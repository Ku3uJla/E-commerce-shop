// Пакет messaging – тонкая обёртка над RabbitMQ (rabbitmq/amqp091-go):
// JSON-конверт события, публикатор и цикл потребителя с гарантией «как минимум
// один раз».
//
// Каждый топик (order.events, payment.events) – это durable topic exchange. У
// каждого потребителя своя durable-очередь, привязанная к exchange, поэтому
// каждый подписанный сервис получает каждое событие.
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"marketplace/observability"
	"sync"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

// Envelope – формат передачи каждого события.
type Envelope struct {
	TraceContext map[string]string `json:"traceContext,omitempty"`
	ID           string            `json:"id"`
	Type         string            `json:"type"`
	Source       string            `json:"source"`
	OccurredAt   time.Time         `json:"occurredAt"`
	Payload      json.RawMessage   `json:"payload"`
}

// NewEnvelope упаковывает нагрузку в новый конверт.
func NewEnvelope(source, eventType string, payload any) (Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{
		ID:         uuid.NewString(),
		Type:       eventType,
		Source:     source,
		OccurredAt: time.Now().UTC(),
		Payload:    raw,
	}, nil
}

// Message – конверт, адресованный топику (exchange). Key – идентификатор
// агрегата (id заказа), он передаётся как correlation id. Порядок сохраняется,
// потому что очередь читает один потребитель с prefetch 1.
type Message struct {
	Topic    string
	Key      string
	Envelope Envelope
}

// Publisher отправляет события в RabbitMQ. Он (пере)подключается лениво, поэтому
// перезапуск брокера ломает только те публикации, которые происходят, пока
// брокер недоступен.
type Publisher struct {
	url  string
	mu   sync.Mutex
	conn *amqp.Connection
	ch   *amqp.Channel
}

func NewPublisher(url string) *Publisher {
	return &Publisher{url: url}
}

// Publish отправляет сообщения и возвращается, когда RabbitMQ подтвердил их все.
func (p *Publisher) Publish(ctx context.Context, msgs ...Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.connect(); err != nil {
		return err
	}
	confirms := make([]*amqp.DeferredConfirmation, 0, len(msgs))
	for _, m := range msgs {
		body, err := json.Marshal(m.Envelope)
		if err != nil {
			return err
		}
		dc, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, m.Topic, m.Envelope.Type, false, false, amqp.Publishing{
			ContentType:   "application/json",
			DeliveryMode:  amqp.Persistent,
			MessageId:     m.Envelope.ID,
			CorrelationId: m.Key,
			Type:          m.Envelope.Type,
			Timestamp:     m.Envelope.OccurredAt,
			Body:          body,
		})
		if err != nil {
			p.reset()
			return err
		}
		confirms = append(confirms, dc)
	}
	for _, dc := range confirms {
		ok, err := dc.WaitContext(ctx)
		if err != nil {
			p.reset()
			return err
		}
		if !ok {
			return errors.New("rabbitmq: message was not confirmed by the broker")
		}
	}
	return nil
}

func (p *Publisher) connect() error {
	if p.ch != nil && !p.ch.IsClosed() {
		return nil
	}
	p.reset()
	conn, ch, err := dial(p.url)
	if err != nil {
		return err
	}
	if err := ch.Confirm(false); err != nil {
		conn.Close()
		return err
	}
	p.conn, p.ch = conn, ch
	return nil
}

func (p *Publisher) reset() {
	if p.conn != nil {
		p.conn.Close()
	}
	p.conn, p.ch = nil, nil
}

func (p *Publisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reset()
	return nil
}

// Handler обрабатывает одно событие. Возврат ошибки заставляет потребителя
// повторить попытку.
type Handler func(ctx context.Context, env Envelope) error

// Consume читает topic через durable-очередь queue, пока не завершится ctx.
// Сообщение подтверждается (ack) только после успешной работы обработчика
// (at-least-once), поэтому обработчики должны быть идемпотентными. Сообщение,
// которое постоянно не обрабатывается (или не декодируется), после maxAttempts
// попыток переносится в dead letter очередь <topic>.dlq: оно не блокирует
// очередь и не теряется молча. При обрыве соединения с брокером потребитель
// переподключается.
func Consume(ctx context.Context, url, queue, topic string, handle Handler) {
	for {
		err := consumeOnce(ctx, url, queue, topic, handle)
		if ctx.Err() != nil {
			return
		}
		log.Printf("consumer %s: connection to %s lost (%v), reconnecting...", queue, topic, err)
		if !sleep(ctx, 2*time.Second) {
			return
		}
	}
}

func consumeOnce(ctx context.Context, url, queue, topic string, handle Handler) error {
	conn, ch, err := dial(url)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		return err
	}
	if err := ch.QueueBind(queue, "#", topic, false, nil); err != nil {
		return err
	}
	// Одно неподтверждённое сообщение за раз сохраняет порядок событий заказа.
	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}
	// Публикации в dead letter на этом канале подтверждаются брокером до ack.
	if err := ch.Confirm(false); err != nil {
		return err
	}
	deliveries, err := ch.ConsumeWithContext(ctx, queue, queue+"-"+uuid.NewString()[:8], false, false, false, false, nil)
	if err != nil {
		return err
	}

	const maxAttempts = 5
	log.Printf("consumer %s subscribed to %s", queue, topic)
	for {
		var msg amqp.Delivery
		var ok bool
		select {
		case <-ctx.Done():
			return ctx.Err() // неподтверждённые сообщения будут доставлены повторно после перезапуска
		case msg, ok = <-deliveries:
			if !ok {
				return errors.New("delivery channel closed")
			}
		}

		var env Envelope
		if err := json.Unmarshal(msg.Body, &env); err != nil {
			log.Printf("consumer %s: malformed message %s -> dead letter queue: %v", queue, msg.MessageId, err)
			if err := deadLetter(ctx, ch, queue, topic, msg, err); err != nil {
				return err
			}
		} else {
			for attempt := 1; attempt <= maxAttempts; attempt++ {
				err = observability.Receive(ctx, "consume "+env.Type, env.TraceContext, func(ctx context.Context) error { return handle(ctx, env) })
				if err == nil || ctx.Err() != nil {
					break
				}
				log.Printf("consumer %s: %s %s attempt %d/%d failed: %v", queue, env.Type, env.ID, attempt, maxAttempts, err)
				sleep(ctx, time.Duration(attempt)*500*time.Millisecond)
			}
			if ctx.Err() != nil {
				return ctx.Err() // ack не отправлен: сообщение будет доставлено повторно после перезапуска
			}
			if err != nil {
				log.Printf("consumer %s: giving up on %s %s -> dead letter queue", queue, env.Type, env.ID)
				if err := deadLetter(ctx, ch, queue, topic, msg, err); err != nil {
					return err
				}
			}
		}

		if err := msg.Ack(false); err != nil {
			return err
		}
	}
}

// DeadLetterTopic – exchange (и очередь), куда попадают сообщения топика,
// которые не удалось обработать.
func DeadLetterTopic(topic string) string { return topic + ".dlq" }

// deadLetter копирует неудачное сообщение в его dead letter очередь вместе с
// причиной сбоя и источником, чтобы его можно было изучить и воспроизвести.
func deadLetter(ctx context.Context, ch *amqp.Channel, queue, topic string, msg amqp.Delivery, cause error) error {
	headers := amqp.Table{}
	for k, v := range msg.Headers {
		headers[k] = v
	}
	headers["dlq-reason"] = cause.Error()
	headers["dlq-origin"] = fmt.Sprintf("%s/%s", topic, msg.RoutingKey)
	headers["dlq-consumer-queue"] = queue

	dc, err := ch.PublishWithDeferredConfirmWithContext(ctx, DeadLetterTopic(topic), msg.RoutingKey, false, false, amqp.Publishing{
		Headers:       headers,
		ContentType:   msg.ContentType,
		DeliveryMode:  amqp.Persistent,
		MessageId:     msg.MessageId,
		CorrelationId: msg.CorrelationId,
		Type:          msg.Type,
		Timestamp:     msg.Timestamp,
		Body:          msg.Body,
	})
	if err != nil {
		return fmt.Errorf("write to %s: %w", DeadLetterTopic(topic), err)
	}
	if _, err := dc.WaitContext(ctx); err != nil {
		return fmt.Errorf("write to %s: %w", DeadLetterTopic(topic), err)
	}
	return nil
}

// EnsureTopics объявляет topic exchanges и для каждого из них dead letter
// exchange с очередью. Повторяет попытки, пока брокер запускается.
func EnsureTopics(ctx context.Context, url string, topics ...string) error {
	var lastErr error
	for attempt := 0; attempt < 30; attempt++ {
		if lastErr = declareTopics(url, topics); lastErr == nil {
			return nil
		}
		log.Printf("rabbitmq not ready (%v), retrying...", lastErr)
		if !sleep(ctx, 2*time.Second) {
			return ctx.Err()
		}
	}
	return fmt.Errorf("ensure topics: %w", lastErr)
}

func declareTopics(url string, topics []string) error {
	conn, ch, err := dial(url)
	if err != nil {
		return err
	}
	defer conn.Close()

	for _, t := range topics {
		if err := ch.ExchangeDeclare(t, amqp.ExchangeTopic, true, false, false, false, nil); err != nil {
			return err
		}
		dlq := DeadLetterTopic(t)
		if err := ch.ExchangeDeclare(dlq, amqp.ExchangeFanout, true, false, false, false, nil); err != nil {
			return err
		}
		if _, err := ch.QueueDeclare(dlq, true, false, false, false, nil); err != nil {
			return err
		}
		if err := ch.QueueBind(dlq, "", dlq, false, nil); err != nil {
			return err
		}
	}
	return nil
}

func dial(url string) (*amqp.Connection, *amqp.Channel, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	return conn, ch, nil
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
