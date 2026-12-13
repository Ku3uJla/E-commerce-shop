package repository

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"payment_service/internal/domain/payment"
)

// PaymentModel – модель GORM для таблицы payments. Уникальный индекс по order_id
// гарантирует один платёж на заказ.
type PaymentModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	OrderID   uuid.UUID `gorm:"type:uuid;not null;uniqueIndex"`
	UserID    uuid.UUID `gorm:"type:uuid;not null;index"`
	Amount    int64     `gorm:"not null"`
	Status    string    `gorm:"size:20;not null"`
	Reason    string    `gorm:"size:255"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (PaymentModel) TableName() string { return "payments" }

// Connect открывает подключение к PostgreSQL по заданному DSN.
func Connect(dsn string) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: quietLogger()})
}

// quietLogger сохраняет предупреждения GORM, но не логирует «record not found»:
// отсутствие строки – нормальный ответ (например, при проверках идемпотентности
// в саге).
func quietLogger() logger.Interface {
	return logger.New(log.New(os.Stdout, "", log.LstdFlags), logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
	})
}

// EnsureDatabase создаёт базу данных, если её ещё нет.
func EnsureDatabase(adminDSN, name string) error {
	db, err := Connect(adminDSN)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	var exists bool
	if err := db.Raw("SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = ?)", name).Scan(&exists).Error; err != nil {
		return err
	}
	if exists {
		return nil
	}
	return db.Exec("CREATE DATABASE " + pgx.Identifier{name}.Sanitize()).Error
}

// AutoMigrate создаёт или обновляет схему платежей.
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(&PaymentModel{})
}

type paymentRepository struct {
	db *gorm.DB
}

func NewPaymentRepo(db *gorm.DB) *paymentRepository {
	return &paymentRepository{db: db}
}

func (r *paymentRepository) Create(ctx context.Context, p *payment.Payment) error {
	err := r.db.WithContext(ctx).Create(toModel(p)).Error
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // нарушение уникальности
		return payment.ErrAlreadyExists
	}
	return err
}

func (r *paymentRepository) Update(ctx context.Context, p *payment.Payment) error {
	return r.db.WithContext(ctx).Model(&PaymentModel{}).
		Where("id = ?", p.ID).
		Updates(map[string]any{"status": string(p.Status), "reason": p.Reason, "updated_at": p.UpdatedAt}).Error
}

func (r *paymentRepository) GetByOrderID(ctx context.Context, orderID string) (*payment.Payment, error) {
	if _, err := uuid.Parse(orderID); err != nil {
		return nil, payment.ErrPaymentNotFound
	}
	var m PaymentModel
	err := r.db.WithContext(ctx).First(&m, "order_id = ?", orderID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, payment.ErrPaymentNotFound
	}
	if err != nil {
		return nil, err
	}
	return &payment.Payment{
		ID:        m.ID.String(),
		OrderID:   m.OrderID.String(),
		UserID:    m.UserID.String(),
		Amount:    m.Amount,
		Status:    payment.Status(m.Status),
		Reason:    m.Reason,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}, nil
}

func toModel(p *payment.Payment) *PaymentModel {
	return &PaymentModel{
		ID:        uuid.MustParse(p.ID),
		OrderID:   uuid.MustParse(p.OrderID),
		UserID:    uuid.MustParse(p.UserID),
		Amount:    p.Amount,
		Status:    string(p.Status),
		Reason:    p.Reason,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}
