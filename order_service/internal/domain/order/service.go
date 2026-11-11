package order

import (
	"context"
	"errors"
	"log"

	"github.com/google/uuid"
)

// Repository сохраняет заказы. Create и Update обязаны записывать заказ и
// переданные события (transactional outbox) в одной транзакции.
type Repository interface {
	Create(ctx context.Context, order *Order, events []Event) error
	Update(ctx context.Context, order *Order, events []Event) error
	GetByID(ctx context.Context, id string) (*Order, error)
	ListByUser(ctx context.Context, userID string) ([]*Order, error)
}

// PriceProvider возвращает актуальные цены каталога (в копейках) для заданных
// товаров. Неизвестных товаров в результате нет.
type PriceProvider interface {
	Prices(ctx context.Context, productIDs []string) (map[string]int64, error)
}

// Service предоставляет транспортному слою сценарии работы с заказами.
type Service interface {
	Place(ctx context.Context, userID string, items []Item) (*Order, error)
	Get(ctx context.Context, id string) (*Order, error)
	ListByUser(ctx context.Context, userID string) ([]*Order, error)
	ChangeStatus(ctx context.Context, id string, status Status) (*Order, error)

	// Реакции саги на payment.events.
	HandlePaymentCompleted(ctx context.Context, orderID, paymentID string) error
	HandlePaymentFailed(ctx context.Context, orderID, reason string) error
}

type orderSrv struct {
	repo    Repository
	catalog PriceProvider
}

func NewService(repo Repository, catalog PriceProvider) *orderSrv {
	return &orderSrv{repo: repo, catalog: catalog}
}

// Place оценивает позиции по каталогу, сохраняет заказ PENDING и событие
// OrderCreated, с которого начинается сага.
func (srv *orderSrv) Place(ctx context.Context, userID string, items []Item) (*Order, error) {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ProductID())
	}
	prices, err := srv.catalog.Prices(ctx, ids)
	if err != nil {
		return nil, err
	}

	o, err := New(userID, items, prices)
	if err != nil {
		return nil, err
	}
	if err := srv.repo.Create(ctx, o, o.PullEvents()); err != nil {
		return nil, err
	}
	log.Printf("saga: order %s created (%s, total %d), event OrderCreated queued", o.ID(), o.Status(), o.Total())
	return o, nil
}

func (srv *orderSrv) Get(ctx context.Context, id string) (*Order, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrInvalidID
	}
	return srv.repo.GetByID(ctx, id)
}

func (srv *orderSrv) ListByUser(ctx context.Context, userID string) ([]*Order, error) {
	if _, err := uuid.Parse(userID); err != nil {
		return nil, ErrInvalidID
	}
	return srv.repo.ListByUser(ctx, userID)
}

func (srv *orderSrv) ChangeStatus(ctx context.Context, id string, status Status) (*Order, error) {
	o, err := srv.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := o.ChangeStatus(status); err != nil {
		return nil, err
	}
	if err := srv.repo.Update(ctx, o, o.PullEvents()); err != nil {
		return nil, err
	}
	return o, nil
}

func (srv *orderSrv) HandlePaymentCompleted(ctx context.Context, orderID, paymentID string) error {
	return srv.react(ctx, orderID, func(o *Order) bool { return o.Confirm(paymentID) })
}

// HandlePaymentFailed выполняет компенсирующую транзакцию: отменяет заказ.
func (srv *orderSrv) HandlePaymentFailed(ctx context.Context, orderID, reason string) error {
	return srv.react(ctx, orderID, func(o *Order) bool { return o.CancelByPayment(reason) })
}

// react загружает заказ, применяет шаг саги и сохраняет его. События
// доставляются как минимум один раз, поэтому шаг, который уже неприменим,
// пропускается, а при конкурентном изменении операция повторяется со свежим
// состоянием.
func (srv *orderSrv) react(ctx context.Context, orderID string, apply func(*Order) bool) error {
	for attempt := 0; attempt < 3; attempt++ {
		o, err := srv.repo.GetByID(ctx, orderID)
		if errors.Is(err, ErrOrderNotFound) {
			log.Printf("saga: order %s not found, event skipped", orderID)
			return nil
		}
		if err != nil {
			return err
		}
		before := o.Status()
		if !apply(o) {
			log.Printf("saga: order %s is %s, event ignored", orderID, o.Status())
			return nil
		}
		events := o.PullEvents()
		err = srv.repo.Update(ctx, o, events)
		if err == nil {
			log.Printf("saga: order %s %s -> %s, event %s queued", orderID, before, o.Status(), events[len(events)-1].Type)
		}
		if !errors.Is(err, ErrConcurrentUpdate) {
			return err
		}
	}
	return ErrConcurrentUpdate
}
