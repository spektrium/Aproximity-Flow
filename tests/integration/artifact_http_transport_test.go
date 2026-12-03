//go:build integration

package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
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

func TestArtifactBytesMoveOverHTTP(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, `version: 2
jobs:
  build:
    image: alpine:3.22
    artifacts:
      paths: [out/small.bin, out/large.bin, out/huge.bin, out/slow.bin, out/left.bin, out/right.bin, out/quota.bin, out/bad.bin, out/drop.bin, out/cancel.bin]
    run: echo build
`)
	ctx := context.Background()
	dir := t.TempDir()
	root, err := artifacts.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, Keep: time.Hour, MaxStream: 512 << 20, MaxProject: 2 << 30}
	var org string
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id::text FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	_, enrollment := mustRunner(t, queue, actor, org, nil, false)
	credential, _, err := queue.Enroll(ctx, enrollment, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "http", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil {
		t.Fatalf("grant %+v %v", grant, err)
	}

	router := chi.NewRouter()
	(&artifacts.Handler{Store: blobs, StreamTimeout: 2 * time.Minute}).MountProtocol(router)
	router.Post("/api/slow", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, "timeout", http.StatusRequestTimeout)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       400 * time.Millisecond,
		WriteTimeout:      400 * time.Millisecond,
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	})
	base := "http://" + listener.Addr().String()
	client := &http.Client{Timeout: 3 * time.Minute}

	blobs.MaxProject = 32
	quotaBody := bytesOf('q', 64)
	quotaSum := sha256.Sum256(quotaBody)
	quota := postArtifact(t, client, base, credential, grant, "out/quota.bin", hex.EncodeToString(quotaSum[:]), bytesReader(quotaBody))
	if quota.StatusCode != http.StatusBadRequest {
		t.Fatalf("quota %d", quota.StatusCode)
	}
	quota.Body.Close()
	if rows := artifactRows(t, ctx, queue, grant.AttemptID, "out/quota.bin"); rows != 0 {
		t.Fatalf("quota stored %d", rows)
	}
	blobs.MaxProject = 2 << 30

	for _, size := range []int64{1 << 20, 100 << 20, 512 << 20} {
		path := "out/small.bin"
		if size == 100<<20 {
			path = "out/large.bin"
		}
		if size == 512<<20 {
			path = "out/huge.bin"
		}
		sum := zeroSum(size)
		res := postArtifact(t, client, base, credential, grant, path, sum, io.LimitReader(zeroReader{}, size))
		if res.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			t.Fatalf("%s %d %s", path, res.StatusCode, body)
		}
		res.Body.Close()
		var stored int64
		if err := queue.Pool.QueryRow(ctx, `SELECT bytes FROM artifacts WHERE attempt_id = $1 AND path = $2`, grant.AttemptID, path).Scan(&stored); err != nil || stored != size {
			t.Fatalf("%s stored %d %v", path, stored, err)
		}
	}
	smallSum := zeroSum(1 << 20)
	replay := postArtifact(t, client, base, credential, grant, "out/small.bin", smallSum, io.LimitReader(zeroReader{}, 1<<20))
	if replay.StatusCode != http.StatusCreated {
		t.Fatalf("replay %d", replay.StatusCode)
	}
	replay.Body.Close()
	if rows := artifactRows(t, ctx, queue, grant.AttemptID, "out/small.bin"); rows != 1 {
		t.Fatalf("replay rows %d", rows)
	}
	bad := postArtifact(t, client, base, credential, grant, "out/bad.bin", smallSum, bytesReader([]byte("not-the-hash")))
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("checksum %d", bad.StatusCode)
	}
	bad.Body.Close()
	if rows := artifactRows(t, ctx, queue, grant.AttemptID, "out/bad.bin"); rows != 0 {
		t.Fatalf("bad checksum stored %d", rows)
	}

	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, path := range []string{"out/left.bin", "out/right.bin"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := bytesOf(path[len(path)-5], 4096)
			sum := sha256.Sum256(body)
			res := postArtifact(t, client, base, credential, grant, path, hex.EncodeToString(sum[:]), bytesReader(body))
			codes <- res.StatusCode
			res.Body.Close()
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusCreated {
			t.Fatalf("concurrent %d", code)
		}
	}

	slowSum := sha256.Sum256(bytesOf('z', 8))
	slow := postArtifact(t, client, base, credential, grant, "out/slow.bin", hex.EncodeToString(slowSum[:]), &trickle{n: 8, gap: 200 * time.Millisecond, value: 'z'})
	if slow.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(slow.Body)
		slow.Body.Close()
		t.Fatalf("slow stream %d %s", slow.StatusCode, body)
	}
	slow.Body.Close()
	control, err := http.NewRequest(http.MethodPost, base+"/api/slow", &trickle{n: 8, gap: 200 * time.Millisecond, value: 'z'})
	if err != nil {
		t.Fatal(err)
	}
	control.ContentLength = 8
	control.Close = true
	slowClient := &http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := slowClient.Do(control)
	if err == nil {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode < 400 {
			t.Fatalf("short API deadline did not stop a slow body: %d %s", res.StatusCode, body)
		}
	}

	dropBody := bytesOf('d', 4096)
	dropSum := sha256.Sum256(dropBody)
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write(dropBody[:1024])
		_ = writer.CloseWithError(errors.New("connection reset"))
	}()
	dropped, dropErr := doArtifact(client, base, credential, grant, "out/drop.bin", hex.EncodeToString(dropSum[:]), reader)
	if dropErr == nil {
		dropped.Body.Close()
		if dropped.StatusCode < 400 {
			t.Fatalf("partial upload status %d", dropped.StatusCode)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	var files int
	for {
		if rows := artifactRows(t, ctx, queue, grant.AttemptID, "out/drop.bin"); rows != 0 {
			t.Fatalf("partial upload stored %d", rows)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE attempt_id = $1`, grant.AttemptID).Scan(&files); err != nil {
			t.Fatal(err)
		}
		if len(entries) == files {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("disk files %d stored rows %d", len(entries), files)
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	failBody := bytesOf('f', 16)
	failSum := sha256.Sum256(failBody)
	failed := postArtifact(t, client, base, credential, grant, "out/quota.bin", hex.EncodeToString(failSum[:]), bytesReader(failBody))
	if failed.StatusCode < 500 {
		t.Fatalf("storage error %d", failed.StatusCode)
	}
	failed.Body.Close()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var storedAfter int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE attempt_id = $1`, grant.AttemptID).Scan(&storedAfter); err != nil || storedAfter != files {
		t.Fatalf("storage error stored a row %d %d %v", files, storedAfter, err)
	}

	cancelBody := bytesOf('c', 32)
	cancelSum := sha256.Sum256(cancelBody)
	held, release := io.Pipe()
	releaseUpload := make(chan struct{})
	go func() {
		_, _ = release.Write(cancelBody[:1])
		<-releaseUpload
		_, _ = release.Write(cancelBody[1:])
		_ = release.Close()
	}()
	done := make(chan int, 1)
	go func() {
		res := postArtifact(t, client, base, credential, grant, "out/cancel.bin", hex.EncodeToString(cancelSum[:]), held)
		code := res.StatusCode
		res.Body.Close()
		done <- code
	}()
	time.Sleep(200 * time.Millisecond)
	if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	close(releaseUpload)
	select {
	case code := <-done:
		if code != http.StatusBadRequest {
			t.Fatalf("cancel during upload %d", code)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("cancel upload hung")
	}
	if rows := artifactRows(t, ctx, queue, grant.AttemptID, "out/cancel.bin"); rows != 0 {
		t.Fatalf("canceled upload stored %d", rows)
	}
}

func postArtifact(t *testing.T, client *http.Client, base, token string, grant *engine.Grant, path, sum string, body io.Reader) *http.Response {
	t.Helper()
	res, err := doArtifact(client, base, token, grant, path, sum, body)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return res
}

func doArtifact(client *http.Client, base, token string, grant *engine.Grant, path, sum string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, base+"/runner/v1/artifacts", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Attempt-Id", grant.AttemptID.String())
	req.Header.Set("X-Fencing-Epoch", strconv.FormatInt(grant.FencingEpoch, 10))
	req.Header.Set("X-Artifact-Path", path)
	req.Header.Set("X-Checksum-SHA256", sum)
	return client.Do(req)
}

func artifactRows(t *testing.T, ctx context.Context, queue *engine.Store, attempt uuid.UUID, path string) int {
	t.Helper()
	var rows int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE attempt_id = $1 AND path = $2`, attempt, path).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func zeroSum(size int64) string {
	sum := sha256.New()
	_, _ = io.Copy(sum, io.LimitReader(zeroReader{}, size))
	return hex.EncodeToString(sum.Sum(nil))
}

func bytesOf(value byte, n int) []byte {
	body := make([]byte, n)
	for i := range body {
		body[i] = value
	}
	return body
}

func bytesReader(body []byte) io.Reader { return &resetReader{body: body} }

type resetReader struct {
	body []byte
	at   int
}

func (r *resetReader) Read(p []byte) (int, error) {
	if r.at >= len(r.body) {
		return 0, io.EOF
	}
	n := copy(p, r.body[r.at:])
	r.at += n
	return n, nil
}

type trickle struct {
	n     int
	gap   time.Duration
	value byte
	sent  int
}

func (t *trickle) Read(p []byte) (int, error) {
	if t.sent >= t.n {
		return 0, io.EOF
	}
	if t.sent > 0 {
		time.Sleep(t.gap)
	}
	p[0] = t.value
	t.sent++
	return 1, nil
}
