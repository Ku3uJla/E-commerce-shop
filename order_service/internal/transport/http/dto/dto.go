package dto

import "time"

// ItemRequest – одна позиция заказа в запросе на создание.
type ItemRequest struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// CreateOrderRequest – тело запроса эндпоинта создания заказа.
type CreateOrderRequest struct {
	UserID string        `json:"userId"`
	Items  []ItemRequest `json:"items"`
}

// ChangeStatusRequest – тело запроса эндпоинта смены статуса.
type ChangeStatusRequest struct {
	Status string `json:"status"`
}

// ItemResponse – публичное представление позиции заказа.
type ItemResponse struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unitPrice"`
}

// OrderResponse – публичное представление заказа.
type OrderResponse struct {
	ID           string         `json:"id"`
	UserID       string         `json:"userId"`
	Status       string         `json:"status"`
	Total        int64          `json:"total"`
	CancelReason string         `json:"cancelReason,omitempty"`
	PaymentID    string         `json:"paymentId,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	Items        []ItemResponse `json:"items"`
}

// OrderListResponse оборачивает список заказов.
type OrderListResponse struct {
	Items []OrderResponse `json:"items"`
	Count int             `json:"count"`
}

// ErrorResponse – единый формат ошибки.
type ErrorResponse struct {
	Error string `json:"error"`
}
