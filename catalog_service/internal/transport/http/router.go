package http

import (
	"io"
	nethttp "net/http"

	"catalog_service/internal/transport/http/docs"
	"catalog_service/internal/transport/http/handler"
)

// X-Instance-Id on every response shows which replica answered
func NewRouter(h *handler.Handler, instanceID string) nethttp.Handler {
	mux := nethttp.NewServeMux()

	mux.HandleFunc("GET /healthz", h.Health)

	mux.HandleFunc("POST /products", adminOnly(h.CreateProduct))
	mux.HandleFunc("POST /api/catalog/products", adminOnly(h.Create))
	mux.HandleFunc("POST /api/v1/products", adminOnly(h.Create))
	for _, prefix := range []string{"/products", "/api/catalog/products", "/api/v1/products"} {
		mux.HandleFunc("GET "+prefix, h.List)
		mux.HandleFunc("GET "+prefix+"/{id}", h.Get)
		mux.HandleFunc("PUT "+prefix+"/{id}", adminOnly(h.Update))
		mux.HandleFunc("DELETE "+prefix+"/{id}", adminOnly(h.Delete))
	}

	docs.Register(mux)

	return withInstanceHeader(instanceID, mux)
}

func withInstanceHeader(instanceID string, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("X-Instance-Id", instanceID)
		next.ServeHTTP(w, r)
	})
}

func adminOnly(next nethttp.HandlerFunc) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.Header.Get("X-User-Role") != "admin" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(nethttp.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"admin role required"}`)
			return
		}
		next(w, r)
	}
}
