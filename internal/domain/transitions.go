package domain

import "fmt"

type rule struct {
	to             Status
	requiresReason bool
	guard          func(Shipment) error
}

// transitions is the single source of truth for the lifecycle.
// Any pair not listed here is rejected.
var transitions = map[Status][]rule{
	StatusCreated: {
		{to: StatusInTransit, guard: requireMethod(MethodHomeDelivery)},
		{to: StatusReadyForPickup, guard: requireMethod(MethodStorePickup)},
		{to: StatusCancelled, requiresReason: true},
	},
	StatusReadyForPickup: {
		{to: StatusDelivered},
		{to: StatusReturned, requiresReason: true},
	},
	StatusInTransit: {
		{to: StatusDelivered},
		{to: StatusFailed, requiresReason: true},
	},
	StatusFailed: {
		{to: StatusInTransit, guard: attemptsLeft},
		{to: StatusReturned, requiresReason: true},
	},
}

func findRule(from, to Status) (rule, bool) {
	for _, r := range transitions[from] {
		if r.to == to {
			return r, true
		}
	}
	return rule{}, false
}

// AllowedTransitions returns the target states reachable from the current
// state whose guards pass. Reason requirements are not evaluated here.
func AllowedTransitions(s Shipment) []Status {
	out := make([]Status, 0, len(transitions[s.Status]))
	for _, r := range transitions[s.Status] {
		if r.guard != nil && r.guard(s) != nil {
			continue
		}
		out = append(out, r.to)
	}
	return out
}

func requireMethod(m DeliveryMethod) func(Shipment) error {
	return func(s Shipment) error {
		if s.Method != m {
			return fmt.Errorf("%w: only allowed for %s shipments", ErrInvalidTransition, m)
		}
		return nil
	}
}

func attemptsLeft(s Shipment) error {
	if s.Attempts >= MaxDeliveryAttempts {
		return fmt.Errorf("%w: %d of %d", ErrMaxAttemptsReached, s.Attempts, MaxDeliveryAttempts)
	}
	return nil
}
