package registration_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func cancelTokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// signupCancelFixture creates a capacity-1 event with Alice confirmed and
// Bob waitlisted, and returns both registration ids.
func signupCancelFixture(t *testing.T, store *registration.Store, pool *pgxpool.Pool) (int64, int64, int64) {
	t.Helper()
	ctx := context.Background()
	eventID := createTestEvent(t, store, pool, "Cancel Link Fixture", time.Now().UTC().Add(24*time.Hour), 1)
	alice, err := store.Signup(ctx, eventID, "Alice", "alice@example.com")
	if err != nil {
		t.Fatalf("signup alice: %v", err)
	}
	bob, err := store.Signup(ctx, eventID, "Bob", "bob@example.com")
	if err != nil {
		t.Fatalf("signup bob: %v", err)
	}
	return eventID, alice.ID, bob.ID
}
func TestCancelLinkRequestRules(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	_, aliceID, _ := signupCancelFixture(t, store, pool)

	// Wrong email -> created=false, no error, no token.
	tok, stored, created, err := store.RequestCancelLink(ctx, aliceID, "wrong@example.com", time.Hour)
	if err != nil || created || tok != "" || stored != "" {
		t.Fatalf("wrong email = (%q, %q, %v, %v), want all zero/nil", tok, stored, created, err)
	}

	// Right email in different case -> created=true, storedEmail is the stored address.
	tok, stored, created, err = store.RequestCancelLink(ctx, aliceID, "ALICE@example.com", time.Hour)
	if err != nil || !created {
		t.Fatalf("right email = (%q, %v, %v), want created=true", tok, created, err)
	}
	if stored != "alice@example.com" {
		t.Fatalf("storedEmail = %q, want alice@example.com", stored)
	}

	// Only the hash is stored: no plaintext anywhere in the row.
	var hash []byte
	err = pool.QueryRow(ctx, `SELECT token_hash FROM cancel_tokens WHERE registration_id = $1 AND used_at IS NULL`, aliceID).Scan(&hash)
	if err != nil {
		t.Fatalf("fetch hash: %v", err)
	}
	if string(hash) != string(cancelTokenHash(tok)) {
		t.Fatalf("stored token_hash is not sha256(token)")
	}
	var plaintextRows int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM cancel_tokens WHERE registration_id = $1 AND token_hash::text LIKE $2`, aliceID, "%"+tok+"%").Scan(&plaintextRows)
	if err != nil || plaintextRows != 0 {
		t.Fatalf("plaintext rows = %d (err %v), want 0", plaintextRows, err)
	}

	// 4th request within the hour -> created=false (rate limit is 3/hour).
	for i := 0; i < 2; i++ {
		if _, _, created, err := store.RequestCancelLink(ctx, aliceID, "alice@example.com", time.Hour); err != nil || !created {
			t.Fatalf("request %d: created=%v err=%v", i, created, err)
		}
	}
	if _, _, created, err := store.RequestCancelLink(ctx, aliceID, "alice@example.com", time.Hour); err != nil || created {
		t.Fatalf("4th request = created=%v err=%v, want created=false", created, err)
	}
}

func TestCancelLinkInfoDoesNotConsume(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	_, aliceID, _ := signupCancelFixture(t, store, pool)

	tok, _, created, err := store.RequestCancelLink(ctx, aliceID, "alice@example.com", time.Hour)
	if err != nil || !created {
		t.Fatalf("request: created=%v err=%v", created, err)
	}

	// Info twice is read-only.
	for i := 0; i < 2; i++ {
		info, err := store.CancelLinkInfo(ctx, tok)
		if err != nil {
			t.Fatalf("info %d: %v", i, err)
		}
		if info.Name != "Alice" || info.Status != registration.Confirmed || info.EventTitle == "" {
			t.Fatalf("info %d = %+v, want Alice/confirmed", i, info)
		}
	}

	// Token still usable after two lookups.
	if _, err := store.ConfirmCancelLink(ctx, "not-a-token"); !errors.Is(err, registration.ErrCancelTokenGone) {
		t.Fatalf("unknown token err = %v, want ErrCancelTokenGone", err)
	}
	reg, err := store.ConfirmCancelLink(ctx, tok)
	if err != nil {
		t.Fatalf("confirm after info: %v", err)
	}
	if reg.Status != registration.Cancelled {
		t.Fatalf("confirmed reg status = %s, want cancelled", reg.Status)
	}
}

func TestCancelLinkConfirmPromotesLikeDirectCancel(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	eventID, aliceID, bobID := signupCancelFixture(t, store, pool)

	var released []int64
	store.SetEnqueueFunc(func(_ context.Context, _ pgx.Tx, args registration.JobArgs) error {
		if j, ok := args.(registration.SeatReleasedJobArgs); ok {
			released = append(released, j.RegistrationID)
		}
		return nil
	})

	tok, _, created, err := store.RequestCancelLink(ctx, aliceID, "alice@example.com", time.Hour)
	if err != nil || !created {
		t.Fatalf("request: created=%v err=%v", created, err)
	}

	// Confirm cancels Alice and enqueues seat.released exactly like Cancel.
	reg, err := store.ConfirmCancelLink(ctx, tok)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if reg.Status != registration.Cancelled {
		t.Fatalf("status = %s, want cancelled", reg.Status)
	}
	if len(released) != 1 || released[0] != aliceID {
		t.Fatalf("seat.released jobs = %v, want [%d]", released, aliceID)
	}

	// The seat.released step (same path as a direct cancel) promotes Bob.
	awarded, err := store.PromoteNext(ctx, eventID)
	if err != nil || !awarded {
		t.Fatalf("promote: awarded=%v err=%v", awarded, err)
	}
	bob, err := store.Registration(ctx, bobID)
	if err != nil {
		t.Fatalf("fetch bob: %v", err)
	}
	if bob.Status != registration.Confirmed {
		t.Fatalf("bob status = %s, want confirmed", bob.Status)
	}

	// Second confirm -> ErrCancelTokenGone.
	if _, err := store.ConfirmCancelLink(ctx, tok); !errors.Is(err, registration.ErrCancelTokenGone) {
		t.Fatalf("second confirm err = %v, want ErrCancelTokenGone", err)
	}
}

func TestCancelLinkExpiry(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	_, aliceID, _ := signupCancelFixture(t, store, pool)

	base := time.Now().UTC()
	store.SetNowFunc(func() time.Time { return base })

	tok, _, created, err := store.RequestCancelLink(ctx, aliceID, "alice@example.com", 30*time.Minute)
	if err != nil || !created {
		t.Fatalf("request: created=%v err=%v", created, err)
	}

	// Advance past the TTL.
	store.SetNowFunc(func() time.Time { return base.Add(31 * time.Minute) })
	if _, err := store.CancelLinkInfo(ctx, tok); !errors.Is(err, registration.ErrCancelTokenGone) {
		t.Fatalf("expired info err = %v, want ErrCancelTokenGone", err)
	}
	if _, err := store.ConfirmCancelLink(ctx, tok); !errors.Is(err, registration.ErrCancelTokenGone) {
		t.Fatalf("expired confirm err = %v, want ErrCancelTokenGone", err)
	}
}
