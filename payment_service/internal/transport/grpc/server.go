// Пакет grpc отдаёт gRPC-сервис PaymentService (CheckPaymentStatus).
package grpc

import (
	"context"
	"log"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment_service/internal/paymentpb"
)

// Server реализует paymentpb.PaymentServiceServer.
type Server struct {
	paymentpb.UnimplementedPaymentServiceServer
}

// CheckPaymentStatus возвращает статус платежа. Если в запросе simulate_failure
// = true, сервер имитирует сбой и отвечает кодом UNAVAILABLE.
func (Server) CheckPaymentStatus(_ context.Context, req *paymentpb.PaymentRequest) (*paymentpb.PaymentResponse, error) {
	if req.SimulateFailure {
		log.Printf("grpc: order %s -> UNAVAILABLE (simulate_failure)", req.OrderId)
		return nil, status.Error(codes.Unavailable, "payment system is unavailable (simulated)")
	}
	log.Printf("grpc: order %s -> SUCCESS", req.OrderId)
	return &paymentpb.PaymentResponse{
		TransactionId: uuid.NewString(),
		Status:        "SUCCESS",
		Message:       "payment confirmed",
	}, nil
}
