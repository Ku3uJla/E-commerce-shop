package payment

// Топики RabbitMQ (exchanges) и типы событий саги заказа (см. order_service).
const (
	TopicOrderEvents   = "order.events"
	TopicPaymentEvents = "payment.events"

	EventOrderCreated   = "OrderCreated"
	EventOrderCancelled = "OrderCancelled"

	EventPaymentCompleted = "PaymentCompleted"
	EventPaymentFailed    = "PaymentFailed"
	EventPaymentRefunded  = "PaymentRefunded"
)

// OrderCreatedPayload читается из order.events.
type OrderCreatedPayload struct {
	OrderID     string `json:"orderId"`
	UserID      string `json:"userId"`
	TotalAmount int64  `json:"totalAmount"`
}

// OrderCancelledPayload читается из order.events.
type OrderCancelledPayload struct {
	OrderID string `json:"orderId"`
	UserID  string `json:"userId"`
	Reason  string `json:"reason"`
}

// ResultPayload публикуется в payment.events для каждого исхода платежа.
type ResultPayload struct {
	OrderID       string `json:"orderId"`
	UserID        string `json:"userId"`
	TransactionID string `json:"transactionId"`
	Amount        int64  `json:"amount"`
	Reason        string `json:"reason,omitempty"`
}
