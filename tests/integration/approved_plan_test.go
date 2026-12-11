//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestManagedInfrastructurePlanApproval(t *testing.T) {
	for _, scenario := range []struct {
		command string
		stale   bool
		manual  bool
	}{{"tofu", false, false}, {"terraform", false, false}, {"tofu", true, false}, {"tofu", false, true}} {
		label := scenario.command
		if scenario.stale {
			label += "-stale"
		}
		if scenario.manual {
			label += "-manual"
		}
		t.Run(label, func(t *testing.T) {
			bin, err := exec.LookPath(scenario.command)
			if err != nil {
				t.Skipf("%s CLI is unavailable", scenario.command)
			}
			checkManagedApproval(t, bin, scenario.command, scenario.stale, scenario.manual)
		})
	}
}

func checkManagedApproval(t *testing.T, bin, namespace string, stale, manual bool) {
	ctx := t.Context()
	f := setupState(t)
	pool := f.store.Pool
	deployer := &deploy.Service{Pool: pool, Accounts: f.store.Accounts}
	_, err := deployer.CreateEnvironment(ctx, f.actor, f.project, deploy.Environment{
		Name: "lab", Kind: "testing", Protected: true, AllowedRefs: []string{"refs/heads/main"}, ApprovalPolicy: json.RawMessage(`{"required_count":1}`),
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	key := f.store.Key
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	blobs := &artifacts.Store{Pool: pool, Accounts: f.store.Accounts, Root: root, PrivateKey: key}
	projects := &variables.Store{Pool: pool, Accounts: f.store.Accounts, Key: key}
	queue := &engine.Store{Pool: pool, Accounts: f.store.Accounts, Deploy: deployer, PrivateDataEnabled: true,
		LeaseFor: time.Minute, AttemptEnvironment: projects.ForAttempt}
	queue.ManagedStateEnv = func(ctx context.Context, id uuid.UUID, name string) (map[string]string, error) {
		return f.store.AttemptEnvironment(ctx, id, name, "https://flow.example.test")
	}
	source, err := os.ReadFile("../../examples/v3/approved-infrastructure-plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	document := strings.ReplaceAll(string(source), "tofu.", namespace+".")
	if manual {
		document = strings.Replace(document, "  apply:\n", "  apply:\n    manual: true\n", 1)
	}
	stored := &compiler.Store{Pool: pool, Accounts: f.store.Accounts}
	if _, err := stored.Save(ctx, f.actor, f.project, document, "test"); err != nil {
		t.Fatal(err)
	}
	var org uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id=$1`, f.project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
		Logger: logger, Engine: &engine.Handler{Store: queue, Log: logger}})
	type runner struct {
		token   string
		session uuid.UUID
	}
	newRunner := func() runner {
		t.Helper()
		_, enrollment := mustRunner(t, queue, f.actor, org.String(), nil, true)
		id := uuid.New()
		token, _, err := queue.EnrollWithProof(ctx, enrollment, "test", engine.CurrentProtocolVersion, id, validRegistrationProof(t))
		if err != nil {
			t.Fatal(err)
		}
		abi := 3
		if err := queue.HeartbeatSession(runnerauth.WithSession(ctx, id), token, "test", engine.CurrentProtocolVersion, false, nil, &abi, nil); err != nil {
			t.Fatal(err)
		}
		return runner{token, id}
	}
	r1, r2 := newRunner(), newRunner()
	acquire := func(r runner, status int) engine.Grant {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/runner/v1/acquire", nil)
		req.Header.Set("Authorization", "Bearer "+r.token)
		req.Header.Set(engine.SecretCapabilityHeader, "1")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		req.Header.Set(runnerauth.SessionHeader, r.session.String())
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("acquire status %d want %d", response.Code, status)
		}
		var grant engine.Grant
		if status == http.StatusOK {
			if err := json.Unmarshal(response.Body.Bytes(), &grant); err != nil {
				t.Fatal(err)
			}
			if grant.Secrets["TF_HTTP_PASSWORD"] == "" {
				t.Fatal("state credential not issued")
			}
		}
		return grant
	}
	run, _, err := queue.CreateRun(ctx, f.actor, f.project, "", "test", engine.RunMeta{
		Trigger: "manual", Ref: "refs/heads/main", Protected: true, SHA: strings.Repeat("a", 40),
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := acquire(r1, http.StatusOK)
	if plan.JobName != "plan" || run.ID != plan.PipelineID {
		t.Fatal("wrong plan assignment")
	}
	if err := queue.Start(runnerauth.WithSession(ctx, r1.session), r1.token, plan.AttemptID, plan.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	hcl, err := os.ReadFile("../../examples/managed-state/main.tf")
	if err != nil {
		t.Fatal(err)
	}
	workspace := func() string {
		t.Helper()
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "main.tf"), hcl, 0o600); err != nil {
			t.Fatal(err)
		}
		return d
	}
	runCLI := func(dir, token string, args ...string) string {
		t.Helper()
		deadline, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		cmd := exec.CommandContext(deadline, bin, args...)
		addr := f.address(f.project)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=true", "TF_HTTP_ADDRESS="+addr,
			"TF_HTTP_LOCK_ADDRESS="+addr+"/lock", "TF_HTTP_UNLOCK_ADDRESS="+addr+"/lock",
			"TF_HTTP_LOCK_METHOD=POST", "TF_HTTP_UNLOCK_METHOD=DELETE",
			"TF_HTTP_USERNAME=flow-state", "TF_HTTP_PASSWORD="+token)
		result, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, result)
		}
		return string(result)
	}
	first := workspace()
	runCLI(first, plan.Secrets["TF_HTTP_PASSWORD"], "init", "-input=false", "-no-color")
	runCLI(first, plan.Secrets["TF_HTTP_PASSWORD"], "plan", "-input=false", "-no-color", "-out=approved.tfplan")
	raw, err := os.ReadFile(filepath.Join(first, "approved.tfplan"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	r1ctx := runnerauth.WithSession(ctx, r1.session)
	review := runCLI(first, plan.Secrets["TF_HTTP_PASSWORD"], "show", "-json", "approved.tfplan")
	evidence, err := planreport.Parse(namespace, hash, "", []byte(review))
	if err != nil || evidence.Create != 1 || evidence.Delete != 0 {
		t.Fatalf("plan report: %+v %v", evidence, err)
	}
	item, err := blobs.PutPrivate(r1ctx, r1.token, plan.AttemptID, plan.FencingEpoch,
		"examples/managed-state/approved.tfplan", "infrastructure-plan", hash, bytes.NewReader(raw), &evidence)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(r1ctx, r1.token, plan.AttemptID, plan.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	approvals, err := deployer.ListApprovals(ctx, f.actor, f.project)
	if err != nil || len(approvals) != 1 || approvals[0].InfrastructurePlan == nil || approvals[0].InfrastructurePlan.SHA256 != hash {
		t.Fatalf("plan approval metadata: %+v %v", approvals, err)
	}
	acquire(r2, http.StatusNoContent)
	if manual {
		if err := queue.Play(ctx, f.actor, approvals[0].JobID, "test"); !errors.Is(err, engine.ErrConflict) {
			t.Fatalf("manual Play bypassed plan approval: %v", err)
		}
	}
	if stale {
		c := f.issue(t, true)
		lock := uuid.NewString()
		addr := f.address(f.project)
		for _, request := range []struct{ method, path, body string }{
			{"POST", addr + "/lock", `{"ID":"` + lock + `"}`},
			{"POST", addr + "?ID=" + lock, `{"version":4,"lineage":"another-writer","serial":1}`},
			{"DELETE", addr + "/lock", `{"ID":"` + lock + `"}`},
		} {
			status, _, err := requestState(request.method, request.path, request.body, c)
			if err != nil || status != http.StatusOK {
				t.Fatalf("state change failed: %d %v", status, err)
			}
		}
		if err := deployer.DecideApproval(ctx, f.actor, approvals[0].ID, "approve", "", "test"); !errors.Is(err, deploy.ErrConflict) {
			t.Fatalf("stale plan was not rejected: %v", err)
		}
		acquire(r2, http.StatusNoContent)
		return
	}
	if err := deployer.DecideApproval(ctx, f.actor, approvals[0].ID, "approve", "", "test"); err != nil {
		t.Fatal(err)
	}
	if manual {
		acquire(r2, http.StatusNoContent)
		if err := queue.Play(ctx, f.actor, approvals[0].JobID, "test"); err != nil {
			t.Fatal(err)
		}
	}
	apply := acquire(r2, http.StatusOK)
	if apply.JobName != "apply" || len(apply.Files) != 1 || apply.Files[0].ID != item.ID ||
		apply.Steps[len(apply.Steps)-1].With["plan_checksum"] != hash {
		t.Fatal("apply did not receive the approved file and digest")
	}
	r2ctx := runnerauth.WithSession(ctx, r2.session)
	if err := queue.Start(r2ctx, r2.token, apply.AttemptID, apply.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	_, file, err := blobs.OpenPrivate(r2ctx, r2.token, apply.AttemptID, apply.FencingEpoch, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || !bytes.Equal(raw, payload) {
		t.Fatalf("approved bytes changed: %v", err)
	}
	second := workspace()
	if err := os.WriteFile(filepath.Join(second, "approved.tfplan"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	token := apply.Secrets["TF_HTTP_PASSWORD"]
	runCLI(second, token, "init", "-input=false", "-no-color")
	runCLI(second, token, "apply", "-input=false", "-no-color", "approved.tfplan")
	if got := runCLI(second, token, "output", "-raw", "proof"); got != "Flow managed state" {
		t.Fatalf("output %q", got)
	}
	if err := queue.Finish(r2ctx, r2.token, apply.AttemptID, apply.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	fresh, err := queue.GetRun(ctx, f.actor, run.ID)
	if err != nil || fresh.Status != "succeeded" {
		t.Fatalf("pipeline status %s %v", fresh.Status, err)
	}
}
