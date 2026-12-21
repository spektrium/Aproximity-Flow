// Package db opens PostgreSQL and applies Goose migrations.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"aproximity.dev/flow/migrations"
)

const applicationName = "aproximity-flow"

// RequiredSchema is the Goose version this server requires.
const RequiredSchema int64 = 35

// OpenPool creates a UTC connection pool. The pool does not connect until used.
func OpenPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("database URL could not be parsed")
	}
	cfg.MaxConns = 10
	cfg.MinConns = 0
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 15 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["application_name"] = applicationName
	if os.Getenv("AFLOW_HIERARCHY") == "on" {
		cfg.ConnConfig.RuntimeParams["aflow.hierarchy"] = "on"
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("database pool could not be created")
	}
	return pool, nil
}

// MigrationFS returns the embedded migrations or a directory override.
func MigrationFS(dir string) (fs.FS, error) {
	if dir == "" {
		return migrations.FS, nil
	}
	return osDirFS(dir)
}

// Up applies all pending migrations.
func Up(ctx context.Context, databaseURL string, files fs.FS) error {
	return withProvider(ctx, databaseURL, files, func(provider *goose.Provider) error {
		_, err := provider.Up(ctx)
		return err
	})
}

// Down rolls back exactly one migration.
func Down(ctx context.Context, databaseURL string, files fs.FS) error {
	return withProvider(ctx, databaseURL, files, func(provider *goose.Provider) error {
		_, err := provider.Down(ctx)
		return err
	})
}

// Status is one migration row.
type Status struct {
	Version int64
	Name    string
	Applied bool
}

// List returns migration status.
func List(ctx context.Context, databaseURL string, files fs.FS) ([]Status, error) {
	var out []Status
	err := withProvider(ctx, databaseURL, files, func(provider *goose.Provider) error {
		rows, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		out = make([]Status, 0, len(rows))
		for _, row := range rows {
			if row == nil || row.Source == nil {
				continue
			}
			out = append(out, Status{
				Version: row.Source.Version,
				Name:    row.Source.Path,
				Applied: row.State == goose.StateApplied,
			})
		}
		return nil
	})
	return out, err
}

func withProvider(ctx context.Context, databaseURL string, files fs.FS, fn func(*goose.Provider) error) error {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("database connection could not be opened")
	}
	defer sqlDB.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return errors.New("database is not reachable")
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, files, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("migration provider: %w", err)
	}
	return fn(provider)
}
