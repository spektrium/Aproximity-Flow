//go:build integration

package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

func TestTrustedDockerBuildPushAndRun(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	registryPort := freePort(t)
	gitPort := freePort(t)
	name := fmt.Sprintf("aflow%x", time.Now().UnixNano()&0xfffffff)
	image := fmt.Sprintf("127.0.0.1:%d/%s:probe", registryPort, name)
	networkName := name + "-net"
	registryName := name + "-reg"
	hadRegistry := exec.Command("docker", "image", "inspect", "registry:2").Run() == nil
	if out, err := exec.Command("docker", "network", "create", networkName).CombinedOutput(); err != nil {
		t.Fatalf("network: %v %s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", registryName).Run()
		_ = exec.Command("docker", "network", "rm", networkName).Run()
		_ = exec.Command("docker", "image", "rm", image).Run()
		if !hadRegistry {
			_ = exec.Command("docker", "image", "rm", "registry:2").Run()
		}
	})
	if out, err := exec.Command("docker", "run", "-d", "--name", registryName, "--network", networkName, "-p", fmt.Sprintf("127.0.0.1:%d:5000", registryPort), "registry:2").CombinedOutput(); err != nil {
		t.Fatalf("registry: %v %s", err, out)
	}
	waitHTTP(t, fmt.Sprintf("http://127.0.0.1:%d/v2/", registryPort))

	repoDir := t.TempDir()
	sourceDir := filepath.Join(repoDir, "src")
	bareDir := filepath.Join(repoDir, "repo.git")
	if err := os.MkdirAll(sourceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "Dockerfile"), []byte("FROM alpine:3.22\nCMD [\"echo\", \"aflow-accept-ok\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitCmd := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
		}
	}
	gitCmd(sourceDir, "init")
	gitCmd(sourceDir, "config", "user.email", "ada@example.com")
	gitCmd(sourceDir, "config", "user.name", "Ada")
	gitCmd(sourceDir, "add", "Dockerfile")
	gitCmd(sourceDir, "commit", "-m", "probe")
	shaBytes, err := exec.Command("git", "-C", sourceDir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.TrimSpace(string(shaBytes))
	gitCmd(repoDir, "clone", "--bare", sourceDir, bareDir)
	gitCmd(bareDir, "update-server-info")
	gitHTTP := exec.Command("python3", "-m", "http.server", fmt.Sprint(gitPort), "--bind", "0.0.0.0", "--directory", repoDir)
	if err := gitHTTP.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if gitHTTP.Process != nil {
			_ = gitHTTP.Process.Kill()
			_, _ = gitHTTP.Process.Wait()
		}
	})
	repoURL := fmt.Sprintf("http://%s:%d/repo.git", dockerGateway(t), gitPort)
	waitHTTP(t, fmt.Sprintf("http://127.0.0.1:%d/repo.git/info/refs", gitPort))

	source := fmt.Sprintf(`version: 2
jobs:
  image:
    image: docker:27-cli
    timeout: 300
    runner:
      tags: [linux, docker-socket]
    run: |
      docker build -t %s .
      docker push %s
`, image, image)
	queue, actor, project, _ := engineFixture(t, source)
	run, _, err := queue.CreateRun(ctx, actor, project, name, "test", engine.RunMeta{
		Trigger: "manual", Protected: true, Repository: repoURL, SHA: sha, Ref: "refs/heads/main",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !jobProtected(t, ctx, queue.Pool, run.ID) {
		t.Fatal("internal protected run was not protected")
	}

	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	_, ordinaryEnrollment := mustRunner(t, queue, actor, org.String(), []string{"linux"}, false)
	ordinary, _, err := queue.Enroll(ctx, ordinaryEnrollment, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Heartbeat(ctx, ordinary, "dev", engine.ProtocolVersion); err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, ordinary); err != nil || grant != nil {
		t.Fatalf("ordinary runner received a grant %+v %v", grant, err)
	}

	_, enrollment, _, err := queue.CreateEnrollment(ctx, actor, org, name, []string{"linux", "trusted-docker"}, 1, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	spool := &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	handler := server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
		Logger: log,
		Engine: &engine.Handler{Store: queue, Log: log},
		Logs:   &logs.Handler{Store: spool, Log: log},
	})
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	dir := t.TempDir()
	bin := filepath.Join(dir, "runner")
	cfg := filepath.Join(dir, "runner.json")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/runner")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build runner: %v\n%s", err, out)
	}
	register := exec.CommandContext(ctx, bin, "enroll", "--server", httpServer.URL, "--allow-insecure-http", "--token-stdin", "--config", cfg)
	register.Stdin = strings.NewReader(enrollment + "\n")
	if out, err := register.CombinedOutput(); err != nil {
		t.Fatalf("enroll: %v %s", err, out)
	}
	runnerCmd := exec.CommandContext(ctx, bin, "run", "--config", cfg)
	runnerCmd.Env = append(os.Environ(), "AFLOW_TRUSTED_DOCKER=true", "AFLOW_DOCKER_SOCKET=/var/run/docker.sock")
	var stderr strings.Builder
	runnerCmd.Stderr = &stderr
	if err := runnerCmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if runnerCmd.Process != nil {
			_ = runnerCmd.Process.Kill()
			_, _ = runnerCmd.Process.Wait()
		}
		if t.Failed() && stderr.Len() > 0 {
			t.Log(stderr.String())
		}
	})

	awaitRunner(t, ctx, 4*time.Minute, func() bool {
		loaded, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			return false
		}
		switch loaded.Status {
		case "succeeded", "failed", "canceled", "unknown":
			return true
		default:
			return false
		}
	})
	loaded, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != "succeeded" {
		t.Fatalf("build %s\n%s", loaded.Status, stderr.String())
	}
	pulled, err := exec.CommandContext(ctx, "docker", "pull", image).CombinedOutput()
	if err != nil {
		t.Fatalf("pull: %v %s", err, pulled)
	}
	repo := strings.TrimSuffix(image, ":probe")
	refs, err := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{range .RepoDigests}}{{println .}}{{end}}", image).Output()
	if err != nil {
		t.Fatal(err)
	}
	digest := regexp.MustCompile("(?m)^" + regexp.QuoteMeta(repo) + "@sha256:[a-f0-9]{64}$").FindString(string(refs))
	if digest == "" {
		t.Fatal("pushed repository digest is missing")
	}
	if out, err := exec.CommandContext(ctx, "docker", "pull", digest).CombinedOutput(); err != nil {
		t.Fatalf("pull by digest: %v %s", err, out)
	}
	ran, err := exec.CommandContext(ctx, "docker", "run", "--rm", digest).CombinedOutput()
	if err != nil || strings.TrimSpace(string(ran)) != "aflow-accept-ok" {
		t.Fatalf("run: %v %q", err, ran)
	}
	jobs := runJobs(t, queue, actor, run.ID)
	if len(jobs) != 1 || len(jobs[0].Attempts) != 1 {
		t.Fatalf("attempts %+v", jobs)
	}
	if leftover := ownedContainerID(t, ctx, jobs[0].Attempts[0].ID); leftover != "" {
		t.Fatalf("job container left behind %s", leftover)
	}
	awaitAttemptCleanup(t, ctx, queue)
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port
}

func waitHTTP(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		res, err := http.Get(url)
		if err == nil {
			res.Body.Close()
			if res.StatusCode < 500 {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", url)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
