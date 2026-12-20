// Package saga holds the doc comments that describe how the signup and
// cancellation sagas fit together.
//
// The state machine lives in internal/registration. The queue steps live in
// internal/queue. This file only documents the flows.
//
// Registration states: requested, confirmed, waitlisted, rejected, cancelled,
// promoted (promoted is transient: waitlisted -> promoted -> confirmed).
//
//	requested  -> confirmed | waitlisted | rejected (duplicate email, past or unknown event)
//	confirmed  -> cancelled
//	waitlisted -> cancelled | promoted
//	promoted   -> confirmed
//
// Invariants kept at every step:
//   - confirmed count never exceeds capacity
//   - the waitlist is FIFO by created_at
//   - one active registration per email per event
//   - every step is idempotent on registration id; re-running a step on an
//     already-applied registration is a no-op
//
// Signup saga (one transaction, event row locked FOR UPDATE):
//
//	ValidateEvent  unknown or past event rejects the registration and returns
//	               404 or 422
//	ReserveSeat    the pivot; confirmed if seats remain, waitlisted with a
//	               position otherwise; never rolled back
//	InsertTx       enqueues registration.notify inside the same transaction
//	               (outbox); the worker only logs, River retries then
//	               discards, and the seat is kept
//
// Cancel saga (cancellation transaction, then one job chain):
//
//	CancelRegistration  one transaction: lock the event row FOR UPDATE, set
//	                     cancelled (+cancelled_at) if the registration is
//	                     confirmed or waitlisted; already cancelled is a
//	                     no-op returning 200. When a confirmed seat was
//	                     released, enqueue seat.released inside the same
//	                     transaction (outbox).
//	PromoteNext         seat.released worker: lock the event, take the first
//	                     waitlisted registration with FOR UPDATE SKIP LOCKED,
//	                     move it waitlisted -> promoted -> confirmed, and
//	                     enqueue registration.promoted inside the same
//	                     transaction. If the event is past, no seat is free,
//	                     or nobody waits, it logs and leaves the seat open
//	                     (compensation). Transient errors are returned so
//	                     River retries with backoff; the step is idempotent
//	                     on registration id.
//	registration.promoted worker logs the win. On failure River retries and
//	                     then dead-letters the job while the confirmed seat
//	                     stays given.
//
// The three River job kinds are exactly: registration.notify,
// seat.released, registration.promoted.
package saga
