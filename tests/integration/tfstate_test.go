//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/tfstate"
	"aproximity.dev/flow/internal/variables"
)

type stateFixture struct {
	store                 *tfstate.Store
	actor, project, other uuid.UUID
	addr                  string
}

func setupState(t *testing.T) stateFixture {
	t.Helper()
	ctx := context.Background()
	dsn := disposableDatabase(t)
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
	storage, err := blobstore.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })
	const bootstrap = "local-bootstrap-token-1"
	accounts, err := identity.NewService(pool, bootstrap, time.Hour, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	store := &tfstate.Store{Pool: pool, Accounts: accounts, Backend: "local", Local: storage, Key: bytes.Repeat([]byte{7}, 32)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Logger: log, Identity: &identity.Handler{Service: accounts, Log: log}, States: &tfstate.Handler{Store: store}})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	actor := userFrom(t, handler, session)
	cookies := []http.Cookie{session, csrfCookie}
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Infrastructure"}, cookies, csrf))
	projects := "/api/v1/organizations/" + org + "/projects"
	project := decodeID(t, call(t, handler, http.MethodPost, projects, map[string]string{"name": "State"}, cookies, csrf))
	other := decodeID(t, call(t, handler, http.MethodPost, projects, map[string]string{"name": "Isolation"}, cookies, csrf))
	route := "/api/v1/projects/" + project + "/terraform/state"
	if rec := call(t, handler, http.MethodPost, route, map[string]string{"name": "lab"}, cookies, ""); rec.Code != 403 {
		t.Fatalf("create without CSRF returned %d", rec.Code)
	}
	if rec := call(t, handler, http.MethodPost, route, map[string]string{"name": "lab"}, cookies, csrf); rec.Code != 201 {
		t.Fatalf("create returned %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(t, handler, http.MethodGet, route+"/lab/versions", nil, cookies, ""); rec.Code != 200 {
		t.Fatalf("history returned %d %s", rec.Code, rec.Body.String())
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	return stateFixture{store: store, actor: actor, project: mustParse(t, project), other: mustParse(t, other), addr: httpServer.URL}
}

func (f stateFixture) address(project uuid.UUID) string {
	return f.addr + "/api/v1/projects/" + project.String() + "/terraform/state/lab"
}

func (f stateFixture) issue(t *testing.T, writable bool) tfstate.Credential {
	t.Helper()
	c, err := f.store.Issue(t.Context(), f.actor, f.project, "lab", writable, time.Hour, "test")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func requestState(method, endpoint, body string, c tfstate.Credential) (int, string, error) {
	req, err := http.NewRequest(method, endpoint, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.SetBasicAuth(c.Username, c.Password)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw), err
}

func TestManagedStateArchiveRevokesCredentials(t *testing.T) {
	f := setupState(t)
	ctx := t.Context()
	old := f.issue(t, true)
	addr := f.address(f.project)
	lock := uuid.NewString()
	lockPayload := `{"ID":"` + lock + `"}`
	state := `{"version":4,"lineage":"archive-test","serial":1}`
	expect := func(status int, method, url, payload string, credential tfstate.Credential) {
		t.Helper()
		code, _, err := requestState(method, url, payload, credential)
		if code != status || err != nil {
			t.Fatalf("%s returned %d (want %d): %v", method, code, status, err)
		}
	}
	expect(200, "POST", addr+"/lock", lockPayload, old)
	expect(200, "POST", addr+"?ID="+lock, state, old)
	var locked *tfstate.Locked
	if err := f.store.Archive(ctx, f.actor, f.project, "lab", true, "test"); !errors.As(err, &locked) {
		t.Fatalf("archive while locked: %v", err)
	}
	expect(200, "DELETE", addr+"/lock", lockPayload, old)
	if err := f.store.Archive(ctx, f.actor, f.project, "lab", true, "test"); err != nil {
		t.Fatal(err)
	}
	expect(401, "GET", addr, "", old)
	if _, err := f.store.Issue(ctx, f.actor, f.project, "lab", false, time.Hour, "test"); err == nil {
		t.Fatal("issued credentials for an archived state")
	}
	if err := f.store.Archive(ctx, f.actor, f.project, "lab", false, "test"); err != nil {
		t.Fatal(err)
	}
	expect(401, "GET", addr, "", old)
	expect(200, "GET", addr, "", f.issue(t, false))
}

func TestManagedStateFencingAndRestore(t *testing.T) {
	f := setupState(t)
	write, competing, read := f.issue(t, true), f.issue(t, true), f.issue(t, false)
	addr := f.address(f.project)
	call := func(status int, method, url, payload string, c tfstate.Credential) string {
		t.Helper()
		code, body, err := requestState(method, url, payload, c)
		if code != status || err != nil {
			t.Fatalf("%s %s returned %d %q %v, want %d", method, url, code, body, err, status)
		}
		return body
	}
	call(404, "GET", addr, "", read)
	call(401, "GET", f.address(f.other), "", read)
	const first = `{"version":4,"lineage":"test-stack","serial":1,"values":{"secret":"private-payload"}}`
	const second = `{"version":4,"lineage":"test-stack","serial":2}`
	var lock string
	var owner tfstate.Credential
	type attempt struct {
		id   string
		c    tfstate.Credential
		code int
		err  error
	}
	results := make(chan attempt, 2)
	for _, c := range []tfstate.Credential{write, competing} {
		go func() {
			id := uuid.NewString()
			code, _, err := requestState("POST", addr+"/lock", `{"ID":"`+id+`"}`, c)
			results <- attempt{id, c, code, err}
		}()
	}
	for range 2 {
		res := <-results
		if res.err != nil || (res.code != 200 && res.code != 423) {
			t.Fatalf("lock attempt %+v", res)
		}
		if res.code == 200 {
			if lock != "" {
				t.Fatal("two writers acquired the lock")
			}
			lock, owner = res.id, res.c
		}
	}
	if lock == "" {
		t.Fatal("no writer acquired the lock")
	}
	update := addr + "?ID=" + lock
	call(403, "POST", update, first, read)
	call(423, "POST", update, first, tfstate.Credential{Username: owner.Username, Password: map[uuid.UUID]string{write.ID: competing.Password, competing.ID: write.Password}[owner.ID]})
	call(200, "POST", update, first, owner)
	call(200, "POST", update, first, owner)
	call(200, "POST", update, second, owner)
	call(409, "POST", update, first, owner)
	if err := f.store.ForceUnlock(t.Context(), f.actor, f.project, "lab", uuid.MustParse(lock), "test"); err != nil {
		t.Fatal(err)
	}
	call(409, "POST", update, second, owner)
	call(409, "POST", addr+"/lock", `{"ID":"`+lock+`"}`, owner)
	versions, err := f.store.History(t.Context(), f.actor, f.project, "lab")
	if err != nil || len(versions) != 2 {
		t.Fatalf("history: %+v %v", versions, err)
	}
	onDisk, err := f.store.Local.Open(t.Context(), "state-"+versions[1].ID.String())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(onDisk)
	_ = onDisk.Close()
	if err != nil || bytes.Contains(raw, []byte("private-payload")) {
		t.Fatalf("state was not encrypted: %v", err)
	}
	if err := f.store.Restore(t.Context(), f.actor, f.project, "lab", versions[1].ID, "test"); err != nil {
		t.Fatal(err)
	}
	var restored struct {
		Serial int
		Values map[string]string
	}
	if err := json.Unmarshal([]byte(call(200, "GET", addr, "", read)), &restored); err != nil || restored.Serial != 3 || restored.Values["secret"] != "private-payload" {
		t.Fatalf("restore %+v %v", restored, err)
	}
	if err := f.store.Revoke(t.Context(), f.actor, f.project, "lab", read.ID, "test"); err != nil {
		t.Fatal(err)
	}
	call(401, "GET", addr, "", read)
}

func TestManagedStateCLI(t *testing.T) {
	for _, binary := range []string{"terraform", "tofu"} {
		t.Run(binary, func(t *testing.T) {
			command, err := exec.LookPath(binary)
			if err != nil {
				t.Skipf("%s CLI is not installed", binary)
			}
			f := setupState(t)
			c := f.issue(t, true)
			addr := f.address(f.project)
			const hcl = `terraform {
  backend "http" {}
}
resource "terraform_data" "proof" {
  input = "Flow managed state"
}
output "proof" {
  value = terraform_data.proof.output
}
`
			run := func(t *testing.T, dir, addr string, c tfstate.Credential, args ...string) string {
				t.Helper()
				ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, command, args...)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=true", "TF_HTTP_ADDRESS="+addr,
					"TF_HTTP_LOCK_ADDRESS="+addr+"/lock", "TF_HTTP_UNLOCK_ADDRESS="+addr+"/lock",
					"TF_HTTP_LOCK_METHOD=POST", "TF_HTTP_UNLOCK_METHOD=DELETE",
					"TF_HTTP_USERNAME="+c.Username, "TF_HTTP_PASSWORD="+c.Password)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s %s: %v\n%s", binary, strings.Join(args, " "), err, strings.ReplaceAll(string(out), c.Password, "***"))
				}
				return string(out)
			}
			for index := range 2 {
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(hcl), 0o600); err != nil {
					t.Fatal(err)
				}
				run(t, dir, addr, c, "init", "-input=false", "-no-color")
				if index == 0 {
					run(t, dir, addr, c, "plan", "-input=false", "-no-color", "-out=approved.tfplan")
					run(t, dir, addr, c, "apply", "-input=false", "-no-color", "approved.tfplan")
				} else if out := run(t, dir, addr, c, "output", "-raw", "proof"); out != "Flow managed state" {
					t.Fatalf("second workspace read %q", out)
				}
			}
			if binary == "tofu" {
				t.Run("independent-states", func(t *testing.T) {
					testIndependentPlans(t, f, run)
				})
			}
		})
	}
}

func TestManagedStateAttemptCredential(t *testing.T) {
	f := setupState(t)
	ctx := t.Context()
	projectVariables := &variables.Store{Pool: f.store.Pool, Accounts: f.store.Accounts, Key: f.store.Key}
	queue := &engine.Store{Pool: f.store.Pool, Accounts: f.store.Accounts, AttemptEnvironment: projectVariables.ForAttempt}
	queue.ManagedStateEnv = func(ctx context.Context, attempt uuid.UUID, name string) (map[string]string, error) {
		return f.store.AttemptEnvironment(ctx, attempt, name, "https://flow.example.test")
	}
	source := `version: 3
jobs:
  state:
    image: alpine:3.22
    state: {name: lab}
    steps:
      - run: test -n "$TF_HTTP_PASSWORD"
`
	documents := &compiler.Store{Pool: f.store.Pool, Accounts: f.store.Accounts}
	saved, err := documents.Save(ctx, f.actor, f.project, source, "state")
	if err != nil {
		t.Fatal(err)
	}
	var org uuid.UUID
	if err := f.store.Pool.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id=$1", f.project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	_, enrollment := mustRunner(t, queue, f.actor, org.String(), nil, true)
	session := uuid.New()
	runnerCtx := runnerauth.WithSession(ctx, session)
	token, _, err := queue.EnrollWithProof(ctx, enrollment, "state-test", engine.CurrentProtocolVersion, session, validRegistrationProof(t))
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, f.actor, f.project, "", "test", engine.RunMeta{
		Trigger: "manual", Ref: "refs/heads/main", Protected: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
		Logger: logger, Engine: &engine.Handler{Store: queue, Log: logger}})
	key := uuid.NewString()
	acquire := func(abi int) *httptest.ResponseRecorder {
		t.Helper()
		if err := queue.HeartbeatSession(runnerCtx, token, "state-test", engine.CurrentProtocolVersion, false, nil, &abi, nil); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/runner/v1/acquire", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set(engine.SecretCapabilityHeader, "1")
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set(runnerauth.SessionHeader, session.String())
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := acquire(1); rec.Code != http.StatusNoContent {
		t.Fatalf("ABI 1 runner assigned state job: %d", rec.Code)
	}
	if rec := acquire(2); rec.Code != http.StatusOK {
		t.Fatalf("ABI 2 runner: HTTP %d", rec.Code)
	} else {
		var grant engine.Grant
		if err := json.Unmarshal(rec.Body.Bytes(), &grant); err != nil || grant.PipelineID != run.ID {
			t.Fatalf("assignment invalid: %v", err)
		}
		password := grant.Secrets["TF_HTTP_PASSWORD"]
		if len(password) != 43 || grant.Env["TF_HTTP_PASSWORD"] != "" || !strings.HasPrefix(grant.Env["TF_HTTP_ADDRESS"], "https://flow.example.test/") {
			t.Fatal("managed state was not delivered through typed credentials")
		}
		stored, err := json.Marshal(saved.Snapshot)
		if err != nil || bytes.Contains(stored, []byte(password)) {
			t.Fatal("snapshot contains the state credential")
		}
		if err := queue.Start(runnerCtx, token, grant.AttemptID, grant.FencingEpoch); err != nil {
			t.Fatal(err)
		}
		c := tfstate.Credential{Username: grant.Env["TF_HTTP_USERNAME"], Password: password}
		lockID := uuid.NewString()
		addr := f.address(f.project)
		status, _, err := requestState("POST", addr+"/lock", `{"ID":"`+lockID+`"}`, c)
		if err != nil || status != 200 {
			t.Fatalf("state lock: %d %v", status, err)
		}
		status, _, err = requestState("POST", addr+"?ID="+lockID, `{"version":4,"lineage":"attempt-test","serial":1}`, c)
		if err != nil || status != 200 {
			t.Fatalf("state update: %d %v", status, err)
		}
		history, err := f.store.History(ctx, f.actor, f.project, "lab")
		if err != nil || len(history) != 1 || history[0].Attempt == nil || *history[0].Attempt != grant.AttemptID ||
			history[0].Pipeline == nil || *history[0].Pipeline != run.ID || history[0].Lock == nil || history[0].Lock.String() != lockID {
			t.Fatalf("state provenance: %+v %v", history, err)
		}
		if _, err := f.store.Pool.Exec(ctx, "UPDATE leases SET expires_at=now()-interval '1 second' WHERE attempt_id=$1", grant.AttemptID); err != nil {
			t.Fatal(err)
		}
		status, _, err = requestState("DELETE", addr+"/lock", `{"ID":"`+lockID+`"}`, c)
		if err != nil || status != 401 {
			t.Fatalf("expired lease unlocked state: %d %v", status, err)
		}
	}
}

func TestManagedStateS3(t *testing.T) {
	endpoint := os.Getenv("AFLOW_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("AFLOW_TEST_S3_ENDPOINT is not configured")
	}
	f := setupState(t)
	remote, err := artifacts.OpenS3(endpoint, os.Getenv("AFLOW_TEST_S3_BUCKET"), "us-east-1",
		"flow-test/"+uuid.NewString(), os.Getenv("AFLOW_TEST_S3_ACCESS_KEY"), os.Getenv("AFLOW_TEST_S3_SECRET_KEY"),
		os.Getenv("AFLOW_TEST_S3_CA_FILE"), true)
	if err != nil {
		t.Fatal(err)
	}
	f.store.Remote = remote
	f.store.Backend = "s3"
	credential := f.issue(t, true)
	c, err := f.store.Authenticate(t.Context(), f.project, "lab", credential.Password, true)
	if err != nil {
		t.Fatal(err)
	}
	lock := uuid.NewString()
	if err := f.store.Lock(t.Context(), c, []byte(`{"ID":"`+lock+`"}`), "test"); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"version":4,"lineage":"remote","serial":1,"private":"` + strings.Repeat("x", 9<<20) + `"}`)
	if err := f.store.Update(t.Context(), c, lock, raw, "test"); err != nil {
		t.Fatal(err)
	}
	versions, err := f.store.History(t.Context(), f.actor, f.project, "lab")
	if err != nil || len(versions) != 1 {
		t.Fatalf("remote history: %d %v", len(versions), err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := remote.Delete(ctx, "state-"+versions[0].ID.String()); err != nil {
			t.Errorf("remove disposable state: %v", err)
		}
	})
	f.store.Backend = "local"
	got, err := f.store.Read(t.Context(), c, "test")
	if err != nil || !bytes.Equal(raw, got) {
		t.Fatalf("remote state after changing the default backend: %v", err)
	}
}

type stateDelayedBackend struct {
	blobstore.Backend
	opening, writing, resume chan struct{}
}

func (b stateDelayedBackend) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if b.opening != nil {
		close(b.opening)
		select {
		case <-b.resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return b.Backend.Open(ctx, key)
}

func (b stateDelayedBackend) Put(ctx context.Context, key string, src io.Reader) (int64, string, error) {
	if b.writing != nil {
		close(b.writing)
		select {
		case <-b.resume:
		case <-ctx.Done():
			return 0, "", ctx.Err()
		}
	}
	return b.Backend.Put(ctx, key, src)
}

func TestManagedStateRevalidatesAfterSlowReadsAndWrites(t *testing.T) {
	f := setupState(t)
	ctx := t.Context()
	admin := f.issue(t, true)
	writer, err := f.store.Authenticate(ctx, f.project, "lab", admin.Password, true)
	if err != nil {
		t.Fatal(err)
	}
	lock := uuid.New()
	if err := f.store.Lock(ctx, writer, []byte(`{"ID":"`+lock.String()+`"}`), "test"); err != nil {
		t.Fatal(err)
	}
	put := func(serial int) error {
		return f.store.Update(ctx, writer, lock.String(), []byte(fmt.Sprintf(`{"version":4,"lineage":"concurrent","serial":%d}`, serial)), "test")
	}
	if err := put(1); err != nil {
		t.Fatal(err)
	}
	reader := f.issue(t, false)
	c, err := f.store.Authenticate(ctx, f.project, "lab", reader.Password, false)
	if err != nil {
		t.Fatal(err)
	}
	local := f.store.Local
	delayed := stateDelayedBackend{Backend: local, opening: make(chan struct{}), resume: make(chan struct{})}
	f.store.Local = delayed
	result := make(chan error, 1)
	go func() {
		raw, err := f.store.Read(ctx, c, "test")
		if len(raw) > 0 {
			err = fmt.Errorf("read exposed state after revoke")
		}
		result <- err
	}()
	select {
	case <-delayed.opening:
	case <-time.After(5 * time.Second):
		t.Fatal("read did not reach blob backend")
	}
	err = f.store.Revoke(ctx, f.actor, f.project, "lab", reader.ID, "test")
	close(delayed.resume)
	readErr := <-result
	if err != nil || !errors.Is(readErr, tfstate.ErrUnauthorized) {
		t.Fatalf("revoke: %v; revalidation: %v", err, readErr)
	}

	delayed = stateDelayedBackend{Backend: local, writing: make(chan struct{}), resume: make(chan struct{})}
	f.store.Local = delayed
	go func() { result <- put(2) }()
	select {
	case <-delayed.writing:
	case <-time.After(5 * time.Second):
		t.Fatal("write did not reach blob backend")
	}
	acquired := f.store.Pool.Stat().AcquiredConns()
	err = f.store.Revoke(ctx, f.actor, f.project, "lab", admin.ID, "test")
	close(delayed.resume)
	writeErr := <-result
	if acquired != 0 || err != nil || !errors.Is(writeErr, tfstate.ErrUnauthorized) {
		t.Fatalf("held DB connections=%d, revoke=%v, write=%v", acquired, err, writeErr)
	}
	history, err := f.store.History(ctx, f.actor, f.project, "lab")
	if err != nil || len(history) != 1 || history[0].Serial != 1 {
		t.Fatalf("unexpected history: %+v %v", history, err)
	}
}

// Applying the first target must not invalidate the other saved plan.
// The HTTP state server, credentials and HCL are the ones used by the CLI.
func testIndependentPlans(t *testing.T, f stateFixture, run func(*testing.T, string, string, tfstate.Credential, ...string) string) {
	type target struct {
		name, dir, addr string
		credential      tfstate.Credential
	}
	var targets []target
	for _, name := range []string{"east", "west"} {
		stateName := "lab-" + name
		if _, err := f.store.Create(t.Context(), f.actor, f.project, stateName, "pair"); err != nil {
			t.Fatal(err)
		}
		c, err := f.store.Issue(t.Context(), f.actor, f.project, stateName, true, time.Hour, "pair")
		if err != nil {
			t.Fatal(err)
		}
		hcl, err := os.ReadFile(filepath.Join("../../acceptance/tofu-pair", name, "main.tf"))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "main.tf"), hcl, 0o600); err != nil {
			t.Fatal(err)
		}
		addr := f.address(f.project) + "-" + name
		run(t, dir, addr, c, "init", "-input=false", "-no-color")
		run(t, dir, addr, c, "validate", "-no-color")
		run(t, dir, addr, c, "plan", "-input=false", "-no-color", "-out=approved.tfplan")
		targets = append(targets, target{name, dir, addr, c})
	}
	east, west := targets[0], targets[1]
	if status, _, err := requestState("GET", west.addr, "", east.credential); err != nil || status != http.StatusUnauthorized {
		t.Fatalf("cross-environment read: HTTP %d, %v", status, err)
	}
	for i, item := range targets {
		run(t, item.dir, item.addr, item.credential, "apply", "-input=false", "-no-color", "approved.tfplan")
		if i == 0 {
			if status, _, err := requestState("GET", west.addr, "", west.credential); err != nil || status != http.StatusNotFound {
				t.Fatalf("unexpected west state after east apply: HTTP %d, %v", status, err)
			}
		}
	}
	for _, item := range targets {
		if got := run(t, item.dir, item.addr, item.credential, "output", "-raw", "proof"); got != item.name {
			t.Fatalf("wrong state output for %s", item.name)
		}
	}
}
