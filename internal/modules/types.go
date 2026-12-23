// Package modules is the built-in module registry, schema checker, and executor.
// Modules share one descriptor format. They do not each bring a parser.
package modules

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/runctx"
)

const Version = "1.0.0"

// Field is one input or output. Secret fields accept only a secret reference.
type Field struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Default     any      `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	ItemType    string   `json:"item_type,omitempty"`
	Properties  []Field  `json:"properties,omitempty"`
	Conflicts   []string `json:"conflicts,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`
}

// Descriptor is the contract stored with a resolved module.
type Descriptor struct {
	Namespace    string   `json:"namespace"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Inputs       []Field  `json:"inputs"`
	Outputs      []Field  `json:"outputs"`
	Secrets      []string `json:"secrets"`
	Capabilities []string `json:"capabilities"`
	Contexts     []string `json:"contexts"`
	Executables  []string `json:"executables"`
	SideEffect   string   `json:"side_effect"`
	RetrySafe    bool     `json:"retry_safe"`
	Timeout      string   `json:"timeout"`
	Network      bool     `json:"network"`
	Filesystem   string   `json:"filesystem"`
	Privilege    string   `json:"privilege"`
	Examples     []string `json:"examples"`
	Deprecated   bool     `json:"deprecated,omitempty"`
	Pinned       string   `json:"-"`
}

// Pin is the digest stored in the compiled plan.
func (d Descriptor) Pin() string {
	if d.Pinned != "" {
		return d.Pinned
	}
	return d.Digest()
}

// ID is namespace.name.
func (d Descriptor) ID() string { return d.Namespace + "." + d.Name }

// Digest pins the built-in implementation. It does not include examples.
func (d Descriptor) Digest() string {
	payload, _ := json.Marshal(struct {
		ID         string   `json:"id"`
		Version    string   `json:"version"`
		Inputs     []Field  `json:"inputs"`
		Outputs    []Field  `json:"outputs"`
		SideEffect string   `json:"side_effect"`
		Contexts   []string `json:"contexts"`
	}{d.ID(), d.Version, d.Inputs, d.Outputs, d.SideEffect, d.Contexts})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// Allow is one external plugin an organization has pinned.
type Allow struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// Ref is a secret reference found in inputs. The value is not here.
type Ref struct {
	Name  string
	Input string
}

// Call is one execution. Secrets are resolved by the runner and are not logged.
type Call struct {
	SummarizePlan bool
	ApprovedPlan  *planreport.Report
	Module        Descriptor
	Inputs        map[string]any
	Secrets       map[string]string
	SecretPaths   map[string]string
	Env           map[string]string
	Workdir       string
	Context       runctx.Context
	ExecuteLogged func(context.Context, runctx.Context, runctx.Exec, bool) (runctx.Result, error)
	Note          func(string)
	Attempt       string
	Plugins       string
	Files         Artifacts
}

// A command opts in to streaming only the pipes that were already public logs.
func (call Call) execute(ctx context.Context, execution runctx.Context, req runctx.Exec, stdout bool) (runctx.Result, error) {
	if call.ExecuteLogged != nil {
		return call.ExecuteLogged(ctx, execution, req, stdout)
	}
	return execution.Execute(ctx, req)
}

// Artifacts is the existing runner transport. Modules do not open a second store.
type Artifacts interface {
	Upload(ctx context.Context, path string) error
	Download(ctx context.Context, name, dest string) error
}

// Result is a module outcome. Env is published only for the keys the executor sets.
type Result struct {
	ExitCode int
	Outputs  map[string]string
	Env      map[string]string
	Unknown  bool
	Logs     string
}

// Error is a schema or execution explanation with a source location when it has one.
type Error struct {
	Field      string
	Line       int
	Column     int
	Code       string
	Message    string
	Suggestion string
}

func (e *Error) Error() string { return e.Message }

func fail(field, code, message string) error {
	return &Error{Field: field, Code: code, Message: message}
}
