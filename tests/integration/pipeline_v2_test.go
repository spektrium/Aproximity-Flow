//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/logs"
)

func TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is required")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	root := t.TempDir()
	sha := commitRepo(t, root)
	gitServer := serveGit(t, root)
	defer gitServer.Close()
	_, port, err := net.SplitHostPort(gitServer.Addr)
	if err != nil {
		t.Fatal(err)
	}
	gateway := dockerGateway(t)
	base := "http://" + gateway + ":" + port
	probe := exec.Command("docker", "run", "--rm", "--network", "bridge", "alpine:3.22", "wget", "-Y", "off", "-qO-", base+"/deps.txt")
	var body, pull bytes.Buffer
	probe.Stdout, probe.Stderr = &body, &pull
	if err := probe.Run(); err != nil || strings.TrimSpace(body.String()) != "fetched" {
		t.Fatalf("job network cannot reach the fixture %v %s %s", err, body.String(), pull.String())
	}
	source := `version: 2
on:
  manual: true
jobs:
  build:
    image: alpine:3.22
    timeout: 120
    env:
      DEPS: ` + base + `/deps.txt
    artifacts:
      paths: [out/note.txt, out/build.env]
    steps:
      - run: |
          mkdir -p out
          wget -Y off -qO out/note.txt "$DEPS"
          printf 'DISPATCH_IMAGE_TAG=test-1\n' > out/build.env
          test -f README
          echo BEFORE_SERVER_RESTART
          sleep 8
          echo AFTER_SERVER_RESTART
  skipped:
    image: alpine:3.22
    if: "false"
    steps:
      - run: echo SHOULD_NOT_RUN
  deploy:
    image: alpine:3.22
    timeout: 60
    needs: [build]
    dotenv: [out/build.env]
    steps:
      - run: |
          grep -F fetched out/note.txt
          test "$DISPATCH_IMAGE_TAG" = test-1
          echo DEPLOYED
  approve:
    image: alpine:3.22
    manual: true
    steps:
      - run: echo MANUAL_RAN
`
	queue, actor, project, _ := engineFixture(t, source)
	key, pin := bindCheckoutFixture(t, queue, actor, project, base+"/repo.git", gateway)
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	endpoint := "http://" + addr
	startServer := func() func() {
		server := exec.CommandContext(ctx, filepath.Join(dir, "server"))
		server.Env = append(os.Environ(), "AFLOW_DATABASE_URL="+queue.Pool.Config().ConnString(), "AFLOW_AUTO_MIGRATE=false",
			"AFLOW_CREDENTIAL_KEY="+base64.StdEncoding.EncodeToString(key), "AFLOW_GIT_ALLOWLIST=127.0.0.1,"+gateway,
			"AFLOW_HTTP_ADDR="+addr, "AFLOW_ENV=development", "AFLOW_RUNNER_ALLOW_HTTP=true", "AFLOW_ARTIFACT_DIR="+filepath.Join(dir, "artifacts"), "AFLOW_WEB_DIR=")
		stop := launchTestProcess(t, server, filepath.Join(dir, "server.log"))
		ready := http.Client{Timeout: time.Second}
		awaitRunner(t, ctx, 15*time.Second, func() bool {
			response, err := ready.Get(endpoint + "/readyz")
			if err != nil {
				return false
			}
			defer response.Body.Close()
			_, _ = io.Copy(io.Discard, response.Body)
			return response.StatusCode == http.StatusOK
		})
		return stop
	}
	stopServer := startServer()
	serverUp := true
	defer func() {
		if serverUp {
			stopServer()
		}
	}()
	run, _, err := queue.CreateRun(ctx, actor, project, "v2-real", "test", engine.RunMeta{
		GitSource: pin, Trigger: "manual", Repository: base + "/repo.git", SHA: sha, Ref: "refs/heads/main",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := provisionTestRunner(t, ctx, queue, actor, project, "v2", endpoint, dir)
	runner := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
	stopRunner := launchTestProcess(t, runner, filepath.Join(dir, "runner.log"))
	defer stopRunner()
	spool := logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	var attempt string
	awaitRunner(t, ctx, 90*time.Second, func() bool {
		jobs := runJobs(t, queue, actor, run.ID)
		for _, job := range jobs {
			if job.Name != "build" || len(job.Attempts) == 0 {
				continue
			}
			attempt = job.Attempts[0].ID.String()
			page, err := spool.Read(ctx, actor, job.Attempts[0].ID, 0, 0)
			if err != nil {
				return false
			}
			var text strings.Builder
			for _, chunk := range page.Chunks {
				text.WriteString(chunk.Text)
			}
			return strings.Contains(text.String(), "BEFORE_SERVER_RESTART")
		}
		return false
	})
	stopServer()
	serverUp = false
	time.Sleep(3 * time.Second)
	stopServer = startServer()
	serverUp = true
	awaitRunner(t, ctx, 90*time.Second, func() bool {
		return statusOf(runJobs(t, queue, actor, run.ID), "deploy") == "succeeded"
	})
	jobs := runJobs(t, queue, actor, run.ID)
	if statusOf(jobs, "build") != "succeeded" || statusOf(jobs, "skipped") != "skipped" || statusOf(jobs, "approve") != "manual" {
		t.Fatalf("statuses %+v", jobs)
	}
	for _, job := range jobs {
		switch job.Name {
		case "build", "deploy":
			if len(job.Attempts) != 1 {
				t.Fatalf("%s attempts %+v", job.Name, job.Attempts)
			}
			if job.Name == "build" && job.Attempts[0].ID.String() != attempt {
				t.Fatalf("server restart created attempt %s", job.Attempts[0].ID)
			}
		case "skipped", "approve":
			if len(job.Attempts) != 0 {
				t.Fatalf("%s ran %+v", job.Name, job.Attempts)
			}
		}
	}
	var output strings.Builder
	for _, job := range jobs {
		if job.Name != "build" && job.Name != "deploy" {
			continue
		}
		page, err := spool.Read(ctx, actor, job.Attempts[0].ID, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, chunk := range page.Chunks {
			output.WriteString(chunk.Text)
		}
	}
	text := output.String()
	if strings.Count(text, "BEFORE_SERVER_RESTART") != 1 || strings.Count(text, "AFTER_SERVER_RESTART") != 1 || strings.Count(text, "DEPLOYED") != 1 {
		t.Fatalf("output %s", text)
	}
	if strings.Contains(text, "SHOULD_NOT_RUN") || strings.Contains(text, "MANUAL_RAN") {
		t.Fatalf("unexpected execution %s", text)
	}
	current, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil || current.Status == "succeeded" {
		t.Fatalf("manual job did not keep the run open %+v %v", current.Status, err)
	}
	linkSource := "version: 2\njobs:\n  link:\n    image: alpine:3.22\n    timeout: 60\n    artifacts:\n      paths: [out/link]\n    steps:\n      - run: |\n          mkdir -p out\n          ln -s /etc/passwd out/link\n          echo LINKED\n"
	if _, err := (&compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}).Save(ctx, actor, project, linkSource, "link"); err != nil {
		t.Fatal(err)
	}
	linkRun, _, err := queue.CreateRun(ctx, actor, project, "symlink", "test", engine.RunMeta{Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	var linkStatus string
	awaitRunner(t, ctx, 60*time.Second, func() bool {
		tail, err := os.ReadFile(filepath.Join(dir, "runner.log"))
		if err != nil || !strings.Contains(string(tail), "declared artifact was not a regular workspace file") {
			return false
		}
		linkStatus = statusOf(runJobs(t, queue, actor, linkRun.ID), "link")
		switch linkStatus {
		case "failed", "succeeded", "canceled", "unknown":
			return true
		default:
			return false
		}
	})
	if linkStatus != "failed" {
		t.Fatalf("expected the server to record an artifact failure, got %s", linkStatus)
	}
	if tail, err := os.ReadFile(filepath.Join(dir, "runner.log")); err == nil {
		t.Logf("runner log:\n%s", tail)
	}
	if tail, err := os.ReadFile(filepath.Join(dir, "server.log")); err == nil {
		t.Logf("server log:\n%s", tail)
	}
	awaitAttemptCleanup(t, ctx, queue)
}

func commitRepo(t *testing.T, root string) string {
	t.Helper()
	work := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "README"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v %s", args, err, out)
		}
	}
	git(work, "init")
	git(work, "add", "README")
	git(work, "commit", "-m", "init")
	bare := filepath.Join(root, "repo.git")
	git("", "clone", "--bare", work, bare)
	cmd := exec.Command("git", "-C", work, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil || len(strings.TrimSpace(string(out))) != 40 {
		t.Fatalf("sha %q %v", out, err)
	}
	return strings.TrimSpace(string(out))
}

func dockerGateway(t *testing.T) string {
	t.Helper()
	if host := os.Getenv("AFLOW_TEST_DOCKER_HOST"); host != "" {
		if ip := net.ParseIP(host); ip == nil || ip.To4() == nil {
			t.Fatal("AFLOW_TEST_DOCKER_HOST must be an IPv4 address reachable from the Docker bridge")
		}
		return host
	}
	out, err := exec.Command("docker", "network", "inspect", "bridge", "-f", "{{(index .IPAM.Config 0).Gateway}}").Output()
	host := strings.TrimSpace(string(out))
	if err != nil || net.ParseIP(host) == nil {
		t.Fatalf("gateway %q %v", out, err)
	}
	return host
}

func serveGit(t *testing.T, root string) *http.Server {
	t.Helper()
	backend := filepath.Join(gitExecPath(t), "git-http-backend")
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/deps.txt" {
			w.Write([]byte("fetched\n"))
			return
		}
		cmd := exec.Command(backend)
		cmd.Env = append(os.Environ(),
			"GIT_PROJECT_ROOT="+root,
			"GIT_HTTP_EXPORT_ALL=1",
			"REQUEST_METHOD="+r.Method,
			"PATH_INFO="+r.URL.Path,
			"QUERY_STRING="+r.URL.RawQuery,
			"CONTENT_TYPE="+r.Header.Get("Content-Type"),
			"CONTENT_LENGTH="+strconv.FormatInt(r.ContentLength, 10),
		)
		cmd.Stdin = r.Body
		out, err := cmd.CombinedOutput()
		if err != nil {
			http.Error(w, "git", http.StatusBadGateway)
			return
		}
		head, body, ok := bytes.Cut(out, []byte("\r\n\r\n"))
		if !ok {
			head, body, ok = bytes.Cut(out, []byte("\n\n"))
		}
		if !ok {
			http.Error(w, "git headers", http.StatusBadGateway)
			return
		}
		status := http.StatusOK
		for _, line := range bytes.Split(head, []byte("\n")) {
			line = bytes.TrimSpace(line)
			name, value, found := bytes.Cut(line, []byte(":"))
			if !found {
				continue
			}
			if bytes.Equal(bytes.ToLower(name), []byte("status")) {
				code, _ := strconv.Atoi(strings.Fields(string(value))[0])
				if code != 0 {
					status = code
				}
				continue
			}
			w.Header().Add(string(name), strings.TrimSpace(string(value)))
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})}
	go server.Serve(listener)
	server.Addr = listener.Addr().String()
	t.Cleanup(func() {
		_ = server.Close()
	})
	return server
}

func gitExecPath(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// Use a real imported binding. A bare clone URL no longer proves which
// integration may authorize checkout after a server restart.
func bindCheckoutFixture(t *testing.T, queue *engine.Store, actor, project uuid.UUID, clone, gateway string) ([]byte, string) {
	t.Helper()
	ctx := t.Context()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	token := rand.Text()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		repo := map[string]any{"id": 1, "name": "repo", "owner": map[string]string{"login": "lab"}, "clone_url": clone, "default_branch": "main"}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version", "/api/v1/user":
			_, _ = io.WriteString(w, `{"version":"test","login":"lab"}`)
		case "/api/v1/user/repos":
			_ = json.NewEncoder(w).Encode([]any{repo})
		case "/api/v1/repos/lab/repo":
			_ = json.NewEncoder(w).Encode(repo)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)
	store := &git.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: key, Allow: []string{"127.0.0.1", gateway}}
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id=$1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	conn, err := store.Create(ctx, actor, org, git.Connect{Provider: "gitea", BaseURL: api.URL, Name: "checkout", Token: token}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Import(ctx, actor, conn.ID, project, "1", "test", false); err != nil {
		t.Fatal(err)
	}
	var pin string
	if err := queue.Pool.QueryRow(ctx, `SELECT `+engine.SourceSQL+` FROM repositories r WHERE project_id=$1`, project).Scan(&pin); err != nil {
		t.Fatal(err)
	}
	queue.Checkout = store.CheckoutMaterial
	return key, pin
}
