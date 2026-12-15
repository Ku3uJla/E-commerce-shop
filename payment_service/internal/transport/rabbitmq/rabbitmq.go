// Пакет rabbitmq связывает домен платежей с RabbitMQ.
package rabbitmq

import (
	"context"
	"encoding/json"
	"marketplace/observability"

	"payment_service/internal/domain/payment"
	"payment_service/internal/messaging"
)

// OrderEventsHandler направляет order.events в шаги саги оплаты.
func OrderEventsHandler(svc payment.Service) messaging.Handler {
	return func(ctx context.Context, env messaging.Envelope) error {
		switch env.Type {
		case payment.EventOrderCreated:
			var e payment.OrderCreatedPayload
			if err := json.Unmarshal(env.Payload, &e); err != nil {
				return nil // некорректная нагрузка: повтор не поможет
			}
			ctx, span := observability.Begin(ctx, "process_payment")
			defer span.End()
			return svc.HandleOrderCreated(ctx, e)
		case payment.EventOrderCancelled:
			var e payment.OrderCancelledPayload
			if err := json.Unmarshal(env.Payload, &e); err != nil {
				return nil
			}
			return svc.HandleOrderCancelled(ctx, e)
		default:
			return nil
		}
	}
}

// Publisher адаптирует messaging.Publisher к payment.Publisher.
type Publisher struct {
	pub *messaging.Publisher
}

func NewPublisher(pub *messaging.Publisher) *Publisher {
	return &Publisher{pub: pub}
}

func (p *Publisher) Publish(ctx context.Context, eventType, key string, payload any) error {
	env, err := messaging.NewEnvelope("payment-service", eventType, payload)
	if err != nil {
		return err
	}
	env.TraceContext = observability.Headers(ctx)
	return p.pub.Publish(ctx, messaging.Message{Topic: payment.TopicPaymentEvents, Key: key, Envelope: env})
}
