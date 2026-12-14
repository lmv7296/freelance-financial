// Command migrate applies the database migrations in api/migrations.
//
//	go run ./cmd/migrate up        apply all pending migrations
//	go run ./cmd/migrate status    show which migrations have run
//	go run ./cmd/migrate down      roll back the latest migration
//	go run ./cmd/migrate baseline  mark an existing database (created before
//	                               the migration tool) as being at the baseline
//
// The connection comes from DATABASE_URL or the DB_* settings, like the API.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"go-freelancer/internal/config"
	"go-freelancer/migrations"
)

const baselineVersion = 1

// baselineTables are the tables 00001_baseline.sql creates. A database must have
// all of them before it may be marked as being at the baseline.
var baselineTables = []string{
	"users", "sessions", "email_verification_tokens", "user_preferences",
	"companies", "company_lists", "clients", "company_invoices", "company_expenses",
	"invoice_defaults", "whatsapp_senders", "tax_rules", "tax_profiles", "tax_exports",
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: migrate up|status|down|baseline")
		os.Exit(2)
	}
	if err := run(context.Background(), os.Args[1]); err != nil {
		slog.Error("migrate failed", slog.String("command", os.Args[1]), slog.Any("err", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, command string) error {
	dsn := config.Load().DSN()
	if dsn == "" {
		return errors.New("no database configured: set DATABASE_URL or DB_HOST/DB_PORT/DB_USER/DB_NAME")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	switch command {
	case "up":
		if err := refuseUnbaselined(ctx, db); err != nil {
			return err
		}
		return goose.UpContext(ctx, db, ".")
	case "status":
		return goose.StatusContext(ctx, db, ".")
	case "down":
		return goose.DownContext(ctx, db, ".")
	case "baseline":
		return baseline(ctx, db)
	default:
		return fmt.Errorf("unknown command %q (use up, status, down or baseline)", command)
	}
}

// refuseUnbaselined stops `up` on a database that already has the app's tables
// but no migration history: running the baseline there would fail halfway.
func refuseUnbaselined(ctx context.Context, db *sql.DB) error {
	version, err := goose.EnsureDBVersionContext(ctx, db)
	if err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}
	if version > 0 {
		return nil
	}
	var users sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.users')::text").Scan(&users); err != nil {
		return fmt.Errorf("check existing tables: %w", err)
	}
	if users.Valid {
		return errors.New("this database was created before the migration tool: run `migrate baseline` once, then `migrate up`")
	}
	return nil
}

// baseline records the baseline migration as applied without running it, for a
// database whose schema was built by the legacy hand-run migrations. It changes
// no tables and no data, only goose's version table.
func baseline(ctx context.Context, db *sql.DB) error {
	version, err := goose.EnsureDBVersionContext(ctx, db)
	if err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}
	if version >= baselineVersion {
		slog.Info("database is already tracked by migrations, nothing to do", slog.Int64("version", version))
		return nil
	}

	var missing []string
	for _, table := range baselineTables {
		var found sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT to_regclass($1)::text", "public."+table).Scan(&found); err != nil {
			return fmt.Errorf("check table %s: %w", table, err)
		}
		if !found.Valid {
			missing = append(missing, table)
		}
	}
	if len(missing) == len(baselineTables) {
		return errors.New("database is empty: run `migrate up` instead of baseline")
	}
	if len(missing) > 0 {
		return fmt.Errorf("database does not match the baseline, missing tables: %v", missing)
	}

	if _, err := db.ExecContext(ctx,
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)", baselineVersion); err != nil {
		return fmt.Errorf("record baseline: %w", err)
	}
	slog.Info("marked database as being at the baseline; run `migrate up` for newer migrations")
	return nil
}
