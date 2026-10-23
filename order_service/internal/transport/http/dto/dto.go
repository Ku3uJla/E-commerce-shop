package dto

import "time"

type ItemRequest struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type CreateOrderRequest struct {
	UserID string        `json:"userId"`
	Items  []ItemRequest `json:"items"`
}

type ItemResponse struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type OrderResponse struct {
	ID        string         `json:"id"`
	UserID    string         `json:"userId"`
	CreatedAt time.Time      `json:"createdAt"`
	Items     []ItemResponse `json:"items"`
}

type OrderListResponse struct {
	Items []OrderResponse `json:"items"`
	Count int             `json:"count"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
