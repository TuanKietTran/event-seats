package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// storeErrors maps what the store can refuse to an HTTP status and a stable
// code. The message is the error's own text.
var storeErrors = []struct {
	err    error
	status int
	code   string
}{
	{registration.ErrInvalidInput, http.StatusBadRequest, "bad_request"},
	{registration.ErrEventNotFound, http.StatusNotFound, "not_found"},
	{registration.ErrRegistrationNotFound, http.StatusNotFound, "not_found"},
	{registration.ErrHoldNotFound, http.StatusNotFound, "hold_not_found"},
	{registration.ErrTemplateNotFound, http.StatusNotFound, "not_found"},
	{registration.ErrVoucherNotFound, http.StatusNotFound, "not_found"},
	{registration.ErrLookNotFound, http.StatusNotFound, "not_found"},
	{registration.ErrTenantNotFound, http.StatusNotFound, "not_found"},
	{registration.ErrTenantSlugTaken, http.StatusConflict, "slug_taken"},
	{registration.ErrPastEvent, http.StatusConflict, "event_past"},
	{registration.ErrBookingNotOpen, http.StatusConflict, "booking_not_open"},
	{registration.ErrBookingClosed, http.StatusConflict, "booking_closed"},
	{registration.ErrDuplicateEmail, http.StatusConflict, "duplicate_email"},
	{registration.ErrPersonLimit, http.StatusConflict, "person_limit"},
	{registration.ErrSeatTaken, http.StatusConflict, "seat_taken"},
	{registration.ErrNoSeats, http.StatusConflict, "no_seats"},
	{registration.ErrSeatsAssigned, http.StatusConflict, "seats_assigned"},
	{registration.ErrCapacityBelowConfirmed, http.StatusConflict, "capacity_below_confirmed"},
	{registration.ErrVoucherRequired, http.StatusUnprocessableEntity, "voucher_required"},
	{registration.ErrVoucherInvalid, http.StatusUnprocessableEntity, "voucher_invalid"},
	{registration.ErrVoucherUsedUp, http.StatusConflict, "voucher_used_up"},
	{registration.ErrVoucherCodeTaken, http.StatusConflict, "voucher_code_taken"},
}

// writeStoreError answers a failed store call; op names it in the log when the
// failure is ours.
func writeStoreError(w http.ResponseWriter, op string, err error) {
	for _, e := range storeErrors {
		if errors.Is(err, e.err) {
			msg := err.Error()
			if errors.Is(err, registration.ErrDuplicateEmail) {
				msg = "email already has an active registration for this event"
			}
			writeError(w, e.status, e.code, msg)
			return
		}
	}
	slog.Error(op, "error", err)
	writeError(w, http.StatusInternalServerError, "internal", op+" failed")
}
