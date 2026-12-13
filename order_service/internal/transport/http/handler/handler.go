package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"order_service/internal/catalog"
	"order_service/internal/domain/order"
	"order_service/internal/transport/http/dto"
)

// Handler содержит HTTP-обработчики сервиса заказов.
type Handler struct {
	svc        order.Service
	instanceID string
	payments   PaymentChecker
}

// New создаёт Handler поверх переданного сервиса заказов.
func New(svc order.Service, instanceID string) *Handler {
	return &Handler{svc: svc, instanceID: instanceID}
}

// Health сообщает, что экземпляр работает. Consul использует его как проверку
// работоспособности.
func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "instance": h.instanceID})
}

// Create обрабатывает POST /api/orders. Заказ создаётся в статусе PENDING; сага
// оплаты асинхронно переводит его в CONFIRMED или CANCELLED.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	h.create(w, r, h.svc.Place)
}

func (h *Handler) CreateManual(w http.ResponseWriter, r *http.Request) {
	h.create(w, r, h.svc.PlaceManual)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request, place func(context.Context, string, []order.Item) (*order.Order, error)) {
	role := r.Header.Get("X-User-Role")
	if role != "user" && role != "admin" {
		writeError(w, http.StatusForbidden, "order creation requires user or admin role")
		return
	}

	var req dto.CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if role == "user" || req.UserID == "" {
		req.UserID = r.Header.Get("X-User-Id")
	}

	items := make([]order.Item, 0, len(req.Items))
	for _, it := range req.Items {
		item, err := order.NewItem(it.ProductID, it.Quantity)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		items = append(items, item)
	}

	o, err := place(r.Context(), req.UserID, items)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResponse(o))
}

// List обрабатывает GET /api/orders?userId=.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("userId")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "userId query parameter is required")
		return
	}
	orders, err := h.svc.ListByUser(r.Context(), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	items := make([]dto.OrderResponse, 0, len(orders))
	for _, o := range orders {
		items = append(items, toResponse(o))
	}
	writeJSON(w, http.StatusOK, dto.OrderListResponse{Items: items, Count: len(items)})
}

// Get обрабатывает GET /api/orders/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	o, err := h.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(o))
}

// ChangeStatus обрабатывает PATCH /api/orders/{id}/status.
func (h *Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangeStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	status, err := order.ParseStatus(req.Status)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	o, err := h.svc.ChangeStatus(r.Context(), r.PathValue("id"), status)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(o))
}

func (h *Handler) Pay(w http.ResponseWriter, r *http.Request) {
	writeCommandResponse(w, h.svc.Pay, r)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	writeCommandResponse(w, h.svc.Cancel, r)
}

func writeCommandResponse(w http.ResponseWriter, cmd func(context.Context, string) (*order.Order, error), r *http.Request) {
	o, err := cmd(r.Context(), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(o))
}

func toResponse(o *order.Order) dto.OrderResponse {
	items := make([]dto.ItemResponse, 0, len(o.Items()))
	for _, it := range o.Items() {
		items = append(items, dto.ItemResponse{ProductID: it.ProductID(), Quantity: it.Quantity(), UnitPrice: it.UnitPrice()})
	}
	return dto.OrderResponse{
		ID:           o.ID(),
		UserID:       o.UserID(),
		Status:       string(o.Status()),
		Total:        o.Total(),
		CancelReason: o.CancelReason(),
		PaymentID:    o.PaymentID(),
		CreatedAt:    o.CreatedAt(),
		UpdatedAt:    o.UpdatedAt(),
		Items:        items,
	}
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, order.ErrInvalidID),
		errors.Is(err, order.ErrEmptyOrder),
		errors.Is(err, order.ErrTooManyItems),
		errors.Is(err, order.ErrInvalidQuantity),
		errors.Is(err, order.ErrInvalidStatus),
		errors.Is(err, order.ErrProductNotFound):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, order.ErrInvalidTransition),
		errors.Is(err, order.ErrConcurrentUpdate):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, catalog.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "catalog service unavailable")
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, dto.ErrorResponse{Error: message})
}
