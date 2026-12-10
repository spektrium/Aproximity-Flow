//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/db"
)

func TestStorageUpgradeFromSchema23KeepsLegacyCache(t *testing.T) {
	ctx := context.Background()
	dsn := disposableDatabase(t)
	migrations, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	legacy := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		version, _, ok := strings.Cut(name, "_")
		if !ok || version > "00023" || !strings.HasSuffix(name, ".sql") {
			continue
		}
		data, err := fs.ReadFile(migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		legacy[name] = &fstest.MapFile{Data: data}
	}
	if len(legacy) != 23 {
		t.Fatalf("found %d legacy migrations", len(legacy))
	}
	if err := db.Up(ctx, dsn, legacy); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accounts, err := identity.NewService(pool, "upgrade-bootstrap-token", time.Hour, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	user, org, project, cache := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	contents := []byte("cache created by schema 23\n")
	size, sum, err := root.Blobs().Put(ctx, cache.String(), bytes.NewReader(contents))
	if err != nil {
		t.Fatal(err)
	}
	seeds := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at)
			VALUES ($1,'upgrade','upgrade@example.test','Upgrade','unused','admin','active',now(),now())`, []any{user}},
		{`INSERT INTO organizations (id,name,slug,created_at) VALUES ($1,'Upgrade','upgrade',now())`, []any{org}},
		{`INSERT INTO projects (id,organization_id,name,slug,created_at) VALUES ($1,$2,'Legacy','legacy',now())`, []any{project, org}},
		{`INSERT INTO memberships (organization_id,user_id,role,created_at) VALUES ($1,$2,'owner',now())`, []any{org, user}},
		{`INSERT INTO caches (id,project_id,name,bytes,sha256,created_at) VALUES ($1,$2,'legacy',$3,$4,now())`, []any{cache, project, size, sum}},
	}
	for i, seed := range seeds {
		if _, err := pool.Exec(ctx, seed.query, seed.args...); err != nil {
			t.Fatal(fmt.Errorf("seed %d: %w", i, err))
		}
	}
	if err := db.Up(ctx, dsn, migrations); err != nil {
		t.Fatal(err)
	}
	store := artifacts.Store{Accounts: accounts, Pool: pool, Root: root}
	item, file, err := store.OpenCache(ctx, user, project, "legacy")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := io.ReadAll(file)
	if err != nil || !bytes.Equal(got, contents) || item.SHA256 != sum || item.Bytes != size {
		t.Fatalf("legacy cache changed: bytes=%q item=%+v err=%v", got, item, err)
	}

	if _, err := pool.Exec(ctx, "UPDATE caches SET expires_at=now()-interval '1 minute' WHERE id=$1", cache); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.OpenCache(ctx, user, project, "legacy"); !errors.Is(err, artifacts.ErrNotFound) {
		t.Fatalf("read expired cache: %v", err)
	}
	if err := store.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	expired, err := root.Blobs().Open(ctx, cache.String())
	if err == nil {
		_ = expired.Close()
		t.Fatal("GC retained the expired legacy cache blob")
	}
}
