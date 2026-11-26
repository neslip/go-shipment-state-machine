package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/neslip/go-shipment-state-machine/internal/adapters/store"
	"github.com/neslip/go-shipment-state-machine/internal/app"
	"github.com/neslip/go-shipment-state-machine/internal/domain"
)

func TestFullHomeDeliveryLifecycle(t *testing.T) {
	ctx := context.Background()
	svc := app.NewService(store.NewMemory())

	sh, err := svc.Create(ctx, app.CreateInput{OrderID: "ord_1", Method: domain.MethodHomeDelivery})
	require.NoError(t, err)

	steps := []app.TransitionInput{
		{To: domain.StatusInTransit},
		{To: domain.StatusFailed, Reason: "nobody home"},
		{To: domain.StatusInTransit},
		{To: domain.StatusDelivered, Actor: "courier_7"},
	}
	for _, step := range steps {
		sh, err = svc.Transition(ctx, sh.ID, step)
		require.NoError(t, err)
	}

	assert.Equal(t, domain.StatusDelivered, sh.Status)
	assert.Equal(t, 2, sh.Attempts)

	events, err := svc.Events(ctx, sh.ID)
	require.NoError(t, err)
	require.Len(t, events, 5)
	for i, e := range events {
		assert.Equal(t, i+1, e.Sequence)
	}
	assert.Equal(t, "courier_7", events[4].Actor)
}

func TestExpectedVersionMismatch(t *testing.T) {
	ctx := context.Background()
	svc := app.NewService(store.NewMemory())
	sh, err := svc.Create(ctx, app.CreateInput{OrderID: "ord_1", Method: domain.MethodStorePickup})
	require.NoError(t, err)

	stale := sh.Version + 1
	_, err = svc.Transition(ctx, sh.ID, app.TransitionInput{To: domain.StatusReadyForPickup, ExpectedVersion: &stale})
	assert.ErrorIs(t, err, domain.ErrVersionConflict)
}

func TestTransitionNotFound(t *testing.T) {
	svc := app.NewService(store.NewMemory())
	_, err := svc.Transition(context.Background(), "missing", app.TransitionInput{To: domain.StatusInTransit})
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

// Many concurrent requests race to dispatch the same shipment. Exactly one
// must win and the audit log must not contain duplicated transitions.
func TestConcurrentTransitionsAreSerialized(t *testing.T) {
	ctx := context.Background()
	svc := app.NewService(store.NewMemory())
	sh, err := svc.Create(ctx, app.CreateInput{OrderID: "ord_1", Method: domain.MethodHomeDelivery})
	require.NoError(t, err)

	const workers = 50
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
		rejected  int
	)
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			_, err := svc.Transition(ctx, sh.ID, app.TransitionInput{To: domain.StatusInTransit})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				successes++
			case errors.Is(err, domain.ErrInvalidTransition):
				rejected++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, 1, successes)
	assert.Equal(t, workers-1, rejected)

	events, err := svc.Events(ctx, sh.ID)
	require.NoError(t, err)
	assert.Len(t, events, 2)

	got, err := svc.Get(ctx, sh.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, got.Attempts)
}
