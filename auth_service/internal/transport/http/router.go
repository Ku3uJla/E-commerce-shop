package http

import (
	nethttp "net/http"

	"auth_service/internal/transport/http/docs"
	"auth_service/internal/transport/http/handler"
)

func NewRouter(h *handler.Handler) *nethttp.ServeMux {
	mux := nethttp.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.WriteHeader(nethttp.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	for _, prefix := range []string{"/auth", "/api/auth", "/api/v1/auth"} {
		mux.HandleFunc("POST "+prefix+"/register", h.Register)
		mux.HandleFunc("POST "+prefix+"/login", h.Login)
		mux.HandleFunc("GET "+prefix+"/me", h.Me)
	}

	docs.Register(mux)

	return mux
}
