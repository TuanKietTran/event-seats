package registration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrCancelTokenGone means a cancel-link token is unknown, used or expired.
var ErrCancelTokenGone = errors.New("cancel link is gone")

// CancelLinkInfo is what a valid cancel link reveals before confirming.
type CancelLinkInfo struct {
	EventTitle string `json:"event_title"`
	Name       string `json:"name"`
	Status     Status `json:"status"`
}

const maxCancelTokensPerHour = 3

func hashCancelToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// RequestCancelLink creates a one-time cancel token when the registration is
// active and email matches the stored address (case-insensitive). It returns
// created=false, with no error, for every other case so callers cannot use it
// to enumerate registrations. Only the token hash is stored; older unused
// tokens for the registration are invalidated. At most 3 tokens per
// registration per hour.
func (s *Store) RequestCancelLink(ctx context.Context, id int64, email string, ttl time.Duration) (token, storedEmail string, created bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", "", false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	reg, err := s.fetchRegistrationForUpdateTx(ctx, tx, id)
	if errors.Is(err, ErrRegistrationNotFound) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	switch reg.Status {
	case Confirmed, Waitlisted, Promoted:
	default:
		return "", "", false, nil
	}
	if !strings.EqualFold(strings.TrimSpace(email), reg.Email) {
		return "", "", false, nil
	}

	now := s.nowFn()
	var recent int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM cancel_tokens
		WHERE registration_id = $1 AND created_at > $2`, id, now.Add(-time.Hour)).Scan(&recent); err != nil {
		return "", "", false, err
	}
	if recent >= maxCancelTokensPerHour {
		return "", "", false, nil
	}

	if _, err := tx.Exec(ctx, `
		UPDATE cancel_tokens SET used_at = $2
		WHERE registration_id = $1 AND used_at IS NULL`, id, now); err != nil {
		return "", "", false, err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", false, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	if _, err := tx.Exec(ctx, `
		INSERT INTO cancel_tokens (registration_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4)`, id, hashCancelToken(token), now.Add(ttl), now); err != nil {
		return "", "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", false, err
	}
	return token, reg.Email, true, nil
}

// CancelLinkInfo looks up a token without consuming it (prefetch-safe).
func (s *Store) CancelLinkInfo(ctx context.Context, token string) (CancelLinkInfo, error) {
	var info CancelLinkInfo
	err := s.pool.QueryRow(ctx, `
		SELECT e.title, r.name, r.status
		FROM cancel_tokens ct
		JOIN registrations r ON r.id = ct.registration_id
		JOIN events e ON e.id = r.event_id
		WHERE ct.token_hash = $1 AND ct.used_at IS NULL AND ct.expires_at > $2
		  AND ($3 = 0 OR e.tenant_id = $3)`,
		hashCancelToken(token), s.nowFn(), s.tenant).Scan(&info.EventTitle, &info.Name, &info.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return CancelLinkInfo{}, ErrCancelTokenGone
	}
	return info, err
}

// ConfirmCancelLink consumes the token and cancels the registration in one
// transaction, so seat release and FIFO promotion happen exactly as with a
// direct cancel. A used, expired or unknown token returns ErrCancelTokenGone.
func (s *Store) ConfirmCancelLink(ctx context.Context, token string) (*Registration, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var registrationID int64
	err = tx.QueryRow(ctx, `
		UPDATE cancel_tokens SET used_at = $2
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
		RETURNING registration_id`, hashCancelToken(token), s.nowFn()).Scan(&registrationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCancelTokenGone
	}
	if err != nil {
		return nil, err
	}

	reg, _, err := s.cancelTx(ctx, tx, registrationID)
	if errors.Is(err, ErrRegistrationNotFound) {
		return nil, ErrCancelTokenGone // a link of another tenant
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return reg, nil
}
