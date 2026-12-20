package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed *.sql
var embedFS embed.FS

const migrationLockID int64 = 874321901

// Apply runs all embedded migrations against the database, serialized with a
// Postgres advisory lock so concurrent startups do not race on DDL.
func Apply(ctx context.Context, url string) error {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()

	lockConn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = lockConn.Close() }()

	if _, err := lockConn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return err
	}
	defer func() {
		_, _ = lockConn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID)
	}()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, embedFS, goose.WithLogger(slogLogger{}))
	if err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return err
	}
	return nil
}

type slogLogger struct{}

func (slogLogger) Printf(format string, v ...any) { slog.Info(fmt.Sprintf(format, v...)) }
func (slogLogger) Fatalf(format string, v ...any) { slog.Error(fmt.Sprintf(format, v...)) }
