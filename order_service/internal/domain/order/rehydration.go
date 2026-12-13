package order

import (
	"encoding/json"
	"fmt"
	"time"
)

const EventTopic = "orders-events"

type StoredEvent struct {
	EventID   string          `json:"eventId"`
	OrderID   string          `json:"orderId"`
	Type      string          `json:"eventType"`
	Payload   json.RawMessage `json:"payload"`
	Timestamp time.Time       `json:"timestamp"`
	Version   int             `json:"version"`
}

// ImportedPayload captures the state available in the pre-Event Sourcing tables.
type ImportedPayload struct {
	OrderCreatedPayload
	Status       Status `json:"status"`
	CancelReason string `json:"cancelReason,omitempty"`
	PaymentID    string `json:"transactionId,omitempty"`
}

func Rehydrate(id string, history []StoredEvent) (*Order, error) {
	o := &Order{id: id}
	for _, event := range history {
		if err := o.Apply(event); err != nil {
			return nil, err
		}
	}
	return o, nil
}

// Apply replays a committed event without recording a new one.
func (o *Order) Apply(event StoredEvent) error {
	if event.OrderID != o.id || event.Version != o.version+1 {
		return fmt.Errorf("out of sequence event %s (order %s, version %d)", event.EventID, event.OrderID, event.Version)
	}
	first := event.Type == EventOrderCreated || event.Type == EventOrderImported
	if first != (o.version == 0) {
		return fmt.Errorf("invalid first event for order %s at version %d", o.id, event.Version)
	}

	var payload any
	var err error
	switch event.Type {
	case EventOrderCreated:
		payload, err = decode[OrderCreatedPayload](event.Payload)
	case EventOrderImported:
		payload, err = decode[ImportedPayload](event.Payload)
	case EventOrderPaid:
		payload, err = decode[OrderConfirmedPayload](event.Payload)
	case EventOrderCancelled:
		payload, err = decode[OrderCancelledPayload](event.Payload)
	case EventOrderStatusChanged:
		payload, err = decode[OrderStatusChangedPayload](event.Payload)
	default:
		return fmt.Errorf("unknown order event type %q", event.Type)
	}
	if err != nil {
		return fmt.Errorf("decode event %s: %w", event.EventID, err)
	}
	o.apply(Event{Type: event.Type, AggregateID: event.OrderID, Payload: payload, Timestamp: event.Timestamp})
	return nil
}

func decode[T any](raw json.RawMessage) (T, error) {
	var payload T
	err := json.Unmarshal(raw, &payload)
	return payload, err
}

func (o *Order) apply(event Event) {
	switch p := event.Payload.(type) {
	case OrderCreatedPayload:
		o.applyCreated(p)
	case ImportedPayload:
		o.applyCreated(p.OrderCreatedPayload)
		o.status, o.cancelReason, o.paymentID = p.Status, p.CancelReason, p.PaymentID
	case OrderConfirmedPayload:
		o.status, o.paymentID = StatusConfirmed, p.PaymentID
	case OrderCancelledPayload:
		o.status, o.cancelReason = StatusCancelled, p.Reason
	case OrderStatusChangedPayload:
		o.status = Status(p.Status)
	}
	o.updatedAt = event.Timestamp
	o.version++
}

func (o *Order) applyCreated(p OrderCreatedPayload) {
	o.userID, o.total, o.createdAt = p.UserID, p.TotalAmount, p.CreatedAt
	o.manualPayment, o.status = p.ManualPayment, StatusPending
	o.items = make([]Item, 0, len(p.Items))
	for _, item := range p.Items {
		o.items = append(o.items, ReconstituteItem(item.ProductID, item.Quantity, item.UnitPrice))
	}
}
