package registration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// newAccessToken returns a random token and its sha256 hash. Only the hash is
// stored.
func newAccessToken() (token string, hash []byte, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}

// RegistrationWithToken returns a registration only when token matches the one
// issued at signup. A wrong or missing token, an unknown id and a registration
// without a token all answer ErrRegistrationNotFound, so ids cannot be probed.
func (s *Store) RegistrationWithToken(ctx context.Context, id int64, token string) (*Registration, error) {
	if token == "" {
		return nil, ErrRegistrationNotFound
	}
	var stored []byte
	err := s.pool.QueryRow(ctx, `SELECT access_token_hash FROM registrations WHERE id = $1`, id).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRegistrationNotFound
	}
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(token))
	if len(stored) != len(sum) || subtle.ConstantTimeCompare(stored, sum[:]) != 1 {
		return nil, ErrRegistrationNotFound
	}
	return s.Registration(ctx, id)
}

// RequestCancelLinkByEmail finds the active registration of email for the
// event and issues a cancel link for it. Like RequestCancelLink it returns
// created=false, without an error, when nothing matches.
func (s *Store) RequestCancelLinkByEmail(ctx context.Context, eventID int64, email string, ttl time.Duration) (token, storedEmail string, created bool, err error) {
	var id int64
	err = s.pool.QueryRow(ctx, `
		SELECT id FROM registrations
		WHERE event_id = $1 AND lower(email) = lower($2)
		  AND status IN ('confirmed', 'waitlisted', 'promoted')
		ORDER BY id LIMIT 1`, eventID, email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return s.RequestCancelLink(ctx, id, email, ttl)
}
