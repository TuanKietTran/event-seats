package httpapi

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// allowVoucherTry limits how fast one address can try codes. It answers the
// request itself when the limit is hit.
func (h *handler) allowVoucherTry(w http.ResponseWriter, r *http.Request) bool {
	if h.voucherLimiter.allow(clientIP(r), time.Now()) {
		return true
	}
	writeError(w, http.StatusTooManyRequests, "too_many_requests", "too many voucher tries, try again in a minute")
	return false
}

func (h *handler) quoteVoucher(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok || !h.allowVoucherTry(w, r) {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	quote, err := h.db(r).QuoteVoucher(r.Context(), eventID, req.Code)
	if err != nil {
		writeStoreError(w, "quote voucher", err)
		return
	}
	writeJSON(w, http.StatusOK, quote)
}

func (h *handler) listVouchers(w http.ResponseWriter, r *http.Request) {
	vouchers, err := h.db(r).Vouchers(r.Context())
	if err != nil {
		writeStoreError(w, "list vouchers", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vouchers": vouchers})
}

// createVoucherRequest leaves out what the server decides (id, active, used).
type createVoucherRequest struct {
	Code         string                   `json:"code"`
	Label        string                   `json:"label"`
	Kind         registration.VoucherKind `json:"kind"`
	Value        int64                    `json:"value"`
	Currency     string                   `json:"currency"`
	MaxUses      *int                     `json:"max_uses"`
	MaxPerPerson int                      `json:"max_per_person"`
	ValidFrom    *time.Time               `json:"valid_from"`
	ValidUntil   *time.Time               `json:"valid_until"`
	AllEvents    bool                     `json:"all_events"`
	Series       string                   `json:"series"`
	EventIDs     []int64                  `json:"event_ids"`
}

func (h *handler) createVoucher(w http.ResponseWriter, r *http.Request) {
	var req createVoucherRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	v, err := h.db(r).CreateVoucher(r.Context(), registration.Voucher{
		Code: req.Code, Label: req.Label, Kind: req.Kind, Value: req.Value, Currency: req.Currency,
		MaxUses: req.MaxUses, MaxPerPerson: req.MaxPerPerson, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil,
		AllEvents: req.AllEvents, Series: req.Series, EventIDs: req.EventIDs,
	})
	if err != nil {
		writeStoreError(w, "create voucher", err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (h *handler) updateVoucher(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r, "voucherID")
	if !ok {
		return
	}
	var patch registration.VoucherPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	v, err := h.db(r).UpdateVoucher(r.Context(), id, patch)
	if err != nil {
		writeStoreError(w, "update voucher", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// voucherSheet returns an event's voucher sheet, as JSON or with ?format=csv as
// a spreadsheet of the bookings that used a code.
func (h *handler) voucherSheet(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	sheet, err := h.db(r).VoucherSheet(r.Context(), eventID)
	if err != nil {
		writeStoreError(w, "voucher sheet", err)
		return
	}
	if r.URL.Query().Get("format") != "csv" {
		writeJSON(w, http.StatusOK, sheet)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="event-%d-vouchers.csv"`, eventID))
	out := csv.NewWriter(w)
	_ = out.Write([]string{"code", "name", "email", "status", "seat", "price_minor", "discount_minor", "currency", "redeemed_at", "released_at"})
	for _, e := range sheet.Entries {
		seat, released := "", ""
		if e.Seat != nil {
			seat = *e.Seat
		}
		if e.ReleasedAt != nil {
			released = e.ReleasedAt.UTC().Format(time.RFC3339)
		}
		_ = out.Write([]string{
			e.Code, csvText(e.Name), csvText(e.Email), string(e.Status), seat,
			strconv.FormatInt(e.PriceMinor, 10), strconv.FormatInt(e.DiscountMinor, 10), sheet.Event.Currency,
			e.RedeemedAt.UTC().Format(time.RFC3339), released,
		})
	}
	out.Flush()
}

// csvText keeps a spreadsheet from running what a booker typed as a formula.
func csvText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
