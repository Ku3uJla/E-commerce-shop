package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"marketplace/observability"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"order_service/internal/config"
	"order_service/internal/eventstream"
	repository "order_service/internal/repository/postgres"
)

func main() {
	defer observability.Start("analytics-service")()
	cfg := config.Load()
	database := cfg.DB
	admin := database
	admin.Name = "postgres"
	if err := repository.EnsureDatabase(admin.DSN(), database.Name); err != nil {
		log.Fatal(err)
	}
	db, err := repository.Connect(database.DSN())
	if err != nil {
		log.Fatal(err)
	}
	projection := repository.NewProjection(db)
	if err := projection.Migrate(); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go eventstream.Consume(ctx, eventstream.Brokers(os.Getenv("KAFKA_BROKERS")), "orders-analytics", projection.Apply)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /analytics/summary", func(w http.ResponseWriter, r *http.Request) {
		summary, err := projection.Summary(r.Context())
		if err != nil {
			log.Printf("analytics summary: %v", err)
			http.Error(w, "summary unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(summary)
	})
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: observability.HTTP(mux), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("analytics service listening on %s", cfg.HTTPAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
