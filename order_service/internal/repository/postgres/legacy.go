package repository

import (
	"gorm.io/gorm"

	"order_service/internal/domain/order"
)

// Import the last available state once. Keep the old tables readable as a backup.
func importLegacyOrders(db *gorm.DB) error {
	if !db.Migrator().HasTable(&OrderModel{}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(61001)").Error; err != nil {
			return err
		}
		var legacy []OrderModel
		result := tx.Preload("Items", func(query *gorm.DB) *gorm.DB {
			return query.Order("id")
		}).Where("NOT EXISTS (SELECT 1 FROM order_events e WHERE e.order_id = orders.id)").
			FindInBatches(&legacy, 250, func(_ *gorm.DB, _ int) error {
				for _, old := range legacy {
					row, err := legacyEvent(old)
					if err != nil {
						return err
					}
					if err := tx.Create(&row).Error; err != nil {
						return err
					}
				}
				return nil
			})
		return result.Error
	})
}

func legacyEvent(old OrderModel) (eventRow, error) {
	id := old.ID.String()
	status := order.Status(old.Status)
	switch status {
	case "PAID":
		status = order.StatusConfirmed
	case "":
		status = order.StatusPending
	}
	items := make([]order.OrderItemPayload, 0, len(old.Items))
	var itemsTotal int64
	for _, item := range old.Items {
		items = append(items, order.OrderItemPayload{
			ProductID: item.ProductID.String(), Quantity: item.Quantity, UnitPrice: item.UnitPrice,
		})
		itemsTotal += item.UnitPrice * int64(item.Quantity)
	}
	total := old.Total
	if total == 0 {
		total = itemsTotal
	}
	updated := old.UpdatedAt
	if updated.IsZero() {
		updated = old.CreatedAt
	}
	return makeEventRow(order.Event{
		Type: order.EventOrderImported, AggregateID: id, Timestamp: updated,
		Payload: order.ImportedPayload{
			OrderCreatedPayload: order.OrderCreatedPayload{
				OrderID: id, UserID: old.UserID.String(), TotalAmount: total, CreatedAt: old.CreatedAt, Items: items,
			},
			Status: status, CancelReason: old.CancelReason, PaymentID: old.PaymentID,
		},
	}, 1)
}
