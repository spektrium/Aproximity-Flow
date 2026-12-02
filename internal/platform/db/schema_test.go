package db

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSchemaMatchesMigration(t *testing.T) {
	schema := strings.ReplaceAll(string(mustRead(t, filepath.Join(repoRoot(t), "db", "schema.sql"))), "\r\n", "\n")
	migration := strings.ReplaceAll(string(mustRead(t, filepath.Join(repoRoot(t), "migrations", "00001_platform_meta.sql"))), "\r\n", "\n")
	create := extractCreate(schema)
	if create == "" {
		t.Fatal("schema has no CREATE TABLE")
	}
	up, down, ok := strings.Cut(migration, "-- +goose Down")
	if !ok {
		t.Fatal("migration has no down section")
	}
	if !strings.Contains(up, create) {
		t.Fatal("migration up section does not contain the sqlc schema")
	}
	if !strings.Contains(up, "gen_random_uuid()") {
		t.Fatal("migration does not create the singleton row")
	}
	if !strings.Contains(down, "DROP TABLE IF EXISTS platform_meta") {
		t.Fatal("rollback does not drop platform_meta")
	}
}

func extractCreate(schema string) string {
	start := strings.Index(schema, "CREATE TABLE platform_meta")
	if start < 0 {
		return ""
	}
	rest := schema[start:]
	end := strings.Index(rest, ";")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:end+1])
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
