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
	Art     string `json:"art"` // the pictures events get, or "none"
	Seats   string `json:"seats"`
	Booking string `json:"booking"` // where booking opens on a wide screen
	Flow    string `json:"flow"`    // one step at a time, or all on one page
}

// DefaultLook is what a site shows until it chooses one.
const DefaultLook = "house"

// lookParts lists every part with its variants. The web app has the same list
// in web/src/look/look.ts.
var lookParts = []struct {
	name    string
	of      func(*Look) *string
	allowed []string
}{
	{"theme", func(l *Look) *string { return &l.Theme }, append([]string{
		"graphite", "velvet", "exit", "clay", "tide", "moss", "signal", "carbon", "pitch", "indigo"}, lightThemes...)},
	{"type", func(l *Look) *string { return &l.Type }, []string{
		"sans", "serif", "condensed", "workshop", "book", "poster", "sign", "slab", "wide", "mono"}},
	{"corners", func(l *Look) *string { return &l.Corners }, []string{"soft", "square", "round", "leaf"}},
	{"layout", func(l *Look) *string { return &l.Layout }, []string{"rail", "stage", "marquee", "mirror", "spread", "split"}},
	{"list", func(l *Look) *string { return &l.List }, []string{
		"rows", "agenda", "showtimes", "covers", "calendar", "board", "index"}},
	{"header", func(l *Look) *string { return &l.Header }, []string{
		"plain", "poster", "ticket", "scene", "plate", "playbill", "datebook"}},
	{"art", func(l *Look) *string { return &l.Art }, []string{
		"none", "sea", "night", "garden", "stage", "city", "land", "table", "play", "pattern"}},
	{"seats", func(l *Look) *string { return &l.Seats }, []string{"chairs", "dots", "blocks", "arc", "numbers"}},
	{"booking", func(l *Look) *string { return &l.Booking }, []string{"dialog", "drawer", "full"}},
	{"flow", func(l *Look) *string { return &l.Flow }, []string{"steps", "page"}},
}

// lightThemes have a light ground, so their accents have to be dark.
var lightThemes = []string{"paper", "gallery", "linen", "salt"}

// BuiltinLooks returns the looks that ship with the server.
func BuiltinLooks() []Look {
	look := func(key, name, theme, typeface, corners, layout, list, header, art, seats, booking, flow string) Look {
		return Look{Key: key, Name: name, Builtin: true, Theme: theme, Type: typeface, Corners: corners,
			Layout: layout, List: list, Header: header, Art: art, Seats: seats, Booking: booking, Flow: flow}
	}
	return []Look{
		look(DefaultLook, "House", "graphite", "sans", "soft", "rail", "rows", "plain", "none", "chairs", "dialog", "steps"),
		look("hall", "Concert hall", "velvet", "serif", "square", "stage", "agenda", "poster", "none", "dots", "drawer", "page"),
		look("cinema", "Cinema", "exit", "condensed", "square", "marquee", "showtimes", "plain", "none", "blocks", "drawer", "steps"),
		look("studio", "Studio", "clay", "workshop", "round", "rail", "agenda", "ticket", "none", "blocks", "dialog", "page"),
		look("playhouse", "Playhouse", "signal", "book", "square", "spread", "index", "playbill", "stage", "arc", "full", "steps"),
		look("terrace", "Terrace", "pitch", "poster", "square", "marquee", "board", "datebook", "none", "blocks", "drawer", "page"),
		look("field", "Festival field", "moss", "sign", "leaf", "stage", "covers", "scene", "land", "dots", "dialog", "page"),
		look("museum", "Museum", "gallery", "book", "square", "stage", "calendar", "plate", "city", "numbers", "drawer", "steps"),
		look("observatory", "Observatory", "indigo", "mono", "soft", "split", "agenda", "plain", "night", "dots", "drawer", "steps"),
		look("press", "Print shop", "paper", "slab", "square", "split", "index", "datebook", "pattern", "blocks", "dialog", "page"),
		look("ferry", "Ferry line", "tide", "wide", "round", "mirror", "board", "scene", "sea", "blocks", "dialog", "steps"),
		look("glasshouse", "Glasshouse", "linen", "workshop", "leaf", "marquee", "covers", "plate", "garden", "numbers", "full", "page"),
		look("basement", "Basement club", "carbon", "wide", "square", "stage", "index", "datebook", "none", "blocks", "drawer", "page"),
		look("table", "Long table", "salt", "serif", "round", "spread", "calendar", "plate", "table", "arc", "dialog", "page"),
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
	if l.Art == "" { // looks saved before there were pictures
		l.Art = "none"
	}
	for _, part := range lookParts {
		if !slices.Contains(part.allowed, *part.of(&l)) {
			return bad(fmt.Sprintf("%s must be one of %s", part.name, strings.Join(part.allowed, ", ")))
		}
	}
	l.Accent = strings.ToLower(l.Accent)
	if l.Accent != "" {
		if !accentRe.MatchString(l.Accent) {
			return bad("accent is a color like #d98ca6, or empty")
		}
		// The accent marks seats and focus, so it has to stand out.
		switch light := slices.Contains(lightThemes, l.Theme); {
		case !light && luminance(l.Accent) < 0.16:
			return bad("this accent is too dark to see on the page")
		case light && luminance(l.Accent) > 0.25:
			return bad("this accent is too light to see on the page")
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
	for i := range saved {
		if saved[i].Art == "" {
			saved[i].Art = "none"
		}
	}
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
