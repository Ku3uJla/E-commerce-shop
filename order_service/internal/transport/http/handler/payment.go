package handler

import (
	"context"
	"net/http"

	"order_service/internal/paymentpb"
)

// PaymentChecker запрашивает статус платежа у сервиса оплаты (gRPC + Circuit
// Breaker); при недоступности сервиса возвращает fallback-ответ.
type PaymentChecker interface {
	CheckPayment(ctx context.Context, orderID string, amount float64, simulateFailure bool) *paymentpb.PaymentResponse
}

// WithPayments подключает клиента сервиса оплаты.
func (h *Handler) WithPayments(p PaymentChecker) *Handler {
	h.payments = p
	return h
}

// CheckPayment обрабатывает GET /api/orders/check-payment/{orderId}.
// Параметр ?simulateFailure=true просит сервис оплаты имитировать сбой.
func (h *Handler) CheckPayment(w http.ResponseWriter, r *http.Request) {
	if h.payments == nil {
		writeError(w, http.StatusServiceUnavailable, "payment client is not configured")
		return
	}
	resp := h.payments.CheckPayment(r.Context(), r.PathValue("orderId"), 0, r.URL.Query().Get("simulateFailure") == "true")
	writeJSON(w, http.StatusOK, map[string]string{
		"transaction_id": resp.TransactionId,
		"status":         resp.Status,
		"message":        resp.Message,
	})
}
