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

// Service evaluates probe results.
type Service struct {
	Store     Store
	Version   string
	Revision  string
	Channel   string
	SourceURL string
	Now       func() time.Time
	Timeout   time.Duration
	Draining  func() bool
	Log       *slog.Logger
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
	Status    string `json:"status"`
	LatencyMS *int64 `json:"latency_ms,omitempty"`
	Phase     string `json:"phase,omitempty"`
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
