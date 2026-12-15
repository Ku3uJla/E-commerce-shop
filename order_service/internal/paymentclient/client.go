// Пакет paymentclient – gRPC-клиент сервиса оплаты, обёрнутый в Circuit Breaker.
package paymentclient

import (
	"context"
	"log"
	"marketplace/observability"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"order_service/internal/paymentpb"
)

const callTimeout = 3 * time.Second // таймаут одного вызова

// Client вызывает PaymentService.CheckPaymentStatus через Circuit Breaker.
type Client struct {
	conn    *grpc.ClientConn
	api     paymentpb.PaymentServiceClient
	breaker *gobreaker.CircuitBreaker[*paymentpb.PaymentResponse]
}

func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithStatsHandler(observability.GRPCClient()), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	breaker := gobreaker.NewCircuitBreaker[*paymentpb.PaymentResponse](gobreaker.Settings{
		Name:        "payment-grpc",
		MaxRequests: 1,                // в HALF-OPEN пропускаем один пробный запрос
		Interval:    30 * time.Second, // окно, за которое считаются ошибки в CLOSED
		Timeout:     10 * time.Second, // reset timeout: сколько цепь остаётся OPEN
		// Цепь открывается, когда доля ошибок >= 50% (минимум 5 запросов в окне).
		ReadyToTrip: func(c gobreaker.Counts) bool {
			return c.Requests >= 5 && float64(c.TotalFailures)/float64(c.Requests) >= 0.5
		},
		OnStateChange: func(name string, from, to gobreaker.State) {
			log.Printf("circuit breaker %q: %s -> %s", name, stateName(from), stateName(to))
		},
	})
	return &Client{conn: conn, api: paymentpb.NewPaymentServiceClient(conn), breaker: breaker}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// CheckPayment возвращает статус платежа. Когда вызов не удался или цепь
// разомкнута (OPEN), вместо ошибки возвращается fallback-ответ PROCESSING.
func (c *Client) CheckPayment(ctx context.Context, orderID string, amount float64, simulateFailure bool) *paymentpb.PaymentResponse {
	resp, err := c.breaker.Execute(func() (*paymentpb.PaymentResponse, error) {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		return c.api.CheckPaymentStatus(ctx, &paymentpb.PaymentRequest{
			OrderId: orderID, Amount: amount, SimulateFailure: simulateFailure,
		})
	})
	if err != nil {
		log.Printf("payment call failed (breaker %s): %v -> fallback", stateName(c.breaker.State()), err)
		return fallback()
	}
	return resp
}

// fallback – ответ, когда платёжная система недоступна.
func fallback() *paymentpb.PaymentResponse {
	return &paymentpb.PaymentResponse{
		TransactionId: "fallback-tx",
		Status:        "PROCESSING",
		Message:       "Платёжная система временно недоступна, попробуйте позже",
	}
}

func stateName(s gobreaker.State) string {
	switch s {
	case gobreaker.StateClosed:
		return "CLOSED"
	case gobreaker.StateOpen:
		return "OPEN"
	default:
		return "HALF-OPEN"
	}
}
