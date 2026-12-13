package payment

import (
	"context"
	"errors"
	"log"
	"time"
)

// Repository сохраняет платежи. Create возвращает ErrAlreadyExists, если у
// заказа уже есть платёж (уникальный order_id).
type Repository interface {
	Create(ctx context.Context, p *Payment) error
	Update(ctx context.Context, p *Payment) error
	GetByOrderID(ctx context.Context, orderID string) (*Payment, error)
}

// Publisher отправляет событие в payment.events с ключом – id заказа.
type Publisher interface {
	Publish(ctx context.Context, eventType, key string, payload any) error
}

// Service реализует шаг оплаты в саге.
type Service interface {
	HandleOrderCreated(ctx context.Context, e OrderCreatedPayload) error
	HandleOrderCancelled(ctx context.Context, e OrderCancelledPayload) error
	GetByOrderID(ctx context.Context, orderID string) (*Payment, error)
}

type paymentSrv struct {
	repo      Repository
	gateway   Gateway
	publisher Publisher
}

func NewService(repo Repository, gateway Gateway, publisher Publisher) *paymentSrv {
	return &paymentSrv{repo: repo, gateway: gateway, publisher: publisher}
}

// HandleOrderCreated списывает деньги с клиента и сообщает результат.
//
// Идемпотентность: платёж сохраняется до публикации результата. Если событие
// доставлено повторно (например, публикация не удалась или сервис упал),
// сохранённый платёж находится и его исход публикуется заново, поэтому клиента
// никогда не спишут дважды.
func (srv *paymentSrv) HandleOrderCreated(ctx context.Context, e OrderCreatedPayload) error {
	existing, err := srv.repo.GetByOrderID(ctx, e.OrderID)
	switch {
	case err == nil:
		log.Printf("payment: order %s already processed (%s), re-publishing result", e.OrderID, existing.Status)
		return srv.publishResult(ctx, existing)
	case !errors.Is(err, ErrPaymentNotFound):
		return err
	}

	chargeErr := srv.gateway.Charge(ctx, e.UserID, e.TotalAmount)
	if chargeErr != nil && !errors.Is(chargeErr, ErrDeclined) {
		return chargeErr // техническая проблема: повторяем событие
	}

	p := newPayment(e.OrderID, e.UserID, e.TotalAmount, chargeErr)
	if err := srv.repo.Create(ctx, p); err != nil {
		if errors.Is(err, ErrAlreadyExists) { // параллельная доставка успела раньше
			return srv.HandleOrderCreated(ctx, e)
		}
		return err
	}
	log.Printf("payment: order %s amount %d -> %s %s", e.OrderID, e.TotalAmount, p.Status, p.Reason)
	return srv.publishResult(ctx, p)
}

// HandleOrderCancelled – компенсация на стороне оплаты: при отмене оплаченного
// заказа деньги возвращаются.
func (srv *paymentSrv) HandleOrderCancelled(ctx context.Context, e OrderCancelledPayload) error {
	p, err := srv.repo.GetByOrderID(ctx, e.OrderID)
	if errors.Is(err, ErrPaymentNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	switch p.Status {
	case StatusFailed:
		return nil // ничего не списывалось
	case StatusRefunded:
		return srv.publishResult(ctx, p) // повторная доставка: убеждаемся, что результат опубликован
	}

	if err := srv.gateway.Refund(ctx, p.ID, p.Amount); err != nil {
		return err
	}
	p.Status = StatusRefunded
	p.Reason = e.Reason
	p.UpdatedAt = time.Now().UTC()
	if err := srv.repo.Update(ctx, p); err != nil {
		return err
	}
	log.Printf("payment: order %s cancelled, payment %s refunded", e.OrderID, p.ID)
	return srv.publishResult(ctx, p)
}

func (srv *paymentSrv) GetByOrderID(ctx context.Context, orderID string) (*Payment, error) {
	return srv.repo.GetByOrderID(ctx, orderID)
}

func (srv *paymentSrv) publishResult(ctx context.Context, p *Payment) error {
	eventType := map[Status]string{
		StatusCompleted: EventPaymentCompleted,
		StatusFailed:    EventPaymentFailed,
		StatusRefunded:  EventPaymentRefunded,
	}[p.Status]
	return srv.publisher.Publish(ctx, eventType, p.OrderID, ResultPayload{
		OrderID:       p.OrderID,
		UserID:        p.UserID,
		TransactionID: p.ID,
		Amount:        p.Amount,
		Reason:        p.Reason,
	})
}
