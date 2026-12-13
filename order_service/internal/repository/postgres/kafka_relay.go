package repository

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
	"gorm.io/gorm"
)

func RelayKafka(ctx context.Context, db *gorm.DB, writer *kafka.Writer) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		count, err := relayKafkaBatch(ctx, db, writer)
		if err != nil && ctx.Err() == nil {
			log.Printf("kafka relay: %v", err)
		}
		if err == nil && count > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func relayKafkaBatch(ctx context.Context, db *gorm.DB, writer *kafka.Writer) (int, error) {
	var count int
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A single relay holds the lock so a later version cannot overtake an earlier one.
		var locked bool
		if err := tx.Raw("SELECT pg_try_advisory_xact_lock(61002)").Scan(&locked).Error; err != nil || !locked {
			return err
		}
		var rows []eventRow
		if err := tx.Where("kafka_published_at IS NULL").Order("sequence").Limit(50).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			data, err := json.Marshal(row.event())
			if err != nil {
				return err
			}
			if err := writer.WriteMessages(ctx, kafka.Message{Key: []byte(row.OrderID), Value: data, Time: row.Timestamp}); err != nil {
				return err
			}
			if err := tx.Model(&eventRow{}).Where("sequence = ?", row.Sequence).
				Update("kafka_published_at", time.Now().UTC()).Error; err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}
