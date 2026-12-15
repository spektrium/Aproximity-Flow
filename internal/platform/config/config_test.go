package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load([]string{
		"AFLOW_DATABASE_URL=postgres://flow:secret@db:5432/flow?sslmode=disable",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("addr %s", cfg.HTTPAddr)
	}
	if cfg.Environment != EnvDevelopment {
		t.Fatalf("env %s", cfg.Environment)
	}
	if cfg.AutoMigrate {
		t.Fatal("auto migrate default should be false")
	}
	if cfg.ShutdownTimeout != 15*time.Second {
		t.Fatalf("shutdown %s", cfg.ShutdownTimeout)
	}
	if cfg.ReadyTimeout != 2*time.Second {
		t.Fatalf("ready %s", cfg.ReadyTimeout)
	}
	if cfg.WriteTimeout != 30*time.Second || cfg.StreamTimeout != 15*time.Minute {
		t.Fatalf("timeouts write=%s stream=%s", cfg.WriteTimeout, cfg.StreamTimeout)
	}
}

func TestLoadRejectsSourceURL(t *testing.T) {
	_, err := Load([]string{
		"AFLOW_DATABASE_URL=postgres://flow:secret@db:5432/flow?sslmode=disable",
		"AFLOW_SOURCE_URL=http://example.com/source",
	})
	if err == nil || !strings.Contains(err.Error(), "AFLOW_SOURCE_URL") {
		t.Fatalf("got %v", err)
	}
	cfg, err := Load([]string{
		"AFLOW_DATABASE_URL=postgres://flow:secret@db:5432/flow?sslmode=disable",
		"AFLOW_SOURCE_URL=https://github.com/example/flow/commit/0123456789abcdef0123456789abcdef01234567",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SourceURL != "https://github.com/example/flow/commit/0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("source %s", cfg.SourceURL)
	}
}

func TestLoadRejectsMissingDatabase(t *testing.T) {
	_, err := Load(nil)
	if err == nil || !strings.Contains(err.Error(), "AFLOW_DATABASE_URL") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadRejectsSecretInError(t *testing.T) {
	_, err := Load([]string{"AFLOW_DATABASE_URL=not a url with secret-token"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error leaked url: %v", err)
	}
}

func TestLoadProductionRequiresTLS(t *testing.T) {
	_, err := Load([]string{
		"AFLOW_ENV=production",
		"AFLOW_DATABASE_URL=postgres://flow:secret@db:5432/flow?sslmode=disable",
	})
	if err == nil || !strings.Contains(err.Error(), "sslmode") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error leaked secret: %v", err)
	}

	cfg, err := Load([]string{
		"AFLOW_ENV=production",
		"AFLOW_DATABASE_URL=postgres://flow:secret@db:5432/flow?sslmode=verify-full",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Environment != EnvProduction {
		t.Fatalf("env %s", cfg.Environment)
	}
}

func TestLoadRejectsBadDurationAndBool(t *testing.T) {
	base := "AFLOW_DATABASE_URL=postgres://flow:secret@db:5432/flow?sslmode=disable"
	if _, err := Load([]string{base, "AFLOW_SHUTDOWN_TIMEOUT=0s"}); err == nil {
		t.Fatal("expected duration error")
	}
	if _, err := Load([]string{base, "AFLOW_AUTO_MIGRATE=maybe"}); err == nil {
		t.Fatal("expected bool error")
	}
	if _, err := Load([]string{base, "AFLOW_HTTP_ADDR=8080"}); err == nil {
		t.Fatal("expected addr error")
	}
	if _, err := Load([]string{base, "AFLOW_LOG_LEVEL=verbose"}); err == nil {
		t.Fatal("expected log level error")
	}
}

func TestRedactDatabaseURL(t *testing.T) {
	got := RedactDatabaseURL("postgres://flow:secret@db:5432/flow?sslmode=disable")
	if strings.Contains(got, "secret") || strings.Contains(got, "flow:") {
		t.Fatalf("redact failed: %s", got)
	}
	if !strings.Contains(got, "db:5432") {
		t.Fatalf("host lost: %s", got)
	}
}
