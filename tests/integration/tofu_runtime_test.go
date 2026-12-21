//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestOpenTofuLocalStatePlanAndApply(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 100*time.Second)
	defer stop()
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  prepare:
    image: alpine:3.22
    artifacts:
      paths: [infra/main.tf]
    steps:
      - run: |
          mkdir -p infra
          cat > infra/main.tf <<'HCL'
          variable "resource_name" {
            type = string
          }
          resource "terraform_data" "fixture" {
            input = var.resource_name
          }
          output "fixture_value" {
            value = terraform_data.fixture.output
          }
          HCL
  verify:
    image: ghcr.io/opentofu/opentofu:1.8
    needs: [prepare]
    secrets: []
    outputs:
      fixture: ${{ steps.state.outputs.value }}
    workdir: infra
    timeout: 60
    env:
      TF_VAR_resource_name: test-fixture
    steps:
      - uses: tofu.init@1
      - uses: tofu.validate@1
      - id: plan
        uses: tofu.plan@1
        with:
          out: create.tfplan
      - uses: tofu.apply@1
        with:
          plan: create.tfplan
          plan_checksum: ${{ steps.plan.outputs.checksum }}
      - id: again
        uses: tofu.plan@1
        with:
          out: unchanged.tfplan
      - id: state
        uses: tofu.output@1
        with:
          name: fixture_value
      - env:
          CHANGES: ${{ steps.again.outputs.changes }}
          FIXTURE_VALUE: ${{ steps.state.outputs.value }}
        run: |
          test "$CHANGES" = none
          test "$FIXTURE_VALUE" = test-fixture
      - id: destroy
        uses: tofu.destroy_plan@1
        with:
          out: destroy.tfplan
      - uses: tofu.apply@1
        with:
          plan: destroy.tfplan
          plan_checksum: ${{ steps.destroy.outputs.checksum }}
      - run: |
          test -z "$(tofu state list)"
          echo TOFU_LOCAL_STATE_VERIFIED
  consume:
    image: alpine:3.22
    needs: [verify]
    steps:
      - env:
          FROM_STATE: ${{ needs.verify.outputs.fixture }}
        run: |
          test "$FROM_STATE" = test-fixture
          echo JOB_OUTPUT_VERIFIED
`)
	projectVariables := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	queue.AttemptEnvironment = projectVariables.ForAttempt
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, Keep: time.Hour}
	spool := &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	endpoint := httptest.NewServer(server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
		Engine: &engine.Handler{Store: queue, Log: log}, Logs: &logs.Handler{Store: spool, Log: log},
		Artifacts: &artifacts.Handler{Store: blobs, Log: log},
	}))
	defer endpoint.Close()
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	cfg := provisionTestRunner(t, ctx, queue, actor, project, "tofu-runner", endpoint.URL, dir)
	runner := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
	defer launchTestProcess(t, runner, filepath.Join(dir, "runner.log"))()
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 65*time.Second, func() bool {
		loaded, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			return false
		}
		switch loaded.Status {
		case "succeeded", "failed", "unknown", "canceled":
			for _, job := range loaded.Jobs {
				for _, attempt := range job.Attempts {
					page, err := spool.Read(ctx, actor, attempt.ID, 0, 0)
					if err != nil {
						t.Fatal(err)
					}
					for _, chunk := range page.Chunks {
						if loaded.Status != "succeeded" {
							t.Log(chunk.Text)
						}
						if strings.Contains(chunk.Text, "JOB_OUTPUT_VERIFIED") && loaded.Status == "succeeded" {
							return true
						}
					}
				}
			}
			t.Fatalf("pipeline status %s without successful OpenTofu verification", loaded.Status)
		}
		return false
	})
	awaitAttemptCleanup(t, ctx, queue)
}
