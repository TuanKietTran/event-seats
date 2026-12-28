package queue

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/TuanKietTran/event-seats/api/internal/mail"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// Store is the storage backend the queue workers need.
type Store interface {
	PromoteNext(ctx context.Context, eventID int64) (bool, error)
	Registration(ctx context.Context, id int64) (*registration.Registration, error)
	FetchEvent(ctx context.Context, id int64) (registration.Event, error)
}

// Queue owns the River client for this service.
type Queue struct {
	client  *river.Client[pgx.Tx]
	started atomic.Bool
}

// seatsQueue hands freed seats to the waitlist. It is apart from the mails, so
// a rush of confirmations or a slow mail server never holds a seat back.
const seatsQueue = "seats"

const riverMigrationLockID int64 = 874321902

// NewQueue runs River's schema migrations (serialized with a Postgres advisory
// lock so concurrent startups do not race on DDL) and builds the River client
// with the saga workers registered.
func NewQueue(ctx context.Context, pool *pgxpool.Pool, store Store, sender mail.Sender, logger *slog.Logger) (*Queue, error) {
	driver := riverpgxv5.New(pool)

	lockConn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer lockConn.Release()

	if _, err := lockConn.Exec(ctx, `SELECT pg_advisory_lock($1)`, riverMigrationLockID); err != nil {
		return nil, err
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, riverMigrationLockID)
	}()

	migrator, err := rivermigrate.New(driver, nil)
	if err != nil {
		return nil, err
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return nil, err
	}

	workers := river.NewWorkers()
	river.AddWorker(workers, &notifyWorker{store: store, mail: sender})
	river.AddWorker(workers, &seatReleasedWorker{store: store})
	river.AddWorker(workers, &promotedWorker{})

	client, err := river.NewClient(driver, &river.Config{
		Workers:     workers,
		Queues:      map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 16}, seatsQueue: {MaxWorkers: 8}},
		MaxAttempts: 5,
		Logger:      logger,
	})
	if err != nil {
		return nil, err
	}

	return &Queue{client: client}, nil
}

// Start launches the queue workers.
func (q *Queue) Start(ctx context.Context) error {
	if err := q.client.Start(ctx); err != nil {
		return err
	}
	q.started.Store(true)
	go func() {
		<-q.client.Stopped()
		q.started.Store(false)
	}()
	return nil
}

// Started reports whether the queue is currently running.
func (q *Queue) Started() bool {
	return q != nil && q.started.Load()
}

// Stop gracefully stops the queue workers.
func (q *Queue) Stop(ctx context.Context) error {
	err := q.client.Stop(ctx)
	q.started.Store(false)
	return err
}

// InsertTx inserts a job of any registered kind inside tx.
func (q *Queue) InsertTx(ctx context.Context, tx pgx.Tx, args registration.JobArgs) error {
	var opts *river.InsertOpts
	if _, ok := args.(SeatReleasedJobArgs); ok {
		opts = &river.InsertOpts{Queue: seatsQueue}
	}
	_, err := q.client.InsertTx(ctx, tx, args, opts)
	return err
}
