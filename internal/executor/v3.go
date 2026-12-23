package executor

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/modules"
	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/runctx"
	"aproximity.dev/flow/internal/variables"
)

// Plan is one version 3 job. Secrets are values already resolved for this run.
// They are not written into records or events.
type Plan struct {
	SummarizePlan    bool
	ApprovedPlan     *planreport.Report
	JobOutputDecls   []compiler.JobOutput
	NeedsOutputs     map[string]map[string]string
	SecretScope      *[]string
	ShellCredentials map[string]string
	Steps            []compiler.Step
	Env              map[string]string
	Inputs           []compiler.ResolvedInput
	Matrix           map[string]string
	Locked           map[string]struct{}
	Shell            string
	Workdir          string
	FinallyTimeout   time.Duration
	Secrets          map[string]string
	SecretPaths      map[string]string
	CredentialMasks  []string
	SecretErrors     map[string]string
	Prior            []StepState
	Plugins          string
	Files            modules.Artifacts
	Log              io.Writer
	FinalContext     context.Context
}

// StepState is durable metadata for one step. A finished step is not repeated.
type StepState struct {
	ID         string
	Parent     string
	Phase      string
	Module     string
	Version    string
	Context    string
	Status     string
	ExitCode   int
	SideEffect string
	Recovery   string
	Outputs    map[string]string
	Sensitive  map[string]bool
	Error      string
	Started    time.Time
	Finished   time.Time
}

// Event is one structured log line. It does not carry secret values.
type Event struct {
	Sequence int
	Kind     string
	Step     string
	Module   string
	Version  string
	Context  string
	Message  string
}

// Report is the job outcome. Unknown means a side effect may have happened.
type Report struct {
	JobOutputs map[string]string
	Status     string
	Error      string
	Records    []StepState
	Outputs    map[string]string
	Events     []Event
}

type planRun struct {
	plan     Plan
	ctx      runctx.Context
	outputs  map[string]map[string]string
	prior    map[string]StepState
	records  []StepState
	events   []Event
	seq      int
	env      map[string]string
	primary  string
	finalErr string
}

// RunPlan executes a compiled version 3 job in order.
// After runs only when the main sequence succeeded.
// Finally is attempted on success, failure, cancellation, and timeout.
// A finally error does not replace an earlier error.
func RunPlan(ctx context.Context, base runctx.Context, plan Plan) Report {
	run := &planRun{
		plan:    plan,
		ctx:     base,
		outputs: map[string]map[string]string{},
		prior:   map[string]StepState{},
		env:     cloneMap(plan.Env),
	}
	if plan.SecretScope != nil {
		for _, name := range *plan.SecretScope {
			if reason := plan.SecretErrors[name]; reason != "" {
				return Report{Status: "failed", Error: fmt.Sprintf("job secret %s: %s", name, reason)}
			}
			if _, available := run.shellCredential(name); !available {
				return Report{Status: "failed", Error: fmt.Sprintf("job secret %s is unavailable", name)}
			}
		}
	}
	for _, state := range plan.Prior {
		run.prior[state.ID] = state
		if state.Status == "succeeded" {
			run.keepOutputs(state)
		}
	}
	if run.env == nil {
		run.env = map[string]string{}
	}
	primary, after, finally := splitPhases(plan.Steps)
	run.emit("hook", "started", "before", "", "", "")
	status, message := run.sequence(ctx, primary)
	run.emit("hook", "completed", "before", "", "", status)
	if status == "succeeded" {
		run.emit("hook", "started", "after", "", "", "")
		afterStatus, afterMessage := run.sequence(ctx, after)
		run.emit("hook", "completed", "after", "", "", afterStatus)
		if afterStatus != "succeeded" {
			status, message = afterStatus, afterMessage
		}
	}
	run.primary = message
	finalCtx := plan.FinalContext
	if finalCtx == nil {
		finalCtx = context.WithoutCancel(ctx)
	}
	timeout := plan.FinallyTimeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	if timeout > 30*time.Minute {
		timeout = 30 * time.Minute
	}
	finalCtx, cancel := context.WithTimeout(finalCtx, timeout)
	defer cancel()
	finalStatus, finalMessage := "", ""
	if status != "unknown" {
		run.emit("hook", "started", "finally", "", "", "")
		finalStatus, finalMessage = run.sequence(finalCtx, finally)
		run.emit("hook", "completed", "finally", "", "", finalStatus)
	}
	if finalStatus != "succeeded" && finalStatus != "" {
		run.finalErr = finalMessage
	}
	switch {
	case status == "unknown":
		message = firstText(message, "a step ended in an unknown state")
		if run.finalErr != "" {
			message += "; finally also failed: " + run.finalErr
		}
	case status == "canceled":
		message = firstText(message, "the job was canceled")
		if run.finalErr != "" {
			message += "; finally also failed: " + run.finalErr
		}
	case status == "failed":
		message = firstText(message, "a step failed")
		if run.finalErr != "" {
			message += "; finally also failed: " + run.finalErr
		}
	case finalStatus == "unknown":
		status = "unknown"
		message = "finally ended in an unknown state"
	case finalStatus == "failed" || finalStatus == "canceled":
		status = "failed"
		message = "finally failed: " + finalMessage
	default:
		status = "succeeded"
		message = ""
	}
	outputs := map[string]string{}
	for _, step := range plan.Steps {
		for _, output := range step.OutputDecls {
			if output.Sensitive {
				continue
			}
			if value, ok := run.outputs[step.ID][output.Name]; ok {
				outputs[output.Name] = value
			}
		}
	}
	var jobOutputs map[string]string
	if status == "succeeded" && len(plan.JobOutputDecls) > 0 {
		jobOutputs = make(map[string]string, len(plan.JobOutputDecls))
		size := 0
		for _, decl := range plan.JobOutputDecls {
			value, ok := run.outputs[decl.FromStep][decl.FromOutput]
			size += len(value)
			if !ok || decl.Sensitive || !compiler.ValidJobOutput(decl.Type, value) || size > 8<<10 {
				status, message = "failed", "job output "+decl.Name+" is missing or has the wrong type or size"
				jobOutputs = nil
				break
			}
			jobOutputs[decl.Name] = value
		}
	}
	return Report{Status: status, Error: message, Records: run.records, Outputs: outputs, JobOutputs: jobOutputs, Events: run.events}
}

func (run *planRun) sequence(ctx context.Context, steps []compiler.Step) (string, string) {
	for _, step := range steps {
		if ctx.Err() != nil {
			return "canceled", "the job was canceled"
		}
		status, message := run.one(ctx, step)
		if status == "succeeded" || status == "skipped" {
			continue
		}
		if step.ContinueOnError && status == "failed" {
			continue
		}
		return status, message
	}
	return "succeeded", ""
}

func (run *planRun) one(ctx context.Context, step compiler.Step) (string, string) {
	if step.Skip {
		run.record(step, "skipped", 0, "condition", nil, nil)
		run.emit("step", "skipped", step.ExecutionID, step.Uses, step.ModuleVersion, step.Context)
		return "skipped", ""
	}
	if step.IfRuntime {
		ok, err := compiler.RuntimeConditionWith(step.IfExpr, run.outputs, compiler.RuntimeFromShell(run.env), run.plan.Inputs, run.plan.Matrix)
		if err != nil {
			message := "runtime condition: " + err.Error()
			run.record(step, "failed", 1, message, nil, nil)
			run.emit("step", "failed", step.ExecutionID, step.Uses, step.ModuleVersion, message)
			return "failed", message
		}
		if !ok {
			run.record(step, "skipped", 0, "condition", nil, nil)
			run.emit("step", "skipped", step.ExecutionID, step.Uses, step.ModuleVersion, step.Context)
			return "skipped", ""
		}
	}
	if prior, ok := run.prior[step.ExecutionID]; ok && prior.Status != "" && prior.Status != "started" {
		run.records = append(run.records, prior)
		run.keepOutputs(prior)
		run.emit("step", "skipped", step.ExecutionID, step.Uses, step.ModuleVersion, "already "+prior.Status)
		if prior.Status == "succeeded" || prior.Status == "skipped" {
			return "skipped", ""
		}
		return prior.Status, prior.Error
	}
	if prior, ok := run.prior[step.ExecutionID]; ok && prior.Status == "started" {
		effect := step.SideEffect
		if effect == "" {
			effect = prior.SideEffect
		}
		if effect == "write" || effect == "unknown" {
			state := prior
			state.Status = "unknown"
			state.Recovery = "not_rerun"
			state.Error = "the step had started and its result is unknown"
			run.records = append(run.records, state)
			return "unknown", state.Error
		}
	}
	run.emit("step", "started", step.ExecutionID, step.Uses, step.ModuleVersion, step.Context)
	if step.Uses != "" {
		run.emit("step", "module_resolved", step.ExecutionID, step.Uses, step.ModuleVersion, step.ModuleDigest)
	}
	started := time.Now()
	if step.Action == "run" || (step.Action == "" && step.Run != "") {
		return run.shell(ctx, step, started)
	}
	if step.Uses == "ssh.session" {
		return run.session(ctx, step, started)
	}
	if step.Action == "component" || (len(step.Children) > 0 && step.Uses != "ssh.session") {
		status, message := run.sequence(ctx, phaseChildren(step.Children, false))
		if status == "succeeded" {
			status, message = run.nestedFinally(ctx, step)
		} else if status != "unknown" {
			_, _ = run.nestedFinally(ctx, step)
		}
		run.finish(step, status, 0, message, nil, nil, started)
		return status, message
	}
	return run.module(ctx, step, started)
}

func (run *planRun) shell(ctx context.Context, step compiler.Step, started time.Time) (string, string) {
	env, err := run.stepEnv(step)
	if err != nil {
		run.finish(step, "failed", 1, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	dir := firstText(step.Workdir, run.plan.Workdir)
	if remote, ok := run.ctx.(*runctx.SSH); ok && dir == "" {
		dir = remote.Workdir
	}
	outputFile := ""
	if len(step.OutputDecls) > 0 {
		name := ".aflow-output-" + uuid.NewString()
		outputFile = path.Join(dir, name)
		if err := run.ctx.WriteFile(ctx, outputFile, []byte("\n"), 0o600); err != nil {
			run.finish(step, "failed", 0, "could not create the output file", nil, nil, started)
			return "failed", "could not create the output file"
		}
		defer func() {
			cleanupCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer stop()
			_ = run.ctx.Remove(cleanupCtx, outputFile)
		}()
		env["AFLOW_OUTPUT"] = "./" + name
	}
	shell := step.Shell
	if shell == "" {
		shell = run.plan.Shell
	}
	if shell == "" {
		shell = "sh"
	}
	timeout := time.Duration(step.StepTimeout) * time.Second
	ran, err := run.executeLogged(ctx, run.ctx, runctx.Exec{Shell: shell, Script: "set -e\n" + step.Run, Dir: dir, Env: env, Timeout: timeout}, true)
	if ctx.Err() != nil {
		status := "canceled"
		if ran.Unknown {
			status = "unknown"
		}
		run.finish(step, status, ran.ExitCode, "the job was interrupted", nil, nil, started)
		return status, "the job was interrupted"
	}
	if ran.Unknown || (err != nil && ran.ExitCode == 0 && !step.ContinueOnError) {
		run.finish(step, "unknown", ran.ExitCode, "the command result is unknown", nil, nil, started)
		return "unknown", "the command result is unknown"
	}
	if ran.ExitCode != 0 {
		message := fmt.Sprintf("the command failed (exit %d)", ran.ExitCode)
		run.finish(step, "failed", ran.ExitCode, message, nil, nil, started)
		return "failed", message
	}
	var body []byte
	if outputFile != "" {
		body, err = run.ctx.ReadFile(ctx, outputFile, 64<<10)
		if err != nil {
			run.finish(step, "failed", 0, "could not read the output file", nil, nil, started)
			return "failed", "could not read the output file"
		}
	}
	outputs, sensitive := parseOutputFile(body, step.OutputDecls)
	if run.containsCredential(outputs) {
		const message = "a step output contains a credential"
		run.finish(step, "failed", 1, message, nil, nil, started)
		return "failed", message
	}
	run.keep(step.ID, outputs)
	run.finish(step, "succeeded", 0, "", outputs, sensitive, started)
	return "succeeded", ""
}

// Each pipe needs its own redactor: a write to stderr can arrive between
// two fragments of a credential printed to stdout. The runner also masks
// the merged stream before it reaches the spool.
func (run *planRun) executeLogged(ctx context.Context, execution runctx.Context, req runctx.Exec, showStdout bool) (runctx.Result, error) {
	if run.plan.Log == nil {
		return execution.Execute(ctx, req)
	}
	stderr := variables.NewRedactor(run.plan.Log, run.plan.CredentialMasks)
	req.Stderr = stderr
	var stdout *variables.Redactor
	if showStdout {
		stdout = variables.NewRedactor(run.plan.Log, run.plan.CredentialMasks)
		req.Stdout = stdout
	}
	result, err := execution.Execute(ctx, req)
	if stdout != nil {
		_ = stdout.Flush()
	}
	_ = stderr.Flush()
	return result, err
}

func (run *planRun) module(ctx context.Context, step compiler.Step, started time.Time) (string, string) {
	module, ok := modules.Find(step.Uses)
	if !ok && strings.HasPrefix(step.Uses, "ext.") {
		module = modules.Descriptor{Namespace: "ext", Name: strings.TrimPrefix(step.Uses, "ext."), Version: step.ModuleVersion, Contexts: []string{"local"}, SideEffect: "unknown", Pinned: step.ModuleDigest}
	}
	if module.ID() != step.Uses && !strings.HasPrefix(step.Uses, "ext.") {
		run.finish(step, "failed", 0, "the pinned module is not available", nil, nil, started)
		return "failed", "the pinned module is not available"
	}
	inputs, err := resolveStepInputs(step.With, run.outputs)
	if err != nil {
		run.finish(step, "failed", 0, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	secrets, err := run.stepSecrets(step)
	if err != nil {
		run.finish(step, "failed", 1, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	env, err := run.stepEnv(step)
	if err != nil {
		run.finish(step, "failed", 1, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	call := modules.Call{
		Module: module, Inputs: inputs, Secrets: secrets, SecretPaths: run.plan.SecretPaths, Env: env,
		Workdir: firstText(step.Workdir, run.plan.Workdir), Context: run.ctx, Plugins: run.plan.Plugins, Files: run.plan.Files,
		SummarizePlan: run.plan.SummarizePlan, ApprovedPlan: run.plan.ApprovedPlan,
	}
	if run.plan.Log != nil {
		call.ExecuteLogged = run.executeLogged
		call.Note = func(line string) {
			_, _ = io.WriteString(run.plan.Log, line)
		}
	}
	timeout := time.Duration(step.StepTimeout) * time.Second
	moduleCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		moduleCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	result, err := modules.Execute(moduleCtx, call)
	if run.plan.Log != nil && result.Logs != "" {
		_, _ = io.WriteString(run.plan.Log, result.Logs)
	}
	if ctx.Err() != nil {
		status := "canceled"
		if result.Unknown || step.SideEffect == "write" || step.SideEffect == "unknown" {
			status = "unknown"
		}
		run.finish(step, status, result.ExitCode, "the job was canceled", nil, nil, started)
		return status, "the job was canceled"
	}
	if result.Unknown {
		run.finish(step, "unknown", result.ExitCode, "the module result is unknown", nil, nil, started)
		return "unknown", "the module result is unknown"
	}
	if err != nil {
		run.finish(step, "failed", result.ExitCode, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	sensitive := map[string]bool{}
	for _, decl := range step.OutputDecls {
		if decl.Sensitive {
			sensitive[decl.Name] = true
		}
	}
	if run.containsCredential(result.Outputs) {
		const message = "a module output contains a credential"
		run.finish(step, "failed", 1, message, nil, nil, started)
		return "failed", message
	}
	run.keep(step.ID, result.Outputs)
	run.publish(result.Env)
	run.finish(step, "succeeded", result.ExitCode, "", result.Outputs, sensitive, started)
	return "succeeded", ""
}

func (run *planRun) session(ctx context.Context, step compiler.Step, started time.Time) (string, string) {
	module, _ := modules.Find("ssh.session")
	inputs, err := resolveStepInputs(step.With, run.outputs)
	if err != nil {
		run.finish(step, "failed", 0, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	secrets, err := run.stepSecrets(step)
	if err != nil {
		run.finish(step, "failed", 1, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	remote, err := modules.OpenSession(ctx, modules.Call{Module: module, Inputs: inputs, Secrets: secrets, Context: run.ctx})
	if err != nil {
		run.finish(step, "failed", 0, err.Error(), nil, nil, started)
		return "failed", err.Error()
	}
	run.emit("context", "opened", step.ExecutionID, "ssh.session", step.ModuleVersion, "ssh")
	previous := run.ctx
	run.ctx = remote
	status, message := run.sequence(ctx, phaseChildren(step.Children, false))
	if status == "succeeded" {
		status, message = run.nestedFinally(ctx, step)
	} else if status != "unknown" {
		_, _ = run.nestedFinally(ctx, step)
	}
	run.ctx = previous
	_ = remote.Cleanup(context.WithoutCancel(ctx))
	run.emit("context", "closed", step.ExecutionID, "ssh.session", step.ModuleVersion, "ssh")
	run.finish(step, status, 0, message, nil, nil, started)
	return status, message
}

func (run *planRun) nestedFinally(ctx context.Context, step compiler.Step) (string, string) {
	children := phaseChildren(step.Children, true)
	if len(children) == 0 {
		return "succeeded", ""
	}
	timeout := 5 * time.Minute
	base := run.plan.FinalContext
	if base == nil {
		base = context.WithoutCancel(ctx)
	}
	ctx, cancel := context.WithTimeout(base, timeout)
	defer cancel()
	return run.sequence(ctx, children)
}

func (run *planRun) stepSecrets(step compiler.Step) (map[string]string, error) {
	secrets := make(map[string]string, len(step.SecretRefs))
	for _, ref := range step.SecretRefs {
		value, ok := run.plan.Secrets[ref.Name]
		if !ok {
			reason := run.plan.SecretErrors[ref.Name]
			if reason == "" {
				reason = "the secret is unavailable for this run"
			}
			return nil, fmt.Errorf("secret %s (%s): %s", ref.Name, ref.Input, reason)
		}
		secrets[ref.Name] = value
	}
	return secrets, nil
}

func (run *planRun) containsCredential(outputs map[string]string) bool {
	for _, value := range outputs {
		if matched, _ := variables.ContainsSecret(strings.NewReader(value), run.plan.CredentialMasks); matched {
			return true
		}
	}
	return false
}

func (run *planRun) stepEnv(step compiler.Step) (map[string]string, error) {
	env := cloneMap(run.env)
	for key, value := range step.Env {
		if locked(run, key) {
			continue
		}
		if strings.Contains(value, "steps.") && strings.Contains(value, ".outputs.") {
			binding := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "${{"), "}}"))
			parts := strings.Split(binding, ".")
			if len(parts) == 4 {
				resolved, ok := run.outputs[parts[1]][parts[3]]
				if !ok {
					return nil, errText("step " + parts[1] + " has no output " + parts[3] + " for " + key)
				}
				env[key] = resolved
				continue
			}
		}
		env[key] = value
	}
	for _, binding := range step.Bindings {
		if binding.Name == "" || locked(run, binding.Name) {
			continue
		}
		if binding.Job != "" {
			value, ok := run.plan.NeedsOutputs[binding.Job][binding.Output]
			if !ok {
				return nil, fmt.Errorf("required output needs.%s.outputs.%s is unavailable", binding.Job, binding.Output)
			}
			env[binding.Name] = value
			continue
		}
		value, ok := run.outputs[binding.Step][binding.Output]
		if !ok {
			return nil, errText("step " + binding.Step + " has no output " + binding.Output + " for " + binding.Name)
		}
		env[binding.Name] = value
	}
	if run.plan.SecretScope != nil && run.ctx.Kind() == "local" {
		for _, name := range *run.plan.SecretScope {
			env[name], _ = run.shellCredential(name)
		}
		for _, name := range step.ShellSecrets {
			if value, ok := run.shellCredential(name); ok {
				env[name] = value
			} else {
				reason := run.plan.SecretErrors[name]
				if reason == "" {
					reason = "the secret is unavailable"
				}
				return nil, fmt.Errorf("step secret %s: %s", name, reason)
			}
		}
	}
	if run.plan.Workdir != "" && env["PWD"] == "" {
		env["PWD"] = run.plan.Workdir
	}
	return env, nil
}

func (run *planRun) shellCredential(name string) (string, bool) {
	if value, ok := run.plan.SecretPaths[name]; ok {
		return value, true
	}
	value, ok := run.plan.ShellCredentials[name]
	return value, ok
}

func (run *planRun) publish(env map[string]string) {
	for key, value := range env {
		if locked(run, key) || !publishable(key) || strings.ContainsAny(value, "\x00\r\n") {
			continue
		}
		run.env[key] = value
	}
}

func (run *planRun) keep(id string, outputs map[string]string) {
	if id == "" || len(outputs) == 0 {
		return
	}
	if run.outputs[id] == nil {
		run.outputs[id] = map[string]string{}
	}
	for key, value := range outputs {
		run.outputs[id][key] = value
	}
}

func (run *planRun) keepOutputs(state StepState) {
	run.keep(state.ID, state.Outputs)
}

func (run *planRun) finish(step compiler.Step, status string, exit int, message string, outputs map[string]string, sensitive map[string]bool, started time.Time) {
	public := map[string]string{}
	for key, value := range outputs {
		if sensitive[key] {
			continue
		}
		public[key] = value
	}
	run.records = append(run.records, StepState{
		ID: step.ExecutionID, Parent: step.ParentID, Phase: step.Phase, Module: step.Uses, Version: step.ModuleVersion,
		Context: step.Context, Status: status, ExitCode: exit, SideEffect: step.SideEffect, Outputs: public,
		Sensitive: sensitive, Error: message, Started: started, Finished: time.Now(),
	})
	kind := "completed"
	switch status {
	case "failed":
		kind = "failed"
	case "skipped":
		kind = "skipped"
	case "unknown":
		kind = "failed"
	}
	run.emit("step", kind, step.ExecutionID, step.Uses, step.ModuleVersion, step.Context)
}

func (run *planRun) record(step compiler.Step, status string, exit int, message string, outputs map[string]string, sensitive map[string]bool) {
	run.finish(step, status, exit, message, outputs, sensitive, time.Now())
}

func (run *planRun) emit(group, kind, step, module, version, message string) {
	run.seq++
	run.events = append(run.events, Event{Sequence: run.seq, Kind: group + "." + kind, Step: step, Module: module, Version: version, Context: message})
	if run.plan.Log != nil {
		fmt.Fprintf(run.plan.Log, "[%s.%s] %s %s\n", group, kind, step, module)
	}
}

func splitPhases(steps []compiler.Step) (primary, after, finally []compiler.Step) {
	for _, step := range steps {
		switch step.Phase {
		case "after":
			after = append(after, step)
		case "finally":
			finally = append(finally, step)
		default:
			primary = append(primary, step)
		}
	}
	return primary, after, finally
}

func phaseChildren(steps []compiler.Step, finally bool) []compiler.Step {
	var out []compiler.Step
	for _, step := range steps {
		if finally == (step.Phase == "finally") {
			out = append(out, step)
		}
	}
	return out
}

func resolveStepInputs(value map[string]any, outputs map[string]map[string]string) (map[string]any, error) {
	resolved, err := resolveValue(value, outputs)
	if err != nil {
		return nil, err
	}
	typed, _ := resolved.(map[string]any)
	if typed == nil {
		typed = map[string]any{}
	}
	return typed, nil
}

func resolveValue(value any, outputs map[string]map[string]string) (any, error) {
	switch typed := value.(type) {
	case map[string]any:
		step, _ := typed["$step"].(string)
		output, _ := typed["$output"].(string)
		if step != "" && output != "" {
			table := outputs[step]
			got, ok := table[output]
			if !ok {
				return nil, errText("step " + step + " has no output " + output)
			}
			return got, nil
		}
		out := map[string]any{}
		for key, child := range typed {
			next, err := resolveValue(child, outputs)
			if err != nil {
				return nil, err
			}
			out[key] = next
		}
		return out, nil
	case []any:
		out := make([]any, len(typed))
		for i, child := range typed {
			next, err := resolveValue(child, outputs)
			if err != nil {
				return nil, err
			}
			out[i] = next
		}
		return out, nil
	default:
		return value, nil
	}
}

type errText string

func (e errText) Error() string { return string(e) }

func parseOutputFile(body []byte, decls []compiler.OutputDecl) (map[string]string, map[string]bool) {
	want := map[string]compiler.OutputDecl{}
	for _, decl := range decls {
		want[decl.Name] = decl
	}
	outputs := map[string]string{}
	sensitive := map[string]bool{}
	for _, line := range strings.Split(string(body), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		decl, known := want[key]
		if !known || strings.ContainsAny(value, "\r\n") {
			continue
		}
		outputs[key] = value
		if decl.Sensitive {
			sensitive[key] = true
		}
	}
	return outputs, sensitive
}

func locked(run *planRun, key string) bool {
	if strings.HasPrefix(key, "AFLOW_") && key != "AFLOW_SSH_CONFIG" {
		return true
	}
	_, ok := run.plan.Locked[key]
	return ok
}

func publishable(key string) bool {
	if key == "DOCKER_CONFIG" || key == "GIT_SSH_COMMAND" || key == "AFLOW_SSH_CONFIG" {
		return true
	}
	if key == "" || strings.HasPrefix(key, "AFLOW_") {
		return false
	}
	for i, r := range key {
		if i == 0 && (r < 'A' || r > 'Z') && r != '_' {
			return false
		}
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

func cloneMap(values map[string]string) map[string]string {
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func firstText(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
