package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/httpx"
)

// FileSource reads pipeline documents from the linked Git host.
type FileSource interface {
	Resolve(ctx context.Context, projectID uuid.UUID, ref string) (sha, repository string, err error)
	Files(ctx context.Context, projectID uuid.UUID, sha string) ([]PipelineFile, error)
	File(ctx context.Context, projectID uuid.UUID, sha, path string) (string, error)
}

func (h *Handler) definitions(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}
	items, err := h.Store.ListDefinitions(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) discover(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Ref string `json:"ref"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || h.Git == nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	if _, err := h.Store.maintainDefinitions(r.Context(), actor, projectID); err != nil {
		h.fail(w, r, err)
		return
	}
	ctx := r.Context()
	var source string
	var pin catalogPin
	err := h.Store.Pool.QueryRow(ctx, `SELECT `+SourceSQL+`,r.xmin::text,i.xmin::text,r.default_branch
 FROM repositories r JOIN git_integrations i ON i.id=r.integration_id
 WHERE r.project_id=$1 AND r.removed_at IS NULL AND NOT r.archived AND i.status='active'`, projectID).Scan(&source, &pin.revision, &pin.integration, &pin.branch)
	if err != nil || pin.branch == "" || body.Ref != "refs/heads/"+pin.branch {
		httpx.WriteError(w, r, http.StatusConflict, "canonical_ref_required", "Select the active repository's default branch.")
		return
	}
	ctx = WithGitSource(ctx, source)
	sha, _, err := h.Git.Resolve(ctx, projectID, body.Ref)
	if err != nil || sha == "" {
		httpx.WriteError(w, r, http.StatusConflict, "ref_unresolved", "The Git host did not confirm that ref.")
		return
	}
	files, err := h.Git.Files(ctx, projectID, sha)
	if err != nil {
		httpx.WriteError(w, r, http.StatusConflict, "files_unavailable", "The pipeline files could not be read from that commit.")
		return
	}
	tip, _, err := h.Git.Resolve(ctx, projectID, body.Ref)
	if err != nil || tip != sha {
		httpx.WriteError(w, r, http.StatusConflict, "tip_changed", "The Git host could not confirm the same branch tip. Repeat discovery.")
		return
	}
	pin.sha = sha
	ctx = context.WithValue(ctx, catalogKey{}, pin)
	found, err := h.Store.ApplyGitFiles(ctx, actor, projectID, sha, files, httpx.RequestID(r.Context()))
	if errors.Is(err, identity.ErrConflict) {
		httpx.WriteError(w, r, http.StatusConflict, "source_changed", "The repository or catalog changed. Repeat discovery.")
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sha": sha, "definitions": found.Definitions, "failures": found.Failures})
}

func (h *Handler) enableDefinition(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}
	definitionID, err := uuid.Parse(chi.URLParam(r, "definitionID"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	item, err := h.Store.SetDefinitionEnabled(r.Context(), actor, projectID, definitionID, body.Enabled, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}
