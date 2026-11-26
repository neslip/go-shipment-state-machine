// Package store provides Repository implementations.
package store

import (
	"context"
	"fmt"
	"sync"

	"github.com/neslip/go-shipment-state-machine/internal/domain"
)

// Memory is a thread-safe in-memory repository with optimistic locking.
type Memory struct {
	mu        sync.RWMutex
	shipments map[string]domain.Shipment
	events    map[string][]domain.Event
}

func NewMemory() *Memory {
	return &Memory{
		shipments: make(map[string]domain.Shipment),
		events:    make(map[string][]domain.Event),
	}
}

func (m *Memory) Create(_ context.Context, s domain.Shipment, e domain.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.shipments[s.ID]; exists {
		return fmt.Errorf("%w: shipment %s already exists", domain.ErrInvalidInput, s.ID)
	}
	m.shipments[s.ID] = s
	m.events[s.ID] = []domain.Event{e}
	return nil
}

func (m *Memory) Get(_ context.Context, id string) (domain.Shipment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	s, ok := m.shipments[id]
	if !ok {
		return domain.Shipment{}, domain.ErrNotFound
	}
	return s, nil
}

func (m *Memory) Save(_ context.Context, s domain.Shipment, expectedVersion int, e domain.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	current, ok := m.shipments[s.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if current.Version != expectedVersion {
		return domain.ErrVersionConflict
	}
	m.shipments[s.ID] = s
	m.events[s.ID] = append(m.events[s.ID], e)
	return nil
}

func (m *Memory) Events(_ context.Context, id string) ([]domain.Event, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	evs, ok := m.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	out := make([]domain.Event, len(evs))
	copy(out, evs)
	return out, nil
}
