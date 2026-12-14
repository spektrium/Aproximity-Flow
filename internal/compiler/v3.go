package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"aproximity.dev/flow/internal/modules"
)

const (
	version3              = "3"
	maxV3Steps            = 64
	maxV3Depth            = 4
	maxRemoteConnections  = 4
	maxPlanBytes          = 512 * 1024
	defaultFinallyTimeout = 5 * time.Minute
	maxFinallyTimeout     = 30 * time.Minute
)

// CompileOptions carries files and plugin pins that the pipeline text does not embed.
// Secrets are never an option. A plugin runs only when an administrator pinned it.
type CompileOptions struct {
	Inputs     map[string]json.RawMessage
	Files      map[string][]byte
	Plugins    []modules.Allow
	Disabled   []string
	SourceName string
}

type v3component struct {
	name         string
	version      string
	description  string
	inputs       []modules.Field
	secrets      []modules.Field
	outputs      []modules.Field
	contexts     []string
	capabilities []string
	steps        *yaml.Node
	finally      *yaml.Node
	line         int
}

type hookSpec struct {
	set     bool
	inherit bool
	steps   []Step
}

func compileV3(doc *yaml.Node, source []byte, opts CompileOptions) (Snapshot, error) {
	pairs, err := mapping(doc, "source")
	if err != nil {
		return Snapshot{}, err
	}
	if err := rejectKeys(pairs, "source", map[string]struct{}{
		"version": {}, "id": {}, "name": {}, "on": {}, "inputs": {}, "defaults": {}, "stages": {}, "jobs": {}, "components": {},
	}, map[string]string{
		"secrets":   "Secret values are not written in the pipeline file. Reference protected project secrets with ${{ secrets.NAME }}.",
		"include":   "Version 3 does not include another snapshot. Define a component in this file or pin a file digest.",
		"templates": "Use components.",
		"variables": "Use inputs and env. A concurrency group is a job field.",
		"services":  "Service containers belong on a job, not on the document.",
		"cache":     "Cache restore is not available in this build.",
	}); err != nil {
		return Snapshot{}, err
	}
	fields := index(pairs)
	snapshot := Snapshot{CompilerVersion: version3, Stages: []string{}, Jobs: []Job{}, Warnings: []Warning{}, Inputs: []ResolvedInput{}}
	if item, ok := fields["id"]; ok {
		snapshot.ID, err = ident(item.node, "id")
		if err != nil {
			return Snapshot{}, err
		}
	}
	if item, ok := fields["name"]; ok {
		snapshot.Name, err = boundedString(item.node, "name", 80)
		if err != nil {
			return Snapshot{}, err
		}
	}
	triggers, warnings, err := decodeTriggers(fields["on"])
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Triggers = triggers
	snapshot.ManualOnly = !triggers.automatic()
	snapshot.Warnings = append(snapshot.Warnings, warnings...)
	decls, err := decodeInputs(fields["inputs"])
	if err != nil {
		return Snapshot{}, err
	}
	values, resolved, err := resolveInputs(decls, opts.Inputs)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Inputs = resolved
	components, err := decodeComponents(fields["components"], opts)
	if err != nil {
		return Snapshot{}, err
	}
	inherited, err := decodeV3Defaults(fields["defaults"], components, opts)
	if err != nil {
		return Snapshot{}, err
	}
	var stages []string
	if item, ok := fields["stages"]; ok {
		stages, err = decodeNames(item.node, "stages", MaxStages)
		if err != nil {
			return Snapshot{}, err
		}
	}
	jobNode, ok := fields["jobs"]
	if !ok {
		return Snapshot{}, fail("jobs", doc.Line, "required", "Add at least one job.")
	}
	exprInputs := map[string]exprValue{}
	for name, value := range values {
		exprInputs[name] = value
	}
	jobs, err := decodeV3Jobs(jobNode.node, stages, inherited, components, opts, exprInputs)
	if err != nil {
		return Snapshot{}, err
	}
	if len(stages) == 0 {
		stages = []string{"main"}
		for _, job := range jobs {
			job.stage = "main"
		}
	}
	if err := expandDrafts(jobs); err != nil {
		return Snapshot{}, err
	}
	if len(jobs) > MaxJobs {
		return Snapshot{}, fail("jobs", jobNode.line, "limit", "Too many jobs.")
	}
	for _, job := range jobs {
		if err := specialize(job, exprEnv{inputs: exprInputs, matrix: job.matrix}); err != nil {
			return Snapshot{}, err
		}
		if err := checkStepTree(job.steps, map[string]OutputDecl{}, "jobs."+job.name); err != nil {
			return Snapshot{}, err
		}
		if err := countPlan(job); err != nil {
			return Snapshot{}, err
		}
	}
	if err := bindNeeds(jobs, stages); err != nil {
		return Snapshot{}, err
	}
	for _, job := range jobs {
		if err := validateApprovedPlan(job, jobs); err != nil {
			return Snapshot{}, err
		}
		if err := validatePrivateData(job, jobs); err != nil {
			return Snapshot{}, err
		}
		if err := validateProjectStorage(job); err != nil {
			return Snapshot{}, err
		}
		if err := validateJobBindings(job, job.steps, jobs); err != nil {
			return Snapshot{}, err
		}
	}
	raw := map[string]*rawJob{}
	for name, job := range jobs {
		needs := make([]string, len(job.needs))
		for i, need := range job.needs {
			needs[i] = need.job
		}
		raw[name] = &rawJob{name: name, needs: needs, line: job.line}
	}
	if cycle := findCycle(raw); len(cycle) > 0 {
		return Snapshot{}, fail("jobs", jobNode.line, "cycle", "The job graph contains a cycle: "+strings.Join(cycle, " -> ")+".")
	}
	snapshot.Warnings = append(snapshot.Warnings, draftWarnings(jobs)...)
	snapshot.Warnings = append(snapshot.Warnings, pushWarnings(jobs, triggers)...)
	snapshot.Stages = stages
	snapshot.Jobs = orderDrafts(jobs, stages)
	for _, job := range snapshot.Jobs {
		for _, filename := range job.Artifacts {
			if PrivateArtifactPath(job, filename) {
				return Snapshot{}, fail("jobs."+job.Name+".artifacts.paths", jobs[job.Name].line,
					"private_artifact", "State and saved plans must remain in the job workspace.")
			}
		}
	}
	if snapshot.Warnings == nil {
		snapshot.Warnings = []Warning{}
	}
	encoded, err := json.Marshal(snapshot.Jobs)
	if err != nil {
		return Snapshot{}, err
	}
	if len(encoded) > maxPlanBytes {
		return Snapshot{}, fail("jobs", jobNode.line, "limit", "The expanded plan is larger than 512 KiB.")
	}
	snapshot.Digest = digestV3(source, snapshot)
	return snapshot, nil
}

func digestV3(source []byte, snapshot Snapshot) string {
	payload, _ := json.Marshal(struct {
		CompilerVersion string          `json:"compiler_version"`
		ID              string          `json:"id,omitempty"`
		Name            string          `json:"name"`
		Stages          []string        `json:"stages"`
		Jobs            []Job           `json:"jobs"`
		Warnings        []Warning       `json:"warnings"`
		ManualOnly      bool            `json:"manual_only,omitempty"`
		Triggers        *Triggers       `json:"triggers,omitempty"`
		Inputs          []ResolvedInput `json:"inputs,omitempty"`
	}{
		snapshot.CompilerVersion, snapshot.ID, snapshot.Name, snapshot.Stages, snapshot.Jobs,
		snapshot.Warnings, snapshot.ManualOnly, snapshot.Triggers, snapshot.Inputs,
	})
	sum := sha256.New()
	sum.Write([]byte(version3))
	sum.Write([]byte{0})
	sum.Write(source)
	sum.Write([]byte{0})
	sum.Write(payload)
	return hex.EncodeToString(sum.Sum(nil))
}

type v3defaults struct {
	image    string
	timeout  time.Duration
	setTime  bool
	tags     []string
	env      map[string]string
	shell    string
	workdir  string
	before   hookSpec
	after    hookSpec
	finally  hookSpec
	finallyT time.Duration
}

func decodeV3Defaults(item pair, components map[string]*v3component, opts CompileOptions) (v3defaults, error) {
	out := v3defaults{shell: "sh", finallyT: defaultFinallyTimeout}
	if item.node == nil {
		return out, nil
	}
	pairs, err := mapping(item.node, "defaults")
	if err != nil {
		return v3defaults{}, err
	}
	if err := rejectKeys(pairs, "defaults", map[string]struct{}{
		"image": {}, "timeout": {}, "runner": {}, "env": {}, "before": {}, "after": {}, "finally": {}, "workdir": {}, "shell": {},
	}, nil); err != nil {
		return v3defaults{}, err
	}
	fields := index(pairs)
	if image, ok := fields["image"]; ok {
		out.image, err = boundedString(image.node, "defaults.image", 200)
		if err != nil {
			return v3defaults{}, err
		}
	}
	if timeout, ok := fields["timeout"]; ok {
		out.timeout, err = timeoutValue(timeout.node, "defaults.timeout")
		if err != nil {
			return v3defaults{}, err
		}
		out.setTime = true
	}
	if runner, ok := fields["runner"]; ok {
		out.tags, err = decodeRunnerTags(runner.node, "defaults.runner")
		if err != nil {
			return v3defaults{}, err
		}
	}
	if env, ok := fields["env"]; ok {
		out.env, err = decodeEnv(env.node, "defaults.env", nil)
		if err != nil {
			return v3defaults{}, err
		}
	}
	if shell, ok := fields["shell"]; ok {
		out.shell, err = shellValue(shell.node, "defaults.shell")
		if err != nil {
			return v3defaults{}, err
		}
	}
	if work, ok := fields["workdir"]; ok {
		out.workdir, err = workspaceRel(work.node, "defaults.workdir")
		if err != nil {
			return v3defaults{}, err
		}
	}
	for _, name := range []string{"before", "after", "finally"} {
		if hook, ok := fields[name]; ok {
			decoded, err := decodeHook(hook.node, "defaults."+name, components, opts, "local", 1)
			if err != nil {
				return v3defaults{}, err
			}
			switch name {
			case "before":
				out.before = decoded
			case "after":
				out.after = decoded
			default:
				out.finally = decoded
			}
		}
	}
	return out, nil
}

func decodeV3Jobs(node *yaml.Node, stages []string, inherited v3defaults, components map[string]*v3component, opts CompileOptions, inputs map[string]exprValue) (map[string]*draft, error) {
	pairs, err := mapping(node, "jobs")
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, fail("jobs", node.Line, "required", "Add at least one job.")
	}
	jobs := map[string]*draft{}
	for _, item := range pairs {
		if !namePattern.MatchString(item.key) {
			return nil, fail("jobs."+item.key, item.line, "invalid", "Job ids use lowercase letters, digits, and hyphens.")
		}
		job, err := decodeV3Job(item.key, item.node, stages, inherited, components, opts, inputs)
		if err != nil {
			return nil, err
		}
		jobs[item.key] = job
	}
	return jobs, nil
}

func decodeV3Job(name string, node *yaml.Node, stages []string, inherited v3defaults, components map[string]*v3component, opts CompileOptions, inputs map[string]exprValue) (*draft, error) {
	pairs, err := mapping(node, "jobs."+name)
	if err != nil {
		return nil, err
	}
	path := "jobs." + name
	if err := rejectKeys(pairs, path, map[string]struct{}{
		"name": {}, "description": {}, "stage": {}, "image": {}, "runner": {}, "timeout": {}, "needs": {},
		"manual": {}, "allow_failure": {}, "env": {}, "steps": {}, "before": {}, "after": {}, "finally": {},
		"artifacts": {}, "dotenv": {}, "matrix": {}, "group": {}, "if": {}, "shell": {}, "workdir": {}, "outputs": {}, "secrets": {},
		"environment": {}, "concurrency": {}, "services": {}, "network": {}, "changes": {}, "state": {}, "data": {}, "approval": {}, "storage": {},
	}, map[string]string{
		"run":   "Put the command in steps as a run step. A job does not have a second command form.",
		"cache": "Cache restore is not available in this build.",
		"retry": "Retry belongs on a step, and only when the module is safe to repeat.",
	}); err != nil {
		return nil, err
	}
	fields := index(pairs)
	job := &draft{
		name: name, line: node.Line, language: "3", tags: append([]string{}, inherited.tags...),
		timeout: inherited.timeout, env: cloneEnv(inherited.env), shell: inherited.shell, workdir: inherited.workdir,
		finallyTimeout: inherited.finallyT, image: inherited.image,
	}
	if item, ok := fields["secrets"]; ok {
		names, err := decodeSecretNames(item.node, path+".secrets")
		if err != nil {
			return nil, err
		}
		job.secretScope = &names
	}
	if !inherited.setTime && job.timeout == 0 {
		job.timeout = DefaultTimeout
	}
	if item, ok := fields["name"]; ok {
		job.display, err = boundedString(item.node, path+".name", 80)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["description"]; ok {
		job.description, err = boundedString(item.node, path+".description", 200)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["stage"]; ok {
		job.stage, err = ident(item.node, path+".stage")
		if err != nil {
			return nil, err
		}
	} else if len(stages) > 0 {
		job.stage = stages[0]
	} else {
		job.stage = "main"
	}
	if len(stages) > 0 && !containsStage(stages, job.stage) {
		return nil, fail(path+".stage", node.Line, "unknown", "The stage is not listed.")
	}
	if item, ok := fields["image"]; ok {
		job.image, err = boundedString(item.node, path+".image", 200)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["runner"]; ok {
		job.tags, job.runnerProtection, err = decodeV3Runner(item.node, path+".runner")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["timeout"]; ok {
		job.timeout, err = timeoutValue(item.node, path+".timeout")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["shell"]; ok {
		job.shell, err = shellValue(item.node, path+".shell")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["workdir"]; ok {
		job.workdir, err = workspaceRel(item.node, path+".workdir")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["env"]; ok {
		overlay, err := decodeEnv(item.node, path+".env", nil)
		if err != nil {
			return nil, err
		}
		if job.env == nil {
			job.env = map[string]string{}
		}
		for key, value := range overlay {
			job.env[key] = value
		}
	}
	if item, ok := fields["needs"]; ok {
		job.needs, err = decodeNeedRefs(item.node, path+".needs")
		if err != nil {
			return nil, err
		}
		job.needsSet = true
	}
	if item, ok := fields["manual"]; ok {
		job.manual, job.blocking, job.confirmation, err = decodeManual(item.node, path+".manual")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["allow_failure"]; ok {
		job.allowFailure, err = boolValue(item.node, path+".allow_failure")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["if"]; ok {
		job.ifExpr, err = boundedString(item.node, path+".if", 1024)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["artifacts"]; ok {
		job.artifacts, err = decodeArtifacts(item.node, path+".artifacts")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["dotenv"]; ok {
		job.dotenv, err = decodeDotenv(item.node, path+".dotenv")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["matrix"]; ok {
		job.spec, err = decodeMatrixSpec(item.node, path+".matrix", false)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["group"]; ok {
		job.group, err = ident(item.node, path+".group")
		if err != nil {
			return nil, err
		}
	}
	before := inherited.before
	after := inherited.after
	finally := inherited.finally
	if item, ok := fields["before"]; ok {
		before, err = decodeHook(item.node, path+".before", components, opts, "local", 1)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["after"]; ok {
		after, err = decodeHook(item.node, path+".after", components, opts, "local", 1)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["finally"]; ok {
		finally, err = decodeHook(item.node, path+".finally", components, opts, "local", 1)
		if err != nil {
			return nil, err
		}
	}
	var main []Step
	if item, ok := fields["steps"]; ok {
		main, err = decodeStepList(item.node, path+".steps", components, opts, "local", 1, nil)
		if err != nil {
			return nil, err
		}
	}
	if len(main) == 0 && len(mergeHook(hookSpec{}, before)) == 0 {
		return nil, fail(path+".steps", node.Line, "required", "Add at least one step.")
	}
	job.steps = append(tagPhase(mergeHook(inherited.before, before), "before"), tagPhase(main, "main")...)
	job.steps = append(job.steps, tagPhase(mergeHook(inherited.after, after), "after")...)
	job.steps = append(job.steps, tagPhase(mergeHook(inherited.finally, finally), "finally")...)
	seq := 0
	if err := assignIDs(job.steps, "", "local", &seq, 1); err != nil {
		return nil, err
	}
	if item, ok := fields["outputs"]; ok {
		job.outputs, err = decodeJobOutputs(item.node, path+".outputs", job.steps)
		if err != nil {
			return nil, err
		}
	}
	caps := map[string]struct{}{}
	collectCapabilities(job.steps, "local", caps)
	names := make([]string, 0, len(caps))
	for cap := range caps {
		names = append(names, cap)
	}
	sortStrings(names)
	job.capabilities = names
	for _, cap := range names {
		if cap == "docker-socket" {
			job.tags = appendTag(job.tags, "docker-socket")
		}
	}
	_ = inputs
	if err := applyDeployment(job, fields, path); err != nil {
		return nil, err
	}
	if item, ok := fields["storage"]; ok {
		if err := decodeProjectStorage(job, item.node, path+".storage"); err != nil {
			return nil, err
		}
	}
	if item, ok := fields["approval"]; ok {
		job.approvedPlan, err = decodeApprovedPlan(item.node, path+".approval")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["data"]; ok {
		if err := decodePrivateData(job, item.node, path+".data"); err != nil {
			return nil, err
		}
	}
	if item, ok := fields["state"]; ok {
		job.managedState, err = decodeManagedState(item.node, path+".state")
		if err != nil {
			return nil, err
		}
		if job.runnerProtection == "ordinary" {
			return nil, fail(path+".runner.protection", item.line, "invalid", "Managed state requires a protected runner.")
		}
	}
	if job.secretScope == nil && (hasShellSecrets(job.steps) || job.managedState != "") {
		names := []string{}
		job.secretScope = &names
	}
	return job, nil
}

func decodeV3Runner(node *yaml.Node, path string) ([]string, string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, "", err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"tags": {}, "protection": {}}, nil); err != nil {
		return nil, "", err
	}
	fields := index(pairs)
	var tags []string
	if item, ok := fields["tags"]; ok {
		tags, err = decodeTagValues(item.node, path+".tags")
		if err != nil {
			return nil, "", err
		}
	}
	var protection string
	if item, ok := fields["protection"]; ok {
		protection, err = boundedString(item.node, path+".protection", 12)
		if err != nil {
			return nil, "", err
		}
		if protection != "ordinary" && protection != "protected" {
			return nil, "", fail(path+".protection", item.line, "invalid", "Choose ordinary or protected.")
		}
	}
	return tags, protection, nil
}

func mergeHook(parent, child hookSpec) []Step {
	if !child.set {
		return append([]Step{}, parent.steps...)
	}
	if child.inherit {
		return append(append([]Step{}, parent.steps...), child.steps...)
	}
	return append([]Step{}, child.steps...)
}

func tagPhase(steps []Step, phase string) []Step {
	out := cloneSteps(steps)
	for i := range out {
		if out[i].Phase == "" {
			out[i].Phase = phase
		}
	}
	return out
}

func decodeHook(node *yaml.Node, path string, components map[string]*v3component, opts CompileOptions, kind string, depth int) (hookSpec, error) {
	node = resolve(node)
	if node.Kind == yaml.SequenceNode {
		steps, err := decodeStepList(node, path, components, opts, kind, depth, nil)
		if err != nil {
			return hookSpec{}, err
		}
		return hookSpec{set: true, steps: steps}, nil
	}
	pairs, err := mapping(node, path)
	if err != nil {
		return hookSpec{}, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"inherit": {}, "steps": {}}, nil); err != nil {
		return hookSpec{}, err
	}
	fields := index(pairs)
	inherit := false
	if item, ok := fields["inherit"]; ok {
		inherit, err = boolValue(item.node, path+".inherit")
		if err != nil {
			return hookSpec{}, err
		}
	}
	var steps []Step
	if item, ok := fields["steps"]; ok {
		steps, err = decodeStepList(item.node, path+".steps", components, opts, kind, depth, nil)
		if err != nil {
			return hookSpec{}, err
		}
	}
	return hookSpec{set: true, inherit: inherit, steps: steps}, nil
}
