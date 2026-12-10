package modules

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"

	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/runctx"
)

const PlanEvidenceOutput = "flow_plan_evidence"

func providerLock(ctx context.Context, call Call, dir string) (string, error) {
	file := path.Join(dir, ".terraform.lock.hcl")
	found, err := call.Context.Execute(ctx, runctx.Exec{Argv: []string{"test", "-e", file}, Dir: call.Workdir})
	if err != nil || found.Unknown {
		return "", fail("plan", "provenance", "Could not inspect the provider lock file.")
	}
	if found.ExitCode == 1 {
		return "", nil
	}
	if found.ExitCode != 0 {
		return "", fail("plan", "provenance", "Could not inspect the provider lock file.")
	}
	raw, err := call.Context.ReadFile(ctx, path.Join(call.Workdir, file), 1<<20)
	if err != nil {
		return "", fail("plan", "provenance", "Could not read the provider lock file.")
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), nil
}

func collectPlanEvidence(ctx context.Context, call Call, sha string) (string, error) {
	tool := call.Module.Namespace
	dir := text(call.Inputs, "directory")
	lock, err := providerLock(ctx, call, dir)
	if err != nil {
		return "", err
	}
	argv := []string{tool}
	if dir != "" {
		argv = append(argv, "-chdir="+dir)
	}
	argv = append(argv, "show", "-json", text(call.Inputs, "out"))
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: argv, Dir: call.Workdir, Env: commandEnv(call, iacEnv(call))})
	if err != nil || ran.Unknown || ran.ExitCode != 0 {
		return "", fail("plan", "provenance", "Could not inspect the saved infrastructure plan.")
	}
	report, err := planreport.Parse(tool, sha, lock, ran.Stdout)
	if err != nil {
		return "", fail("plan", "provenance", "Could not decode the saved infrastructure plan report.")
	}
	encoded, err := json.Marshal(report)
	return string(encoded), err
}

func verifyPlanEvidence(ctx context.Context, call Call, sha string) error {
	report := call.ApprovedPlan
	if report == nil {
		return nil
	}
	tool := call.Module.Namespace
	if report.Tool != tool || !report.Valid(sha) {
		return fail("plan", "provenance", "The plan report does not match the saved plan.")
	}
	dir := text(call.Inputs, "directory")
	lock, err := providerLock(ctx, call, dir)
	if err != nil {
		return err
	}
	if lock != report.LockSHA256 {
		return fail("plan", "provenance", "The provider lock file has changed since plan creation.")
	}
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: []string{tool, "version", "-json"}, Dir: call.Workdir, Env: commandEnv(call, iacEnv(call))})
	var cliVersion struct {
		Terraform string `json:"terraform_version"`
		Tofu      string `json:"tofu_version"`
	}
	if err != nil || ran.Unknown || ran.ExitCode != 0 || json.Unmarshal(ran.Stdout, &cliVersion) != nil {
		return fail("plan", "provenance", "Could not verify the infrastructure CLI version.")
	}
	version := cliVersion.Terraform
	if tool == "tofu" && cliVersion.Tofu != "" {
		version = cliVersion.Tofu
	}
	if version != report.Version {
		return fail("plan", "provenance", "The infrastructure CLI version has changed since plan creation.")
	}
	return nil
}
