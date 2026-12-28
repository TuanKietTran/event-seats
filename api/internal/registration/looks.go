package registration

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrLookNotFound means no saved look has that key.
var ErrLookNotFound = errors.New("look not found")

// Look is a page template made of smaller ones. Each part names one variant the
// web app ships; a look never carries CSS or markup.
type Look struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Builtin bool   `json:"builtin"`

	// The base theme.
	Theme   string `json:"theme"`   // colors
	Accent  string `json:"accent"`  // "#rrggbb" instead of the theme's own, or empty
	Type    string `json:"type"`    // typeface of titles
	Corners string `json:"corners"` // of controls and panels

	// The page. An event with its own look does not change these two, so the
	// page does not rearrange itself while somebody browses.
	Layout string `json:"layout"`
	List   string `json:"list"` // how events are listed

	// The event and its booking.
	Header  string `json:"header"`
	Seats   string `json:"seats"`
	Booking string `json:"booking"` // where booking opens on a wide screen
	Flow    string `json:"flow"`    // one step at a time, or all on one page
}

// DefaultLook is what a site shows until it chooses one.
const DefaultLook = "house"

// BuiltinLooks returns the looks that ship with the server.
func BuiltinLooks() []Look {
	return []Look{
		{Key: DefaultLook, Name: "House", Builtin: true, Theme: "graphite", Type: "sans", Corners: "soft",
			Layout: "rail", List: "rows", Header: "plain", Seats: "chairs", Booking: "dialog", Flow: "steps"},
		{Key: "hall", Name: "Concert hall", Builtin: true, Theme: "velvet", Type: "serif", Corners: "square",
			Layout: "stage", List: "agenda", Header: "poster", Seats: "dots", Booking: "drawer", Flow: "page"},
		{Key: "cinema", Name: "Cinema", Builtin: true, Theme: "exit", Type: "condensed", Corners: "square",
			Layout: "marquee", List: "showtimes", Header: "plain", Seats: "blocks", Booking: "drawer", Flow: "steps"},
		{Key: "studio", Name: "Studio", Builtin: true, Theme: "clay", Type: "workshop", Corners: "round",
			Layout: "rail", List: "agenda", Header: "ticket", Seats: "blocks", Booking: "dialog", Flow: "page"},
	}
}

var accentRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func validateLook(l Look) (Look, error) {
	bad := func(msg string) (Look, error) {
		return Look{}, fmt.Errorf("%w: look: %s", ErrInvalidInput, msg)
	}
	l.Builtin = false
	l.Name = strings.TrimSpace(l.Name)
	if len(l.Key) > 40 || !slugRe.MatchString(l.Key) {
		return bad("the key is lowercase letters and digits with single dashes, at most 40")
	}
	if slices.ContainsFunc(BuiltinLooks(), func(b Look) bool { return b.Key == l.Key }) {
		return bad("built-in looks cannot be changed, save it under another name")
	}
	if l.Name == "" || len(l.Name) > 80 {
		return bad("the name is 1-80 characters")
	}
	for _, part := range []struct {
		name, value string
		allowed     []string
	}{
		{"theme", l.Theme, []string{"graphite", "velvet", "exit", "clay"}},
		{"type", l.Type, []string{"sans", "serif", "condensed", "workshop"}},
		{"corners", l.Corners, []string{"soft", "square", "round"}},
		{"layout", l.Layout, []string{"rail", "stage", "marquee"}},
		{"list", l.List, []string{"rows", "agenda", "showtimes"}},
		{"header", l.Header, []string{"plain", "poster", "ticket"}},
		{"seats", l.Seats, []string{"chairs", "dots", "blocks"}},
		{"booking", l.Booking, []string{"dialog", "drawer"}},
		{"flow", l.Flow, []string{"steps", "page"}},
	} {
		if !slices.Contains(part.allowed, part.value) {
			return bad(fmt.Sprintf("%s must be one of %s", part.name, strings.Join(part.allowed, ", ")))
		}
	}
	l.Accent = strings.ToLower(l.Accent)
	if l.Accent != "" {
		if !accentRe.MatchString(l.Accent) {
			return bad("accent is a color like #d98ca6, or empty")
		}
		// Every theme is dark, and the accent marks seats and focus on it.
		if luminance(l.Accent) < 0.16 {
			return bad("this accent is too dark to see on the page")
		}
	}
	return l, nil
}

// luminance is the WCAG relative luminance of "#rrggbb".
func luminance(hex string) float64 {
	channel := func(s string) float64 {
		n, _ := strconv.ParseUint(s, 16, 8)
		c := float64(n) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(hex[1:3]) + 0.7152*channel(hex[3:5]) + 0.0722*channel(hex[5:7])
}

// Looks lists the built-in looks followed by the tenant's saved ones.
func (s *Store) Looks(ctx context.Context) ([]Look, error) {
	rows, err := s.pool.Query(ctx, `SELECT spec FROM looks WHERE tenant_id = $1 ORDER BY key`, s.tenant)
	if err != nil {
		return nil, err
	}
	saved, err := pgx.CollectRows(rows, pgx.RowTo[Look])
	return append(BuiltinLooks(), saved...), err
}

// SaveLook creates or replaces a saved look. Sites and events refer to a look
// by its key, so they follow the change.
func (s *Store) SaveLook(ctx context.Context, l Look) (Look, error) {
	tenant, err := s.owner()
	if err != nil {
		return Look{}, err
	}
	if l, err = validateLook(l); err != nil {
		return Look{}, err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO looks (tenant_id, key, spec) VALUES ($1, $2, $3)
		ON CONFLICT (tenant_id, key) DO UPDATE SET spec = EXCLUDED.spec, updated_at = now()`, tenant, l.Key, l)
	return l, err
}

// DeleteLook removes a saved look. Whatever used it falls back to the site's
// look, and the site to the standard one.
func (s *Store) DeleteLook(ctx context.Context, key string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM looks WHERE tenant_id = $1 AND key = $2`, s.tenant, key)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrLookNotFound
	}
	return err
}

// SetSiteLook chooses the look of the tenant's site.
func (s *Store) SetSiteLook(ctx context.Context, key string) error {
	tenant, err := s.owner()
	if err != nil {
		return err
	}
	if err := s.checkLook(ctx, s.pool, key); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE tenants SET look = $2 WHERE id = $1`, tenant, key)
	return err
}

// checkLook refuses the key of a look the tenant does not have. Empty is fine.
func (s *Store) checkLook(ctx context.Context, q pgxRunner, key string) error {
	if key == "" || slices.ContainsFunc(BuiltinLooks(), func(l Look) bool { return l.Key == key }) {
		return nil
	}
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM looks WHERE tenant_id = $1 AND key = $2)`, s.tenant, key).Scan(&ok)
	if err == nil && !ok {
		return fmt.Errorf("%w: there is no look %q", ErrInvalidInput, key)
	}
	return err
}
