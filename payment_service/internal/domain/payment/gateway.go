package payment

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
)

// ErrDeclined оборачивает каждый бизнес-отказ шлюза.
var ErrDeclined = errors.New("payment declined")

// Gateway списывает и возвращает деньги через внешнего платёжного провайдера.
// Ошибка, оборачивающая ErrDeclined, – окончательный бизнес-отказ; любая другая
// ошибка техническая, и шаг саги повторяется.
type Gateway interface {
	Charge(ctx context.Context, userID string, amount int64) error
	Refund(ctx context.Context, paymentID string, amount int64) error
}

// SimulatedGateway заменяет настоящего провайдера: отклоняет платежи выше
// maxAmount и случайную долю failureRate остальных.
type SimulatedGateway struct {
	maxAmount   int64
	failureRate float64
}

func NewSimulatedGateway(maxAmount int64, failureRate float64) *SimulatedGateway {
	return &SimulatedGateway{maxAmount: maxAmount, failureRate: failureRate}
}

func (g *SimulatedGateway) Charge(_ context.Context, _ string, amount int64) error {
	if amount <= 0 {
		return fmt.Errorf("%w: invalid amount", ErrDeclined)
	}
	if amount > g.maxAmount {
		return fmt.Errorf("%w: insufficient funds (amount %.2f exceeds limit %.2f)",
			ErrDeclined, float64(amount)/100, float64(g.maxAmount)/100)
	}
	if g.failureRate > 0 && rand.Float64() < g.failureRate {
		return fmt.Errorf("%w: rejected by issuing bank", ErrDeclined)
	}
	return nil
}

func (g *SimulatedGateway) Refund(context.Context, string, int64) error { return nil }
