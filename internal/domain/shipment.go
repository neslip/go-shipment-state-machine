// Package domain contains the shipment aggregate and its lifecycle rules.
// It has no dependencies on transport or storage.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Status string

const (
	StatusCreated        Status = "created"
	StatusReadyForPickup Status = "ready_for_pickup"
	StatusInTransit      Status = "in_transit"
	StatusDelivered      Status = "delivered"
	StatusFailed         Status = "failed"
	StatusReturned       Status = "returned"
	StatusCancelled      Status = "cancelled"
)

func (s Status) Valid() bool {
	switch s {
	case StatusCreated, StatusReadyForPickup, StatusInTransit, StatusDelivered,
		StatusFailed, StatusReturned, StatusCancelled:
		return true
	}
	return false
}

func (s Status) Terminal() bool {
	return s == StatusDelivered || s == StatusReturned || s == StatusCancelled
}

type DeliveryMethod string

const (
	MethodHomeDelivery DeliveryMethod = "home_delivery"
	MethodStorePickup  DeliveryMethod = "store_pickup"
)

func (m DeliveryMethod) Valid() bool {
	return m == MethodHomeDelivery || m == MethodStorePickup
}

// MaxDeliveryAttempts bounds how many times a home delivery can go out.
const MaxDeliveryAttempts = 3

var (
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidTransition  = errors.New("invalid transition")
	ErrReasonRequired     = errors.New("reason required")
	ErrMaxAttemptsReached = errors.New("max delivery attempts reached")
	ErrNotFound           = errors.New("shipment not found")
	ErrVersionConflict    = errors.New("version conflict")
)

type Shipment struct {
	ID        string
	OrderID   string
	Method    DeliveryMethod
	Status    Status
	Attempts  int
	Version   int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Event is an append-only audit record. Sequence matches the shipment
// version produced by the change, so the log can be replayed in order.
type Event struct {
	ShipmentID string
	Sequence   int
	From       Status
	To         Status
	Reason     string
	Actor      string
	OccurredAt time.Time
}

func NewShipment(id, orderID string, method DeliveryMethod, actor string, now time.Time) (Shipment, Event, error) {
	orderID = strings.TrimSpace(orderID)
	if id == "" || orderID == "" {
		return Shipment{}, Event{}, fmt.Errorf("%w: id and order_id are required", ErrInvalidInput)
	}
	if !method.Valid() {
		return Shipment{}, Event{}, fmt.Errorf("%w: unknown delivery method %q", ErrInvalidInput, method)
	}

	s := Shipment{
		ID:        id,
		OrderID:   orderID,
		Method:    method,
		Status:    StatusCreated,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	e := Event{
		ShipmentID: id,
		Sequence:   1,
		To:         StatusCreated,
		Actor:      actor,
		OccurredAt: now,
	}
	return s, e, nil
}

// Transition applies a state change if the transition table and its guards
// allow it. On error the shipment is left untouched.
func (s *Shipment) Transition(to Status, reason, actor string, now time.Time) (Event, error) {
	if !to.Valid() {
		return Event{}, fmt.Errorf("%w: unknown status %q", ErrInvalidInput, to)
	}

	r, ok := findRule(s.Status, to)
	if !ok {
		return Event{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, s.Status, to)
	}

	reason = strings.TrimSpace(reason)
	if r.requiresReason && reason == "" {
		return Event{}, fmt.Errorf("%w: %s -> %s", ErrReasonRequired, s.Status, to)
	}
	if r.guard != nil {
		if err := r.guard(*s); err != nil {
			return Event{}, err
		}
	}

	from := s.Status
	s.Status = to
	if to == StatusInTransit {
		s.Attempts++
	}
	s.Version++
	s.UpdatedAt = now

	return Event{
		ShipmentID: s.ID,
		Sequence:   s.Version,
		From:       from,
		To:         to,
		Reason:     reason,
		Actor:      actor,
		OccurredAt: now,
	}, nil
}
