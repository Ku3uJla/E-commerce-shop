package order

import "time"

// Топики RabbitMQ (exchanges) и типы событий саги заказа. JSON-нагрузки – общий
// публичный контракт с сервисами оплаты и уведомлений.
const (
	TopicOrderEvents   = "order.events"
	TopicPaymentEvents = "payment.events"

	EventOrderCreated       = "OrderCreated"
	EventOrderConfirmed     = "OrderConfirmed" // RabbitMQ contract
	EventOrderPaid          = "OrderPaid"
	EventOrderImported      = "OrderImported"
	EventOrderCancelled     = "OrderCancelled"
	EventOrderStatusChanged = "OrderStatusChanged"

	EventPaymentCompleted = "PaymentCompleted"
	EventPaymentFailed    = "PaymentFailed"
)

// Event – доменное событие, ожидающее записи в outbox.
type Event struct {
	Type        string
	AggregateID string // ключ сообщения (correlation id) заказа
	Payload     any
	Timestamp   time.Time
}

type OrderItemPayload struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unitPrice"`
}

type OrderCreatedPayload struct {
	OrderID       string             `json:"orderId"`
	UserID        string             `json:"userId"`
	TotalAmount   int64              `json:"totalAmount"` // в копейках
	CreatedAt     time.Time          `json:"createdAt"`
	ManualPayment bool               `json:"manualPayment,omitempty"`
	Items         []OrderItemPayload `json:"items"`
}

type OrderConfirmedPayload struct {
	OrderID   string `json:"orderId"`
	UserID    string `json:"userId"`
	PaymentID string `json:"transactionId"`
	Amount    int64  `json:"amount"`
}

type OrderCancelledPayload struct {
	OrderID   string `json:"orderId"`
	UserID    string `json:"userId"`
	Reason    string `json:"reason"`
	PaymentID string `json:"transactionId,omitempty"` // заполняется, когда нужен возврат денег
}

type OrderStatusChangedPayload struct {
	OrderID string `json:"orderId"`
	UserID  string `json:"userId"`
	Status  string `json:"status"`
}

// PaymentResultPayload читается из payment.events.
type PaymentResultPayload struct {
	OrderID       string `json:"orderId"`
	TransactionID string `json:"transactionId"`
	Reason        string `json:"reason"`
}
