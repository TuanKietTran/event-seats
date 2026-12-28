package registration

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrTenantNotFound means there is no active tenant with that slug.
	ErrTenantNotFound = errors.New("tenant not found")
	// ErrTenantSlugTaken means another tenant has the address.
	ErrTenantSlugTaken = errors.New("that address is already taken")
)

// MainTenant is the tenant at the root address. It always exists.
const MainTenant int64 = 1

// anyTenant marks a store that sees all tenants.
const anyTenant int64 = 0

// Tenant is one organizer. Events, vouchers and saved templates belong to
// exactly one tenant.
type Tenant struct {
	ID          int64     `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Active      bool      `json:"active"`
	HasPassword bool      `json:"has_password"`
	Events      int       `json:"events"`
	Look        string    `json:"look"` // key; empty is the standard look
	CreatedAt   time.Time `json:"created_at"`

	// PasswordHash is empty when only the site owner manages the tenant.
	PasswordHash string `json:"-"`
}

// NewTenant is what it takes to create a tenant.
type NewTenant struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Password string `json:"password"` // optional
}

// TenantPatch changes a tenant. The slug is fixed: people have links to it.
type TenantPatch struct {
	Name     *string `json:"name"`
	Active   *bool   `json:"active"`
	Password *string `json:"password"`
}

// For returns a store that only sees one tenant. The two share everything else.
func (s *Store) For(tenantID int64) *Store {
	if tenantID <= 0 {
		panic("registration: For needs a real tenant id")
	}
	return &Store{core: s.core, tenant: tenantID}
}

// AllTenants returns a store that sees every tenant, for background work that
// starts from an event id. Never answer a request with it.
func (s *Store) AllTenants() *Store {
	return &Store{core: s.core, tenant: anyTenant}
}

// owner is the tenant new rows belong to.
func (s *Store) owner() (int64, error) {
	if s.tenant == anyTenant {
		return 0, errors.New("registration: creating needs a store for one tenant")
	}
	return s.tenant, nil
}

const tenantColumns = `t.id, t.slug, t.name, t.active, t.password_hash IS NOT NULL,
	(SELECT count(*) FROM events WHERE tenant_id = t.id), t.look, t.created_at, COALESCE(t.password_hash, '')`

func scanTenant(row pgx.CollectableRow) (Tenant, error) {
	var t Tenant
	err := row.Scan(&t.ID, &t.Slug, &t.Name, &t.Active, &t.HasPassword, &t.Events, &t.Look, &t.CreatedAt, &t.PasswordHash)
	return t, err
}

// Tenants lists all tenants, the main one first.
func (s *Store) Tenants(ctx context.Context) ([]Tenant, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+tenantColumns+` FROM tenants t ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanTenant)
}

// TenantBySlug finds an active tenant.
func (s *Store) TenantBySlug(ctx context.Context, slug string) (Tenant, error) {
	return s.oneTenant(ctx, `t.slug = $1 AND t.active`, slug)
}

func (s *Store) oneTenant(ctx context.Context, where string, arg any) (Tenant, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+tenantColumns+` FROM tenants t WHERE `+where, arg)
	if err != nil {
		return Tenant{}, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, scanTenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrTenantNotFound
	}
	return t, err
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// CreateTenant adds a tenant with no events.
func (s *Store) CreateTenant(ctx context.Context, n NewTenant) (Tenant, error) {
	slug := strings.ToLower(strings.TrimSpace(n.Slug))
	if len(slug) < 2 || len(slug) > 40 || !slugRe.MatchString(slug) {
		return Tenant{}, fmt.Errorf("%w: the address is 2-40 letters and digits, with single dashes between them", ErrInvalidInput)
	}
	name, err := tenantName(n.Name)
	if err != nil {
		return Tenant{}, err
	}
	var hash *string
	if n.Password != "" {
		h, err := hashPassword(n.Password)
		if err != nil {
			return Tenant{}, err
		}
		hash = &h
	}
	var id int64
	err = s.pool.QueryRow(ctx, `INSERT INTO tenants (slug, name, password_hash) VALUES ($1, $2, $3) RETURNING id`,
		slug, name, hash).Scan(&id)
	if isUniqueViolation(err) {
		return Tenant{}, ErrTenantSlugTaken
	}
	if err != nil {
		return Tenant{}, err
	}
	return s.oneTenant(ctx, `t.id = $1`, id)
}

// UpdateTenant applies a patch. A new password ends the tenant's sessions.
func (s *Store) UpdateTenant(ctx context.Context, id int64, p TenantPatch) (Tenant, error) {
	if p.Active != nil && !*p.Active && id == MainTenant {
		return Tenant{}, fmt.Errorf("%w: the main site cannot be paused", ErrInvalidInput)
	}
	if p.Name != nil {
		name, err := tenantName(*p.Name)
		if err != nil {
			return Tenant{}, err
		}
		p.Name = &name
	}
	var hash *string
	if p.Password != nil {
		h, err := hashPassword(*p.Password)
		if err != nil {
			return Tenant{}, err
		}
		hash = &h
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE tenants SET name = COALESCE($2, name), active = COALESCE($3, active),
		       password_hash = COALESCE($4, password_hash)
		WHERE id = $1`, id, p.Name, p.Active, hash)
	if err != nil {
		return Tenant{}, err
	}
	return s.oneTenant(ctx, `t.id = $1`, id)
}

func tenantName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return "", fmt.Errorf("%w: the name is 1-80 characters", ErrInvalidInput)
	}
	return name, nil
}

const (
	minPassword  = 10
	pbkdf2Rounds = 600_000
)

// hashPassword returns salt and PBKDF2-SHA256 key, both base64.
func hashPassword(password string) (string, error) {
	if len(password) < minPassword || len(password) > 200 {
		return "", fmt.Errorf("%w: the password is %d-200 characters", ErrInvalidInput, minPassword)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Rounds, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return enc.EncodeToString(salt) + "$" + enc.EncodeToString(key), nil
}

// CheckPassword reports whether password is the tenant's own.
func (t Tenant) CheckPassword(password string) bool {
	saltText, keyText, ok := strings.Cut(t.PasswordHash, "$")
	if !ok || len(password) > 200 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(saltText)
	want, err2 := base64.RawStdEncoding.DecodeString(keyText)
	if err1 != nil || err2 != nil || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Rounds, 32)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}
