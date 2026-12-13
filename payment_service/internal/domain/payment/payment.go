package payment

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrPaymentNotFound = errors.New("payment not found")
	ErrAlreadyExists   = errors.New("payment for this order already exists")
)

// Status – состояние платежа.
type Status string

const (
	StatusCompleted Status = "COMPLETED"
	StatusFailed    Status = "FAILED"
	StatusRefunded  Status = "REFUNDED"
)

// Payment – результат списания денег с клиента за один заказ. На заказ
// приходится не более одного платежа, что делает шаг саги идемпотентным.
type Payment struct {
	ID        string
	OrderID   string
	UserID    string
	Amount    int64 // в копейках
	Status    Status
	Reason    string // почему платёж не прошёл
	CreatedAt time.Time
	UpdatedAt time.Time
}

func newPayment(orderID, userID string, amount int64, chargeErr error) *Payment {
	now := time.Now().UTC()
	p := &Payment{
		ID:        uuid.NewString(),
		OrderID:   orderID,
		UserID:    userID,
		Amount:    amount,
		Status:    StatusCompleted,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if chargeErr != nil {
		p.Status = StatusFailed
		p.Reason = chargeErr.Error()
	}
	return p
}
