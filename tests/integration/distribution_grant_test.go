//go:build integration

package integration

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/platform/db"
)

func TestDownloadGrantIsBoundToArtifactKind(t *testing.T) {
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	admin := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, username, email, display_name, password_hash, platform_role, status, created_at, updated_at)
		VALUES ($1, 'dist-admin', 'dist-admin@example.test', 'Dist Admin', 'x', 'admin', 'active', now(), now())`, admin); err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	debSHA := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	binSHA := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		manifest := distribution.Manifest{
			SchemaVersion: distribution.SchemaVersion, Version: "1.2.3", Channel: "stable",
			ReleasedAt: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), ProtocolVersion: 2,
			ServerVersions: []string{"*"}, Notes: "grant",
			Artifacts: []distribution.Artifact{
				{OS: "linux", Arch: "amd64", Kind: "binary", URL: "http://" + r.Host + "/linux-amd64/aproximity-runner", SHA256: binSHA, Size: 10},
				{OS: "linux", Arch: "amd64", Kind: "deb", URL: "http://" + r.Host + "/linux-amd64/aproximity-runner.deb", SHA256: debSHA, Size: 11},
			},
			Images: []distribution.Image{{Reference: "registry.example/flow/runner:1.2.3", Digest: "sha256:" + binSHA}},
		}
		signed, signErr := distribution.Sign(priv, manifest)
		if signErr != nil {
			http.Error(w, signErr.Error(), 500)
			return
		}
		_ = json.NewEncoder(w).Encode(signed)
	}))
	t.Cleanup(server.Close)

	service := &distribution.Service{
		Pool: pool,
		Env: distribution.Env{
			DistributionURL: server.URL,
			ManifestURL:     server.URL + "/manifest.json",
			Insecure:        true,
			InsecureSet:     true,
		},
		PublicKey:     pub,
		PublicURL:     "https://flow.example",
		ServerVersion: "1.2.3",
		Protocol:      2,
	}
	token, command, expires, err := service.Grant(ctx, admin, "linux", "amd64", "deb")
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || expires.Before(time.Now()) || command == "" {
		t.Fatalf("grant token=%q command=%q expires=%s", token, command, expires)
	}
	if _, err := service.Consume(ctx, token, "linux", "amd64", "binary"); err == nil {
		t.Fatal("DEB grant was accepted as a binary download")
	}
	version, err := service.Consume(ctx, token, "linux", "amd64", "deb")
	if err != nil || version != "1.2.3" {
		t.Fatalf("DEB retry: version=%q err=%v", version, err)
	}
	if _, err := service.Consume(ctx, token, "linux", "amd64", "deb"); err != nil {
		t.Fatalf("allowed retry before expiry: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE distribution_grants SET expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Consume(ctx, token, "linux", "amd64", "deb"); err == nil {
		t.Fatal("expired grant was accepted")
	}
}
