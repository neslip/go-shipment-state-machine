# ADR 0001: Explicit transition table

## Status
Accepted

## Context
Shipment status is touched by several actors (dispatch, couriers, stores, support).
When transitions are validated with scattered `if` statements, invalid states leak
into production and nobody can answer "which transitions are possible?" without
reading the whole codebase.

## Decision
All valid transitions live in a single table in `internal/domain/transitions.go`.
Each entry declares the target state, whether a reason is mandatory, and an
optional guard (delivery method, retry limit). Anything not listed is rejected
with `invalid_transition`.

## Consequences
- The lifecycle is reviewable in one screen and matches the diagram in the README.
- Adding a state forces an explicit decision about its incoming and outgoing edges.
- `AllowedTransitions` is derived from the same table, so the API can tell clients
  what they may do next without duplicating rules.
