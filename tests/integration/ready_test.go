//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestMigrationReadinessRollback(t *testing.T) {
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}

	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := health.NewPGStore(pool)
	handler := server.NewHandler(server.Options{
		Config:  config.Config{Environment: config.EnvDevelopment, ReadyTimeout: 2 * time.Second},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:   store,
		Version: "integration",
	})

	before := getReady(t, handler)
	if before.Checks.Database.Status != health.CheckUp || before.Checks.Schema.Status != health.CheckDown || before.Ready {
		t.Fatalf("before migrate: %+v", before)
	}

	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatalf("second up: %v", err)
	}
	applied := getReady(t, handler)
	if !applied.Ready || applied.Checks.Schema.Phase != "00" || applied.Checks.Schema.Version == nil || *applied.Checks.Schema.Version != db.RequiredSchema {
		t.Fatalf("after up: %+v", applied)
	}
	if applied.Checks.Database.LatencyMS == nil {
		t.Fatal("missing latency")
	}

	rows, err := db.List(ctx, dsn, files)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(rows)) != db.RequiredSchema {
		t.Fatalf("status %+v", rows)
	}
	for i, row := range rows {
		if row.Version != int64(i+1) || !row.Applied {
			t.Fatalf("migration %d: %+v", i+1, row)
		}
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatalf("empty schema 35 downgrade: %v", err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatalf("empty schema 34 downgrade: %v", err)
	}
	if err := db.Down(ctx, dsn, files); err == nil || !strings.Contains(err.Error(), "cannot preserve audit scope") {
		t.Fatalf("unsafe downgrade: %v", err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if !getReady(t, handler).Ready {
		t.Fatal("refused downgrade changed schema")
	}

	// Keep testing all historical down migrations on a separate pre-33 instance.
	dsn = disposableDatabase(t)
	if err := db.Up(ctx, dsn, migrationsThrough(t, files, "00032")); err != nil {
		t.Fatal(err)
	}
	oldPool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(oldPool.Close)
	handler = server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, ReadyTimeout: 2 * time.Second}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: health.NewPGStore(oldPool), Version: "integration"})
	if getReady(t, handler).Ready {
		t.Fatal("schema 32 stayed ready")
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	behind := getReady(t, handler)
	if behind.Ready || behind.Checks.Schema.Migration != "behind" {
		t.Fatalf("schema 31 stayed ready: %+v", behind)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterDeployments := getReady(t, handler)
	if afterDeployments.Ready || afterDeployments.Checks.Schema.Phase != "00" {
		t.Fatalf("after deployments rollback: %+v", afterDeployments)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterDescriptions := getReady(t, handler)
	if afterDescriptions.Ready || afterDescriptions.Checks.Schema.Phase != "00" {
		t.Fatalf("after descriptions rollback: %+v", afterDescriptions)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterModules := getReady(t, handler)
	if afterModules.Ready || afterModules.Checks.Schema.Phase != "00" {
		t.Fatalf("after module rollback: %+v", afterModules)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterDefinitions := getReady(t, handler)
	if afterDefinitions.Ready || afterDefinitions.Checks.Schema.Phase != "00" {
		t.Fatalf("after definition rollback: %+v", afterDefinitions)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterTrustedLaunch := getReady(t, handler)
	if afterTrustedLaunch.Ready || afterTrustedLaunch.Checks.Schema.Phase != "00" {
		t.Fatalf("after trusted launch rollback: %+v", afterTrustedLaunch)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterDistribution := getReady(t, handler)
	if afterDistribution.Ready || afterDistribution.Checks.Schema.Phase != "00" {
		t.Fatalf("after distribution rollback: %+v", afterDistribution)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterGitProviders := getReady(t, handler)
	if afterGitProviders.Ready || afterGitProviders.Checks.Schema.Phase != "00" {
		t.Fatalf("after git provider rollback: %+v", afterGitProviders)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterTrust := getReady(t, handler)
	if afterTrust.Ready || afterTrust.Checks.Schema.Phase != "00" {
		t.Fatalf("after trust rollback: %+v", afterTrust)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterSchedule := getReady(t, handler)
	if afterSchedule.Ready || afterSchedule.Checks.Schema.Phase != "00" {
		t.Fatalf("after schedule rollback: %+v", afterSchedule)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterContext := getReady(t, handler)
	if afterContext.Ready || afterContext.Checks.Schema.Phase != "00" {
		t.Fatalf("after pipeline context rollback: %+v", afterContext)
	}

	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterArtifacts := getReady(t, handler)
	if afterArtifacts.Ready || afterArtifacts.Checks.Schema.Phase != "00" {
		t.Fatalf("after artifacts rollback: %+v", afterArtifacts)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterVariables := getReady(t, handler)
	if afterVariables.Ready || afterVariables.Checks.Schema.Phase != "00" {
		t.Fatalf("after variables rollback: %+v", afterVariables)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterGit := getReady(t, handler)
	if afterGit.Ready || afterGit.Checks.Schema.Phase != "00" {
		t.Fatalf("after git rollback: %+v", afterGit)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterLogs := getReady(t, handler)
	if afterLogs.Ready || afterLogs.Checks.Schema.Phase != "00" {
		t.Fatalf("after log rollback: %+v", afterLogs)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterRunner := getReady(t, handler)
	if afterRunner.Ready || afterRunner.Checks.Schema.Phase != "00" {
		t.Fatalf("after runner rollback: %+v", afterRunner)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterEngine := getReady(t, handler)
	if afterEngine.Ready || afterEngine.Checks.Schema.Phase != "00" {
		t.Fatalf("after engine rollback: %+v", afterEngine)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterCompiler := getReady(t, handler)
	if afterCompiler.Ready || afterCompiler.Checks.Schema.Phase != "00" {
		t.Fatalf("after compiler rollback: %+v", afterCompiler)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	afterIdentity := getReady(t, handler)
	if afterIdentity.Ready || afterIdentity.Checks.Schema.Phase != "00" {
		t.Fatalf("after identity rollback: %+v", afterIdentity)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	rolled := getReady(t, handler)
	if rolled.Ready || rolled.Checks.Schema.Status != health.CheckDown || rolled.Checks.Database.Status != health.CheckUp {
		t.Fatalf("after down: %+v", rolled)
	}

	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	restored := getReady(t, handler)
	if !restored.Ready || restored.Checks.Schema.Phase != "00" {
		t.Fatalf("after restore: %+v", restored)
	}
}

func getReady(t *testing.T, handler http.Handler) health.Readiness {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	var body health.Readiness
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func disposableDatabase(t *testing.T) string {
	t.Helper()
	admin := os.Getenv("AFLOW_TEST_DATABASE_URL")
	if admin == "" {
		t.Fatal("AFLOW_TEST_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	name := fmt.Sprintf("flow_it_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE DATABASE "+quoteIdent(name)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dropCancel()
		_, _ = pool.Exec(dropCtx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, name)
		if _, err := pool.Exec(dropCtx, "DROP DATABASE IF EXISTS "+quoteIdent(name)); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})

	dsn, err := replaceDatabase(admin, name)
	if err != nil {
		t.Fatal(err)
	}
	return dsn
}

func quoteIdent(name string) string {
	return `"` + name + `"`
}

func replaceDatabase(raw, name string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("AFLOW_TEST_DATABASE_URL is invalid")
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func TestConcurrentAuditUpgrade(t *testing.T) {
	ctx := t.Context()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"00023", "00029", "00030", "00031", "00032"} {
		t.Run(version, func(t *testing.T) {
			dsn := disposableDatabase(t)
			if err := db.Up(ctx, dsn, migrationsThrough(t, files, version)); err != nil {
				t.Fatal(err)
			}
			// A failed transactional migration must not leave half-created columns.
			broken := migrationsThrough(t, files, "00033")
			name := "00033_audit_scope.sql"
			broken[name].Data = []byte(strings.Replace(string(broken[name].Data), "-- +goose Down", "SELECT 1/0;\n-- +goose Down", 1))
			if err := db.Up(ctx, dsn, broken); err == nil || !strings.Contains(err.Error(), "division by zero") {
				t.Fatalf("fault injection: %v", err)
			}
			done := make(chan error, 2)
			for range 2 {
				go func() { done <- db.Up(ctx, dsn, files) }()
			}
			for range 2 {
				if err := <-done; err != nil {
					t.Error(err)
				}
			}
			rows, err := db.List(ctx, dsn, files)
			if err != nil || len(rows) != int(db.RequiredSchema) || !rows[len(rows)-1].Applied {
				t.Fatalf("upgrade: %v %v", rows, err)
			}
		})
	}
}
