//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"testing"
	"time"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/engine"

	"github.com/google/uuid"
)

func TestReleaseS3TLSUploadAndLocalMigration(t *testing.T) {
	endpoint := os.Getenv("AFLOW_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("AFLOW_TEST_S3_ENDPOINT is not configured")
	}
	ctx := t.Context()
	remote, err := artifacts.OpenS3(endpoint, os.Getenv("AFLOW_TEST_S3_BUCKET"), "us-east-1",
		"flow-test/"+uuid.NewString(), os.Getenv("AFLOW_TEST_S3_ACCESS_KEY"), os.Getenv("AFLOW_TEST_S3_SECRET_KEY"),
		os.Getenv("AFLOW_TEST_S3_CA_FILE"), true)
	if err != nil {
		t.Fatal(err)
	}
	queue, actor, project, _, blobs, credential := artifactPipeline(t)
	if _, _, err := queue.CreateRun(ctx, actor, project, "artifacts", "s3-release", engine.RunMeta{}); err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil {
		t.Fatalf("artifact lease: %v", err)
	}

	local := []byte("local migration fixture\n")
	localHash := sha256.Sum256(local)
	item, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch,
		"out/note.txt", hex.EncodeToString(localHash[:]), bytes.NewReader(local))
	if err != nil {
		t.Fatal(err)
	}
	blobs.Remote = remote
	cleanS3Fixture(t, remote, item.ID)
	dry, err := blobs.Migrate(ctx, true)
	if err != nil || !dry.DryRun || dry.Copied != 1 || dry.Failed != 0 {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
	migrated, err := blobs.Migrate(ctx, false)
	if err != nil || migrated.Copied != 1 || migrated.Failed != 0 {
		t.Fatalf("migration: %+v %v", migrated, err)
	}
	again, err := blobs.Migrate(ctx, false)
	if err != nil || again.Copied != 0 || again.Failed != 0 {
		t.Fatalf("migration retry: %+v %v", again, err)
	}
	saved, err := blobs.Root.Open(item.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	content, readErr := io.ReadAll(saved)
	saved.Close()
	if readErr != nil || !bytes.Equal(content, local) {
		t.Fatal("migration did not retain the local source")
	}
	metadata, body, err := blobs.Open(ctx, actor, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, readErr = io.ReadAll(body)
	body.Close()
	if readErr != nil || metadata.Backend != "s3" || !bytes.Equal(content, local) {
		t.Fatal("migrated object did not round-trip from S3")
	}

	blobs.Backend = "s3"
	large := bytes.Repeat([]byte("multipart fixture"), 600000)
	largeHash := sha256.Sum256(large)
	uploaded, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch,
		"out/medium.bin", hex.EncodeToString(largeHash[:]), bytes.NewReader(large))
	if err != nil {
		t.Fatal(err)
	}
	cleanS3Fixture(t, remote, uploaded.ID)
	_, body, err = blobs.Open(ctx, actor, uploaded.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, readErr = io.ReadAll(body)
	body.Close()
	if readErr != nil || uploaded.Backend != "s3" || !bytes.Equal(content, large) {
		t.Fatal("multipart object did not round-trip from S3")
	}
	outsider, _, err := queue.Accounts.CreateUser(ctx, actor, "s3-outsider", "s3-outsider@example.test", "S3", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, body, err := blobs.Open(ctx, outsider.ID, uploaded.ID); err == nil {
		body.Close()
		t.Fatal("another user read an S3 artifact")
	}
}

func cleanS3Fixture(t *testing.T, remote *artifacts.S3, id uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := remote.Delete(ctx, id.String()); err != nil {
			t.Errorf("remove disposable S3 fixture: %v", err)
		}
	})
}
