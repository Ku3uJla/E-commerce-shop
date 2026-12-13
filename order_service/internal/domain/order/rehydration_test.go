package order

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestRehydratePaidThenCancelled(t *testing.T) {
	userID, productID := uuid.NewString(), uuid.NewString()
	item, err := NewItem(productID, 2)
	if err != nil {
		t.Fatal(err)
	}
	o, err := New(userID, []Item{item}, map[string]int64{productID: 125})
	if err != nil {
		t.Fatal(err)
	}
	paymentID := uuid.NewString()
	if !o.Confirm(paymentID) || o.Confirm(paymentID) {
		t.Fatal("only the first payment should be accepted")
	}
	if err := o.ChangeStatus(StatusCancelled); err != nil {
		t.Fatal(err)
	}
	events := o.PullEvents()
	var history []StoredEvent
	for i, event := range events {
		payload, err := json.Marshal(event.Payload)
		if err != nil {
			t.Fatal(err)
		}
		history = append(history, StoredEvent{
			EventID: uuid.NewString(), OrderID: o.ID(), Type: event.Type,
			Payload: payload, Timestamp: event.Timestamp, Version: i + 1,
		})
	}
	replayed, err := Rehydrate(o.ID(), history)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Status() != StatusCancelled || replayed.Total() != 250 ||
		replayed.Version() != 3 || replayed.PaymentID() != paymentID ||
		replayed.UserID() != userID || len(replayed.Items()) != 1 ||
		replayed.Items()[0].ProductID() != productID || !replayed.UpdatedAt().Equal(o.UpdatedAt()) {
		t.Fatalf("replayed state: %+v", replayed)
	}
	if len(replayed.PullEvents()) != 0 {
		t.Fatal("replay queued events for publication")
	}
	if _, err := Rehydrate(o.ID(), []StoredEvent{history[0], history[2]}); err == nil {
		t.Fatal("rehydration accepted a version gap")
	}
	if err := replayed.ChangeStatus(StatusConfirmed); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("invalid transition after rehydration: %v", err)
	}
}
