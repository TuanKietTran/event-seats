package registration

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrVoucherInvalid means the code cannot be used here and now. It does
	// not say why, so codes cannot be explored.
	ErrVoucherInvalid = errors.New("voucher is not valid for this event")
	// ErrVoucherUsedUp means the code, or this person's share of it, is spent.
	ErrVoucherUsedUp = errors.New("voucher has no uses left")
	// ErrVoucherRequired means the event only takes bookings with a code.
	ErrVoucherRequired = errors.New("this event needs a voucher code")
	// ErrVoucherNotFound means the voucher id is unknown.
	ErrVoucherNotFound = errors.New("voucher not found")
	// ErrVoucherCodeTaken means another voucher has the same code.
	ErrVoucherCodeTaken = errors.New("voucher code already exists")
)

// VoucherKind is how the value of a voucher is read.
type VoucherKind string

const (
	// VoucherPercent takes value percent off the price.
	VoucherPercent VoucherKind = "percent"
	// VoucherAmount takes value, in minor units of its currency, off the price.
	VoucherAmount VoucherKind = "amount"
)

// Voucher is a code that lowers the price of a booking, or simply lets someone
// book when the event requires a code (value 0 is fine for that).
type Voucher struct {
	ID           int64       `json:"id"`
	Code         string      `json:"code"`
	Label        string      `json:"label"`
	Kind         VoucherKind `json:"kind"`
	Value        int64       `json:"value"`
	Currency     string      `json:"currency"` // amount vouchers only
	MaxUses      *int        `json:"max_uses"` // nil = unlimited
	MaxPerPerson int         `json:"max_per_person"`
	ValidFrom    *time.Time  `json:"valid_from"`
	ValidUntil   *time.Time  `json:"valid_until"`
	Active       bool        `json:"active"`

	// Where it works: everywhere, in every event of a series, or in the
	// listed events.
	AllEvents bool    `json:"all_events"`
	Series    string  `json:"series"`
	EventIDs  []int64 `json:"event_ids"`

	Used      int       `json:"used"`
	CreatedAt time.Time `json:"created_at"`
}

// VoucherPatch changes a voucher. Code and value are fixed once created, so a
// sheet always explains the discounts on it.
type VoucherPatch struct {
	Active     *bool               `json:"active"`
	MaxUses    Nullable[int]       `json:"max_uses"`
	ValidUntil Nullable[time.Time] `json:"valid_until"`
	EventIDs   *[]int64            `json:"event_ids"`
}

const voucherColumns = `v.id, v.code, v.label, v.kind, v.value, v.currency, v.max_uses, v.max_per_person,
	v.valid_from, v.valid_until, v.active, v.all_events, v.series,
	ARRAY(SELECT event_id FROM voucher_events WHERE voucher_id = v.id ORDER BY event_id),
	(SELECT count(*) FROM voucher_redemptions WHERE voucher_id = v.id AND released_at IS NULL),
	v.created_at`

func scanVoucher(row pgx.CollectableRow) (Voucher, error) {
	var v Voucher
	err := row.Scan(&v.ID, &v.Code, &v.Label, &v.Kind, &v.Value, &v.Currency, &v.MaxUses, &v.MaxPerPerson,
		&v.ValidFrom, &v.ValidUntil, &v.Active, &v.AllEvents, &v.Series, &v.EventIDs, &v.Used, &v.CreatedAt)
	return v, err
}

var (
	voucherCodeRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{2,39}$`)
	currencyRe    = regexp.MustCompile(`^[A-Z]{3}$`)
)

func normalizeCode(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

func validateVoucher(v Voucher) (Voucher, error) {
	bad := func(msg string) (Voucher, error) {
		return v, fmt.Errorf("%w: %s", ErrInvalidInput, msg)
	}
	v.Code = normalizeCode(v.Code)
	v.Label = strings.TrimSpace(v.Label)
	v.Series = strings.TrimSpace(v.Series)
	if !voucherCodeRe.MatchString(v.Code) {
		return bad("code must be 3-40 letters, digits, dashes or underscores")
	}
	if len(v.Label) > 120 {
		return bad("label is at most 120 characters")
	}
	switch v.Kind {
	case VoucherPercent:
		if v.Value < 0 || v.Value > 100 {
			return bad("percent must be between 0 and 100")
		}
		v.Currency = ""
	case VoucherAmount:
		if v.Value < 0 {
			return bad("value cannot be negative")
		}
		if !currencyRe.MatchString(v.Currency) {
			return bad("an amount voucher needs a three-letter currency")
		}
	default:
		return bad(`kind must be "percent" or "amount"`)
	}
	if v.MaxUses != nil && *v.MaxUses < 1 {
		return bad("max_uses must be at least 1, or empty for no limit")
	}
	if v.MaxPerPerson == 0 {
		v.MaxPerPerson = 1
	}
	if v.MaxPerPerson < 0 {
		return bad("max_per_person must be at least 1")
	}
	if v.ValidFrom != nil && v.ValidUntil != nil && !v.ValidFrom.Before(*v.ValidUntil) {
		return bad("valid_from must be before valid_until")
	}
	if !v.AllEvents && v.Series == "" && len(v.EventIDs) == 0 {
		return bad("say where the voucher works: all_events, series or event_ids")
	}
	return v, nil
}

// CreateVoucher stores a new voucher.
func (s *Store) CreateVoucher(ctx context.Context, v Voucher) (Voucher, error) {
	tenant, err := s.owner()
	if err != nil {
		return Voucher{}, err
	}
	v, err = validateVoucher(v)
	if err != nil {
		return Voucher{}, err
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO vouchers (code, label, kind, value, currency, max_uses, max_per_person,
			                      valid_from, valid_until, all_events, series, tenant_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			v.Code, v.Label, v.Kind, v.Value, v.Currency, v.MaxUses, v.MaxPerPerson,
			v.ValidFrom, v.ValidUntil, v.AllEvents, v.Series, tenant).Scan(&id)
		if isUniqueViolation(err) {
			return ErrVoucherCodeTaken
		}
		if err != nil {
			return err
		}
		return setVoucherEventsTx(ctx, tx, id, v.EventIDs)
	})
	if err != nil {
		return Voucher{}, err
	}
	return s.voucher(ctx, id)
}

// UpdateVoucher applies a patch.
func (s *Store) UpdateVoucher(ctx context.Context, id int64, p VoucherPatch) (Voucher, error) {
	if p.MaxUses.Value != nil && *p.MaxUses.Value < 1 {
		return Voucher{}, fmt.Errorf("%w: max_uses must be at least 1, or null for no limit", ErrInvalidInput)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE vouchers SET active = COALESCE($2, active),
			       max_uses    = CASE WHEN $3 THEN $4 ELSE max_uses END,
			       valid_until = CASE WHEN $5 THEN $6 ELSE valid_until END
			WHERE id = $1 AND ($7 = 0 OR tenant_id = $7)`,
			id, p.Active, p.MaxUses.Set, p.MaxUses.Value, p.ValidUntil.Set, p.ValidUntil.Value, s.tenant)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrVoucherNotFound
		}
		if p.EventIDs == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM voucher_events WHERE voucher_id = $1`, id); err != nil {
			return err
		}
		return setVoucherEventsTx(ctx, tx, id, *p.EventIDs)
	})
	if err != nil {
		return Voucher{}, err
	}
	return s.voucher(ctx, id)
}

func setVoucherEventsTx(ctx context.Context, tx pgx.Tx, id int64, eventIDs []int64) error {
	if len(eventIDs) == 0 {
		return nil
	}
	// Only events of the voucher's own tenant count as existing.
	var missing bool
	err := tx.QueryRow(ctx, `
		WITH ok AS (
			SELECT e.id FROM events e JOIN vouchers v ON v.id = $1 AND v.tenant_id = e.tenant_id
			WHERE e.id = ANY($2::bigint[])
		), added AS (
			INSERT INTO voucher_events (voucher_id, event_id) SELECT $1, id FROM ok
		)
		SELECT EXISTS (SELECT unnest($2::bigint[]) EXCEPT SELECT id FROM ok)`, id, eventIDs).Scan(&missing)
	if err == nil && missing {
		return fmt.Errorf("%w: event_ids names an event that does not exist", ErrInvalidInput)
	}
	return err
}

// Vouchers lists all vouchers, newest first.
func (s *Store) Vouchers(ctx context.Context) ([]Voucher, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+voucherColumns+` FROM vouchers v
		WHERE $1 = 0 OR v.tenant_id = $1 ORDER BY v.id DESC`, s.tenant)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanVoucher)
}

func (s *Store) voucher(ctx context.Context, id int64) (Voucher, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+voucherColumns+` FROM vouchers v WHERE v.id = $1`, id)
	if err != nil {
		return Voucher{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanVoucher)
}

// worksFor is the SQL condition that voucher v covers the event with id $1. A
// voucher never works outside its own tenant.
const worksFor = `v.tenant_id = (SELECT tenant_id FROM events WHERE id = $1) AND (v.all_events
	OR (v.series <> '' AND lower(v.series) = (SELECT lower(series) FROM events WHERE id = $1))
	OR EXISTS (SELECT 1 FROM voucher_events ve WHERE ve.voucher_id = v.id AND ve.event_id = $1))`

type voucherQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	pgxRunner
}

// checkVoucher finds the voucher behind code and works out the discount for one
// booking of ev by email. With lock set the voucher row stays locked, so two
// bookings (of any events) cannot both take the last use.
func checkVoucher(ctx context.Context, q voucherQuerier, ev Event, code, email string, now time.Time, lock bool) (Voucher, int64, error) {
	if ev.Rules.Voucher == VoucherOff {
		return Voucher{}, 0, ErrVoucherInvalid
	}
	code = normalizeCode(code)
	if lock {
		// Lock first and count after: the count must see every use that was
		// committed while this transaction waited for the lock.
		if _, err := q.Exec(ctx, `
			SELECT 1 FROM vouchers
			WHERE lower(code) = lower($1) AND tenant_id = (SELECT tenant_id FROM events WHERE id = $2)
			FOR UPDATE`, code, ev.ID); err != nil {
			return Voucher{}, 0, err
		}
	}
	rows, err := q.Query(ctx, `
		SELECT `+voucherColumns+` FROM vouchers v
		WHERE lower(v.code) = lower($2) AND v.active AND `+worksFor+`
		  AND (v.valid_from IS NULL OR v.valid_from <= $3)
		  AND (v.valid_until IS NULL OR v.valid_until > $3)
		  AND (v.kind = 'percent' OR v.currency = $4)`, ev.ID, code, now, ev.Currency)
	if err != nil {
		return Voucher{}, 0, err
	}
	v, err := pgx.CollectExactlyOneRow(rows, scanVoucher)
	if errors.Is(err, pgx.ErrNoRows) {
		return Voucher{}, 0, ErrVoucherInvalid
	}
	if err != nil {
		return Voucher{}, 0, err
	}
	if v.MaxUses != nil && v.Used >= *v.MaxUses {
		return v, 0, ErrVoucherUsedUp
	}
	if email != "" {
		var mine int
		err := q.QueryRow(ctx, `
			SELECT count(*) FROM voucher_redemptions vr JOIN registrations r ON r.id = vr.registration_id
			WHERE vr.voucher_id = $1 AND vr.released_at IS NULL AND lower(r.email) = lower($2)`,
			v.ID, email).Scan(&mine)
		if err != nil {
			return v, 0, err
		}
		if mine >= v.MaxPerPerson {
			return v, 0, ErrVoucherUsedUp
		}
	}
	discount := v.Value
	if v.Kind == VoucherPercent {
		discount = percentOf(ev.PriceMinor, v.Value)
	}
	return v, min(discount, ev.PriceMinor), nil
}

// percentOf rounds down and cannot overflow for any price.
func percentOf(price, percent int64) int64 {
	return price/100*percent + price%100*percent/100
}

// Quote is what a booking would cost with a voucher.
type Quote struct {
	Label         string `json:"label"`
	PriceMinor    int64  `json:"price_minor"`
	DiscountMinor int64  `json:"discount_minor"`
	TotalMinor    int64  `json:"total_minor"`
	Currency      string `json:"currency"`
}

// QuoteVoucher prices one booking without using the voucher up.
func (s *Store) QuoteVoucher(ctx context.Context, eventID int64, code string) (Quote, error) {
	ev, err := s.FetchEvent(ctx, eventID)
	if err != nil {
		return Quote{}, err
	}
	v, discount, err := checkVoucher(ctx, s.pool, ev, code, "", s.nowFn(), false)
	if err != nil {
		return Quote{}, err
	}
	return Quote{
		Label: v.Label, PriceMinor: ev.PriceMinor, DiscountMinor: discount,
		TotalMinor: ev.PriceMinor - discount, Currency: ev.Currency,
	}, nil
}

// redeemTx uses a voucher for a new booking and returns the discount.
func (s *Store) redeemTx(ctx context.Context, tx pgx.Tx, ev Event, regID int64, code, email string) (int64, error) {
	if strings.TrimSpace(code) == "" {
		if ev.Rules.Voucher == VoucherRequired {
			return 0, ErrVoucherRequired
		}
		return 0, nil
	}
	now := s.nowFn()
	v, discount, err := checkVoucher(ctx, tx, ev, code, email, now, true)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO voucher_redemptions (registration_id, voucher_id, redeemed_at)
		VALUES ($1, $2, $3)`, regID, v.ID, now)
	return discount, err
}

// SheetVoucher is a voucher on an event's sheet.
type SheetVoucher struct {
	Voucher
	UsedHere          int   `json:"used_here"`
	DiscountHereMinor int64 `json:"discount_here_minor"`
}

// SheetEntry is one booking of the event that used a voucher.
type SheetEntry struct {
	Code           string     `json:"code"`
	RegistrationID int64      `json:"registration_id"`
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	Status         Status     `json:"status"`
	Seat           *string    `json:"seat"`
	PriceMinor     int64      `json:"price_minor"`
	DiscountMinor  int64      `json:"discount_minor"`
	RedeemedAt     time.Time  `json:"redeemed_at"`
	ReleasedAt     *time.Time `json:"released_at"` // set when the booking was cancelled
}

// VoucherSheet is the voucher side of one event: which codes work there and
// who used them.
type VoucherSheet struct {
	Event    Event          `json:"event"`
	Vouchers []SheetVoucher `json:"vouchers"`
	Entries  []SheetEntry   `json:"entries"`
}

// VoucherSheet builds the sheet of an event. A voucher that was used there
// stays on it even after it stops covering the event.
func (s *Store) VoucherSheet(ctx context.Context, eventID int64) (VoucherSheet, error) {
	ev, err := s.FetchEvent(ctx, eventID)
	if err != nil {
		return VoucherSheet{}, err
	}
	sheet := VoucherSheet{Event: ev, Vouchers: []SheetVoucher{}}

	rows, err := s.pool.Query(ctx, `
		SELECT v.code, r.id, r.name, r.email, r.status, r.seat, r.price_minor, r.discount_minor,
		       vr.redeemed_at, vr.released_at
		FROM voucher_redemptions vr
		JOIN registrations r ON r.id = vr.registration_id
		JOIN vouchers v ON v.id = vr.voucher_id
		WHERE r.event_id = $1
		ORDER BY vr.redeemed_at, r.id`, eventID)
	if err != nil {
		return sheet, err
	}
	if sheet.Entries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SheetEntry]); err != nil {
		return sheet, err
	}

	rows, err = s.pool.Query(ctx, `
		SELECT `+voucherColumns+` FROM vouchers v
		WHERE (`+worksFor+`) OR EXISTS (
			SELECT 1 FROM voucher_redemptions vr JOIN registrations r ON r.id = vr.registration_id
			WHERE vr.voucher_id = v.id AND r.event_id = $1)
		ORDER BY v.code`, eventID)
	if err != nil {
		return sheet, err
	}
	vouchers, err := pgx.CollectRows(rows, scanVoucher)
	if err != nil {
		return sheet, err
	}
	for _, v := range vouchers {
		sv := SheetVoucher{Voucher: v}
		for _, e := range sheet.Entries {
			if e.Code == v.Code && e.ReleasedAt == nil {
				sv.UsedHere++
				sv.DiscountHereMinor += e.DiscountMinor
			}
		}
		sheet.Vouchers = append(sheet.Vouchers, sv)
	}
	return sheet, nil
}
