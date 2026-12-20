// Package health reports liveness and readiness.
package health

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	StatusOK          = "ok"
	StatusDraining    = "draining"
	StatusUnavailable = "unavailable"
	CheckUp           = "up"
	CheckDown         = "down"
)

// Store is the persistence port used by readiness.
type Store interface {
	Ping(ctx context.Context) error
	SchemaPhase(ctx context.Context) (string, error)
}

// SchemaReporter is implemented by stores that can read the Goose version.
type SchemaReporter interface {
	SchemaVersion(ctx context.Context) (int64, error)
}

// Service evaluates probe results.
type Service struct {
	Store          Store
	Version        string
	Revision       string
	Channel        string
	SourceURL      string
	RequiredSchema int64
	RunnerProtocol int
	ModuleABIMin   int
	ModuleABIMax   int
	Now            func() time.Time
	Timeout        time.Duration
	Draining       func() bool
	Log            *slog.Logger
}

// Liveness is the process probe.
type Liveness struct {
	Status    string    `json:"status"`
	Live      bool      `json:"live"`
	Version   string    `json:"version"`
	Revision  string    `json:"revision,omitempty"`
	Channel   string    `json:"channel,omitempty"`
	SourceURL string    `json:"source_url,omitempty"`
	Time      time.Time `json:"time"`
}

// Check is one readiness dependency.
type Check struct {
	Status         string `json:"status"`
	LatencyMS      *int64 `json:"latency_ms,omitempty"`
	Phase          string `json:"phase,omitempty"`
	Version        *int64 `json:"version,omitempty"`
	Required       *int64 `json:"required,omitempty"`
	Migration      string `json:"migration,omitempty"`
	Revision       string `json:"revision,omitempty"`
	Channel        string `json:"channel,omitempty"`
	RunnerProtocol *int   `json:"runner_protocol,omitempty"`
	ModuleABIMin   *int   `json:"module_abi_min,omitempty"`
	ModuleABIMax   *int   `json:"module_abi_max,omitempty"`
}

// Checks groups readiness dependencies.
type Checks struct {
	Database Check `json:"database"`
	Schema   Check `json:"schema"`
}

// Readiness is the traffic probe.
type Readiness struct {
	Status  string    `json:"status"`
	Ready   bool      `json:"ready"`
	Version string    `json:"version"`
	Time    time.Time `json:"time"`
	Checks  Checks    `json:"checks"`
}

// Live reports whether the process should keep running.
func (s Service) Live() Liveness {
	live := !s.draining()
	status := StatusOK
	if !live {
		status = StatusDraining
	}
	return Liveness{
		Status:    status,
		Live:      live,
		Version:   s.Version,
		Revision:  s.Revision,
		Channel:   s.Channel,
		SourceURL: s.SourceURL,
		Time:      s.now(),
	}
}

// Ready reports whether the process can serve traffic.
func (s Service) Ready(ctx context.Context) Readiness {
	out := Readiness{
		Status:  StatusUnavailable,
		Ready:   false,
		Version: s.Version,
		Time:    s.now(),
		Checks: Checks{
			Database: Check{Status: CheckDown},
			Schema:   Check{Status: CheckDown},
		},
	}
	if s.draining() || s.Store == nil {
		return out
	}

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	started := time.Now()
	err := s.Store.Ping(ctx)
	latency := time.Since(started).Milliseconds()
	out.Checks.Database.LatencyMS = &latency
	if err != nil {
		s.log().Warn("database ping failed", "error", err.Error())
		return out
	}
	out.Checks.Database.Status = CheckUp

	phase, err := s.Store.SchemaPhase(ctx)
	if err != nil || phase == "" {
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			s.log().Warn("schema check failed", "error", err.Error())
		}
		return out
	}
	out.Checks.Schema.Status = CheckUp
	out.Checks.Schema.Phase = phase
	if reporter, ok := s.Store.(SchemaReporter); ok {
		version, err := reporter.SchemaVersion(ctx)
		if err != nil {
			out.Checks.Schema.Status = CheckDown
			s.log().Warn("schema version unavailable")
			return out
		}
		out.Checks.Schema.Version = &version
		required := s.RequiredSchema
		if required == 0 {
			required = version
		}
		out.Checks.Schema.Required = &required
		out.Checks.Schema.Migration = "current"
		if version != required {
			out.Checks.Schema.Migration = "behind"
			if version > required {
				out.Checks.Schema.Migration = "ahead"
			}
			out.Checks.Schema.Status = CheckDown
			return out
		}
	}
	if s.Revision != "" {
		out.Checks.Schema.Revision = s.Revision
	}
	if s.Channel != "" {
		out.Checks.Schema.Channel = s.Channel
	}
	if s.RunnerProtocol > 0 {
		protocol := s.RunnerProtocol
		out.Checks.Schema.RunnerProtocol = &protocol
	}
	if s.ModuleABIMax > 0 {
		minABI, maxABI := s.ModuleABIMin, s.ModuleABIMax
		if minABI == 0 {
			minABI = 1
		}
		out.Checks.Schema.ModuleABIMin = &minABI
		out.Checks.Schema.ModuleABIMax = &maxABI
	}
	out.Status = StatusOK
	out.Ready = true
	return out
}

func (s Service) draining() bool {
	return s.Draining != nil && s.Draining()
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}
