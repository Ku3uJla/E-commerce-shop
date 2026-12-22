package main

import (
	"context"
	"errors"
	"log"
	"marketplace/observability"
	"net"
	nethttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	"payment_service/internal/config"
	"payment_service/internal/discovery"
	"payment_service/internal/domain/payment"
	"payment_service/internal/messaging"
	"payment_service/internal/paymentpb"
	repository "payment_service/internal/repository/postgres"
	grpctransport "payment_service/internal/transport/grpc"
	httptransport "payment_service/internal/transport/http"
	rabbitmqtransport "payment_service/internal/transport/rabbitmq"
)

func main() {
	defer observability.Start("payment-service")()
	_ = godotenv.Load()

	cfg := config.Load()
	instanceID := uuid.NewString()[:8]

	admin := cfg.DB
	admin.Name = "postgres"
	if err := repository.EnsureDatabase(admin.DSN(), cfg.DB.Name); err != nil {
		log.Fatalf("failed to ensure database %q: %v", cfg.DB.Name, err)
	}
	db, err := repository.Connect(cfg.DB.DSN())
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := repository.AutoMigrate(db); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	ctx, stopWorkers := context.WithCancel(context.Background())
	if err := messaging.EnsureTopics(ctx, cfg.RabbitMQURL, payment.TopicOrderEvents, payment.TopicPaymentEvents); err != nil {
		log.Fatalf("failed to prepare rabbitmq exchanges: %v", err)
	}
	publisher := messaging.NewPublisher(cfg.RabbitMQURL)
	defer publisher.Close()

	svc := payment.NewService(
		repository.NewPaymentRepo(db),
		payment.NewSimulatedGateway(cfg.MaxAmount, cfg.FailureRate),
		rabbitmqtransport.NewPublisher(publisher),
	)
	go messaging.Consume(ctx, cfg.RabbitMQURL, "payment-service", payment.TopicOrderEvents, rabbitmqtransport.OrderEventsHandler(svc))

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", cfg.GRPCAddr, err)
	}
	grpcServer := grpc.NewServer(grpc.StatsHandler(observability.GRPCServer()))
	paymentpb.RegisterPaymentServiceServer(grpcServer, grpctransport.Server{})
	go func() {
		log.Printf("payment grpc server listening on %s", cfg.GRPCAddr)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("grpc server error: %v", err)
		}
	}()

	server := &nethttp.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      observability.HTTP(httptransport.NewRouter(svc, instanceID)),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("payment service (instance %s) listening on %s, limit %d, failure rate %.2f",
			instanceID, cfg.HTTPAddr, cfg.MaxAmount, cfg.FailureRate)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	consul := discovery.NewClient(cfg.ConsulAddr)
	serviceID := cfg.ServiceName + "-" + instanceID
	registerWithConsul(consul, cfg, serviceID)

	<-stop
	stopWorkers()
	grpcServer.GracefulStop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	if err := consul.Deregister(serviceID); err != nil {
		log.Printf("failed to deregister from consul: %v", err)
	}
	log.Println("payment service stopped")
}

func registerWithConsul(client *discovery.Client, cfg config.Config, serviceID string) {
	reg := discovery.Registration{
		ID:              serviceID,
		Name:            cfg.ServiceName,
		Address:         discovery.LocalIP(),
		Port:            cfg.ServicePort,
		Tags:            []string{"payments", "http"},
		HealthCheckPath: "/healthz",
	}

	for attempt := 1; attempt <= 30; attempt++ {
		if err := client.Register(reg); err == nil {
			log.Printf("registered %s at %s:%d with consul", serviceID, reg.Address, reg.Port)
			return
		} else if attempt == 30 {
			log.Printf("could not register %s with consul: %v", serviceID, err)
			return
		}
		time.Sleep(2 * time.Second)
	}
}
