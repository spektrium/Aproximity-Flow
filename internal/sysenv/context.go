// Package sysenv is the public CI context pinned by the server.
// Shell variables are always present. A missing fact is an empty string.
// Typed expressions use null for that same fact. A missing fact is not trust.
package sysenv

import (
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ShortSHALength is the fixed hexadecimal prefix of AFLOW_GIT_SHORT_SHA.
// It is not a unique commit id. Pipelines that need identity use AFLOW_GIT_SHA.
const ShortSHALength = 12

// Literal is one typed expression value. Kind null means the fact is unknown.
type Literal struct {
	Kind string
	S    string
	B    bool
	I    int64
}

// Context is the metadata one assignment may expose.
// Job attempt and runner fields are filled when the attempt is leased.
// Earlier fields are pinned when the run is created and are not rewritten by a retry.
type Context struct {
	Ref            string
	SHA            string
	BeforeSHA      string
	DefaultBranch  string
	Repository     string
	RepositoryURL  string
	Provider       string
	PRNumber       string
	PRSourceBranch string
	PRTargetBranch string
	// Trigger is the stored source: webhook, manual, schedule, rerun, rollback, pull_request.
	Trigger      string
	Protected    bool
	ProjectID    string
	ProjectName  string
	PipelineID   string
	PipelineName string
	RunID        string
	RunNumber    int
	RunURL       string
	ServerURL    string
	CreatedAt    time.Time
	JobID        string
	JobName      string
	JobStage     string
	Attempt      int
	RunnerID     string
	RunnerName   string
	Environment  string
	ActorID      string
	ActorName    string
}

// Record is the immutable slice stored on the run.
// SHA, ref, trigger, and the protection bit stay in their existing columns.
type Record struct {
	DocumentPath    string `json:"document_path,omitempty"`
	SourceDigest    string `json:"source_digest,omitempty"`
	PlanDigest      string `json:"plan_digest,omitempty"`
	CompilerVersion string `json:"compiler_version,omitempty"`
	GitSource       string `json:"git_source,omitempty"`
	BeforeSHA       string `json:"before_sha,omitempty"`
	DefaultBranch   string `json:"default_branch,omitempty"`
	Provider        string `json:"provider,omitempty"`
	Repository      string `json:"repository,omitempty"`
	RepositoryURL   string `json:"repository_url,omitempty"`
	ProjectName     string `json:"project_name,omitempty"`
	PipelineName    string `json:"pipeline_name,omitempty"`
	ActorID         string `json:"actor_id,omitempty"`
	TagMoved        bool   `json:"tag_moved,omitempty"`
}

// Variable is one shell binding shown in the run catalog. Values are not secrets.
type Variable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// View is the public run summary. It does not include credentials or webhook bodies.
type View struct {
	Trigger   string     `json:"trigger,omitempty"`
	RefType   string     `json:"ref_type,omitempty"`
	RefName   string     `json:"ref_name,omitempty"`
	Tag       string     `json:"tag,omitempty"`
	Branch    string     `json:"branch,omitempty"`
	ShortSHA  string     `json:"short_sha,omitempty"`
	Protected bool       `json:"protected"`
	Variables []Variable `json:"variables,omitempty"`
}

// RefParts is a checked Git ref. Type is branch, tag, commit, or unknown.
// A bare SHA is a commit. Anything else is unknown: the branch is not guessed.
type RefParts struct {
	Type   string
	Name   string
	Branch string
	Tag    string
}

// ClassifyRef splits a verified ref. It does not invent a branch from a SHA.
func ClassifyRef(ref string) RefParts {
	switch {
	case strings.HasPrefix(ref, "refs/heads/"):
		name := strings.TrimPrefix(ref, "refs/heads/")
		if !safeLeaf(name) {
			return RefParts{Type: "unknown"}
		}
		return RefParts{Type: "branch", Name: name, Branch: name}
	case strings.HasPrefix(ref, "refs/tags/"):
		name := strings.TrimPrefix(ref, "refs/tags/")
		if !safeLeaf(name) {
			return RefParts{Type: "unknown"}
		}
		return RefParts{Type: "tag", Name: name, Tag: name}
	case exactSHA(ref):
		return RefParts{Type: "commit"}
	default:
		return RefParts{Type: "unknown"}
	}
}

// PublicTrigger maps the stored source onto the values pipelines may read.
// api and cross_project are not emitted: this server does not have those sources.
// A webhook becomes push or tag from the verified ref. An unclassified webhook stays webhook.
func PublicTrigger(stored, ref string) string {
	switch stored {
	case "webhook":
		switch ClassifyRef(ref).Type {
		case "tag":
			return "tag"
		case "branch":
			return "push"
		default:
			return "webhook"
		}
	case "manual", "schedule", "rerun", "rollback", "pull_request":
		return stored
	default:
		return ""
	}
}

// ShortSHA returns the documented prefix. A SHA that is not 40 hex digits yields empty.
func ShortSHA(sha string) string {
	if !exactSHA(sha) {
		return ""
	}
	return sha[:ShortSHALength]
}

// SanitizeURL drops userinfo, query, and fragment. Other schemes yield empty.
func SanitizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	switch parsed.Scheme {
	case "https", "http", "ssh":
	default:
		return ""
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

// RepositoryName is owner/repo. Empty pieces stay empty instead of a bare slash.
func RepositoryName(owner, name string) string {
	owner, name = strings.Trim(owner, "/"), strings.Trim(name, "/")
	if owner == "" || name == "" || strings.Contains(owner, "/") || strings.ContainsAny(owner+"/"+name, " \t\r\n@") {
		return ""
	}
	return owner + "/" + name
}

// CleanBranch accepts a provider default branch and rejects traversal.
func CleanBranch(name string) string {
	if !safeLeaf(name) || strings.Contains(name, "refs/") {
		return ""
	}
	return name
}

// RunURL joins the public server origin and the pipeline path. An empty origin stays empty.
func RunURL(server string, runID uuid.UUID) string {
	server = strings.TrimRight(SanitizeURL(server), "/")
	if server == "" || runID == uuid.Nil {
		return ""
	}
	return server + "/pipelines/" + runID.String()
}

// Shell returns every public variable. Booleans are true or false. Unknown text is empty.
// The map is safe to copy into a job. It does not contain tokens or webhook payloads.
func (c Context) Shell() map[string]string {
	parts := ClassifyRef(c.Ref)
	protected := "false"
	if c.Protected {
		protected = "true"
	}
	number := ""
	if c.RunNumber > 0 {
		number = itoa(c.RunNumber)
	}
	attempt := ""
	if c.Attempt > 0 {
		attempt = itoa(c.Attempt)
	}
	created := ""
	if !c.CreatedAt.IsZero() {
		created = c.CreatedAt.UTC().Format(time.RFC3339)
	}
	values := map[string]string{
		"AFLOW_GIT_TAG":              parts.Tag,
		"AFLOW_GIT_BRANCH":           parts.Branch,
		"AFLOW_GIT_REF":              checkedRef(c.Ref),
		"AFLOW_GIT_REF_NAME":         parts.Name,
		"AFLOW_GIT_REF_TYPE":         parts.Type,
		"AFLOW_GIT_SHA":              checkedSHA(c.SHA),
		"AFLOW_GIT_SHORT_SHA":        ShortSHA(c.SHA),
		"AFLOW_GIT_BEFORE_SHA":       checkedSHA(c.BeforeSHA),
		"AFLOW_GIT_DEFAULT_BRANCH":   CleanBranch(c.DefaultBranch),
		"AFLOW_GIT_REPOSITORY":       oneLine(c.Repository),
		"AFLOW_GIT_REPOSITORY_URL":   SanitizeURL(c.RepositoryURL),
		"AFLOW_GIT_PROVIDER":         providerName(c.Provider),
		"AFLOW_GIT_PR_NUMBER":        digits(c.PRNumber),
		"AFLOW_GIT_PR_SOURCE_BRANCH": CleanBranch(c.PRSourceBranch),
		"AFLOW_GIT_PR_TARGET_BRANCH": CleanBranch(c.PRTargetBranch),
		"AFLOW_TRIGGER":              PublicTrigger(c.Trigger, c.Ref),
		"AFLOW_REF_PROTECTED":        protected,
		"AFLOW_PROJECT_ID":           idOrEmpty(c.ProjectID),
		"AFLOW_PROJECT_NAME":         oneLine(c.ProjectName),
		"AFLOW_PIPELINE_ID":          idOrEmpty(c.PipelineID),
		"AFLOW_PIPELINE_NAME":        oneLine(c.PipelineName),
		"AFLOW_RUN_ID":               idOrEmpty(c.RunID),
		"AFLOW_RUN_NUMBER":           number,
		"AFLOW_RUN_URL":              c.RunURL,
		"AFLOW_RUN_CREATED_AT":       created,
		"AFLOW_JOB_ID":               idOrEmpty(c.JobID),
		"AFLOW_JOB_NAME":             oneLine(c.JobName),
		"AFLOW_JOB_STAGE":            oneLine(c.JobStage),
		"AFLOW_JOB_ATTEMPT":          attempt,
		"AFLOW_RUNNER_ID":            idOrEmpty(c.RunnerID),
		"AFLOW_RUNNER_NAME":          oneLine(c.RunnerName),
		"AFLOW_ENVIRONMENT":          oneLine(c.Environment),
		"AFLOW_SERVER_URL":           strings.TrimRight(SanitizeURL(c.ServerURL), "/"),
		"AFLOW_ACTOR_ID":             idOrEmpty(c.ActorID),
		"AFLOW_ACTOR_NAME":           actorLabel(c.ActorName),
	}
	return values
}

// Catalog lists the shell bindings in a stable order.
func (c Context) Catalog() []Variable {
	shell := c.Shell()
	names := Names()
	out := make([]Variable, len(names))
	for i, name := range names {
		out[i] = Variable{Name: name, Value: shell[name]}
	}
	return out
}

// View builds the API summary from this context.
func (c Context) View() View {
	parts := ClassifyRef(c.Ref)
	return View{
		Trigger: PublicTrigger(c.Trigger, c.Ref), RefType: parts.Type, RefName: parts.Name,
		Tag: parts.Tag, Branch: parts.Branch, ShortSHA: ShortSHA(c.SHA), Protected: c.Protected,
		Variables: c.Catalog(),
	}
}

// Runtime is the typed expression context. Empty text is null. Protection is a bool, never null:
// absence of proof is false and does not raise trust.
func (c Context) Runtime() map[string]map[string]Literal { return c.typed() }

// Names is the stable public shell contract.
func Names() []string {
	names := []string{
		"AFLOW_GIT_TAG", "AFLOW_GIT_BRANCH", "AFLOW_GIT_REF", "AFLOW_GIT_REF_NAME", "AFLOW_GIT_REF_TYPE",
		"AFLOW_GIT_SHA", "AFLOW_GIT_SHORT_SHA", "AFLOW_GIT_BEFORE_SHA", "AFLOW_GIT_DEFAULT_BRANCH",
		"AFLOW_GIT_REPOSITORY", "AFLOW_GIT_REPOSITORY_URL", "AFLOW_GIT_PROVIDER",
		"AFLOW_GIT_PR_NUMBER", "AFLOW_GIT_PR_SOURCE_BRANCH", "AFLOW_GIT_PR_TARGET_BRANCH",
		"AFLOW_TRIGGER", "AFLOW_REF_PROTECTED",
		"AFLOW_PROJECT_ID", "AFLOW_PROJECT_NAME", "AFLOW_PIPELINE_ID", "AFLOW_PIPELINE_NAME",
		"AFLOW_RUN_ID", "AFLOW_RUN_NUMBER", "AFLOW_RUN_URL", "AFLOW_RUN_CREATED_AT",
		"AFLOW_JOB_ID", "AFLOW_JOB_NAME", "AFLOW_JOB_STAGE", "AFLOW_JOB_ATTEMPT",
		"AFLOW_RUNNER_ID", "AFLOW_RUNNER_NAME", "AFLOW_ENVIRONMENT", "AFLOW_SERVER_URL",
		"AFLOW_ACTOR_ID", "AFLOW_ACTOR_NAME",
	}
	sort.Strings(names)
	return names
}

// IsPublic reports whether a remote shell may receive this name.
// Checkout helpers such as AFLOW_SHA and AFLOW_OUTPUT stay on the runner.
func IsPublic(name string) bool {
	for _, item := range Names() {
		if item == name {
			return true
		}
	}
	return false
}

// FieldKnown reports whether a typed context field exists.
func FieldKnown(root, field string) bool {
	fields, ok := fieldCatalog[root]
	if !ok {
		return false
	}
	_, ok = fields[field]
	return ok
}

// textFields are stored as strings. Empty becomes null in Runtime().
var fieldCatalog = map[string]map[string]struct{}{
	"git": {
		"tag": {}, "branch": {}, "ref": {}, "ref_name": {}, "ref_type": {}, "sha": {}, "short_sha": {},
		"before_sha": {}, "default_branch": {}, "repository": {}, "repository_url": {}, "provider": {},
		"pr_number": {}, "pr_source_branch": {}, "pr_target_branch": {},
	},
	"run":         {"id": {}, "number": {}, "url": {}, "created_at": {}, "trigger": {}, "protected": {}},
	"project":     {"id": {}, "name": {}, "pipeline_id": {}, "pipeline_name": {}},
	"job":         {"id": {}, "name": {}, "stage": {}, "attempt": {}},
	"environment": {"name": {}},
	"runner":      {"id": {}, "name": {}},
	"actor":       {"id": {}, "name": {}},
}

func textMap(values map[string]string) map[string]Literal {
	out := make(map[string]Literal, len(values))
	for key, value := range values {
		if value == "" {
			out[key] = Literal{Kind: "null"}
		} else {
			out[key] = Literal{Kind: "string", S: value}
		}
	}
	return out
}

func timeText(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func providerName(value string) string {
	switch value {
	case "github", "forgejo", "gitea":
		return value
	default:
		return ""
	}
}

func checkedRef(ref string) string {
	if ClassifyRef(ref).Type == "unknown" {
		return ""
	}
	return ref
}

func checkedSHA(sha string) string {
	if !exactSHA(sha) {
		return ""
	}
	return strings.ToLower(sha)
}

func exactSHA(sha string) bool {
	if len(sha) != 40 || strings.Trim(sha, "0") == "" {
		return false
	}
	for _, r := range sha {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func safeLeaf(name string) bool {
	if name == "" || len(name) > 256 || strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.ContainsAny(name, " \t\r\n") {
		return false
	}
	return true
}

func oneLine(value string) string {
	if strings.ContainsAny(value, "\x00\r\n") {
		return ""
	}
	return value
}

func actorLabel(value string) string {
	value = oneLine(value)
	if strings.Contains(value, "@") {
		return ""
	}
	return value
}

func idOrEmpty(value string) string {
	parsed, err := uuid.Parse(value)
	if err != nil || parsed == uuid.Nil {
		return ""
	}
	return parsed.String()
}

func digits(value string) string {
	if value == "" {
		return ""
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return value
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}

func (c Context) typed() map[string]map[string]Literal {
	parts := ClassifyRef(c.Ref)
	git := textMap(map[string]string{
		"tag": parts.Tag, "branch": parts.Branch, "ref": checkedRef(c.Ref), "ref_name": parts.Name,
		"ref_type": parts.Type, "sha": checkedSHA(c.SHA), "short_sha": ShortSHA(c.SHA),
		"before_sha": checkedSHA(c.BeforeSHA), "default_branch": CleanBranch(c.DefaultBranch),
		"repository": c.Repository, "repository_url": SanitizeURL(c.RepositoryURL),
		"provider": providerName(c.Provider), "pr_number": digits(c.PRNumber),
		"pr_source_branch": CleanBranch(c.PRSourceBranch), "pr_target_branch": CleanBranch(c.PRTargetBranch),
	})
	// ref_type is never unknown-as-null: unknown is the value.
	git["ref_type"] = Literal{Kind: "string", S: parts.Type}
	run := textMap(map[string]string{
		"id": idOrEmpty(c.RunID), "url": c.RunURL, "created_at": timeText(c.CreatedAt),
		"trigger": PublicTrigger(c.Trigger, c.Ref),
	})
	if c.RunNumber > 0 {
		run["number"] = Literal{Kind: "int", I: int64(c.RunNumber)}
	} else {
		run["number"] = Literal{Kind: "null"}
	}
	run["protected"] = Literal{Kind: "bool", B: c.Protected}
	job := textMap(map[string]string{"id": idOrEmpty(c.JobID), "name": oneLine(c.JobName), "stage": oneLine(c.JobStage)})
	if c.Attempt > 0 {
		job["attempt"] = Literal{Kind: "int", I: int64(c.Attempt)}
	} else {
		job["attempt"] = Literal{Kind: "null"}
	}
	return map[string]map[string]Literal{
		"git": git, "run": run, "job": job,
		"project": textMap(map[string]string{
			"id": idOrEmpty(c.ProjectID), "name": oneLine(c.ProjectName),
			"pipeline_id": idOrEmpty(c.PipelineID), "pipeline_name": oneLine(c.PipelineName),
		}),
		"environment": textMap(map[string]string{"name": oneLine(c.Environment)}),
		"runner":      textMap(map[string]string{"id": idOrEmpty(c.RunnerID), "name": oneLine(c.RunnerName)}),
		"actor":       textMap(map[string]string{"id": idOrEmpty(c.ActorID), "name": actorLabel(c.ActorName)}),
	}
}
