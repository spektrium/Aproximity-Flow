package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"gopkg.in/yaml.v3"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

const version2 = "2"

var (
	imagePatternV2 = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]{0,200}$`)
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	inputName      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	cronField      = regexp.MustCompile(`^[0-9*/,\-]+$`)
	scheduleRef    = regexp.MustCompile(`^refs/(heads|tags)/[A-Za-z0-9][A-Za-z0-9._/-]{0,200}$`)
)

// ResolvedInput is one pipeline input after defaults and run overrides.
// The value is not a secret. Secrets are not accepted as inputs.
type ResolvedInput struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Label       string   `json:"label,omitempty"`
	Description string   `json:"description,omitempty"`
	Group       string   `json:"group,omitempty"`
	Order       int      `json:"order,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Options     []string `json:"options,omitempty"`
	Value       any      `json:"value"`
}

type inputDecl struct {
	name        string
	label       string
	description string
	group       string
	typ         string
	pattern     *regexp.Regexp
	required    bool
	order       int
	minSet      bool
	maxSet      bool
	min         float64
	max         float64
	options     []string
	fallback    exprValue
	line        int
}

type needRef struct {
	job      string
	optional bool
	line     int
}

type draft struct {
	storagePublish   []StorageBinding
	storageConsume   []StorageBinding
	approvedPlan     *ApprovedPlan
	planProducer     bool
	runnerProtection string
	usesJobOutputs   bool
	managedState     string
	dataPublish      []PrivatePublication
	dataConsume      []PrivateConsumption
	secretScope      *[]string
	name             string
	display          string
	description      string
	stage            string
	image            string
	tags             []string
	timeout          time.Duration
	needs            []needRef
	needsSet         bool
	manual           bool
	blocking         bool
	confirmation     string
	allowFailure     bool
	steps            []Step
	artifacts        []string
	dotenv           []string
	group            string
	spec             matrixSpec
	logicalName      string
	instanceKey      string
	ifExpr           string
	ifRuntime        bool
	env              map[string]string
	line             int
	skip             bool
	skipReason       string
	matrix           map[string]exprValue
	fromMatrix       bool
	language         string
	shell            string
	workdir          string
	finallyTimeout   time.Duration
	outputs          []JobOutput
	capabilities     []string
	environment      string
	concurrency      string
	network          string
	services         []Service
	changes          *PathFilter
}

type v2defaults struct {
	image   string
	timeout time.Duration
	setTime bool
	tags    []string
	env     map[string]string
}

func compileV2(doc *yaml.Node, source []byte, overrides map[string]json.RawMessage) (Snapshot, error) {
	if len(overrides) > 32 {
		return Snapshot{}, fail("inputs", doc.Line, "limit", "Too many input overrides.")
	}
	pairs, err := mapping(doc, "source")
	if err != nil {
		return Snapshot{}, err
	}
	if err := rejectKeys(pairs, "source", map[string]struct{}{
		"version": {}, "id": {}, "name": {}, "on": {}, "inputs": {}, "defaults": {}, "stages": {}, "jobs": {},
	}, map[string]string{
		"include":   "File and snapshot includes are not resolved for version 2 in this build.",
		"templates": "Templates are not resolved in this build.",
		"secrets":   "Secret values are not accepted in the pipeline file. Use protected project variables on a protected run.",
		"variables": "Use inputs for typed parameters and env for the job environment.",
	}); err != nil {
		return Snapshot{}, err
	}
	fields := index(pairs)
	snapshot := Snapshot{CompilerVersion: version2, Stages: []string{}, Jobs: []Job{}, Warnings: []Warning{}, Inputs: []ResolvedInput{}}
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
	values, resolved, err := resolveInputs(decls, overrides)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Inputs = resolved
	inherited, err := decodeV2Defaults(fields["defaults"])
	if err != nil {
		return Snapshot{}, err
	}
	var stages []string
	if item, ok := fields["stages"]; ok {
		stages, err = decodeNames(item.node, "stages", MaxStages)
		if err != nil {
			return Snapshot{}, err
		}
		if len(stages) == 0 {
			return Snapshot{}, fail("stages", item.line, "required", "List at least one stage or remove stages.")
		}
	}
	jobNode, ok := fields["jobs"]
	if !ok {
		return Snapshot{}, failSuggest("jobs", doc.Line, 0, "required", "Add at least one job.", "A job needs an image and run or steps.")
	}
	jobs, err := decodeV2Jobs(jobNode.node, stages, inherited)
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
	exprInputs := map[string]exprValue{}
	for name, value := range values {
		exprInputs[name] = value
	}
	for _, job := range jobs {
		if err := specialize(job, exprEnv{inputs: exprInputs, matrix: job.matrix}); err != nil {
			return Snapshot{}, err
		}
	}
	if err := bindNeeds(jobs, stages); err != nil {
		return Snapshot{}, err
	}
	if err := artifactCollisions(jobs); err != nil {
		return Snapshot{}, err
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
	snapshot.Stages = stages
	snapshot.Jobs = orderDrafts(jobs, stages)
	if snapshot.Warnings == nil {
		snapshot.Warnings = []Warning{}
	}
	snapshot.Digest = digestV2(source, snapshot)
	return snapshot, nil
}

func digestV2(source []byte, snapshot Snapshot) string {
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
	sum.Write([]byte(version2))
	sum.Write([]byte{0})
	sum.Write(source)
	sum.Write([]byte{0})
	sum.Write(payload)
	return hex.EncodeToString(sum.Sum(nil))
}

func rejectKeys(pairs []pair, path string, allowed map[string]struct{}, future map[string]string) error {
	for _, item := range pairs {
		if _, ok := allowed[item.key]; ok {
			continue
		}
		if message, ok := future[item.key]; ok {
			return failSuggest(path+"."+item.key, item.line, 0, "unsupported", message, "Remove the key until that behavior exists.")
		}
		return failSuggest(path+"."+item.key, item.line, 0, "unknown", "The key is not part of pipeline version 2.", "Remove it or check the specification.")
	}
	return nil
}

func decodeTriggers(item pair) (*Triggers, []Warning, error) {
	triggers := &Triggers{Manual: true}
	if item.node == nil {
		return triggers, nil, nil
	}
	pairs, err := mapping(item.node, "on")
	if err != nil {
		return nil, nil, err
	}
	if err := rejectKeys(pairs, "on", map[string]struct{}{
		"manual": {}, "push": {}, "pull_request": {}, "tag": {}, "schedule": {},
	}, map[string]string{
		"api":      "The run API is always available to a person who can maintain the project. It is not a YAML trigger.",
		"webhook":  "External webhooks are not a pipeline trigger in this build.",
		"upstream": "Downstream pipelines are not started in this build.",
	}); err != nil {
		return nil, nil, err
	}
	fields := index(pairs)
	out := &Triggers{}
	if manual, ok := fields["manual"]; ok {
		out.Manual, err = boolValue(manual.node, "on.manual")
		if err != nil {
			return nil, nil, err
		}
	}
	var warnings []Warning
	if push, ok := fields["push"]; ok {
		decoded, err := decodePush(push.node)
		if err != nil {
			return nil, nil, err
		}
		out.Push = decoded
		if decoded.Paths != nil {
			out.Paths = true
			warnings = append(warnings, Warning{Code: "path_filter_runtime", Message: "Path filters are evaluated when the push arrives. A missing diff starts ordinary CI and does not start a deployment."})
		}
	}
	if pr, ok := fields["pull_request"]; ok {
		branches, paths, err := decodePullRequest(pr.node)
		if err != nil {
			return nil, nil, err
		}
		out.PullRequest = &RefFilter{Branches: branches, Paths: paths}
		if paths != nil {
			out.Paths = true
			warnings = append(warnings, Warning{Code: "path_filter_runtime", Message: "Path filters are evaluated when the event arrives. A missing diff starts ordinary CI and does not start a deployment."})
		}
		warnings = append(warnings, Warning{Code: "pull_request_not_delivered", Message: "Pull request events are not delivered in this build. A push will not start this pipeline for that trigger."})
	}
	if tag, ok := fields["tag"]; ok {
		patterns, err := decodeTagPatterns(tag.node)
		if err != nil {
			return nil, nil, err
		}
		out.Tag = &TagFilter{Patterns: patterns}
	}
	if schedule, ok := fields["schedule"]; ok {
		items, err := decodeSchedule(schedule.node)
		if err != nil {
			return nil, nil, err
		}
		out.Schedule = items
	}
	if !out.Manual && !out.automatic() {
		return nil, nil, failSuggest("on", item.line, 0, "required", "The pipeline has no trigger.", "Set on.manual to true or add a push, tag, or schedule.")
	}
	return out, warnings, nil
}

func decodePush(node *yaml.Node) (*PushTrigger, error) {
	pairs, err := mapping(node, "on.push")
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, "on.push", map[string]struct{}{"branches": {}, "paths": {}}, nil); err != nil {
		return nil, err
	}
	fields := index(pairs)
	branches, err := decodeBranches(node, "on.push")
	if _, ok := fields["branches"]; !ok {
		return nil, failSuggest("on.push.branches", node.Line, node.Column, "required", "List the branches that may start the pipeline.", "An omitted branch list is not treated as every branch.")
	}
	if err != nil {
		return nil, err
	}
	var paths *PathFilter
	if item, ok := fields["paths"]; ok {
		paths, err = decodePaths(item.node)
		if err != nil {
			return nil, err
		}
	}
	return &PushTrigger{Branches: branches, Paths: paths}, nil
}

func decodePullRequest(node *yaml.Node) ([]string, *PathFilter, error) {
	pairs, err := mapping(node, "on.pull_request")
	if err != nil {
		return nil, nil, err
	}
	if err := rejectKeys(pairs, "on.pull_request", map[string]struct{}{"branches": {}, "paths": {}}, nil); err != nil {
		return nil, nil, err
	}
	branches, err := decodeBranches(node, "on.pull_request")
	if err != nil {
		return nil, nil, err
	}
	var paths *PathFilter
	if item, ok := index(pairs)["paths"]; ok {
		paths, err = decodePathFilter(item.node, "on.pull_request.paths")
		if err != nil {
			return nil, nil, err
		}
	}
	return branches, paths, nil
}

func decodeBranches(node *yaml.Node, path string) ([]string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	item, ok := index(pairs)["branches"]
	if !ok {
		return nil, fail(path+".branches", node.Line, "required", "List at least one branch.")
	}
	values, err := stringList(item.node, path+".branches", 32)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fail(path+".branches", item.line, "required", "List at least one branch.")
	}
	seen := map[string]struct{}{}
	for _, value := range values {
		if value == "" || len(value) > 256 || strings.ContainsAny(value, " \t\r\n") {
			return nil, fail(path+".branches", item.line, "invalid", "Branch names cannot contain spaces.")
		}
		if _, ok := seen[value]; ok {
			return nil, fail(path+".branches", item.line, "duplicate", "Branch "+value+" is listed twice.")
		}
		seen[value] = struct{}{}
	}
	return values, nil
}

func decodePaths(node *yaml.Node) (*PathFilter, error) {
	return decodePathFilter(node, "on.push.paths")
}

func decodePathFilter(node *yaml.Node, path string) (*PathFilter, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"include": {}, "exclude": {}}, nil); err != nil {
		return nil, err
	}
	fields := index(pairs)
	out := &PathFilter{}
	if item, ok := fields["include"]; ok {
		out.Include, err = stringList(item.node, path+".include", 64)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["exclude"]; ok {
		out.Exclude, err = stringList(item.node, path+".exclude", 64)
		if err != nil {
			return nil, err
		}
	}
	if len(out.Include) == 0 && len(out.Exclude) == 0 {
		return nil, fail(path, node.Line, "required", "Add an include or exclude list.")
	}
	return out, nil
}

func decodeTagPatterns(node *yaml.Node) ([]string, error) {
	pairs, err := mapping(node, "on.tag")
	if err != nil {
		return nil, err
	}
	item, ok := index(pairs)["patterns"]
	if !ok {
		return nil, fail("on.tag.patterns", node.Line, "required", "List at least one tag pattern.")
	}
	values, err := stringList(item.node, "on.tag.patterns", 32)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fail("on.tag.patterns", item.line, "required", "List at least one tag pattern.")
	}
	for _, value := range values {
		if strings.ContainsAny(value, "?[]") || value == "" {
			return nil, failSuggest("on.tag.patterns", item.line, 0, "invalid", "Tag patterns use * only.", "Use v* to match tags that start with v.")
		}
	}
	return values, nil
}

func decodeSchedule(node *yaml.Node) ([]Schedule, error) {
	items, err := sequence(node, "on.schedule")
	if err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > 8 {
		return nil, fail("on.schedule", node.Line, "limit", "Use one to eight schedules.")
	}
	out := make([]Schedule, 0, len(items))
	for i, item := range items {
		path := "on.schedule[" + strconv.Itoa(i) + "]"
		pairs, err := mapping(item, path)
		if err != nil {
			return nil, err
		}
		if err := rejectKeys(pairs, path, map[string]struct{}{"cron": {}, "timezone": {}, "ref": {}}, map[string]string{
			"misfire": "Missed minutes are skipped. This build does not replay them and does not accept another policy.",
		}); err != nil {
			return nil, err
		}
		fields := index(pairs)
		cronNode, ok := fields["cron"]
		if !ok {
			return nil, fail(path+".cron", item.Line, "required", "Set the cron expression.")
		}
		cron, err := boundedString(cronNode.node, path+".cron", 64)
		if err != nil {
			return nil, err
		}
		if !validCron(cron) {
			return nil, failSuggest(path+".cron", cronNode.line, 0, "invalid", "Use five cron fields.", "Example: 0 3 * * *")
		}
		timezone := "UTC"
		if zone, ok := fields["timezone"]; ok {
			timezone, err = boundedString(zone.node, path+".timezone", 64)
			if err != nil {
				return nil, err
			}
			if _, err := time.LoadLocation(timezone); err != nil {
				return nil, fail(path+".timezone", zone.line, "invalid", "The timezone is not recognized.")
			}
		}
		ref := ""
		if item, ok := fields["ref"]; ok {
			ref, err = boundedString(item.node, path+".ref", 256)
			if err != nil {
				return nil, err
			}
			if !validScheduleRef(ref) {
				return nil, fail(path+".ref", item.line, "invalid", "Use a branch or tag ref, for example refs/heads/main.")
			}
		}
		for _, earlier := range out {
			if earlier.Cron == cron && earlier.Timezone == timezone && earlier.Ref == ref {
				return nil, fail(path, item.Line, "duplicate", "That cron and timezone are already scheduled.")
			}
		}
		out = append(out, Schedule{Cron: cron, Timezone: timezone, Ref: ref})
	}
	return out, nil
}

func validScheduleRef(ref string) bool {
	if strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") {
		return false
	}
	if strings.Contains(ref, "refs/pull/") {
		return false
	}
	return scheduleRef.MatchString(ref)
}

func validCron(value string) bool {
	fields := strings.Fields(value)
	if len(fields) != 5 {
		return false
	}
	for _, field := range fields {
		if len(field) > 32 || !cronField.MatchString(field) {
			return false
		}
	}
	return true
}

func decodeInputs(item pair) ([]inputDecl, error) {
	if item.node == nil {
		return nil, nil
	}
	pairs, err := mapping(item.node, "inputs")
	if err != nil {
		return nil, err
	}
	if len(pairs) > 32 {
		return nil, fail("inputs", item.line, "limit", "Too many inputs.")
	}
	decls := make([]inputDecl, 0, len(pairs))
	seen := map[string]struct{}{}
	for _, pair := range pairs {
		if !inputName.MatchString(pair.key) {
			return nil, failSuggest("inputs."+pair.key, pair.line, 0, "invalid", "Input names start with a letter and then use letters, digits, hyphens, or underscores.", "Use image_tag, not IMAGE_TAG.")
		}
		if _, ok := seen[pair.key]; ok {
			return nil, fail("inputs."+pair.key, pair.line, "duplicate", "The input is declared twice.")
		}
		seen[pair.key] = struct{}{}
		decl, err := decodeInput(pair.key, pair.node)
		if err != nil {
			return nil, err
		}
		decls = append(decls, decl)
	}
	return decls, nil
}

func decodeInput(name string, node *yaml.Node) (inputDecl, error) {
	path := "inputs." + name
	pairs, err := mapping(node, path)
	if err != nil {
		return inputDecl{}, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{
		"type": {}, "label": {}, "description": {}, "default": {}, "required": {}, "options": {},
		"minimum": {}, "maximum": {}, "pattern": {}, "group": {}, "order": {},
	}, map[string]string{
		"secret": "Inputs are stored in the execution plan. Use a protected project variable for a credential.",
	}); err != nil {
		return inputDecl{}, err
	}
	fields := index(pairs)
	typeNode, ok := fields["type"]
	if !ok {
		return inputDecl{}, fail(path+".type", node.Line, "required", "Set the input type.")
	}
	typ, err := boundedString(typeNode.node, path+".type", 32)
	if err != nil {
		return inputDecl{}, err
	}
	switch typ {
	case "string", "integer", "number", "boolean", "choice", "multi_choice":
	default:
		return inputDecl{}, failSuggest(path+".type", typeNode.line, 0, "invalid", "The input type is not supported.", "Use string, integer, number, boolean, choice, or multi_choice.")
	}
	decl := inputDecl{name: name, typ: typ, line: node.Line}
	if item, ok := fields["label"]; ok {
		decl.label, err = boundedString(item.node, path+".label", 80)
		if err != nil {
			return inputDecl{}, err
		}
	}
	if item, ok := fields["description"]; ok {
		decl.description, err = boundedString(item.node, path+".description", 400)
		if err != nil {
			return inputDecl{}, err
		}
	}
	if item, ok := fields["group"]; ok {
		decl.group, err = boundedString(item.node, path+".group", 40)
		if err != nil {
			return inputDecl{}, err
		}
	}
	if item, ok := fields["order"]; ok {
		order, err := intScalar(item.node, path+".order")
		if err != nil {
			return inputDecl{}, err
		}
		if order < 0 || order > 1000 {
			return inputDecl{}, fail(path+".order", item.line, "invalid", "Order must be from 0 to 1000.")
		}
		decl.order = int(order)
	}
	if item, ok := fields["required"]; ok {
		decl.required, err = boolValue(item.node, path+".required")
		if err != nil {
			return inputDecl{}, err
		}
	}
	if item, ok := fields["pattern"]; ok {
		if typ != "string" {
			return inputDecl{}, fail(path+".pattern", item.line, "invalid", "Patterns apply to string inputs.")
		}
		text, err := boundedString(item.node, path+".pattern", 128)
		if err != nil {
			return inputDecl{}, err
		}
		compiled, err := regexp.Compile(`\A(?:` + text + `)\z`)
		if err != nil {
			return inputDecl{}, fail(path+".pattern", item.line, "invalid", "The pattern is not a regular expression.")
		}
		decl.pattern = compiled
	}
	if item, ok := fields["minimum"]; ok {
		decl.min, err = floatScalar(item.node, path+".minimum")
		if err != nil {
			return inputDecl{}, err
		}
		decl.minSet = true
	}
	if item, ok := fields["maximum"]; ok {
		decl.max, err = floatScalar(item.node, path+".maximum")
		if err != nil {
			return inputDecl{}, err
		}
		decl.maxSet = true
	}
	if item, ok := fields["options"]; ok {
		if typ != "choice" && typ != "multi_choice" {
			return inputDecl{}, fail(path+".options", item.line, "invalid", "Options apply to choice inputs.")
		}
		decl.options, err = stringList(item.node, path+".options", 32)
		if err != nil {
			return inputDecl{}, err
		}
		if len(decl.options) == 0 {
			return inputDecl{}, fail(path+".options", item.line, "required", "List at least one option.")
		}
		seen := map[string]struct{}{}
		for _, option := range decl.options {
			if _, ok := seen[option]; ok {
				return inputDecl{}, fail(path+".options", item.line, "duplicate", "Option "+option+" is listed twice.")
			}
			seen[option] = struct{}{}
		}
	} else if typ == "choice" || typ == "multi_choice" {
		return inputDecl{}, fail(path+".options", node.Line, "required", "List the choices.")
	}
	defNode, ok := fields["default"]
	if !ok {
		return inputDecl{}, failSuggest(path+".default", node.Line, 0, "required", "Set a default.", "This build bakes inputs into the execution plan, so every input needs a default. The word all is not a list.")
	}
	decl.fallback, err = valueFromYAML(defNode.node, decl, path+".default")
	if err != nil {
		return inputDecl{}, err
	}
	return decl, nil
}

func resolveInputs(decls []inputDecl, overrides map[string]json.RawMessage) (map[string]exprValue, []ResolvedInput, error) {
	values := map[string]exprValue{}
	resolved := make([]ResolvedInput, 0, len(decls))
	known := map[string]struct{}{}
	for _, decl := range decls {
		known[decl.name] = struct{}{}
		value := decl.fallback
		if raw, ok := overrides[decl.name]; ok {
			parsed, err := valueFromJSON(raw, decl)
			if err != nil {
				return nil, nil, err
			}
			value = parsed
		} else if decl.required && emptyValue(decl.fallback) {
			return nil, nil, failSuggest("inputs."+decl.name, decl.line, 0, "required", "The required input has an empty default and was not provided.", "Pass it when starting the run.")
		}
		if err := checkBounds(decl, value); err != nil {
			return nil, nil, err
		}
		values[decl.name] = value
		resolved = append(resolved, ResolvedInput{
			Name: decl.name, Type: decl.typ, Label: decl.label, Description: decl.description,
			Group: decl.group, Order: decl.order, Required: decl.required, Options: append([]string{}, decl.options...),
			Value: exportValue(value),
		})
	}
	for name := range overrides {
		if _, ok := known[name]; !ok {
			return nil, nil, failSuggest("inputs."+name, 0, 0, "unknown", "The input is not declared.", "Add it under inputs or remove the override.")
		}
	}
	return values, resolved, nil
}

func emptyValue(value exprValue) bool {
	switch value.kind {
	case "string":
		return value.s == ""
	case "list":
		return len(value.list) == 0
	case "null":
		return true
	default:
		return false
	}
}

func exportValue(value exprValue) any {
	switch value.kind {
	case "bool":
		return value.b
	case "int":
		return value.i
	case "float":
		return value.f
	case "string":
		return value.s
	case "list":
		return append([]string{}, value.list...)
	default:
		return nil
	}
}

func valueFromYAML(node *yaml.Node, decl inputDecl, path string) (exprValue, error) {
	node = resolve(node)
	switch decl.typ {
	case "string", "choice":
		text, err := boundedString(node, path, 1024)
		if err != nil {
			return exprValue{}, err
		}
		if decl.typ == "choice" && !containsString(decl.options, text) {
			return exprValue{}, fail(path, node.Line, "invalid", "The default is not one of the options.")
		}
		return exprValue{kind: "string", s: text}, nil
	case "boolean":
		value, err := boolValue(node, path)
		if err != nil {
			return exprValue{}, err
		}
		return exprValue{kind: "bool", b: value}, nil
	case "integer":
		value, err := intScalar(node, path)
		if err != nil {
			return exprValue{}, err
		}
		return exprValue{kind: "int", i: value}, nil
	case "number":
		value, err := floatScalar(node, path)
		if err != nil {
			return exprValue{}, err
		}
		return exprValue{kind: "float", f: value}, nil
	case "multi_choice":
		if node.Kind == yaml.ScalarNode && node.Tag == "!!str" && node.Value == "all" {
			return exprValue{}, failSuggest(path, node.Line, node.Column, "invalid", "all is not a list of choices.", "List every option that should be selected.")
		}
		values, err := stringList(node, path, 32)
		if err != nil {
			return exprValue{}, err
		}
		seen := map[string]struct{}{}
		for _, value := range values {
			if !containsString(decl.options, value) {
				return exprValue{}, fail(path, node.Line, "invalid", value+" is not one of the options.")
			}
			if _, ok := seen[value]; ok {
				return exprValue{}, fail(path, node.Line, "duplicate", value+" is listed twice.")
			}
			seen[value] = struct{}{}
		}
		return exprValue{kind: "list", list: values}, nil
	default:
		return exprValue{}, fail(path, node.Line, "invalid", "The input type is not supported.")
	}
}

func valueFromJSON(raw json.RawMessage, decl inputDecl) (exprValue, error) {
	path := "inputs." + decl.name
	if string(raw) == "null" {
		return exprValue{}, failSuggest(path, decl.line, 0, "invalid", "Null does not select the default.", "Omit the input to use the default, or send a value.")
	}
	switch decl.typ {
	case "string", "choice":
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return exprValue{}, fail(path, decl.line, "invalid", "Expected a string.")
		}
		if len(text) > 1024 {
			return exprValue{}, fail(path, decl.line, "invalid", "The value is too long.")
		}
		if decl.typ == "choice" && !containsString(decl.options, text) {
			return exprValue{}, fail(path, decl.line, "invalid", "The value is not one of the options.")
		}
		return exprValue{kind: "string", s: text}, nil
	case "boolean":
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			return exprValue{}, failSuggest(path, decl.line, 0, "invalid", "Expected a boolean.", "Send true or false, not a string.")
		}
		return exprValue{kind: "bool", b: value}, nil
	case "integer":
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.UseNumber()
		var number json.Number
		if err := dec.Decode(&number); err != nil {
			return exprValue{}, fail(path, decl.line, "invalid", "Expected an integer.")
		}
		parsed, err := strconv.ParseInt(number.String(), 10, 64)
		if err != nil || strings.Contains(number.String(), ".") {
			return exprValue{}, fail(path, decl.line, "invalid", "Expected an integer.")
		}
		return exprValue{kind: "int", i: parsed}, nil
	case "number":
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return exprValue{}, fail(path, decl.line, "invalid", "Expected a number.")
		}
		return exprValue{kind: "float", f: value}, nil
	case "multi_choice":
		var values []string
		if err := json.Unmarshal(raw, &values); err != nil {
			return exprValue{}, failSuggest(path, decl.line, 0, "invalid", "Expected a list of strings.", "List the options. all is not accepted.")
		}
		if len(values) > 32 {
			return exprValue{}, fail(path, decl.line, "limit", "Too many selections.")
		}
		seen := map[string]struct{}{}
		for _, value := range values {
			if !containsString(decl.options, value) || value == "all" && !containsString(decl.options, "all") {
				return exprValue{}, fail(path, decl.line, "invalid", value+" is not one of the options.")
			}
			if _, ok := seen[value]; ok {
				return exprValue{}, fail(path, decl.line, "duplicate", value+" is listed twice.")
			}
			seen[value] = struct{}{}
		}
		return exprValue{kind: "list", list: values}, nil
	default:
		return exprValue{}, fail(path, decl.line, "invalid", "The input type is not supported.")
	}
}

func checkBounds(decl inputDecl, value exprValue) error {
	path := "inputs." + decl.name
	switch decl.typ {
	case "string", "choice":
		if decl.pattern != nil && !decl.pattern.MatchString(value.s) {
			return fail(path, decl.line, "invalid", "The value does not match the pattern.")
		}
		if decl.minSet && float64(len(value.s)) < decl.min {
			return fail(path, decl.line, "invalid", "The value is shorter than the minimum.")
		}
		if decl.maxSet && float64(len(value.s)) > decl.max {
			return fail(path, decl.line, "invalid", "The value is longer than the maximum.")
		}
	case "integer", "number":
		number := value.f
		if value.kind == "int" {
			number = float64(value.i)
		}
		if decl.minSet && number < decl.min {
			return fail(path, decl.line, "invalid", "The value is below the minimum.")
		}
		if decl.maxSet && number > decl.max {
			return fail(path, decl.line, "invalid", "The value is above the maximum.")
		}
	case "multi_choice":
		if decl.minSet && float64(len(value.list)) < decl.min {
			return fail(path, decl.line, "invalid", "Select more options.")
		}
		if decl.maxSet && float64(len(value.list)) > decl.max {
			return fail(path, decl.line, "invalid", "Too many options are selected.")
		}
		if decl.required && len(value.list) == 0 {
			return fail(path, decl.line, "required", "Select at least one option.")
		}
	case "boolean":
		if decl.minSet || decl.maxSet {
			return fail(path, decl.line, "invalid", "Boolean inputs do not use a minimum or maximum.")
		}
	}
	if decl.required && decl.typ == "string" && value.s == "" {
		return fail(path, decl.line, "required", "The value is empty.")
	}
	return nil
}

func decodeV2Defaults(item pair) (v2defaults, error) {
	if item.node == nil {
		return v2defaults{}, nil
	}
	pairs, err := mapping(item.node, "defaults")
	if err != nil {
		return v2defaults{}, err
	}
	if err := rejectKeys(pairs, "defaults", map[string]struct{}{"image": {}, "timeout": {}, "runner": {}, "env": {}}, map[string]string{
		"tags": "Put runner tags under defaults.runner.tags.",
	}); err != nil {
		return v2defaults{}, err
	}
	fields := index(pairs)
	var out v2defaults
	if image, ok := fields["image"]; ok {
		out.image, err = plainString(image.node, "defaults.image", 256)
		if err != nil {
			return v2defaults{}, err
		}
	}
	if timeout, ok := fields["timeout"]; ok {
		out.timeout, err = timeoutValue(timeout.node, "defaults.timeout")
		if err != nil {
			return v2defaults{}, err
		}
		out.setTime = true
	}
	if runner, ok := fields["runner"]; ok {
		out.tags, err = decodeRunnerTags(runner.node, "defaults.runner")
		if err != nil {
			return v2defaults{}, err
		}
	}
	if env, ok := fields["env"]; ok {
		out.env, err = decodeEnv(env.node, "defaults.env", nil)
		if err != nil {
			return v2defaults{}, err
		}
	}
	return out, nil
}

func decodeV2Jobs(node *yaml.Node, stages []string, inherited v2defaults) (map[string]*draft, error) {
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
	jobs := map[string]*draft{}
	for _, pair := range pairs {
		if !namePattern.MatchString(pair.key) {
			return nil, failSuggest("jobs."+pair.key, pair.line, 0, "invalid", "Job ids start with a letter and then use letters, digits, or hyphens.", "The id is not the display name. Keep spaces in name.")
		}
		job, err := decodeDraft(pair.key, pair.node, stageIndex, len(stages) > 0, inherited)
		if err != nil {
			return nil, err
		}
		jobs[pair.key] = job
	}
	return jobs, nil
}

func decodeDraft(name string, node *yaml.Node, stages map[string]struct{}, staged bool, inherited v2defaults) (*draft, error) {
	path := "jobs." + name
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{
		"name": {}, "description": {}, "stage": {}, "image": {}, "runner": {}, "timeout": {}, "needs": {},
		"if": {}, "manual": {}, "allow_failure": {}, "run": {}, "steps": {}, "env": {}, "artifacts": {}, "dotenv": {}, "matrix": {}, "group": {},
		"environment": {}, "concurrency": {}, "services": {}, "network": {}, "changes": {},
	}, map[string]string{
		"when":     "Use manual instead of when.",
		"script":   "Use run or steps.",
		"commands": "Use run or steps.",
		"secrets":  "Secret values are not accepted in the pipeline file. Use protected project variables on a protected run.",
		"cache":    "Cache is not a substitute for artifacts and is not mounted in this build.",
		"retry":    "Automatic retry is not armed in this build.",
		"outputs":  "Job outputs are not transferred in this build.",
		"uses":     "Components are not executed in this build. Use run.",
		"extends":  "Templates are not resolved in this build.",
		"rules":    "Use if for a condition that can be decided when the plan is built.",
		"tags":     "Put runner tags under runner.tags.",
		"optional": "Use needs.optional or manual.blocking.",
	}); err != nil {
		return nil, err
	}
	fields := index(pairs)
	job := &draft{name: name, line: node.Line, tags: append([]string{}, inherited.tags...), timeout: inherited.timeout, env: cloneEnv(inherited.env)}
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
		job.description, err = boundedString(item.node, path+".description", 400)
		if err != nil {
			return nil, err
		}
	}
	if staged {
		stageNode, ok := fields["stage"]
		if !ok {
			return nil, fail(path+".stage", node.Line, "required", "Set the job stage.")
		}
		job.stage, err = ident(stageNode.node, path+".stage")
		if err != nil {
			return nil, err
		}
		if _, ok := stages[job.stage]; !ok {
			return nil, fail(path+".stage", stageNode.line, "unknown", "Stage "+job.stage+" is not listed.")
		}
	} else if _, ok := fields["stage"]; ok {
		return nil, failSuggest(path+".stage", node.Line, 0, "invalid", "A stage was set without a stage list.", "Add stages or remove the stage.")
	}
	if item, ok := fields["image"]; ok {
		job.image, err = plainString(item.node, path+".image", 256)
		if err != nil {
			return nil, err
		}
	} else {
		job.image = inherited.image
	}
	if item, ok := fields["runner"]; ok {
		job.tags, err = decodeRunnerTags(item.node, path+".runner")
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
	if item, ok := fields["needs"]; ok {
		job.needs, err = decodeNeedRefs(item.node, path+".needs")
		if err != nil {
			return nil, err
		}
		job.needsSet = true
	}
	if item, ok := fields["if"]; ok {
		job.ifExpr, err = boundedString(item.node, path+".if", maxExprBytes)
		if err != nil {
			return nil, err
		}
		if strings.Contains(job.ifExpr, "${{") {
			return nil, failSuggest(path+".if", item.line, 0, "invalid", "if is an expression, not an interpolation.", "Write inputs.publish == true.")
		}
	}
	if item, ok := fields["manual"]; ok {
		job.manual = true
		job.blocking = true
		if resolve(item.node).Kind == yaml.ScalarNode {
			value, err := boolValue(item.node, path+".manual")
			if err != nil {
				return nil, err
			}
			job.manual = value
		} else {
			manual, err := mapping(item.node, path+".manual")
			if err != nil {
				return nil, err
			}
			if err := rejectKeys(manual, path+".manual", map[string]struct{}{"blocking": {}, "confirmation": {}}, nil); err != nil {
				return nil, err
			}
			manualFields := index(manual)
			if blocking, ok := manualFields["blocking"]; ok {
				job.blocking, err = boolValue(blocking.node, path+".manual.blocking")
				if err != nil {
					return nil, err
				}
			}
			if confirmation, ok := manualFields["confirmation"]; ok {
				job.confirmation, err = boundedString(confirmation.node, path+".manual.confirmation", 200)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	if item, ok := fields["allow_failure"]; ok {
		job.allowFailure, err = boolValue(item.node, path+".allow_failure")
		if err != nil {
			return nil, err
		}
	}
	_, hasRun := fields["run"]
	_, hasSteps := fields["steps"]
	if hasRun && hasSteps {
		return nil, failSuggest(path, node.Line, 0, "ambiguous", "A job cannot set both run and steps.", "Use run for a short job and steps for named operations.")
	}
	if !hasRun && !hasSteps {
		return nil, fail(path+".run", node.Line, "required", "Add run or steps.")
	}
	if hasRun {
		job.steps, err = decodeRun(fields["run"].node, path+".run")
		if err != nil {
			return nil, err
		}
	}
	if hasSteps {
		job.steps, err = decodeV2Steps(fields["steps"].node, path+".steps")
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["env"]; ok {
		overlay, err := decodeEnv(item.node, path+".env", nil)
		if err != nil {
			return nil, err
		}
		for key, value := range overlay {
			job.env[key] = value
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
	if err := applyDeployment(job, fields, path); err != nil {
		return nil, err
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
	return job, nil
}

func decodeRun(node *yaml.Node, path string) ([]Step, error) {
	node = resolve(node)
	if node.Kind == yaml.ScalarNode {
		text, err := scriptValue(node, path)
		if err != nil {
			return nil, err
		}
		return []Step{{Run: text}}, nil
	}
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > MaxSteps {
		return nil, fail(path, node.Line, "limit", "Use one to fifty commands.")
	}
	steps := make([]Step, 0, len(items))
	for i, item := range items {
		text, err := scriptValue(item, path+"["+strconv.Itoa(i)+"]")
		if err != nil {
			return nil, err
		}
		steps = append(steps, Step{Run: text})
	}
	return steps, nil
}

func scriptValue(node *yaml.Node, path string) (string, error) {
	text, err := boundedString(node, path, MaxRunBytes)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		return "", fail(path, node.Line, "required", "Add the command.")
	}
	if strings.Contains(text, "${{") {
		return "", failSuggest(path, node.Line, node.Column, "expression_in_script", "An expression cannot be pasted into a shell command.", "Put the value in env and read that variable from the command.")
	}
	return text, nil
}

func decodeV2Steps(node *yaml.Node, path string) ([]Step, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > MaxSteps {
		return nil, fail(path, node.Line, "limit", "Use one to fifty steps.")
	}
	steps := make([]Step, 0, len(items))
	seen := map[string]struct{}{}
	for i, item := range items {
		itemPath := path + "[" + strconv.Itoa(i) + "]"
		pairs, err := mapping(item, itemPath)
		if err != nil {
			return nil, err
		}
		if err := rejectKeys(pairs, itemPath, map[string]struct{}{"id": {}, "name": {}, "run": {}}, map[string]string{
			"uses":   "Components are not executed in this build. Use run.",
			"script": "Use run.",
			"if":     "Step conditions are not evaluated in this build. Put the condition on the job.",
			"env":    "Environment belongs to the job. A step does not get its own environment in this build.",
		}); err != nil {
			return nil, err
		}
		fields := index(pairs)
		runNode, ok := fields["run"]
		if !ok {
			return nil, fail(itemPath+".run", item.Line, "required", "Add the step command.")
		}
		text, err := scriptValue(runNode.node, itemPath+".run")
		if err != nil {
			return nil, err
		}
		step := Step{Run: text}
		if id, ok := fields["id"]; ok {
			step.ID, err = ident(id.node, itemPath+".id")
			if err != nil {
				return nil, err
			}
			if _, ok := seen[step.ID]; ok {
				return nil, fail(itemPath+".id", id.line, "duplicate", "The step id is already used.")
			}
			seen[step.ID] = struct{}{}
		}
		if named, ok := fields["name"]; ok {
			step.Name, err = boundedString(named.node, itemPath+".name", 80)
			if err != nil {
				return nil, err
			}
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func decodeNeedRefs(node *yaml.Node, path string) ([]needRef, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) > MaxNeeds {
		return nil, fail(path, node.Line, "limit", "Too many dependencies.")
	}
	refs := make([]needRef, 0, len(items))
	seen := map[string]struct{}{}
	for i, item := range items {
		item = resolve(item)
		ref := needRef{line: item.Line}
		if item.Kind == yaml.ScalarNode {
			ref.job, err = ident(item, path)
			if err != nil {
				return nil, err
			}
		} else {
			itemPath := path + "[" + strconv.Itoa(i) + "]"
			pairs, err := mapping(item, itemPath)
			if err != nil {
				return nil, err
			}
			if err := rejectKeys(pairs, itemPath, map[string]struct{}{"job": {}, "optional": {}}, map[string]string{
				"artifacts": "List artifacts.paths on the producer job. A dependency downloads those files.",
				"outputs":   "Job outputs are not transferred in this build.",
			}); err != nil {
				return nil, err
			}
			fields := index(pairs)
			jobNode, ok := fields["job"]
			if !ok {
				return nil, fail(itemPath+".job", item.Line, "required", "Name the dependency.")
			}
			ref.job, err = ident(jobNode.node, itemPath+".job")
			if err != nil {
				return nil, err
			}
			if optional, ok := fields["optional"]; ok {
				ref.optional, err = boolValue(optional.node, itemPath+".optional")
				if err != nil {
					return nil, err
				}
			}
		}
		if _, ok := seen[ref.job]; ok {
			return nil, fail(path, item.Line, "duplicate", "Needs lists "+ref.job+" more than once.")
		}
		seen[ref.job] = struct{}{}
		refs = append(refs, ref)
	}
	return refs, nil
}

func decodeDotenv(node *yaml.Node, path string) ([]string, error) {
	values, err := stringList(node, path, MaxPaths)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fail(path, node.Line, "required", "List at least one dotenv path.")
	}
	seen := map[string]struct{}{}
	for _, value := range values {
		if strings.Contains(value, "${{") {
			if !templatePath(value) {
				return nil, failSuggest(path, node.Line, node.Column, "invalid", "Dotenv paths stay inside the workspace.", "Use a relative path such as build.env.")
			}
		} else if !validArtifact(value) {
			return nil, failSuggest(path, node.Line, node.Column, "invalid", "Dotenv paths stay inside the workspace.", "Use a relative path such as build.env.")
		}
		if _, ok := seen[value]; ok {
			return nil, fail(path, node.Line, "duplicate", "Dotenv paths are duplicated.")
		}
		seen[value] = struct{}{}
	}
	return values, nil
}

func decodeRunnerTags(node *yaml.Node, path string) ([]string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"tags": {}}, map[string]string{
		"os":       "Operating system selection is not applied in this build. Tags are the selector.",
		"arch":     "Architecture selection is not applied in this build. Tags are the selector.",
		"executor": "The repository cannot choose a privileged executor. Tags are the selector.",
	}); err != nil {
		return nil, err
	}
	item, ok := index(pairs)["tags"]
	if !ok {
		return []string{}, nil
	}
	return decodeTagValues(item.node, path+".tags")
}

func decodeEnv(node *yaml.Node, path string, _ *exprEnv) (map[string]string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if len(pairs) > 64 {
		return nil, fail(path, node.Line, "limit", "Too many environment values.")
	}
	out := map[string]string{}
	for _, item := range pairs {
		if !envNamePattern.MatchString(item.key) || strings.HasPrefix(item.key, "AFLOW_") {
			return nil, failSuggest(path+"."+item.key, item.line, 0, "invalid", "Environment names are uppercase and cannot start with AFLOW_.", "AFLOW_ is reserved for the runner.")
		}
		text, err := plainString(item.node, path+"."+item.key, 4096)
		if err != nil {
			return nil, err
		}
		if strings.ContainsAny(text, "\x00\r\n") {
			return nil, fail(path+"."+item.key, item.line, "invalid", "Environment values cannot contain a line break.")
		}
		out[item.key] = text
	}
	return out, nil
}

func expandDrafts(jobs map[string]*draft) error {
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sortStrings(names)
	type expansion struct {
		from  string
		names []string
	}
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
				return fail("jobs."+name+".matrix", job.line, "invalid", "The expanded job id is too long.")
			}
			if _, exists := jobs[id]; exists {
				return fail("jobs."+id, job.line, "duplicate", "The expanded job id is already used.")
			}
			clone := *job
			if job.approvedPlan != nil {
				declaration := *job.approvedPlan
				clone.approvedPlan = &declaration
			}
			clone.name = id
			clone.spec = matrixSpec{}
			clone.logicalName = name
			clone.instanceKey = key
			clone.fromMatrix = true
			clone.needs = append([]needRef{}, job.needs...)
			clone.tags = append([]string{}, job.tags...)
			clone.steps = cloneSteps(job.steps)
			clone.artifacts = append([]string{}, job.artifacts...)
			clone.dotenv = append([]string{}, job.dotenv...)
			clone.env = cloneEnv(job.env)
			clone.matrix = map[string]exprValue{}
			for axis, value := range combo {
				clone.matrix[axis] = exprValue{kind: "string", s: value}
				envKey, ok := matrixEnvName(axis)
				if !ok {
					continue
				}
				if _, exists := clone.env[envKey]; !exists {
					clone.env[envKey] = value
				}
			}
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
		rewritten := make([]needRef, 0, len(job.needs))
		for _, need := range job.needs {
			replaced := false
			for _, item := range expansions {
				if item.from != need.job {
					continue
				}
				for _, name := range item.names {
					rewritten = append(rewritten, needRef{job: name, optional: need.optional, line: need.line})
				}
				replaced = true
			}
			if !replaced {
				rewritten = append(rewritten, need)
			}
		}
		if len(rewritten) > MaxJobs {
			return fail("jobs."+job.name+".needs", job.line, "limit", "This job depends on more jobs than one pipeline can contain.")
		}
		job.needs = rewritten
	}
	return nil
}

func specialize(job *draft, env exprEnv) error {
	path := "jobs." + job.name
	if err := specializeTemplates(job, env); err != nil {
		return err
	}
	if job.ifExpr != "" {
		runtime, delayed, err := conditionUsesRuntime(job.ifExpr, env)
		if err != nil {
			return failSuggest(path+".if", job.line, 0, "expression", err.Error(), "A job condition can read inputs, matrix, git, run, project, and environment.")
		}
		if delayed {
			return failSuggest(path+".if", job.line, 0, "expression", "The runner, attempt, and step outputs are not known when the job is admitted.", "Use git, run, project, environment, job.name, or job.stage.")
		}
		if runtime {
			job.ifRuntime = true
		} else {
			ok, column, err := evalBool(job.ifExpr, env)
			if err != nil {
				return failSuggest(path+".if", job.line, column, "expression", err.Error(), "Conditions used to build the graph can read inputs and matrix only.")
			}
			if !ok {
				job.skip = true
				job.skipReason = "condition"
			}
		}
	}
	if strings.Contains(job.image, "${{") {
		text, err := interpolate(job.image, env)
		if err != nil {
			return failSuggest(path+".image", job.line, 0, "expression", err.Error(), "Use an input or a matrix value.")
		}
		job.image = text
	}
	if job.image == "" || !imagePatternV2.MatchString(job.image) {
		return failSuggest(path+".image", job.line, 0, "invalid", "Enter one image reference.", "The executor accepts lowercase names, digits, and . _ : / -.")
	}
	resolved := map[string]string{}
	for key, value := range job.env {
		if strings.Contains(value, "${{") {
			text, err := bindTemplate(value, env, false)
			if err != nil {
				return failSuggest(path+".env."+key, job.line, 0, "expression", err.Error(), "Use an input, a matrix value, or a system context such as git.tag. Secrets are not readable here.")
			}
			value = text
		}
		if strings.ContainsAny(value, "\x00\r\n") {
			return fail(path+".env."+key, job.line, "invalid", "The resolved environment value contains a line break.")
		}
		resolved[key] = value
	}
	job.env = resolved
	if job.language == "3" {
		return specializeV3(job, env)
	}
	if len(job.steps) > 0 && len(resolved) > 0 {
		job.steps[0].Env = cloneEnv(resolved)
	}
	return nil
}

func bindNeeds(jobs map[string]*draft, stages []string) error {
	byStage := map[string][]*draft{}
	for _, stage := range stages {
		var list []*draft
		for _, job := range jobs {
			if job.stage == stage {
				list = append(list, job)
			}
		}
		byStage[stage] = list
	}
	for name, job := range jobs {
		if !job.needsSet {
			index := stageAt(stages, job.stage)
			if index > 0 {
				for _, previous := range byStage[stages[index-1]] {
					if previous.skip {
						continue
					}
					job.needs = append(job.needs, needRef{job: previous.name})
				}
			}
		}
		kept := make([]needRef, 0, len(job.needs))
		seen := map[string]struct{}{}
		for _, need := range job.needs {
			if need.job == name {
				return fail("jobs."+name+".needs", job.line, "cycle", "A job cannot need itself.")
			}
			other, ok := jobs[need.job]
			if !ok {
				if need.optional {
					continue
				}
				return fail("jobs."+name+".needs", need.line, "unknown", "Job "+need.job+" is not defined.")
			}
			if other.skip && (need.optional || other.fromMatrix) {
				continue
			}
			if _, ok := seen[need.job]; ok {
				return fail("jobs."+name+".needs", need.line, "duplicate", "Needs lists "+need.job+" more than once.")
			}
			seen[need.job] = struct{}{}
			kept = append(kept, need)
		}
		sortNeeds(kept)
		job.needs = kept
	}
	for name, job := range jobs {
		if job.manual && !job.blocking {
			continue
		}
		for _, need := range job.needs {
			other := jobs[need.job]
			if other.manual && !other.blocking {
				return fail("jobs."+name+".needs", job.line, "optional_manual", "A required job cannot depend on optional manual job "+need.job+".")
			}
		}
	}
	return artifactCollisions(jobs)
}

func artifactCollisions(jobs map[string]*draft) error {
	for name, job := range jobs {
		seen := map[string]string{}
		for _, need := range job.needs {
			other := jobs[need.job]
			if other == nil || other.skip {
				continue
			}
			for _, path := range other.artifacts {
				if prev, ok := seen[path]; ok && prev != other.name {
					return fail("jobs."+name+".needs", job.line, "artifact_collision", "Jobs "+prev+" and "+other.name+" both produce "+path+".")
				}
				seen[path] = other.name
			}
		}
	}
	return nil
}

func sortNeeds(values []needRef) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j].job < values[j-1].job; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func draftWarnings(jobs map[string]*draft) []Warning {
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sortStrings(names)
	var warnings []Warning
	for _, name := range names {
		for _, need := range jobs[name].needs {
			if jobs[need.job].allowFailure {
				warnings = append(warnings, Warning{Code: "allow_failure_satisfies", Job: name, Message: "A failure of " + need.job + " still satisfies " + name + "."})
			}
		}
		if jobs[name].environment != "" {
			warnings = append(warnings, Warning{Code: "environment_resolved_by_server", Job: name, Message: "The environment name is resolved by the server. This file does not grant protection or create the environment."})
		}
		if jobs[name].concurrency != "" {
			warnings = append(warnings, Warning{Code: "concurrency_enforced_by_server", Job: name, Message: "The server serializes this concurrency group. The file does not acquire the lock."})
		}
		if jobs[name].network != "" {
			warnings = append(warnings, Warning{Code: "network_requested", Job: name, Message: "The network profile is a request. The server decides whether this run may use it."})
		}
	}
	return warnings
}

func orderDrafts(jobs map[string]*draft, stages []string) []Job {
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
			needs := make([]string, 0, len(job.needs))
			var optionalNeeds []string
			for _, need := range job.needs {
				needs = append(needs, need.job)
				if need.optional {
					optionalNeeds = append(optionalNeeds, need.job)
				}
			}
			steps := cloneSteps(job.steps)
			orderedJob := Job{
				Name: name, Stage: job.stage, Image: job.image, Tags: nonNil(job.tags),
				TimeoutSeconds: int(job.timeout / time.Second), Needs: nonNil(needs), OptionalNeeds: optionalNeeds,
				Manual: job.manual, Optional: job.manual && !job.blocking, AllowFailure: job.allowFailure,
				Steps: steps, Artifacts: nonNil(job.artifacts), Dotenv: nonNil(job.dotenv), Display: job.display, Description: job.description,
				Confirmation: job.confirmation, Skip: job.skip, SkipReason: job.skipReason,
				IfExpr: job.ifExpr, IfRuntime: job.ifRuntime,
				Group: job.group, LogicalName: job.logicalName, InstanceKey: job.instanceKey, Matrix: matrixStrings(job.matrix),
			}
			if job.language == "3" {
				orderedJob.Language = "3"
				orderedJob.SecretScope = job.secretScope
				orderedJob.ManagedState = job.managedState
				orderedJob.StoragePublish = job.storagePublish
				orderedJob.StorageConsume = job.storageConsume
				orderedJob.ApprovedPlan = job.approvedPlan
				orderedJob.PlanProducer = job.planProducer
				orderedJob.DataPublish = job.dataPublish
				orderedJob.DataConsume = job.dataConsume
				orderedJob.UsesJobOutputs = job.usesJobOutputs
				orderedJob.RunnerProtection = job.runnerProtection
				orderedJob.Env = cloneEnv(job.env)
				orderedJob.Shell = job.shell
				orderedJob.Workdir = job.workdir
				if job.finallyTimeout > 0 {
					orderedJob.FinallyTimeoutSeconds = int(job.finallyTimeout / time.Second)
				}
				orderedJob.Outputs = append([]JobOutput{}, job.outputs...)
				orderedJob.Capabilities = append([]string{}, job.capabilities...)
			}
			orderedJob.Environment = job.environment
			orderedJob.Concurrency = job.concurrency
			orderedJob.Network = job.network
			orderedJob.Services = append([]Service{}, job.services...)
			orderedJob.Changes = job.changes
			ordered = append(ordered, orderedJob)
		}
	}
	return ordered
}

func plainString(node *yaml.Node, path string, limit int) (string, error) {
	text, err := boundedString(node, path, limit)
	if err != nil {
		return "", err
	}
	return text, nil
}

func intScalar(node *yaml.Node, path string) (int64, error) {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" {
		return 0, failSuggest(path, node.Line, node.Column, "invalid", "Expected an integer.", "Do not quote the number.")
	}
	value, err := strconv.ParseInt(node.Value, 10, 64)
	if err != nil {
		return 0, fail(path, node.Line, "invalid", "Expected an integer.")
	}
	return value, nil
}

func floatScalar(node *yaml.Node, path string) (float64, error) {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode || (node.Tag != "!!int" && node.Tag != "!!float") {
		return 0, fail(path, node.Line, "invalid", "Expected a number.")
	}
	value, err := strconv.ParseFloat(node.Value, 64)
	if err != nil {
		return 0, fail(path, node.Line, "invalid", "Expected a number.")
	}
	return value, nil
}

func cloneEnv(values map[string]string) map[string]string {
	if len(values) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}
