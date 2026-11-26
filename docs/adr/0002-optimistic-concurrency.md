# ADR 0002: Optimistic concurrency with versioned writes

## Status
Accepted

## Context
Two requests can try to move the same shipment at the same time, for example a
courier app retrying a request while the dispatcher also updates it. Without
coordination both writes succeed and the audit log records an impossible history.

## Decision
Every shipment carries a `version`. The repository only persists a change if the
stored version still equals the version that was read (compare-and-swap).

- If the client sends `expected_version`, a mismatch returns `409 version_conflict`
  and the client decides what to do.
- If it does not, the service reloads and re-evaluates the transition a bounded
  number of times. Re-evaluation matters: after reload the transition may no
  longer be valid, and the request fails with `invalid_transition` instead of
  overwriting someone else's change.

## Consequences
- No locks are held across the request, so throughput stays high.
- The same contract maps directly to a conditional write in DynamoDB
  (`ConditionExpression`) or `UPDATE ... WHERE version = $n` in SQL.
- `TestConcurrentTransitionsAreSerialized` runs 50 goroutines against one
  shipment under `-race` to verify exactly one wins.
