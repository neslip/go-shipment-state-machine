# go-shipment-state-machine

[![ci](https://github.com/neslip/go-shipment-state-machine/actions/workflows/ci.yml/badge.svg)](https://github.com/neslip/go-shipment-state-machine/actions/workflows/ci.yml)

Shipment lifecycle service in Go with an explicit transition table, guards,
optimistic concurrency and an append-only audit log. Built with Echo and a
hexagonal layout so the domain has zero dependencies on HTTP or storage.

All data is synthetic. This is an original reference implementation, not code
extracted from any company project.

## Lifecycle

```mermaid
stateDiagram-v2
    [*] --> created
    created --> in_transit: home_delivery
    created --> ready_for_pickup: store_pickup
    created --> cancelled: reason required
    ready_for_pickup --> delivered: picked up
    ready_for_pickup --> returned: reason required
    in_transit --> delivered
    in_transit --> failed: reason required
    failed --> in_transit: attempts below 3
    failed --> returned: reason required
    delivered --> [*]
    returned --> [*]
    cancelled --> [*]
```

## What it demonstrates

- **Single source of truth for transitions** (`internal/domain/transitions.go`):
  anything not in the table is rejected. See [ADR 0001](docs/adr/0001-explicit-transition-table.md).
- **Guards**: delivery-method specific paths, mandatory reasons for negative
  outcomes, and a retry limit of 3 dispatch attempts.
- **Audit log**: every change appends an event with `from`, `to`, `actor`,
  `reason` and a sequence equal to the resulting version.
- **Optimistic concurrency**: compare-and-swap on `version`, with optional
  client-side `expected_version`. See [ADR 0002](docs/adr/0002-optimistic-concurrency.md).
- **Discoverability**: responses include `allowed_transitions`, derived from the
  same table.

## Layout

```
cmd/api/                  Echo bootstrap, request logging, graceful shutdown
internal/domain/          Shipment aggregate, transition table, errors
internal/app/             Use cases and the Repository port
internal/adapters/store/  Thread-safe in-memory repository
internal/adapters/httpapi Echo handlers and error mapping
api/openapi.yaml          API contract
docs/adr/                 Architecture decision records
```

## Run

```bash
make run            # http://localhost:8080
make test           # go test -race ./...
make cover          # coverage report
make docker-up      # build and run with Docker
```

## Try it

```bash
# create
curl -s localhost:8080/shipments \
  -H 'content-type: application/json' \
  -d '{"order_id":"ord_42","delivery_method":"home_delivery"}'

# dispatch
curl -s localhost:8080/shipments/<id>/transitions \
  -H 'content-type: application/json' \
  -d '{"to":"in_transit","actor":"dispatcher"}'

# invalid: a home delivery cannot be ready for pickup -> 409 invalid_transition
curl -s localhost:8080/shipments/<id>/transitions \
  -H 'content-type: application/json' \
  -d '{"to":"ready_for_pickup"}'

# audit log
curl -s localhost:8080/shipments/<id>/events
```

## Errors

| Status | Code | When |
|---|---|---|
| 400 | `bad_request` | Malformed JSON |
| 404 | `not_found` | Unknown shipment |
| 409 | `invalid_transition` | Pair not in the table or guard failed |
| 409 | `max_attempts_reached` | Retry limit exhausted |
| 409 | `version_conflict` | Stale `expected_version` |
| 422 | `invalid_input` / `reason_required` | Validation |

## License

MIT, see [LICENSE](LICENSE).
