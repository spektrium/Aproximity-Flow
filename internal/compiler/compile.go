// Package compiler turns project YAML into an immutable pipeline snapshot.
// It does not schedule work or evaluate rules.
package compiler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	// Version is stored with every snapshot.
	Version        = "1"
	MaxSource      = 256 * 1024
	MaxDepth       = 16
	MaxAliases     = 8
	MaxStages      = 20
	MaxJobs        = 160
	MaxSteps       = 50
	MaxNeeds       = 30
	MaxTags        = 10
	MaxPaths       = 20
	MaxMatrix      = 128
	MaxRunBytes    = 16 * 1024
	DefaultTimeout = time.Hour
	MaxTimeout     = 24 * time.Hour
	MinTimeout     = time.Second
)

var (
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	tagPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// Snapshot is the compiled document. Callers treat it as immutable.
type Snapshot struct {
	CompilerVersion string          `json:"compiler_version"`
	ID              string          `json:"id,omitempty"`
	Name            string          `json:"name"`
	Stages          []string        `json:"stages"`
	Jobs            []Job           `json:"jobs"`
	Warnings        []Warning       `json:"warnings"`
	Digest          string          `json:"digest"`
	ManualOnly      bool            `json:"manual_only,omitempty"`
	Triggers        *Triggers       `json:"triggers,omitempty"`
	Inputs          []ResolvedInput `json:"inputs,omitempty"`
}

// JobOutput is one value a version 3 job exports to jobs that need it.
// The plan stores the source step, not the runtime value.
type JobOutput struct {
	Name       string `json:"name"`
	FromStep   string `json:"from_step"`
	FromOutput string `json:"from_output"`
	Type       string `json:"type"`
	Sensitive  bool   `json:"sensitive,omitempty"`
}

// SecretRef names a project secret a step may read. The value is not stored.
type SecretRef struct {
	Name  string `json:"name"`
	Input string `json:"input,omitempty"`
}

// Binding is a runtime environment value taken from an earlier output.
type Binding struct {
	Name   string `json:"name"`
	Step   string `json:"step,omitempty"`
	Output string `json:"output,omitempty"`
	Job    string `json:"job,omitempty"`
}

// OutputDecl is the schema of one step output.
type OutputDecl struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Sensitive bool   `json:"sensitive,omitempty"`
}

// Retry is an explicit execution retry. It is rejected for side-effecting modules.
type Retry struct {
	Attempts     int `json:"attempts"`
	DelaySeconds int `json:"delay_seconds,omitempty"`
}

// Job is one isolated container in the DAG.
type Job struct {
	StoragePublish        []StorageBinding     `json:"storage_publish,omitempty"`
	StorageConsume        []StorageBinding     `json:"storage_consume,omitempty"`
	ApprovedPlan          *ApprovedPlan        `json:"approved_plan,omitempty"`
	PlanProducer          bool                 `json:"plan_producer,omitempty"`
	DataPublish           []PrivatePublication `json:"data_publish,omitempty"`
	DataConsume           []PrivateConsumption `json:"data_consume,omitempty"`
	RunnerProtection      string               `json:"runner_protection,omitempty"`
	UsesJobOutputs        bool                 `json:"uses_job_outputs,omitempty"`
	ManagedState          string               `json:"managed_state,omitempty"`
	SecretScope           *[]string            `json:"secret_scope,omitempty"`
	Name                  string               `json:"name"`
	Stage                 string               `json:"stage"`
	Image                 string               `json:"image"`
	Tags                  []string             `json:"tags"`
	TimeoutSeconds        int                  `json:"timeout_seconds"`
	Needs                 []string             `json:"needs"`
	OptionalNeeds         []string             `json:"optional_needs,omitempty"`
	Manual                bool                 `json:"manual"`
	Optional              bool                 `json:"optional"`
	AllowFailure          bool                 `json:"allow_failure"`
	Steps                 []Step               `json:"steps"`
	Artifacts             []string             `json:"artifacts"`
	Dotenv                []string             `json:"dotenv,omitempty"`
	Display               string               `json:"display_name,omitempty"`
	Description           string               `json:"description,omitempty"`
	Confirmation          string               `json:"confirmation,omitempty"`
	Skip                  bool                 `json:"skip,omitempty"`
	SkipReason            string               `json:"skip_reason,omitempty"`
	IfExpr                string               `json:"if,omitempty"`
	IfRuntime             bool                 `json:"if_runtime,omitempty"`
	Language              string               `json:"language,omitempty"`
	Env                   map[string]string    `json:"env,omitempty"`
	Shell                 string               `json:"shell,omitempty"`
	Workdir               string               `json:"workdir,omitempty"`
	FinallyTimeoutSeconds int                  `json:"finally_timeout_seconds,omitempty"`
	Outputs               []JobOutput          `json:"outputs,omitempty"`
	Capabilities          []string             `json:"capabilities,omitempty"`
	Environment           string               `json:"environment,omitempty"`
	Concurrency           string               `json:"concurrency,omitempty"`
	Network               string               `json:"network,omitempty"`
	Services              []Service            `json:"services,omitempty"`
	Changes               *PathFilter          `json:"changes,omitempty"`
	Group                 string               `json:"group,omitempty"`
	LogicalName           string               `json:"logical_name,omitempty"`
	InstanceKey           string               `json:"instance_key,omitempty"`
	Matrix                map[string]string    `json:"matrix,omitempty"`
}

// Service is one container started for a single job attempt.
// Secret values are not stored. Secrets names a project or environment secret.
type Service struct {
	Name           string            `json:"name"`
	Image          string            `json:"image"`
	Env            map[string]string `json:"env,omitempty"`
	Secrets        []string          `json:"secrets,omitempty"`
	Command        []string          `json:"command,omitempty"`
	Entrypoint     []string          `json:"entrypoint,omitempty"`
	HealthCommand  []string          `json:"health_command,omitempty"`
	StartupTimeout int               `json:"startup_timeout_seconds,omitempty"`
	CPUs           string            `json:"cpus,omitempty"`
	Memory         string            `json:"memory,omitempty"`
	Pids           int               `json:"pids,omitempty"`
	Aliases        []string          `json:"aliases,omitempty"`
}

// Step is one command inside a job. Steps share that job's container.
// Version 1 runs every step in one shell. Env is set by the runner and is not
// concatenated into Run.
type Step struct {
	ShellSecrets    []string          `json:"shell_secrets,omitempty"`
	Name            string            `json:"name"`
	Run             string            `json:"run"`
	ID              string            `json:"id,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
	Phase           string            `json:"phase,omitempty"`
	Action          string            `json:"action,omitempty"`
	Uses            string            `json:"uses,omitempty"`
	ModuleVersion   string            `json:"module_version,omitempty"`
	ModuleDigest    string            `json:"module_digest,omitempty"`
	With            map[string]any    `json:"with,omitempty"`
	SecretRefs      []SecretRef       `json:"secret_refs,omitempty"`
	Workdir         string            `json:"workdir,omitempty"`
	StepTimeout     int               `json:"step_timeout_seconds,omitempty"`
	IfExpr          string            `json:"if,omitempty"`
	IfRuntime       bool              `json:"if_runtime,omitempty"`
	ContinueOnError bool              `json:"continue_on_error,omitempty"`
	Retry           *Retry            `json:"retry,omitempty"`
	OutputDecls     []OutputDecl      `json:"output_decls,omitempty"`
	Bindings        []Binding         `json:"bindings,omitempty"`
	ParentID        string            `json:"parent_id,omitempty"`
	ExecutionID     string            `json:"execution_id,omitempty"`
	Context         string            `json:"context,omitempty"`
	SideEffect      string            `json:"side_effect,omitempty"`
	RetrySafe       bool              `json:"retry_safe,omitempty"`
	Children        []Step            `json:"children,omitempty"`
	Shell           string            `json:"shell,omitempty"`
	Line            int               `json:"line,omitempty"`
	File            string            `json:"file,omitempty"`
	Skip            bool              `json:"skip,omitempty"`
	Capabilities    []string          `json:"capabilities,omitempty"`
}

// Warning is a non-fatal compiler finding.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Job     string `json:"job,omitempty"`
}

// Failure is one schema or graph error.
type Failure struct {
	Field      string `json:"field"`
	File       string `json:"file,omitempty"`
	Line       int    `json:"line,omitempty"`
	Column     int    `json:"column,omitempty"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Invalid is a set of compiler failures.
type Invalid struct {
	Failures []Failure
}

func (e *Invalid) Error() string { return "invalid pipeline" }

// Compile parses source and returns a snapshot. The digest covers the source bytes and the graph.
func Compile(source []byte) (Snapshot, error) {
	return compile(source, nil, nil)
}

// CompileWith parses source and pins included snapshots by their digest.
func CompileWith(source []byte, templates map[string][]byte) (Snapshot, error) {
	return compile(source, templates, nil)
}

// CompileResolved compiles a version 2 document with run inputs. An empty map uses defaults.
func CompileResolved(source []byte, inputs map[string]json.RawMessage) (Snapshot, error) {
	return compile(source, nil, inputs)
}

func compile(source []byte, templates map[string][]byte, inputs map[string]json.RawMessage) (Snapshot, error) {
	if len(source) == 0 {
		return Snapshot{}, &Invalid{Failures: []Failure{{Field: "source", Code: "required", Message: "Enter a pipeline document."}}}
	}
	if len(source) > MaxSource {
		return Snapshot{}, &Invalid{Failures: []Failure{{Field: "source", Code: "too_large", Message: "The pipeline document is larger than 256 KiB."}}}
	}
	var root yaml.Node
	if err := yaml.Unmarshal(source, &root); err != nil {
		return Snapshot{}, &Invalid{Failures: []Failure{{Field: "source", Code: "yaml", Message: "The document is not valid YAML."}}}
	}
	aliases := 0
	if err := walkShape(&root, 0, &aliases, map[*yaml.Node]struct{}{}); err != nil {
		return Snapshot{}, err
	}
	doc, err := document(&root)
	if err != nil {
		return Snapshot{}, err
	}
	version, err := readVersion(doc)
	if err != nil {
		return Snapshot{}, err
	}
	if version == 2 {
		return compileV2(doc, source, inputs)
	}
	if version == 3 {
		return compileV3(doc, source, CompileOptions{Inputs: inputs})
	}
	if len(inputs) > 0 {
		return Snapshot{}, fail("inputs", doc.Line, "invalid", "Inputs are available on pipeline version 2.")
	}
	snapshot, err := decode(doc, templates)
	if err != nil {
		return Snapshot{}, err
	}
	payload, err := json.Marshal(struct {
		CompilerVersion string    `json:"compiler_version"`
		Name            string    `json:"name"`
		Stages          []string  `json:"stages"`
		Jobs            []Job     `json:"jobs"`
		Warnings        []Warning `json:"warnings"`
	}{snapshot.CompilerVersion, snapshot.Name, snapshot.Stages, snapshot.Jobs, snapshot.Warnings})
	if err != nil {
		return Snapshot{}, err
	}
	sum := sha256.New()
	sum.Write([]byte(Version))
	sum.Write([]byte{0})
	sum.Write(source)
	sum.Write([]byte{0})
	sum.Write(payload)
	snapshot.Digest = hex.EncodeToString(sum.Sum(nil))
	return snapshot, nil
}

func walkShape(node *yaml.Node, depth int, aliases *int, stack map[*yaml.Node]struct{}) error {
	if node == nil {
		return nil
	}
	if depth > MaxDepth {
		return &Invalid{Failures: []Failure{{Field: "source", Line: node.Line, Code: "too_deep", Message: "The document is nested too deeply."}}}
	}
	if err := allowedTag(node); err != nil {
		return err
	}
	if node.Kind == yaml.AliasNode {
		*aliases++
		if *aliases > MaxAliases {
			return &Invalid{Failures: []Failure{{Field: "source", Line: node.Line, Code: "too_many_aliases", Message: "The document uses more aliases than this version allows."}}}
		}
		if node.Alias == nil {
			return &Invalid{Failures: []Failure{{Field: "source", Line: node.Line, Code: "alias", Message: "An alias does not point at a node."}}}
		}
		if _, ok := stack[node.Alias]; ok {
			return &Invalid{Failures: []Failure{{Field: "source", Line: node.Line, Code: "alias", Message: "An alias cycle is not allowed."}}}
		}
		stack[node.Alias] = struct{}{}
		err := walkShape(node.Alias, depth+1, aliases, stack)
		delete(stack, node.Alias)
		return err
	}
	for _, child := range node.Content {
		if err := walkShape(child, depth+1, aliases, stack); err != nil {
			return err
		}
	}
	return nil
}

func document(root *yaml.Node) (*yaml.Node, error) {
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 {
		return nil, fail("source", root.Line, "yaml", "The document must contain one pipeline mapping.")
	}
	node := resolve(root.Content[0])
	if node.Kind != yaml.MappingNode {
		return nil, fail("source", node.Line, "yaml", "The document must contain one pipeline mapping.")
	}
	return node, nil
}

func decode(node *yaml.Node, templates map[string][]byte) (Snapshot, error) {
	pairs, err := mapping(node, "source")
	if err != nil {
		return Snapshot{}, err
	}
	fields := index(pairs)
	if err := unknown(pairs, "source", map[string]struct{}{
		"version": {}, "name": {}, "stages": {}, "jobs": {}, "defaults": {}, "include": {},
	}); err != nil {
		return Snapshot{}, err
	}
	version, ok := fields["version"]
	if !ok {
		return Snapshot{}, fail("version", node.Line, "required", "Set version to 1.")
	}
	if err := exactInt(version.node, "version", 1, "version must be 1."); err != nil {
		return Snapshot{}, err
	}
	name := ""
	if item, ok := fields["name"]; ok {
		name, err = boundedString(item.node, "name", 80)
		if err != nil {
			return Snapshot{}, err
		}
	}
	var inherited defaults
	if item, ok := fields["defaults"]; ok {
		inherited, err = decodeDefaults(item.node)
		if err != nil {
			return Snapshot{}, err
		}
	}
	stageNode, ok := fields["stages"]
	if !ok {
		return Snapshot{}, fail("stages", node.Line, "required", "List at least one stage.")
	}
	stages, err := decodeNames(stageNode.node, "stages", MaxStages)
	if err != nil {
		return Snapshot{}, err
	}
	if len(stages) == 0 {
		return Snapshot{}, fail("stages", stageNode.node.Line, "required", "List at least one stage.")
	}
	included, stages, err := includedJobs(fields["include"], stages, templates)
	if err != nil {
		return Snapshot{}, err
	}
	jobNode, ok := fields["jobs"]
	if !ok {
		return Snapshot{}, fail("jobs", node.Line, "required", "Add at least one job.")
	}
	jobs, err := decodeJobs(jobNode.node, stages, inherited)
	if err != nil {
		return Snapshot{}, err
	}
	if len(jobs)+len(included) > MaxJobs {
		return Snapshot{}, fail("jobs", jobNode.line, "limit", fmt.Sprintf("A pipeline can have at most %d jobs including pinned snapshots.", MaxJobs))
	}
	for name, job := range included {
		if _, exists := jobs[name]; exists {
			return Snapshot{}, fail("jobs."+name, job.line, "duplicate", "An included job uses the same name.")
		}
		jobs[name] = job
	}
	if err := requireStages(jobs, stages, jobNode.node.Line); err != nil {
		return Snapshot{}, err
	}
	if err := resolveNeeds(jobs, stages); err != nil {
		return Snapshot{}, err
	}
	if cycle := findCycle(jobs); len(cycle) > 0 {
		return Snapshot{}, fail("jobs", jobNode.node.Line, "cycle", "The job graph contains a cycle: "+strings.Join(cycle, " -> ")+".")
	}
	warnings := allowFailureWarnings(jobs)
	ordered := orderJobs(jobs, stages)
	for _, job := range ordered {
		for _, artifact := range job.Artifacts {
			if strings.Contains(artifact, "${{") {
				return Snapshot{}, fail("jobs."+job.Name+".artifacts", 0, "expression", "Version 1 does not interpolate paths.")
			}
		}
	}
	return Snapshot{
		CompilerVersion: Version,
		Name:            name,
		Stages:          stages,
		Jobs:            ordered,
		Warnings:        warnings,
	}, nil
}

type defaults struct {
	image   string
	timeout time.Duration
	tags    []string
	setTime bool
}

type rawJob struct {
	name         string
	stage        string
	image        string
	tags         []string
	timeout      time.Duration
	needs        []string
	needsSet     bool
	manual       bool
	optional     bool
	allowFailure bool
	steps        []Step
	artifacts    []string
	group        string
	spec         matrixSpec
	logicalName  string
	instanceKey  string
	matrixValues map[string]string
	line         int
}

type axis struct {
	key    string
	values []string
	line   int
}

func decodeDefaults(node *yaml.Node) (defaults, error) {
	pairs, err := mapping(node, "defaults")
	if err != nil {
		return defaults{}, err
	}
	if err := unknown(pairs, "defaults", map[string]struct{}{"image": {}, "timeout": {}, "tags": {}}); err != nil {
		return defaults{}, err
	}
	fields := index(pairs)
	var out defaults
	if item, ok := fields["image"]; ok {
		out.image, err = imageValue(item.node, "defaults.image")
		if err != nil {
			return defaults{}, err
		}
	}
	if item, ok := fields["timeout"]; ok {
		out.timeout, err = timeoutValue(item.node, "defaults.timeout")
		if err != nil {
			return defaults{}, err
		}
		out.setTime = true
	}
	if item, ok := fields["tags"]; ok {
		out.tags, err = decodeTags(item.node, "defaults.tags")
		if err != nil {
			return defaults{}, err
		}
	}
	return out, nil
}

func decodeJobs(node *yaml.Node, stages []string, inherited defaults) (map[string]*rawJob, error) {
	pairs, err := mapping(node, "jobs")
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, fail("jobs", node.Line, "required", "Add at least one job.")
	}
	if len(pairs) > MaxJobs {
		return nil, fail("jobs", node.Line, "limit", "Too many jobs.")
	}
	stageIndex := map[string]struct{}{}
	for _, stage := range stages {
		stageIndex[stage] = struct{}{}
	}
	jobs := map[string]*rawJob{}
	for _, pair := range pairs {
		if !namePattern.MatchString(pair.key) {
			return nil, fail("jobs."+pair.key, pair.line, "invalid", "Job names start with a letter and then use letters, digits, or hyphens.")
		}
		job, err := decodeJob(pair.key, pair.node, stageIndex, inherited)
		if err != nil {
			return nil, err
		}
		jobs[pair.key] = job
	}
	if err := expandMatrix(jobs); err != nil {
		return nil, err
	}
	if len(jobs) > MaxJobs {
		return nil, fail("jobs", node.Line, "limit", "Too many jobs.")
	}
	return jobs, nil
}

func expandMatrix(jobs map[string]*rawJob) error {
	type expansion struct {
		from  string
		names []string
	}
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sortStrings(names)
	var expansions []expansion
	for _, name := range names {
		job := jobs[name]
		if len(job.spec.axes) == 0 {
			continue
		}
		combos, err := job.spec.combinations("jobs." + name + ".matrix")
		if err != nil {
			return err
		}
		if len(jobs)-1+len(combos) > MaxJobs {
			return fail("jobs."+name+".matrix", job.spec.line, "limit", fmt.Sprintf("A pipeline can have at most %d jobs after expansion.", MaxJobs))
		}
		expanded := make([]string, 0, len(combos))
		for _, combo := range combos {
			key := instanceKey(job.spec.axes, combo)
			id := name + "-" + key
			if !namePattern.MatchString(id) {
				return fail("jobs."+name+".matrix", job.line, "invalid", "The expanded job name is too long.")
			}
			if _, exists := jobs[id]; exists {
				return fail("jobs."+id, job.line, "duplicate", "The expanded job name is already used.")
			}
			clone := *job
			clone.spec = matrixSpec{}
			clone.logicalName = name
			clone.instanceKey = key
			clone.matrixValues = combo
			clone.needs = append([]string{}, job.needs...)
			clone.tags = append([]string{}, job.tags...)
			clone.steps = cloneMatrixSteps(job.steps, combo)
			clone.artifacts = append([]string{}, job.artifacts...)
			jobs[id] = &clone
			expanded = append(expanded, id)
		}
		delete(jobs, name)
		expansions = append(expansions, expansion{from: name, names: expanded})
	}
	if len(expansions) == 0 {
		return nil
	}
	for _, job := range jobs {
		needs := make([]string, 0, len(job.needs))
		for _, need := range job.needs {
			replaced := false
			for _, item := range expansions {
				if item.from != need {
					continue
				}
				needs = append(needs, item.names...)
				replaced = true
			}
			if !replaced {
				needs = append(needs, need)
			}
		}
		if len(needs) > MaxJobs {
			return fail("jobs."+job.name+".needs", job.line, "limit", "This job depends on more jobs than one pipeline can contain.")
		}
		job.needs = needs
	}
	return nil
}

func includedJobs(item pair, stages []string, templates map[string][]byte) (map[string]*rawJob, []string, error) {
	if item.node == nil {
		return map[string]*rawJob{}, stages, nil
	}
	values, err := stringList(item.node, "include", 8)
	if err != nil {
		return nil, nil, err
	}
	if len(values) == 0 {
		return nil, nil, fail("include", item.line, "required", "List at least one pinned snapshot.")
	}
	merged := make([]string, 0, len(stages))
	seenStage := map[string]struct{}{}
	jobs := map[string]*rawJob{}
	seenDigest := map[string]struct{}{}
	for _, digest := range values {
		if len(digest) != 64 || strings.Trim(digest, "0123456789abcdef") != "" {
			return nil, nil, fail("include", item.line, "invalid", "Include a 64-character snapshot digest, not a branch.")
		}
		if _, ok := seenDigest[digest]; ok {
			return nil, nil, fail("include", item.line, "duplicate", "The snapshot is included twice.")
		}
		seenDigest[digest] = struct{}{}
		source, ok := templates[digest]
		if !ok {
			return nil, nil, fail("include", item.line, "unknown", "That snapshot is not in this project.")
		}
		snapshot, err := compile(source, nil, nil)
		if err != nil || snapshot.Digest != digest {
			return nil, nil, fail("include", item.line, "invalid", "The included snapshot does not match its digest.")
		}
		// A v1 job cannot represent newer deployment gates or module policies.
		if snapshot.CompilerVersion != Version {
			return nil, nil, fail("include", item.line, "version", "Version 1 can only include version 1 snapshots.")
		}
		if len(jobs)+len(snapshot.Jobs) > MaxJobs {
			return nil, nil, fail("include", item.line, "limit", "Too many included jobs.")
		}
		for _, stage := range snapshot.Stages {
			if _, ok := seenStage[stage]; ok {
				continue
			}
			seenStage[stage] = struct{}{}
			merged = append(merged, stage)
		}
		for _, job := range snapshot.Jobs {
			if _, exists := jobs[job.Name]; exists {
				return nil, nil, fail("jobs."+job.Name, item.line, "duplicate", "Included snapshots use the same job name.")
			}
			jobs[job.Name] = adopt(job)
		}
	}
	for _, stage := range stages {
		if _, ok := seenStage[stage]; ok {
			continue
		}
		seenStage[stage] = struct{}{}
		merged = append(merged, stage)
	}
	if len(merged) > MaxStages {
		return nil, nil, fail("stages", item.line, "limit", "Too many stages.")
	}
	return jobs, merged, nil
}

// IncludeDigests returns pinned snapshot digests. A branch name is rejected.
func IncludeDigests(source []byte) ([]string, error) {
	if len(source) == 0 {
		return nil, nil
	}
	var root yaml.Node
	if err := yaml.Unmarshal(source, &root); err != nil {
		return nil, nil
	}
	doc, err := document(&root)
	if err != nil {
		return nil, nil
	}
	version, err := readVersion(doc)
	if err != nil || version != 1 {
		return nil, err
	}
	pairs, err := mapping(doc, "source")
	if err != nil {
		return nil, nil
	}
	item, ok := index(pairs)["include"]
	if !ok {
		return nil, nil
	}
	values, err := stringList(item.node, "include", 8)
	if err != nil {
		return nil, err
	}
	for _, digest := range values {
		if len(digest) != 64 || strings.Trim(digest, "0123456789abcdef") != "" {
			return nil, fail("include", item.line, "invalid", "Include a 64-character snapshot digest, not a branch.")
		}
	}
	return values, nil
}

func adopt(job Job) *rawJob {
	return &rawJob{
		group: job.Group, logicalName: job.LogicalName, instanceKey: job.InstanceKey, matrixValues: job.Matrix,
		name: job.Name, stage: job.Stage, image: job.Image, tags: append([]string{}, job.Tags...),
		timeout: time.Duration(job.TimeoutSeconds) * time.Second, needs: append([]string{}, job.Needs...), needsSet: true,
		manual: job.Manual, optional: job.Optional, allowFailure: job.AllowFailure,
		steps: append([]Step{}, job.Steps...), artifacts: append([]string{}, job.Artifacts...),
	}
}

func requireStages(jobs map[string]*rawJob, stages []string, line int) error {
	used := map[string]struct{}{}
	for _, job := range jobs {
		used[job.stage] = struct{}{}
	}
	for _, stage := range stages {
		if _, ok := used[stage]; !ok {
			return fail("stages", line, "empty", "Stage "+stage+" has no jobs.")
		}
	}
	return nil
}

func decodeJob(name string, node *yaml.Node, stages map[string]struct{}, inherited defaults) (*rawJob, error) {
	path := "jobs." + name
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := unknown(pairs, path, map[string]struct{}{
		"stage": {}, "image": {}, "tags": {}, "timeout": {}, "needs": {}, "when": {}, "optional": {}, "allow_failure": {}, "steps": {}, "artifacts": {}, "matrix": {}, "group": {},
	}); err != nil {
		return nil, err
	}
	fields := index(pairs)
	stageItem, ok := fields["stage"]
	if !ok {
		return nil, fail(path+".stage", node.Line, "required", "Set the job stage.")
	}
	stage, err := ident(stageItem.node, path+".stage")
	if err != nil {
		return nil, err
	}
	if _, ok := stages[stage]; !ok {
		return nil, fail(path+".stage", stageItem.node.Line, "unknown", "Stage "+stage+" is not listed.")
	}
	image := inherited.image
	if item, ok := fields["image"]; ok {
		image, err = imageValue(item.node, path+".image")
		if err != nil {
			return nil, err
		}
	}
	if image == "" {
		return nil, fail(path+".image", node.Line, "required", "Set an image on the job or in defaults.")
	}
	tags := append([]string(nil), inherited.tags...)
	if item, ok := fields["tags"]; ok {
		tags, err = decodeTags(item.node, path+".tags")
		if err != nil {
			return nil, err
		}
	}
	timeout := inherited.timeout
	if !inherited.setTime && timeout == 0 {
		timeout = DefaultTimeout
	}
	if item, ok := fields["timeout"]; ok {
		timeout, err = timeoutValue(item.node, path+".timeout")
		if err != nil {
			return nil, err
		}
	}
	manual := false
	if item, ok := fields["when"]; ok {
		value, err := boundedString(item.node, path+".when", 16)
		if err != nil {
			return nil, err
		}
		if value != "manual" {
			return nil, fail(path+".when", item.node.Line, "invalid", "The only supported value is manual.")
		}
		manual = true
	}
	optional := false
	if item, ok := fields["optional"]; ok {
		optional, err = boolValue(item.node, path+".optional")
		if err != nil {
			return nil, err
		}
		if optional && !manual {
			return nil, fail(path+".optional", item.node.Line, "invalid", "Only a manual job can be optional.")
		}
	}
	allow := false
	if item, ok := fields["allow_failure"]; ok {
		allow, err = boolValue(item.node, path+".allow_failure")
		if err != nil {
			return nil, err
		}
	}
	var needs []string
	needsSet := false
	if item, ok := fields["needs"]; ok {
		needs, err = decodeNames(item.node, path+".needs", MaxNeeds)
		if err != nil {
			return nil, err
		}
		needsSet = true
	}
	stepNode, ok := fields["steps"]
	if !ok {
		return nil, fail(path+".steps", node.Line, "required", "Add at least one step.")
	}
	steps, err := decodeSteps(stepNode.node, path+".steps")
	if err != nil {
		return nil, err
	}
	var artifacts []string
	if item, ok := fields["artifacts"]; ok {
		artifacts, err = decodeArtifacts(item.node, path+".artifacts")
		if err != nil {
			return nil, err
		}
	}
	var spec matrixSpec
	if item, ok := fields["matrix"]; ok {
		spec, err = decodeMatrixSpec(item.node, path+".matrix", true)
		if err != nil {
			return nil, err
		}
	}
	group := ""
	if item, ok := fields["group"]; ok {
		group, err = ident(item.node, path+".group")
		if err != nil {
			return nil, err
		}
	}
	return &rawJob{
		name: name, stage: stage, image: image, tags: nonNil(tags), timeout: timeout,
		needs: nonNil(needs), needsSet: needsSet, manual: manual, optional: optional, allowFailure: allow,
		steps: steps, artifacts: nonNil(artifacts), group: group, spec: spec, line: node.Line,
	}, nil
}

func decodeSteps(node *yaml.Node, path string) ([]Step, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fail(path, node.Line, "required", "Add at least one step.")
	}
	if len(items) > MaxSteps {
		return nil, fail(path, node.Line, "limit", "Too many steps.")
	}
	steps := make([]Step, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		pairs, err := mapping(item, itemPath)
		if err != nil {
			return nil, err
		}
		if err := unknown(pairs, itemPath, map[string]struct{}{"name": {}, "run": {}}); err != nil {
			return nil, err
		}
		fields := index(pairs)
		runNode, ok := fields["run"]
		if !ok {
			return nil, fail(itemPath+".run", item.Line, "required", "Add the step command.")
		}
		run, err := boundedString(runNode.node, itemPath+".run", MaxRunBytes)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(run) == "" {
			return nil, fail(itemPath+".run", runNode.node.Line, "required", "Add the step command.")
		}
		stepName := ""
		if named, ok := fields["name"]; ok {
			stepName, err = boundedString(named.node, itemPath+".name", 80)
			if err != nil {
				return nil, err
			}
		}
		steps = append(steps, Step{Name: stepName, Run: run})
	}
	return steps, nil
}

func decodeArtifacts(node *yaml.Node, path string) ([]string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := unknown(pairs, path, map[string]struct{}{"paths": {}}); err != nil {
		return nil, err
	}
	fields := index(pairs)
	item, ok := fields["paths"]
	if !ok {
		return nil, fail(path+".paths", node.Line, "required", "List artifact paths.")
	}
	values, err := stringList(item.node, path+".paths", MaxPaths)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fail(path+".paths", item.node.Line, "required", "List artifact paths.")
	}
	seen := map[string]struct{}{}
	for _, value := range values {
		if PrivateArtifactPath(Job{}, value) {
			return nil, fail(path+".paths", item.node.Line, "private_artifact", "State and saved plans must remain in the job workspace.")
		}
		if strings.Contains(value, "${{") {
			if !templatePath(value) {
				return nil, fail(path+".paths", item.node.Line, "invalid", "Artifact paths stay inside the workspace.")
			}
		} else if !validArtifact(value) {
			return nil, fail(path+".paths", item.node.Line, "invalid", "Artifact paths stay inside the workspace.")
		}
		if _, ok := seen[value]; ok {
			return nil, fail(path+".paths", item.node.Line, "duplicate", "Artifact paths are duplicated.")
		}
		seen[value] = struct{}{}
	}
	return values, nil
}

func templatePath(path string) bool {
	if path == "" || strings.Contains(path, "\\") || strings.Contains(path, "\x00") || strings.HasPrefix(path, "/") || len(path) > 256 {
		return false
	}
	return utf8.ValidString(path)
}

func validArtifact(path string) bool {
	if path == "" || strings.Contains(path, "\\") || strings.Contains(path, "\x00") {
		return false
	}
	if strings.HasPrefix(path, "/") || strings.Contains(path, ":") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return utf8.ValidString(path) && len(path) <= 256
}

func resolveNeeds(jobs map[string]*rawJob, stages []string) error {
	byStage := map[string][]string{}
	for _, stage := range stages {
		names := make([]string, 0)
		for name, job := range jobs {
			if job.stage == stage {
				names = append(names, name)
			}
		}
		sortStrings(names)
		byStage[stage] = names
	}
	for name, job := range jobs {
		if !job.needsSet {
			index := stageAt(stages, job.stage)
			if index == 0 {
				job.needs = []string{}
			} else {
				job.needs = append([]string(nil), byStage[stages[index-1]]...)
			}
			continue
		}
		seen := map[string]struct{}{}
		for _, need := range job.needs {
			if need == name {
				return fail("jobs."+name+".needs", job.line, "cycle", "A job cannot need itself.")
			}
			if _, ok := jobs[need]; !ok {
				return fail("jobs."+name+".needs", job.line, "unknown", "Job "+need+" is not defined.")
			}
			if _, ok := seen[need]; ok {
				return fail("jobs."+name+".needs", job.line, "duplicate", "Needs lists "+need+" more than once.")
			}
			seen[need] = struct{}{}
		}
		sortStrings(job.needs)
	}
	for name, job := range jobs {
		if job.optional {
			continue
		}
		for _, need := range job.needs {
			other := jobs[need]
			if other.manual && other.optional {
				return fail("jobs."+name+".needs", job.line, "optional_manual", "A required job cannot depend on optional manual job "+need+".")
			}
		}
	}
	return nil
}

func allowFailureWarnings(jobs map[string]*rawJob) []Warning {
	var warnings []Warning
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sortStrings(names)
	for _, name := range names {
		for _, need := range jobs[name].needs {
			if jobs[need].allowFailure {
				warnings = append(warnings, Warning{
					Code:    "allow_failure_satisfies",
					Job:     name,
					Message: "A failure of " + need + " still satisfies " + name + ".",
				})
			}
		}
	}
	if warnings == nil {
		return []Warning{}
	}
	return warnings
}

func findCycle(jobs map[string]*rawJob) []string {
	color := map[string]int{}
	var stack []string
	var cycle []string
	var visit func(string) bool
	visit = func(name string) bool {
		color[name] = 1
		stack = append(stack, name)
		for _, need := range jobs[name].needs {
			if color[need] == 1 {
				start := 0
				for i, item := range stack {
					if item == need {
						start = i
						break
					}
				}
				cycle = append(append([]string{}, stack[start:]...), need)
				return true
			}
			if color[need] == 0 && visit(need) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		color[name] = 2
		return false
	}
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sortStrings(names)
	for _, name := range names {
		if color[name] == 0 && visit(name) {
			return cycle
		}
	}
	return nil
}

func orderJobs(jobs map[string]*rawJob, stages []string) []Job {
	ordered := make([]Job, 0, len(jobs))
	for _, stage := range stages {
		names := make([]string, 0)
		for name, job := range jobs {
			if job.stage == stage {
				names = append(names, name)
			}
		}
		sortStrings(names)
		for _, name := range names {
			job := jobs[name]
			ordered = append(ordered, Job{
				Name: name, Stage: job.stage, Image: job.image, Tags: job.tags,
				TimeoutSeconds: int(job.timeout / time.Second), Needs: job.needs,
				Manual: job.manual, Optional: job.optional, AllowFailure: job.allowFailure,
				Steps: job.steps, Artifacts: job.artifacts,
				Group: job.group, LogicalName: job.logicalName, InstanceKey: job.instanceKey, Matrix: job.matrixValues,
			})
		}
	}
	return ordered
}

type pair struct {
	key  string
	node *yaml.Node
	line int
}

func mapping(node *yaml.Node, path string) ([]pair, error) {
	node = resolve(node)
	if node.Kind != yaml.MappingNode {
		return nil, fail(path, node.Line, "invalid", "Expected a mapping.")
	}
	if len(node.Content)%2 != 0 {
		return nil, fail(path, node.Line, "yaml", "The mapping is incomplete.")
	}
	pairs := make([]pair, 0, len(node.Content)/2)
	seen := map[string]struct{}{}
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" && keyNode.Tag != "!!int" && keyNode.Tag != "!!bool" {
			if keyNode.Kind != yaml.ScalarNode {
				return nil, fail(path, keyNode.Line, "invalid", "Mapping keys must be strings.")
			}
		}
		key := keyNode.Value
		if _, ok := seen[key]; ok {
			return nil, fail(path+"."+key, keyNode.Line, "duplicate", "The key is duplicated.")
		}
		seen[key] = struct{}{}
		pairs = append(pairs, pair{key: key, node: node.Content[i+1], line: keyNode.Line})
	}
	return pairs, nil
}

func index(pairs []pair) map[string]pair {
	out := make(map[string]pair, len(pairs))
	for _, item := range pairs {
		out[item.key] = item
	}
	return out
}

func unknown(pairs []pair, path string, allowed map[string]struct{}) error {
	for _, item := range pairs {
		if _, ok := allowed[item.key]; !ok {
			return fail(path+"."+item.key, item.line, "unknown", "The key is not part of pipeline version 1.")
		}
	}
	return nil
}

func sequence(node *yaml.Node, path string) ([]*yaml.Node, error) {
	node = resolve(node)
	if node.Kind != yaml.SequenceNode {
		return nil, fail(path, node.Line, "invalid", "Expected a list.")
	}
	return node.Content, nil
}

func decodeNames(node *yaml.Node, path string, limit int) ([]string, error) {
	values, err := stringList(node, path, limit)
	if err != nil {
		return nil, err
	}
	seen := map[string]struct{}{}
	for _, value := range values {
		if !namePattern.MatchString(value) {
			return nil, fail(path, node.Line, "invalid", "Use a letter, then letters, digits, or hyphens.")
		}
		if _, ok := seen[value]; ok {
			return nil, fail(path, node.Line, "duplicate", value+" is listed more than once.")
		}
		seen[value] = struct{}{}
	}
	return values, nil
}

func decodeTags(node *yaml.Node, path string) ([]string, error) {
	values, err := stringList(node, path, MaxTags)
	if err != nil {
		return nil, err
	}
	return finishTags(values, path, false)
}

func decodeTagValues(node *yaml.Node, path string) ([]string, error) {
	values, err := stringList(node, path, MaxTags)
	if err != nil {
		return nil, err
	}
	return finishTags(values, path, true)
}

func finishTags(values []string, path string, expressions bool) ([]string, error) {
	seen := map[string]struct{}{}
	for _, value := range values {
		if expressions && strings.Contains(value, "${{") {
			if strings.ContainsAny(value, "\x00\r\n") || len(value) > 200 {
				return nil, fail(path, 0, "invalid", "A runner tag expression cannot contain a line break.")
			}
		} else if !tagPattern.MatchString(value) {
			return nil, fail(path, 0, "invalid", "Runner tags use letters, digits, dots, or hyphens.")
		}
		if _, ok := seen[value]; ok {
			return nil, fail(path, 0, "duplicate", "Runner tags are duplicated.")
		}
		seen[value] = struct{}{}
	}
	return values, nil
}

func stringList(node *yaml.Node, path string, limit int) ([]string, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) > limit {
		return nil, fail(path, node.Line, "limit", "The list is too long.")
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, err := boundedString(item, path, 256)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func ident(node *yaml.Node, path string) (string, error) {
	value, err := boundedString(node, path, 32)
	if err != nil {
		return "", err
	}
	if !namePattern.MatchString(value) {
		return "", fail(path, node.Line, "invalid", "Use a letter, then letters, digits, or hyphens.")
	}
	return value, nil
}

func imageValue(node *yaml.Node, path string) (string, error) {
	value, err := boundedString(node, path, 256)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" || strings.ContainsAny(value, " \t\r\n") {
		return "", fail(path, node.Line, "invalid", "Enter one image reference.")
	}
	return value, nil
}

func timeoutValue(node *yaml.Node, path string) (time.Duration, error) {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode {
		return 0, fail(path, node.Line, "invalid", "Enter a timeout in seconds or as a duration.")
	}
	var duration time.Duration
	switch node.Tag {
	case "!!int":
		seconds, err := strconv.Atoi(node.Value)
		if err != nil {
			return 0, fail(path, node.Line, "invalid", "Enter a timeout in seconds or as a duration.")
		}
		duration = time.Duration(seconds) * time.Second
	case "!!str":
		parsed, err := time.ParseDuration(node.Value)
		if err != nil {
			return 0, fail(path, node.Line, "invalid", "Enter a timeout in seconds or as a duration.")
		}
		duration = parsed
	default:
		return 0, fail(path, node.Line, "invalid", "Enter a timeout in seconds or as a duration.")
	}
	if duration < MinTimeout || duration > MaxTimeout || duration%time.Second != 0 {
		return 0, fail(path, node.Line, "invalid", "Timeout must be whole seconds from 1s to 24h.")
	}
	return duration, nil
}

func boolValue(node *yaml.Node, path string) (bool, error) {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!bool" {
		return false, fail(path, node.Line, "invalid", "Expected true or false.")
	}
	return node.Value == "true", nil
}

func exactInt(node *yaml.Node, path string, want int, message string) error {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" || node.Value != strconv.Itoa(want) {
		return fail(path, node.Line, "invalid", message)
	}
	return nil
}

func boundedString(node *yaml.Node, path string, limit int) (string, error) {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", fail(path, node.Line, "invalid", "Expected a string.")
	}
	if !utf8.ValidString(node.Value) || len(node.Value) > limit {
		return "", fail(path, node.Line, "invalid", "The value is empty or too long.")
	}
	return node.Value, nil
}

func resolve(node *yaml.Node) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

func fail(field string, line int, code, message string) error {
	return failSuggest(field, line, 0, code, message, "")
}

func failSuggest(field string, line, column int, code, message, suggestion string) error {
	return &Invalid{Failures: []Failure{{Field: field, Line: line, Column: column, Code: code, Message: message, Suggestion: suggestion}}}
}

func allowedTag(node *yaml.Node) error {
	switch node.Tag {
	case "", "!!str", "!!int", "!!float", "!!bool", "!!null", "!!map", "!!seq":
		return nil
	default:
		return failSuggest("source", node.Line, node.Column, "tag", "Custom YAML tags are not allowed.", "Remove the tag. Quote yes, no, on, and off when they should be strings.")
	}
}

func readVersion(doc *yaml.Node) (int, error) {
	pairs, err := mapping(doc, "source")
	if err != nil {
		return 0, err
	}
	item, ok := index(pairs)["version"]
	if !ok {
		return 0, failSuggest("version", doc.Line, doc.Column, "required", "Set version to 1, 2, or 3.", "Version 1 is the original document. Version 2 and 3 are the pipeline language.")
	}
	node := resolve(item.node)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" {
		return 0, failSuggest("version", node.Line, node.Column, "invalid", "Version must be the integer 1 or 2.", "Do not quote the version.")
	}
	switch node.Value {
	case "1":
		return 1, nil
	case "2":
		return 2, nil
	case "3":
		return 3, nil
	default:
		return 0, failSuggest("version", node.Line, node.Column, "unknown_version", "This server compiles pipeline language 1, 2, and 3.", "Use version: 3 for modules. Version 1 and 2 keep their previous meaning.")
	}
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func stageAt(stages []string, name string) int {
	for i, stage := range stages {
		if stage == name {
			return i
		}
	}
	return 0
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// Canonical is the digest input without the digest itself.
func Canonical(snapshot Snapshot) []byte {
	payload, _ := json.Marshal(snapshot)
	return bytes.TrimSpace(payload)
}
