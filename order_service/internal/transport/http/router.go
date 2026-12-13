package http

import (
	nethttp "net/http"

	"order_service/internal/transport/http/docs"
	"order_service/internal/transport/http/handler"
)

// NewRouter подключает HTTP-маршруты сервиса заказов.
func NewRouter(h *handler.Handler, instanceID string) nethttp.Handler {
	mux := nethttp.NewServeMux()

	mux.HandleFunc("GET /healthz", h.Health)
	mux.HandleFunc("POST /orders", h.CreateManual)
	mux.HandleFunc("POST /orders/{id}/pay", h.Pay)
	mux.HandleFunc("POST /orders/{id}/cancel", h.Cancel)
	mux.HandleFunc("GET /orders/{id}", h.Get)
	mux.HandleFunc("POST /api/orders", h.Create)
	mux.HandleFunc("GET /api/orders", h.List)
	mux.HandleFunc("GET /api/orders/{id}", h.Get)
	mux.HandleFunc("PATCH /api/orders/{id}/status", h.ChangeStatus)
	mux.HandleFunc("GET /api/orders/check-payment/{orderId}", h.CheckPayment)

	docs.Register(mux)

	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("X-Instance-Id", instanceID)
		mux.ServeHTTP(w, r)
	})
}
