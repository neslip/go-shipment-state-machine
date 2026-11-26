package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func shipmentIn(status Status, method DeliveryMethod, attempts int) Shipment {
	return Shipment{ID: "shp_1", OrderID: "ord_1", Method: method, Status: status, Attempts: attempts, Version: 1}
}

func TestNewShipment(t *testing.T) {
	s, e, err := NewShipment("shp_1", " ord_1 ", MethodHomeDelivery, "system", now)
	require.NoError(t, err)
	assert.Equal(t, StatusCreated, s.Status)
	assert.Equal(t, "ord_1", s.OrderID)
	assert.Equal(t, 1, s.Version)
	assert.Equal(t, 1, e.Sequence)
	assert.Equal(t, StatusCreated, e.To)
	assert.Empty(t, e.From)
}

func TestNewShipmentValidation(t *testing.T) {
	_, _, err := NewShipment("shp_1", "", MethodHomeDelivery, "system", now)
	assert.ErrorIs(t, err, ErrInvalidInput)

	_, _, err = NewShipment("shp_1", "ord_1", "drone", "system", now)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestTransitions(t *testing.T) {
	home, pickup := MethodHomeDelivery, MethodStorePickup

	tests := []struct {
		name     string
		from     Status
		method   DeliveryMethod
		attempts int
		to       Status
		reason   string
		wantErr  error
	}{
		{"home delivery goes out", StatusCreated, home, 0, StatusInTransit, "", nil},
		{"pickup gets ready", StatusCreated, pickup, 0, StatusReadyForPickup, "", nil},
		{"home delivery cannot be ready for pickup", StatusCreated, home, 0, StatusReadyForPickup, "", ErrInvalidTransition},
		{"pickup cannot go in transit", StatusCreated, pickup, 0, StatusInTransit, "", ErrInvalidTransition},
		{"cancel requires reason", StatusCreated, home, 0, StatusCancelled, "", ErrReasonRequired},
		{"cancel with reason", StatusCreated, home, 0, StatusCancelled, "customer request", nil},
		{"cannot skip to delivered", StatusCreated, home, 0, StatusDelivered, "", ErrInvalidTransition},
		{"picked up", StatusReadyForPickup, pickup, 0, StatusDelivered, "", nil},
		{"not picked up is returned", StatusReadyForPickup, pickup, 0, StatusReturned, "expired", nil},
		{"delivered", StatusInTransit, home, 1, StatusDelivered, "", nil},
		{"failure requires reason", StatusInTransit, home, 1, StatusFailed, "", ErrReasonRequired},
		{"failed delivery", StatusInTransit, home, 1, StatusFailed, "nobody home", nil},
		{"retry after failure", StatusFailed, home, 1, StatusInTransit, "", nil},
		{"retry limit", StatusFailed, home, MaxDeliveryAttempts, StatusInTransit, "", ErrMaxAttemptsReached},
		{"return after failure", StatusFailed, home, 3, StatusReturned, "address not found", nil},
		{"delivered is terminal", StatusDelivered, home, 1, StatusInTransit, "", ErrInvalidTransition},
		{"cancelled is terminal", StatusCancelled, home, 0, StatusInTransit, "", ErrInvalidTransition},
		{"returned is terminal", StatusReturned, home, 3, StatusInTransit, "", ErrInvalidTransition},
		{"unknown target", StatusCreated, home, 0, Status("lost"), "", ErrInvalidInput},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := shipmentIn(tt.from, tt.method, tt.attempts)
			before := s

			e, err := s.Transition(tt.to, tt.reason, "tester", now)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, before, s, "shipment must not change on error")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.to, s.Status)
			assert.Equal(t, before.Version+1, s.Version)
			assert.Equal(t, s.Version, e.Sequence)
			assert.Equal(t, tt.from, e.From)
			assert.Equal(t, tt.to, e.To)
		})
	}
}

func TestAttemptsIncrementOnDispatch(t *testing.T) {
	s := shipmentIn(StatusCreated, MethodHomeDelivery, 0)

	for i := 1; i <= MaxDeliveryAttempts; i++ {
		_, err := s.Transition(StatusInTransit, "", "tester", now)
		require.NoError(t, err)
		assert.Equal(t, i, s.Attempts)
		_, err = s.Transition(StatusFailed, "nobody home", "tester", now)
		require.NoError(t, err)
	}

	_, err := s.Transition(StatusInTransit, "", "tester", now)
	assert.ErrorIs(t, err, ErrMaxAttemptsReached)
	assert.Equal(t, []Status{StatusReturned}, AllowedTransitions(s))
}

func TestAllowedTransitions(t *testing.T) {
	assert.ElementsMatch(t,
		[]Status{StatusInTransit, StatusCancelled},
		AllowedTransitions(shipmentIn(StatusCreated, MethodHomeDelivery, 0)))
	assert.ElementsMatch(t,
		[]Status{StatusReadyForPickup, StatusCancelled},
		AllowedTransitions(shipmentIn(StatusCreated, MethodStorePickup, 0)))
	assert.Empty(t, AllowedTransitions(shipmentIn(StatusDelivered, MethodHomeDelivery, 1)))
}
