// Package app holds the use cases. It coordinates the domain with storage
// through the Repository port.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/neslip/go-shipment-state-machine/internal/domain"
)

type Repository interface {
	Create(ctx context.Context, s domain.Shipment, e domain.Event) error
	Get(ctx context.Context, id string) (domain.Shipment, error)
	// Save persists s and appends e only if the stored version still equals
	// expectedVersion. Otherwise it returns domain.ErrVersionConflict.
	Save(ctx context.Context, s domain.Shipment, expectedVersion int, e domain.Event) error
	Events(ctx context.Context, id string) ([]domain.Event, error)
}

type Service struct {
	repo       Repository
	now        func() time.Time
	newID      func() string
	maxRetries int
}

type Option func(*Service)

func WithClock(now func() time.Time) Option  { return func(s *Service) { s.now = now } }
func WithIDGenerator(f func() string) Option { return func(s *Service) { s.newID = f } }

func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{
		repo:       repo,
		now:        func() time.Time { return time.Now().UTC() },
		newID:      randomID,
		maxRetries: 5,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

type CreateInput struct {
	OrderID string
	Method  domain.DeliveryMethod
	Actor   string
}

type TransitionInput struct {
	To     domain.Status
	Reason string
	Actor  string
	// ExpectedVersion enables client-side optimistic locking. When nil the
	// service retries internally on concurrent updates.
	ExpectedVersion *int
}

func (s *Service) Create(ctx context.Context, in CreateInput) (domain.Shipment, error) {
	sh, ev, err := domain.NewShipment(s.newID(), in.OrderID, in.Method, actorOrDefault(in.Actor), s.now())
	if err != nil {
		return domain.Shipment{}, err
	}
	if err := s.repo.Create(ctx, sh, ev); err != nil {
		return domain.Shipment{}, err
	}
	return sh, nil
}

func (s *Service) Get(ctx context.Context, id string) (domain.Shipment, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Events(ctx context.Context, id string) ([]domain.Event, error) {
	return s.repo.Events(ctx, id)
}

func (s *Service) Transition(ctx context.Context, id string, in TransitionInput) (domain.Shipment, error) {
	for attempt := 0; ; attempt++ {
		sh, err := s.repo.Get(ctx, id)
		if err != nil {
			return domain.Shipment{}, err
		}
		if in.ExpectedVersion != nil && *in.ExpectedVersion != sh.Version {
			return domain.Shipment{}, fmt.Errorf("%w: expected version %d, current %d",
				domain.ErrVersionConflict, *in.ExpectedVersion, sh.Version)
		}

		current := sh.Version
		ev, err := sh.Transition(in.To, in.Reason, actorOrDefault(in.Actor), s.now())
		if err != nil {
			return domain.Shipment{}, err
		}

		err = s.repo.Save(ctx, sh, current, ev)
		if err == nil {
			return sh, nil
		}
		retryable := errors.Is(err, domain.ErrVersionConflict) && in.ExpectedVersion == nil
		if !retryable || attempt >= s.maxRetries {
			return domain.Shipment{}, err
		}
	}
}

func actorOrDefault(actor string) string {
	if actor == "" {
		return "api"
	}
	return actor
}

func randomID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "shp_" + hex.EncodeToString(b)
}
