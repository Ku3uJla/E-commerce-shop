package eventstream

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"order_service/internal/domain/order"
)

func Brokers(value string) []string {
	if value == "" {
		return []string{"localhost:9092"}
	}
	return strings.Split(value, ",")
}

func NewWriter(brokers []string) *kafka.Writer {
	return &kafka.Writer{
		Addr: kafka.TCP(brokers...), Topic: order.EventTopic,
		Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll,
		BatchSize: 1, MaxAttempts: 1, WriteTimeout: 5 * time.Second,
	}
}

func Consume(ctx context.Context, brokers []string, group string, apply func(context.Context, order.StoredEvent) error) {
	for ctx.Err() == nil {
		reader := kafka.NewReader(kafka.ReaderConfig{
			Brokers: brokers, Topic: order.EventTopic, GroupID: group, StartOffset: kafka.FirstOffset,
		})
		err := consume(ctx, reader, apply)
		_ = reader.Close()
		if ctx.Err() == nil {
			log.Printf("kafka consumer %s: %v", group, err)
			wait(ctx)
		}
	}
}

func consume(ctx context.Context, reader *kafka.Reader, apply func(context.Context, order.StoredEvent) error) error {
	for {
		message, err := reader.FetchMessage(ctx)
		if err != nil {
			return err
		}
		var event order.StoredEvent
		if err := json.Unmarshal(message.Value, &event); err != nil {
			return fmt.Errorf("decode partition %d offset %d: %w", message.Partition, message.Offset, err)
		}
		for {
			if err := apply(ctx, event); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Printf("apply event %s (order %s, version %d): %v", event.EventID, event.OrderID, event.Version, err)
				wait(ctx)
				continue
			}
			break
		}
		// Commit only after the durable projection update. If commit fails, rejoin and replay.
		if err := reader.CommitMessages(ctx, message); err != nil {
			return err
		}
	}
}

func wait(ctx context.Context) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
