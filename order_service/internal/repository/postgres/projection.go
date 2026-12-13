package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"order_service/internal/domain/order"
)

type orderView struct {
	ID           string       `gorm:"type:uuid;primaryKey"`
	UserID       string       `gorm:"type:uuid;not null;index"`
	Status       order.Status `gorm:"not null"`
	Total        int64        `gorm:"not null"`
	CancelReason string
	PaymentID    string
	CreatedAt    time.Time `gorm:"not null;autoCreateTime:false"`
	UpdatedAt    time.Time `gorm:"not null;autoUpdateTime:false"`
	Version      int       `gorm:"not null"`
	Items        []byte    `gorm:"type:jsonb;not null"`
}

func (orderView) TableName() string { return "order_read_models" }

type Projection struct {
	db *gorm.DB
}

func NewProjection(db *gorm.DB) *Projection { return &Projection{db: db} }

func (p *Projection) Migrate() error { return p.db.AutoMigrate(&orderView{}) }

func (p *Projection) GetByID(ctx context.Context, id string) (*order.Order, error) {
	var row orderView
	if err := p.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, order.ErrOrderNotFound
		}
		return nil, err
	}
	return row.toOrder()
}

func (p *Projection) ListByUser(ctx context.Context, userID string) ([]*order.Order, error) {
	var rows []orderView
	if err := p.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	orders := make([]*order.Order, 0, len(rows))
	for _, row := range rows {
		o, err := row.toOrder()
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, nil
}

func (p *Projection) Apply(ctx context.Context, event order.StoredEvent) error {
	db := p.db.WithContext(ctx)
	current, err := p.GetByID(ctx, event.OrderID)
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		current, err = order.Rehydrate(event.OrderID, nil)
	case err == nil && current.Version() >= event.Version:
		return nil // Kafka may deliver the same version again.
	}
	if err != nil {
		return err
	}
	priorVersion := current.Version()
	if err := current.Apply(event); err != nil {
		return err
	}
	row, err := viewOf(current)
	if err != nil {
		return err
	}
	// Protect the projection during rebalances when a previous consumer may still be writing.
	result := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		UpdateAll: true,
		Where: clause.Where{Exprs: []clause.Expression{
			clause.Expr{SQL: "order_read_models.version = ?", Vars: []any{priorVersion}},
		}},
	}).Create(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return order.ErrConcurrentUpdate
	}
	return result.Error
}

func viewOf(o *order.Order) (orderView, error) {
	items := make([]order.OrderItemPayload, 0, len(o.Items()))
	for _, item := range o.Items() {
		items = append(items, order.OrderItemPayload{
			ProductID: item.ProductID(), Quantity: item.Quantity(), UnitPrice: item.UnitPrice(),
		})
	}
	raw, err := json.Marshal(items)
	return orderView{
		ID: o.ID(), UserID: o.UserID(), Status: o.Status(), Total: o.Total(),
		CancelReason: o.CancelReason(), PaymentID: o.PaymentID(), CreatedAt: o.CreatedAt(),
		UpdatedAt: o.UpdatedAt(), Version: o.Version(), Items: raw,
	}, err
}

func (v orderView) toOrder() (*order.Order, error) {
	var payload []order.OrderItemPayload
	if err := json.Unmarshal(v.Items, &payload); err != nil {
		return nil, err
	}
	items := make([]order.Item, 0, len(payload))
	for _, item := range payload {
		items = append(items, order.ReconstituteItem(item.ProductID, item.Quantity, item.UnitPrice))
	}
	return order.Reconstitute(v.ID, v.UserID, v.Status, v.Total, v.CancelReason, v.PaymentID,
		v.CreatedAt, v.UpdatedAt, v.Version, items), nil
}
