//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/engine"
)

func TestArtifactStreamsKeepProvenanceAndLimits(t *testing.T) {
	queue, actor, project, handler, blobs, credential := artifactPipeline(t)
	ctx := context.Background()
	run, _, err := queue.CreateRun(ctx, actor, project, "artifacts", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil || grant.JobName != "build" {
		t.Fatalf("grant %+v %v", grant, err)
	}
	if err := queue.Finish(ctx, credential, grant.AttemptID, grant.FencingEpoch, "succeeded"); !errors.Is(err, engine.ErrInvalid) {
		t.Fatalf("finish without artifacts %v", err)
	}
	if statusOf(runJobs(t, queue, actor, run.ID), "build") != "leased" {
		t.Fatal("missing artifacts finished the job")
	}

	blobs.MaxStream = 32
	small := bytes.Repeat([]byte("a"), 64)
	sum := sha256.Sum256(small)
	if _, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, "out/note.txt", hex.EncodeToString(sum[:]), bytes.NewReader(small)); !errors.Is(err, artifacts.ErrTooLarge) {
		t.Fatalf("over limit %v", err)
	}
	blobs.MaxStream = 0
	note := []byte("fetched\n")
	noteSum := sha256.Sum256(note)
	noteDigest := hex.EncodeToString(noteSum[:])
	first, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, "out/note.txt", noteDigest, bytes.NewReader(note))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, "out/note.txt", noteDigest, bytes.NewReader(note))
	if err != nil || replay.ID != first.ID {
		t.Fatalf("replay %+v %v", replay, err)
	}
	var rows int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE attempt_id = $1 AND path = 'out/note.txt'`, grant.AttemptID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows %d %v", rows, err)
	}
	wrong := sha256.Sum256([]byte("other"))
	if _, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, "out/note.txt", hex.EncodeToString(wrong[:]), bytes.NewReader(note)); !errors.Is(err, artifacts.ErrConflict) {
		t.Fatalf("checksum conflict %v", err)
	}
	if _, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, "../secret", noteDigest, bytes.NewReader(note)); !errors.Is(err, artifacts.ErrInvalid) {
		t.Fatalf("traversal %v", err)
	}

	sizes := []struct {
		path string
		size int64
	}{{"out/small.bin", 1 << 20}, {"out/medium.bin", 20 << 20}, {"out/large.bin", 100 << 20}}
	for _, item := range sizes {
		path, digest := zeroFile(t, item.size)
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, item.path, digest, file)
		file.Close()
		if err != nil || stored.Bytes != item.size || stored.SHA256 != digest {
			t.Fatalf("%s %+v %v", item.path, stored, err)
		}
	}
	mediumPath, mediumDigest := zeroFile(t, 20<<20)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			file, err := os.Open(mediumPath)
			if err != nil {
				errs <- err
				return
			}
			defer file.Close()
			_, err = blobs.PutStream(ctx, credential, grant.AttemptID, grant.FencingEpoch, "out/medium.bin", mediumDigest, file)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE attempt_id = $1 AND path = 'out/medium.bin'`, grant.AttemptID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("concurrent rows %d %v", rows, err)
	}
	uploaded := streamUpload(t, handler, credential, grant.AttemptID, grant.FencingEpoch, "out/note.txt", noteDigest, note)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("http replay %d %s", uploaded.Code, uploaded.Body.String())
	}
	if err := queue.Finish(ctx, credential, grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	consumer, err := queue.Acquire(ctx, credential)
	if err != nil || consumer == nil || consumer.JobName != "read" {
		t.Fatalf("consumer %+v %v", consumer, err)
	}
	var found bool
	for _, file := range consumer.Files {
		if file.Path == "out/note.txt" && file.SHA256 == noteDigest {
			found = true
			opened, body, err := blobs.OpenForRunner(ctx, credential, consumer.AttemptID, consumer.FencingEpoch, file.ID)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(body)
			body.Close()
			if err != nil || string(got) != string(note) || opened.ProjectID != project {
				t.Fatalf("opened %+v %q %v", opened, got, err)
			}
		}
	}
	if !found {
		t.Fatalf("files %+v", consumer.Files)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE job_attempts SET status = 'failed', result = 'failed' WHERE id = $1`, grant.AttemptID); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE job_runs SET status = 'failed' WHERE id = $1`, grant.JobID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := blobs.OpenForRunner(ctx, credential, consumer.AttemptID, consumer.FencingEpoch, consumer.Files[0].ID); !errors.Is(err, artifacts.ErrNotFound) {
		t.Fatalf("failed producer still readable %v", err)
	}
}

func artifactPipeline(t *testing.T) (*engine.Store, uuid.UUID, uuid.UUID, http.Handler, *artifacts.Store, string) {
	t.Helper()
	queue, actor, project, _ := engineFixture(t, `version: 2
jobs:
  build:
    image: alpine:3.22
    artifacts:
      paths: [out/note.txt, out/small.bin, out/medium.bin, out/large.bin]
    run: echo build
  read:
    image: alpine:3.22
    needs: [build]
    run: echo read
`)
	ctx := context.Background()
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, Keep: time.Hour}
	var org string
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id::text FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	_, enrollment := mustRunner(t, queue, actor, org, nil, false)
	credential, _, err := queue.Enroll(ctx, enrollment, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	(&artifacts.Handler{Store: blobs}).MountProtocol(router)
	return queue, actor, project, router, blobs, credential
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

func zeroFile(t *testing.T, size int64) (string, string) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "blob")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(zeroReader{}, size)); err != nil {
		t.Fatal(err)
	}
	return file.Name(), hex.EncodeToString(sum.Sum(nil))
}

func streamUpload(t *testing.T, handler http.Handler, token string, attempt uuid.UUID, epoch int64, path, sum string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/runner/v1/artifacts", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Attempt-Id", attempt.String())
	req.Header.Set("X-Fencing-Epoch", strconv.FormatInt(epoch, 10))
	req.Header.Set("X-Artifact-Path", path)
	req.Header.Set("X-Checksum-SHA256", sum)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}
