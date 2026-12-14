package compiler

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"aproximity.dev/flow/internal/sysenv"
)

// RuntimeFromShell rebuilds the typed context from the public shell variables.
// An empty string is null. AFLOW_REF_PROTECTED is a boolean. Missing keys stay null.
func RuntimeFromShell(env map[string]string) map[string]map[string]exprValue {
	out := map[string]map[string]exprValue{}
	put := func(root, field string, value exprValue) {
		if out[root] == nil {
			out[root] = map[string]exprValue{}
		}
		out[root][field] = value
	}
	text := func(root, field, name string) {
		value, ok := env[name]
		if !ok || value == "" {
			put(root, field, exprValue{kind: "null"})
			return
		}
		put(root, field, exprValue{kind: "string", s: value})
	}
	number := func(root, field, name string) {
		value := env[name]
		if value == "" {
			put(root, field, exprValue{kind: "null"})
			return
		}
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			put(root, field, exprValue{kind: "null"})
			return
		}
		put(root, field, exprValue{kind: "int", i: parsed})
	}
	text("git", "tag", "AFLOW_GIT_TAG")
	text("git", "branch", "AFLOW_GIT_BRANCH")
	text("git", "ref", "AFLOW_GIT_REF")
	text("git", "ref_name", "AFLOW_GIT_REF_NAME")
	refType := env["AFLOW_GIT_REF_TYPE"]
	if refType == "" {
		refType = "unknown"
	}
	put("git", "ref_type", exprValue{kind: "string", s: refType})
	text("git", "sha", "AFLOW_GIT_SHA")
	text("git", "short_sha", "AFLOW_GIT_SHORT_SHA")
	text("git", "before_sha", "AFLOW_GIT_BEFORE_SHA")
	text("git", "default_branch", "AFLOW_GIT_DEFAULT_BRANCH")
	text("git", "repository", "AFLOW_GIT_REPOSITORY")
	text("git", "repository_url", "AFLOW_GIT_REPOSITORY_URL")
	text("git", "provider", "AFLOW_GIT_PROVIDER")
	text("git", "pr_number", "AFLOW_GIT_PR_NUMBER")
	text("git", "pr_source_branch", "AFLOW_GIT_PR_SOURCE_BRANCH")
	text("git", "pr_target_branch", "AFLOW_GIT_PR_TARGET_BRANCH")
	text("run", "id", "AFLOW_RUN_ID")
	number("run", "number", "AFLOW_RUN_NUMBER")
	text("run", "url", "AFLOW_RUN_URL")
	text("run", "created_at", "AFLOW_RUN_CREATED_AT")
	text("run", "trigger", "AFLOW_TRIGGER")
	put("run", "protected", exprValue{kind: "bool", b: env["AFLOW_REF_PROTECTED"] == "true"})
	text("project", "id", "AFLOW_PROJECT_ID")
	text("project", "name", "AFLOW_PROJECT_NAME")
	text("project", "pipeline_id", "AFLOW_PIPELINE_ID")
	text("project", "pipeline_name", "AFLOW_PIPELINE_NAME")
	text("job", "id", "AFLOW_JOB_ID")
	text("job", "name", "AFLOW_JOB_NAME")
	text("job", "stage", "AFLOW_JOB_STAGE")
	number("job", "attempt", "AFLOW_JOB_ATTEMPT")
	text("environment", "name", "AFLOW_ENVIRONMENT")
	text("runner", "id", "AFLOW_RUNNER_ID")
	text("runner", "name", "AFLOW_RUNNER_NAME")
	text("actor", "id", "AFLOW_ACTOR_ID")
	text("actor", "name", "AFLOW_ACTOR_NAME")
	return out
}

func literalsToRuntime(values map[string]map[string]sysenv.Literal) map[string]map[string]exprValue {
	out := make(map[string]map[string]exprValue, len(values))
	for root, fields := range values {
		next := make(map[string]exprValue, len(fields))
		for key, value := range fields {
			next[key] = literalValue(value)
		}
		out[root] = next
	}
	return out
}

func literalValue(value sysenv.Literal) exprValue {
	switch value.Kind {
	case "string":
		return exprValue{kind: "string", s: value.S}
	case "bool":
		return exprValue{kind: "bool", b: value.B}
	case "int":
		return exprValue{kind: "int", i: value.I}
	default:
		return exprValue{kind: "null"}
	}
}

func cloneRuntime(in map[string]map[string]exprValue) map[string]map[string]exprValue {
	out := make(map[string]map[string]exprValue, len(in))
	for root, fields := range in {
		next := make(map[string]exprValue, len(fields))
		for key, value := range fields {
			next[key] = value
		}
		out[root] = next
	}
	return out
}

// ConditionEnv is the expression environment for admission. Inputs stay typed.
func ConditionEnv(inputs []ResolvedInput, runtime map[string]map[string]sysenv.Literal) exprEnv {
	env := exprEnv{inputs: map[string]exprValue{}, runtime: literalsToRuntime(runtime)}
	for _, item := range inputs {
		env.inputs[item.Name] = anyToExpr(item.Value)
	}
	return env
}

func anyToExpr(value any) exprValue {
	switch typed := value.(type) {
	case string:
		return exprValue{kind: "string", s: typed}
	case bool:
		return exprValue{kind: "bool", b: typed}
	case float64:
		if typed == float64(int64(typed)) {
			return exprValue{kind: "int", i: int64(typed)}
		}
		return exprValue{kind: "float", f: typed}
	case int:
		return exprValue{kind: "int", i: int64(typed)}
	case int64:
		return exprValue{kind: "int", i: typed}
	case []any:
		list := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return exprValue{kind: "null"}
			}
			list = append(list, text)
		}
		return exprValue{kind: "list", list: list}
	case []string:
		return exprValue{kind: "list", list: append([]string{}, typed...)}
	default:
		return exprValue{kind: "null"}
	}
}

// ApplyConditions evaluates job conditions that read the pinned run.
// Compile-time conditions are already decided. A false result skips the job
// before it is queued. Runner identity is not available here.
func ApplyConditions(jobs []Job, base exprEnv) error {
	skipped := map[string]bool{}
	for i := range jobs {
		job := &jobs[i]
		if job.Skip {
			skipped[job.Name] = true
			continue
		}
		if !job.IfRuntime || job.IfExpr == "" {
			continue
		}
		env := base
		env.matrix = map[string]exprValue{}
		for key, value := range job.Matrix {
			env.matrix[key] = exprValue{kind: "string", s: value}
		}
		env.runtime = cloneRuntime(base.runtime)
		if env.runtime == nil {
			env.runtime = map[string]map[string]exprValue{}
		}
		jobCtx := env.runtime["job"]
		if jobCtx == nil {
			jobCtx = map[string]exprValue{}
			env.runtime["job"] = jobCtx
		}
		jobCtx["name"] = exprValue{kind: "string", s: job.Name}
		jobCtx["stage"] = exprValue{kind: "string", s: job.Stage}
		env.runtime["environment"] = map[string]exprValue{"name": exprValue{kind: "null"}}
		if job.Environment != "" {
			env.runtime["environment"]["name"] = exprValue{kind: "string", s: job.Environment}
		}
		ok, _, err := evalBool(job.IfExpr, env)
		if err != nil {
			return fmt.Errorf("jobs.%s.if: %w", job.Name, err)
		}
		if !ok {
			job.Skip = true
			job.SkipReason = "condition"
			skipped[job.Name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for i := range jobs {
			if jobs[i].Skip {
				continue
			}
			for _, need := range jobs[i].Needs {
				if skipped[need] && !slices.Contains(jobs[i].OptionalNeeds, need) {
					jobs[i].Skip = true
					jobs[i].SkipReason = "condition"
					skipped[jobs[i].Name] = true
					changed = true
				}
			}
		}
	}
	for i := range jobs {
		if len(jobs[i].OptionalNeeds) == 0 {
			continue
		}
		jobs[i].Needs = slices.DeleteFunc(slices.Clone(jobs[i].Needs), func(need string) bool {
			return skipped[need] && slices.Contains(jobs[i].OptionalNeeds, need)
		})
	}
	return nil
}

// FinishTemplates substitutes system expressions on one assignment.
// Shell scripts are left untouched. Null facts become empty strings.
func FinishTemplates(env map[string]string, steps []Step, artifacts []string, services []Service, runtime map[string]map[string]sysenv.Literal) (map[string]string, []Step, []string, []Service, error) {
	expr := exprEnv{runtime: literalsToRuntime(runtime)}
	resolved, err := finishMap(env, expr)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	nextSteps, err := finishSteps(steps, expr)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	nextArtifacts := append([]string{}, artifacts...)
	for i, path := range nextArtifacts {
		text, err := bindTemplate(path, expr, true)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if strings.Contains(text, "${{") || !validArtifact(text) {
			return nil, nil, nil, nil, fmt.Errorf("artifact path %q is not inside the workspace", path)
		}
		nextArtifacts[i] = text
	}
	nextServices := append([]Service{}, services...)
	for i := range nextServices {
		nextServices[i].Env, err = finishMap(nextServices[i].Env, expr)
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}
	return resolved, nextSteps, nextArtifacts, nextServices, nil
}

func onlyStepOutputs(text string) bool {
	if strings.Count(text, "${{") != strings.Count(text, "}}") {
		return false
	}
	for _, body := range templateBodies(text) {
		if !strings.HasPrefix(strings.TrimSpace(body), "steps.") {
			return false
		}
	}
	return strings.Contains(text, "${{")
}

func finishMap(values map[string]string, env exprEnv) (map[string]string, error) {
	if len(values) == 0 {
		return values, nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		text, err := bindTemplate(value, env, true)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if strings.Contains(text, "${{") && !onlyStepOutputs(text) || strings.ContainsAny(text, "\x00\r\n") {
			return nil, fmt.Errorf("%s did not resolve to a single line", key)
		}
		out[key] = text
	}
	return out, nil
}

func finishSteps(steps []Step, env exprEnv) ([]Step, error) {
	if len(steps) == 0 {
		return steps, nil
	}
	out := make([]Step, len(steps))
	for i, step := range steps {
		var err error
		step.Env, err = finishMap(step.Env, env)
		if err != nil {
			return nil, err
		}
		resolved, err := finishAny(step.With, env)
		if err != nil {
			return nil, err
		}
		if mapped, ok := resolved.(map[string]any); ok {
			step.With = mapped
		}
		step.Children, err = finishSteps(step.Children, env)
		if err != nil {
			return nil, err
		}
		out[i] = step
	}
	return out, nil
}

func finishAny(value any, env exprEnv) (any, error) {
	switch typed := value.(type) {
	case string:
		return bindTemplate(typed, env, true)
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			next, err := finishAny(item, env)
			if err != nil {
				return nil, err
			}
			out[key] = next
		}
		return out, nil
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			next, err := finishAny(item, env)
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
