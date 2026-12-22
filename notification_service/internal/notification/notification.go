// Пакет notification превращает события саги в уведомления пользователям.
package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"marketplace/observability"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"notification_service/internal/messaging"
)

const (
	TopicOrderEvents   = "order.events"
	TopicPaymentEvents = "payment.events"
)

// Notification – сообщение, доставляемое пользователю.
type Notification struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	OrderID   string    `json:"orderId"`
	Event     string    `json:"event"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

// Sender доставляет уведомление по каналу (email, SMS, push...).
type Sender interface {
	Send(ctx context.Context, n Notification) error
}

// LogSender имитирует отправку e-mail, записывая её в лог.
type LogSender struct{}

func (LogSender) Send(_ context.Context, n Notification) error {
	log.Printf("Отправлено уведомление клиенту %s [%s]: %s", n.UserID, n.Event, n.Message)
	return nil
}

// eventPayload – объединение полей, используемых из событий заказов и платежей.
type eventPayload struct {
	OrderID     string `json:"orderId"`
	UserID      string `json:"userId"`
	Amount      int64  `json:"amount"`
	TotalAmount int64  `json:"totalAmount"` // в событии OrderCreated
	Reason      string `json:"reason"`
	Status      string `json:"status"`
}

// Service формирует уведомления из событий и хранит последние в памяти, чтобы их
// можно было посмотреть по HTTP.
type Service struct {
	sender Sender
	limit  int

	mu    sync.RWMutex
	items []Notification
	seen  map[string]struct{} // тип события + id заказа: дубликаты доставляются один раз
}

func NewService(sender Sender) *Service {
	return &Service{sender: sender, limit: 1000, seen: map[string]struct{}{}}
}

// Handle – обработчик RabbitMQ для order.events и payment.events.
func (s *Service) Handle(ctx context.Context, env messaging.Envelope) error {
	var p eventPayload
	if err := json.Unmarshal(env.Payload, &p); err != nil || p.UserID == "" {
		return nil // уведомлять не о чем
	}
	if p.Amount == 0 {
		p.Amount = p.TotalAmount
	}
	message, ok := render(env.Type, p)
	if !ok {
		return nil
	}

	// OrderStatusChanged может законно повторяться с другим статусом.
	dedupKey := env.Type + "/" + p.OrderID + "/" + p.Status
	s.mu.RLock()
	_, dup := s.seen[dedupKey]
	s.mu.RUnlock()
	if dup {
		return nil
	}

	n := Notification{
		ID:        uuid.NewString(),
		UserID:    p.UserID,
		OrderID:   p.OrderID,
		Event:     env.Type,
		Message:   message,
		CreatedAt: time.Now().UTC(),
	}
	sendCtx, span := observability.Begin(ctx, "send_notification")
	err := s.sender.Send(sendCtx, n)
	span.End()
	if err != nil {
		return err // потребитель повторит попытку
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen[dedupKey] = struct{}{}
	s.items = append(s.items, n)
	if len(s.items) > s.limit {
		s.items = s.items[len(s.items)-s.limit:]
	}
	return nil
}

// ListByUser возвращает уведомления пользователя, сначала новые.
func (s *Service) ListByUser(userID string) []Notification {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Notification{}
	for _, n := range s.items {
		if n.UserID == userID {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func render(eventType string, p eventPayload) (string, bool) {
	short := p.OrderID
	if len(short) > 8 {
		short = short[:8]
	}
	money := fmt.Sprintf("%.2f", float64(p.Amount)/100)

	switch eventType {
	case "OrderCreated":
		return fmt.Sprintf("Order %s received (total %s). Waiting for payment.", short, money), true
	case "PaymentCompleted":
		return fmt.Sprintf("Payment of %s for order %s succeeded.", money, short), true
	case "PaymentFailed":
		return fmt.Sprintf("Payment for order %s failed: %s.", short, p.Reason), true
	case "OrderCancelled":
		return fmt.Sprintf("Order %s was cancelled: %s.", short, p.Reason), true
	case "PaymentRefunded":
		return fmt.Sprintf("%s for order %s has been refunded.", money, short), true
	case "OrderStatusChanged":
		return fmt.Sprintf("Order %s is now %s.", short, p.Status), true
	default: // например, OrderConfirmed дублирует для пользователя PaymentCompleted
		return "", false
	}
}
