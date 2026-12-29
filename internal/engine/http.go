package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/buildinfo"
	"aproximity.dev/flow/internal/platform/httpx"
	"aproximity.dev/flow/internal/runnerauth"
)

// Handler serves pipeline runs and the queue protocol.
type Handler struct {
	Store     *Store
	Log       *slog.Logger
	PublicURL string
	Draining  *atomic.Bool
	AllowHTTP bool
}

// Mount registers user and runner routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/projects/{id}/pipelines", h.list)
		protected.Get("/projects/{id}/schedules", h.listSchedules)
		protected.Get("/projects/{id}/runner-availability", h.runnerAvailability)
		protected.Get("/organizations/{id}/pipelines", h.history)
		protected.Get("/pipelines", h.accessibleHistory)
		protected.Get("/attention", h.attention)
		protected.Get("/search", h.search)
		protected.Get("/pipelines/{id}", h.get)
		protected.Get("/organizations/{id}/runners", h.listRunners)
		protected.Get("/organizations/{id}/runner-connection", h.runnerConnection)
		protected.Get("/organizations/{id}/runner-metrics", h.runnerMetrics)
		protected.Get("/runners/{id}", h.getRunner)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/projects/{id}/pipelines", h.create)
			write.Post("/projects/{id}/launch-preview", h.preview)
			write.Post("/pipelines/{id}/cancel", h.cancel)
			write.Post("/pipelines/{id}/rerun", h.rerun)
			write.Post("/jobs/{id}/retry", h.retry)
			write.Post("/jobs/{id}/play", h.play)
			write.Post("/schedules/{id}/pause", h.pauseSchedule)
			write.Post("/schedules/{id}/resume", h.resumeSchedule)
			write.Post("/schedules/{id}/run", h.runSchedule)
			write.Post("/organizations/{id}/runners", h.createRunner)
			write.Post("/runners/{id}/pause", h.pause)
			write.Post("/runners/{id}/resume", h.resume)
			write.Post("/runners/{id}/drain", h.drain)
			write.Post("/runners/{id}/revoke", h.revoke)
			write.Delete("/runners/{id}", h.archive)
			write.Post("/runners/{id}/enrollments", h.reenroll)
		})
	})
}

// MountProtocol registers the outbound runner protocol on the server root.
func (h *Handler) MountProtocol(r chi.Router) {
	r.Post("/runner/v1/enroll", h.enroll)
	r.Post("/runner/v1/unregister", h.unregister)
	r.Post("/runner/v1/heartbeat", h.heartbeat)
	r.Post("/runner/v1/diagnose", h.diagnose)
	r.Post("/runner/v1/release", h.release)
	r.Post("/runner/v1/acquire", h.acquire)
	r.Post("/runner/v1/start", h.start)
	r.Post("/runner/v1/renew", h.renew)
	r.Post("/runner/v1/finish", h.finish)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	// Protected, repository, and SHA are not accepted from the client.
	// ref is a lookup key. The server resolves it and does not trust a client SHA.
	meta := RunMeta{Trigger: "manual", serverTrust: true}
	var expectedSHA string
	if r.ContentLength != 0 {
		var body struct {
			Inputs       map[string]json.RawMessage `json:"inputs"`
			Ref          string                     `json:"ref"`
			DefinitionID uuid.UUID                  `json:"definition_id"`
			ExpectedSHA  string                     `json:"expected_sha"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		meta.Inputs = body.Inputs
		meta.DefinitionID = body.DefinitionID
		expectedSHA = body.ExpectedSHA
		if body.Ref != "" {
			if !validRequestedRef(body.Ref) {
				h.fail(w, r, ErrInvalid)
				return
			}
			meta.Ref = body.Ref
		}
	}
	if expectedSHA != "" && (meta.DefinitionID == uuid.Nil || !exactSHA(expectedSHA)) {
		h.fail(w, r, ErrInvalid)
		return
	}
	project, err := h.Store.Accounts.GetProject(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !project.Allows(identity.PermPipelineRun) {
		h.fail(w, r, ErrForbidden)
		return
	}
	if meta.DefinitionID != uuid.Nil {
		if h.Store.Documents == nil {
			h.fail(w, r, ErrInvalid)
			return
		}
		def, err := h.Store.Documents.GetDefinition(r.Context(), actor, projectID, meta.DefinitionID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if !def.Enabled || def.Missing {
			h.fail(w, r, ErrConflict)
			return
		}
		if def.Source == "git" {
			if h.Store.ReadFile == nil {
				h.fail(w, r, ErrRefUnresolved)
				return
			}
			if !h.bindRef(w, r, projectID, &meta) {
				return
			}
			if expectedSHA != "" && meta.SHA != expectedSHA {
				h.fail(w, r, ErrLaunchChanged)
				return
			}
			source, err := h.Store.ReadFile(WithGitSource(r.Context(), meta.GitSource), projectID, meta.SHA, def.Path)
			if err != nil {
				h.fail(w, r, ErrRefUnresolved)
				return
			}
			saved, record, err := h.Store.Documents.SaveGitSource(WithGitSource(r.Context(), meta.GitSource), actor, projectID, def.Path, source, meta.SHA, httpx.RequestID(r.Context()))
			if err != nil {
				h.fail(w, r, err)
				return
			}
			meta.DefinitionID = saved.ID
			meta.SnapshotID = record.ID
		} else {
			if expectedSHA != "" {
				h.fail(w, r, ErrInvalid)
				return
			}
			// A saved document launches from its snapshot. A branch name is not a commit.
			meta.Ref = ""
		}
	} else if meta.Ref != "" && !h.bindRef(w, r, projectID, &meta) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 256 || strings.HasPrefix(key, "webhook:") || strings.HasPrefix(key, "rerun:") {
		h.fail(w, r, ErrInvalid)
		return
	}
	run, created, err := h.Store.CreateRun(r.Context(), actor, projectID, key, httpx.RequestID(r.Context()), meta)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, run)
}

// bindRef turns a requested ref into the commit the server just resolved.
func (h *Handler) bindRef(w http.ResponseWriter, r *http.Request, projectID uuid.UUID, meta *RunMeta) bool {
	if meta.Ref == "" || h.Store.Resolve == nil {
		h.fail(w, r, ErrRefUnresolved)
		return false
	}
	sha, repository, err := h.Store.resolveSource(r.Context(), projectID, meta.Ref, meta)
	if err != nil || !exactSHA(sha) || repository == "" {
		h.fail(w, r, ErrRefUnresolved)
		return false
	}
	meta.SHA = sha
	meta.Repository = repository
	meta.Verified = true
	return true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	query := r.URL.Query()
	var since *time.Time
	if raw := query.Get("since"); raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Invalid since timestamp")
			return
		}
		since = &value
	}
	runs, err := h.Store.ListRuns(r.Context(), actor, projectID, query.Get("summary") == "1", since)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": runs})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	run, err := h.Store.GetRun(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (h *Handler) rerun(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		ConfirmUnknown bool `json:"confirm_unknown"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 256 {
		h.fail(w, r, ErrInvalid)
		return
	}
	run, created, err := h.Store.RerunConfirmed(r.Context(), actor, id, key, httpx.RequestID(r.Context()), body.ConfirmUnknown)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, run)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.Cancel(r.Context(), actor, id, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ConfirmUnknown bool `json:"confirm_unknown"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.RetryJob(r.Context(), actor, id, httpx.RequestID(r.Context()), body.ConfirmUnknown)
	})
}

func (h *Handler) play(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.Play(r.Context(), actor, id, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) listSchedules(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListSchedules(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	history, err := h.Store.ListScheduleHistory(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "history": history})
}

func (h *Handler) pauseSchedule(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.SetSchedulePaused(r.Context(), actor, id, true, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) resumeSchedule(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.SetSchedulePaused(r.Context(), actor, id, false, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) runSchedule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	run, err := h.Store.RunSchedule(r.Context(), actor, id, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, run)
}

func (h *Handler) mutate(w http.ResponseWriter, r *http.Request, fn func(uuid.UUID, uuid.UUID) error) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := fn(actor, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createRunner(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name        string   `json:"name"`
		Tags        []string `json:"tags"`
		Concurrency int      `json:"concurrency"`
		Protected   bool     `json:"protected"`
		ServerURL   string   `json:"server_url"`
		CustomCA    bool     `json:"custom_ca"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Concurrency == 0 {
		body.Concurrency = 1
	}
	endpoint := body.ServerURL
	if endpoint == "" {
		endpoint = h.runnerURL(r)
	}
	parsed, err := runnerauth.ParseOrigin(endpoint)
	if err != nil || len(endpoint) > 1024 || (body.ServerURL != "" && parsed.Scheme == "http" && !h.AllowHTTP) || (body.CustomCA && parsed.Scheme != "https") {
		h.fail(w, r, ErrInvalid)
		return
	}
	endpoint = parsed.String()
	runner, token, expires, err := h.Store.CreateEnrollmentForEndpoint(r.Context(), actor, orgID, body.Name, body.Tags, body.Concurrency, body.Protected, httpx.RequestID(r.Context()), endpoint)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"runner": runner, "enrollment_token": token, "expires_at": expires.UTC().Format(time.RFC3339),
		"install": installText(endpoint, body.CustomCA),
	})
}

func (h *Handler) runnerConnection(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.Store.orgReader(r.Context(), actor, orgID); err != nil {
		h.fail(w, r, err)
		return
	}
	endpoint := ""
	if parsed, err := runnerauth.ParseOrigin(h.PublicURL); err == nil {
		endpoint = parsed.String()
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"server_url": endpoint, "allow_http": h.AllowHTTP})
}

func (h *Handler) getRunner(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	runner, err := h.Store.GetRunner(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, runner)
}

func (h *Handler) runnerMetrics(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	metrics, err := h.Store.GetRunnerMetrics(r.Context(), actor, orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, metrics)
}

// runnerAvailability intentionally exposes no identities, labels, capacity or
// protected infrastructure. Scheduling still evaluates each job separately.
func (h *Handler) runnerAvailability(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	project, err := h.Store.Accounts.GetProject(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var online bool
	err = h.Store.Pool.QueryRow(r.Context(), `SELECT EXISTS (
    SELECT FROM runners WHERE organization_id=$1 AND archived_at IS NULL
      AND status='online' AND NOT protected AND NOT draining AND NOT session_draining
      AND executor_healthy IS NOT FALSE AND last_heartbeat >= $2
      AND (protocol_floor < $3 OR session_id IS NOT NULL)
  )`, project.OrganizationID, h.Store.now().Add(-h.Store.heartbeatFor()*2/3), CurrentProtocolVersion).Scan(&online)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, 200, map[string]bool{"online": online})
}

func (h *Handler) listRunners(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListRunners(r.Context(), actor, orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) reenroll(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	runner, err := h.Store.GetRunner(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	token, expires, err := h.Store.Reenroll(r.Context(), actor, id, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	endpoint := runner.ServerEndpoint
	if endpoint == "" {
		endpoint = h.runnerURL(r)
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"enrollment_token": token, "expires_at": expires.UTC().Format(time.RFC3339),
		"install": installText(endpoint, false),
	})
}

func (h *Handler) pause(w http.ResponseWriter, r *http.Request)  { h.runnerAdmin(w, r, h.Store.Pause) }
func (h *Handler) resume(w http.ResponseWriter, r *http.Request) { h.runnerAdmin(w, r, h.Store.Resume) }
func (h *Handler) drain(w http.ResponseWriter, r *http.Request)  { h.runnerAdmin(w, r, h.Store.Drain) }
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) { h.runnerAdmin(w, r, h.Store.Revoke) }
func (h *Handler) archive(w http.ResponseWriter, r *http.Request) {
	h.runnerAdmin(w, r, h.Store.Archive)
}

func (h *Handler) runnerAdmin(w http.ResponseWriter, r *http.Request, fn func(context.Context, uuid.UUID, uuid.UUID, string) error) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := fn(r.Context(), actor, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) enroll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token     string    `json:"token"`
		Version   string    `json:"version"`
		Protocol  int       `json:"protocol"`
		RequestID uuid.UUID `json:"registration_request_id"`
		Proof     string    `json:"registration_proof"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	credential, runner, err := h.Store.EnrollWithProof(r.Context(), body.Token, body.Version, body.Protocol, body.RequestID, body.Proof)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"token": credential, "runner": runner, "protocol": body.Protocol})
}

func (h *Handler) unregister(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	if err := h.Store.Unregister(r.Context(), token); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body struct {
		Version         string `json:"version"`
		Protocol        int    `json:"protocol"`
		Draining        bool   `json:"draining"`
		ExecutorHealthy *bool  `json:"executor_healthy"`
		ModuleABI       *int   `json:"module_abi"`
		ServiceABI      *int   `json:"service_abi"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.HeartbeatSession(r.Context(), token, body.Version, body.Protocol, body.Draining, body.ExecutorHealthy, body.ModuleABI, body.ServiceABI); err != nil {
		h.fail(w, r, err)
		return
	}
	if body.Protocol == CurrentProtocolVersion {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"protocol_min": ProtocolVersion, "protocol_max": CurrentProtocolVersion, "compatible": true,
			"module_abi_max":    3,
			"heartbeat_seconds": int(h.Store.heartbeatEvery() / time.Second), "lease_ttl_seconds": int(h.Store.leaseFor() / time.Second),
			"maintenance": h.Draining != nil && h.Draining.Load(), "server_version": buildinfo.Version,
		})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) diagnose(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	err := h.Store.tx(r.Context(), func(tx pgx.Tx) error {
		_, err := h.Store.authenticatedRunner(r.Context(), tx, token)
		return err
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"protocol_min": ProtocolVersion, "protocol_max": CurrentProtocolVersion})
}

func (h *Handler) release(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	if err := h.Store.ReleaseSession(r.Context(), token); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SecretCapabilityHeader opts an authenticated runner into typed secret delivery.
const SecretCapabilityHeader = "X-Aflow-Secret-Delivery"

type secretCapabilityKey struct{}

func (h *Handler) acquire(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(SecretCapabilityHeader) == "1" {
		r = r.WithContext(context.WithValue(r.Context(), secretCapabilityKey{}, true))
	}
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	wait := 0
	var acquireRequestID uuid.UUID
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		var err error
		acquireRequestID, err = uuid.Parse(key)
		if err != nil || acquireRequestID == uuid.Nil {
			h.fail(w, r, ErrInvalid)
			return
		}
	}
	if r.URL.Query().Get("resume") == "true" {
		grant, err := h.Store.ReplayAssignment(r.Context(), token, acquireRequestID)
		if err != nil {
			h.fail(w, r, err)
		} else if grant == nil {
			w.WriteHeader(http.StatusNoContent)
		} else {
			httpx.WriteJSON(w, http.StatusOK, grant)
		}
		return
	}
	if raw := r.URL.Query().Get("wait"); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds < 0 {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
			return
		}
		if seconds > 25 {
			seconds = 25
		}
		wait = seconds
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		if h.Draining != nil && h.Draining.Load() {
			w.Header().Set("Retry-After", "5")
			httpx.WriteError(w, r, http.StatusServiceUnavailable, "maintenance", "The server is draining.")
			return
		}
		grant, err := h.Store.AcquireForRequest(r.Context(), token, acquireRequestID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if grant != nil {
			httpx.WriteJSON(w, http.StatusOK, grant)
			return
		}
		if wait == 0 || time.Now().After(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-r.Context().Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	h.runnerCall(w, r, func(token string, body runnerBody) error {
		return h.Store.Start(r.Context(), token, body.AttemptID, body.FencingEpoch)
	})
}

func (h *Handler) renew(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body runnerBody
	if !readJSON(w, r, &body) {
		return
	}
	renewal, err := h.Store.Renew(r.Context(), token, body.LeaseID, body.FencingEpoch)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, renewal)
}

func (h *Handler) finish(w http.ResponseWriter, r *http.Request) {
	h.runnerCall(w, r, func(token string, body runnerBody) error {
		return h.Store.FinishWithOutputs(r.Context(), token, body.AttemptID, body.FencingEpoch, body.Result, body.Outputs)
	})
}

type runnerBody struct {
	Outputs      map[string]string `json:"outputs,omitempty"`
	AttemptID    uuid.UUID         `json:"attempt_id"`
	LeaseID      uuid.UUID         `json:"lease_id"`
	FencingEpoch int64             `json:"fencing_epoch"`
	Result       string            `json:"result"`
}

func (h *Handler) runnerCall(w http.ResponseWriter, r *http.Request, fn func(string, runnerBody) error) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body runnerBody
	if !readJSON(w, r, &body) {
		return
	}
	if err := fn(token, body); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.SessionCookie)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		_, _, err = h.Store.Accounts.LookupSession(r.Context(), cookie.Value)
		if err != nil {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.CSRFCookie)
		header := r.Header.Get("X-CSRF-Token")
		if err != nil || cookie.Value == "" || header == "" || !identity.SameSecret(header, cookie.Value) {
			httpx.WriteError(w, r, http.StatusForbidden, "csrf", "The request could not be verified.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) actor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	cookie, err := r.Cookie(identity.SessionCookie)
	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return uuid.Nil, false
	}
	user, _, err := h.Store.Accounts.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return uuid.Nil, false
	}
	return user.ID, true
}

func bearer(w http.ResponseWriter, r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(header) <= len(prefix) || header[:len(prefix)] != prefix {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return "", false
	}
	return header[len(prefix):], true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *compiler.Invalid
	if errors.As(err, &invalid) {
		httpx.WriteJSON(w, http.StatusBadRequest, httpx.ErrorBody{
			Code: "invalid", Message: "The pipeline document is not valid.", RequestID: httpx.RequestID(r.Context()), FieldErrors: compiler.FieldErrors(invalid.Failures),
		})
		return
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "The pipeline changed. Refresh and try again.")
	case errors.Is(err, ErrStale):
		httpx.WriteError(w, r, http.StatusConflict, "stale", "The lease is no longer current.")
	case errors.Is(err, ErrConfirmUnknown):
		httpx.WriteError(w, r, http.StatusConflict, "confirm_unknown", "The previous command might still be running. Confirm the retry after checking its side effects.")
	case errors.Is(err, errInvalidOutput):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "invalid_output", "A declared job output is invalid or contains a credential.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	case errors.Is(err, ErrRefUnresolved):
		httpx.WriteError(w, r, http.StatusConflict, "ref_unresolved", "The Git host did not confirm that ref.")
	case errors.Is(err, ErrLaunchChanged):
		httpx.WriteError(w, r, http.StatusConflict, "launch_changed", "The Git ref changed. Resolve it again before starting the pipeline.")
	case errors.Is(err, ErrUnauthenticated):
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, ErrUnsupported):
		httpx.WriteError(w, r, http.StatusConflict, "unsupported", "The runner protocol is not supported.")
	case errors.Is(err, ErrSessionBusy):
		w.Header().Set("Retry-After", "5")
		httpx.WriteError(w, r, http.StatusConflict, "runner_session_busy", "Another process owns this runner identity.")
	default:
		if h.Log != nil {
			h.Log.Error("engine", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
}

func (h *Handler) runnerURL(r *http.Request) string {
	if h.PublicURL != "" {
		return h.PublicURL
	}
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}
