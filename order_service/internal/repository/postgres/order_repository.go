package repository

import (
	"context"
	"encoding/json"
	"log"
	"marketplace/observability"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"order_service/internal/domain/order"
	"order_service/internal/messaging"
)

// OrderModel – модель GORM для таблицы orders.
type OrderModel struct {
	ID           uuid.UUID        `gorm:"type:uuid;primaryKey"`
	UserID       uuid.UUID        `gorm:"type:uuid;not null;index"`
	Status       string           `gorm:"size:20;not null;default:PENDING;index"`
	Total        int64            `gorm:"not null;default:0"`
	CancelReason string           `gorm:"size:255"`
	PaymentID    string           `gorm:"size:64"`
	CreatedAt    time.Time        `gorm:"not null"`
	UpdatedAt    time.Time        `gorm:"not null"`
	Version      int              `gorm:"not null;default:0"`
	Items        []OrderItemModel `gorm:"foreignKey:OrderID;constraint:OnDelete:CASCADE"`
}

func (OrderModel) TableName() string { return "orders" }

// OrderItemModel – модель GORM для таблицы order_items.
type OrderItemModel struct {
	ID        uint      `gorm:"primaryKey"`
	OrderID   uuid.UUID `gorm:"type:uuid;not null;index"`
	ProductID uuid.UUID `gorm:"type:uuid;not null"`
	Quantity  int       `gorm:"not null"`
	UnitPrice int64     `gorm:"not null;default:0"`
}

func (OrderItemModel) TableName() string { return "order_items" }

// OutboxModel – событие, ожидающее публикации в RabbitMQ. Записывается в той же
// транзакции, что и изменение заказа (паттерн transactional outbox).
type OutboxModel struct {
	Seq         int64     `gorm:"primaryKey;autoIncrement"`
	EventID     uuid.UUID `gorm:"type:uuid;not null;uniqueIndex"`
	Topic       string    `gorm:"size:100;not null"`
	Key         string    `gorm:"size:100;not null"`
	Envelope    []byte    `gorm:"type:jsonb;not null"`
	CreatedAt   time.Time `gorm:"not null"`
	PublishedAt *time.Time
}

func (OutboxModel) TableName() string { return "outbox" }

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

// EnsureDatabase создаёт базу данных, если её ещё нет. Скрипты initdb
// выполняются только на пустом томе данных, поэтому новый сервис не может на них
// полагаться.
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

func AutoMigrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&eventRow{}, &OutboxModel{}, &orderView{}); err != nil {
		return err
	}
	if err := db.Exec("CREATE INDEX IF NOT EXISTS order_events_pending_kafka ON order_events (sequence) WHERE kafka_published_at IS NULL").Error; err != nil {
		return err
	}
	return importLegacyOrders(db)
}

type eventRow struct {
	Sequence         int64     `gorm:"primaryKey;autoIncrement"`
	EventID          string    `gorm:"type:uuid;not null;uniqueIndex"`
	OrderID          string    `gorm:"type:uuid;not null;uniqueIndex:order_stream_version"`
	Version          int       `gorm:"not null;uniqueIndex:order_stream_version;check:version > 0"`
	EventType        string    `gorm:"not null"`
	Payload          []byte    `gorm:"type:jsonb;not null"`
	Timestamp        time.Time `gorm:"not null"`
	KafkaPublishedAt *time.Time
}

func (eventRow) TableName() string { return "order_events" }

func (r eventRow) event() order.StoredEvent {
	return order.StoredEvent{
		EventID: r.EventID, OrderID: r.OrderID, Type: r.EventType,
		Payload: r.Payload, Timestamp: r.Timestamp, Version: r.Version,
	}
}

type orderRepository struct {
	*Projection
	db *gorm.DB
}

func NewOrderRepo(db *gorm.DB) *orderRepository {
	return &orderRepository{db: db, Projection: NewProjection(db)}
}

func (r *orderRepository) Load(ctx context.Context, id string) (*order.Order, error) {
	var rows []eventRow
	if err := r.db.WithContext(ctx).Where("order_id = ?", id).Order("version").Find(&rows).Error; err != nil {
		return nil, err
	}
	history := make([]order.StoredEvent, 0, len(rows))
	for _, row := range rows {
		history = append(history, row.event())
	}
	return order.Rehydrate(id, history)
}

func (r *orderRepository) Save(ctx context.Context, o *order.Order, events []order.Event) error {
	if len(events) == 0 {
		return nil
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		version := o.Version() - len(events)
		for _, event := range events {
			version++
			row, err := makeEventRow(event, version)
			if err != nil {
				return err
			}
			inserted := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "order_id"}, {Name: "version"}}, DoNothing: true,
			}).Create(&row)
			if inserted.Error != nil {
				return inserted.Error
			}
			if inserted.RowsAffected == 0 {
				return order.ErrConcurrentUpdate
			}
			if err := insertSagaEvent(tx, event, row); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, event := range events {
			observability.OrderEvent(event.Type)
		}
	}
	return err
}

func makeEventRow(e order.Event, version int) (eventRow, error) {
	payload, err := json.Marshal(e.Payload)
	return eventRow{
		EventID: uuid.NewString(), OrderID: e.AggregateID, Version: version,
		EventType: e.Type, Payload: payload, Timestamp: e.Timestamp,
	}, err
}

func insertSagaEvent(tx *gorm.DB, event order.Event, stored eventRow) error {
	eventType := event.Type
	switch payload := event.Payload.(type) {
	case order.OrderCreatedPayload:
		if payload.ManualPayment {
			return nil
		}
	case order.OrderConfirmedPayload:
		// RabbitMQ keeps the event name expected by the previous saga.
		eventType = order.EventOrderConfirmed
	}
	env, err := messaging.NewEnvelope("order-service", eventType, event.Payload)
	if err != nil {
		return err
	}
	env.TraceContext = observability.Headers(tx.Statement.Context)
	env.ID, env.OccurredAt = stored.EventID, stored.Timestamp
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return tx.Create(&OutboxModel{
		EventID: uuid.MustParse(env.ID), Topic: order.TopicOrderEvents,
		Key: event.AggregateID, Envelope: raw, CreatedAt: env.OccurredAt,
	}).Error
}
