package engine

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/platform/httpx"
)

type launchPreview struct {
	DefinitionID uuid.UUID                `json:"definition_id"`
	Ref          string                   `json:"ref,omitempty"`
	SHA          string                   `json:"sha,omitempty"`
	Repository   string                   `json:"repository,omitempty"`
	Protected    bool                     `json:"protected"`
	TrustReason  string                   `json:"trust_reason"`
	Inputs       []compiler.ResolvedInput `json:"inputs"`
	Jobs         []previewJob             `json:"jobs"`
	Resources    []previewResource        `json:"protected_resources"`
	Source       string                   `json:"source_preview"`
}

type previewJob struct {
	Name  string   `json:"name"`
	Image string   `json:"image"`
	Tags  []string `json:"tags"`
}

type previewResource struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		DefinitionID uuid.UUID `json:"definition_id"`
		Ref          string    `json:"ref"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.DefinitionID == uuid.Nil || h.Store.Documents == nil {
		h.fail(w, r, ErrInvalid)
		return
	}
	def, err := h.Store.Documents.GetDefinition(r.Context(), actor, projectID, body.DefinitionID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !def.Enabled || def.Missing {
		h.fail(w, r, ErrConflict)
		return
	}
	meta := RunMeta{Trigger: "manual", serverTrust: true, DefinitionID: def.ID}
	source := ""
	if def.Source == "git" {
		if body.Ref == "" || !validRequestedRef(body.Ref) || h.Store.Resolve == nil || h.Store.ReadFile == nil {
			h.fail(w, r, ErrRefUnresolved)
			return
		}
		sha, repository, err := h.Store.resolveSource(r.Context(), projectID, body.Ref, &meta)
		if err != nil || !exactSHA(sha) || repository == "" {
			h.fail(w, r, ErrRefUnresolved)
			return
		}
		meta.Ref, meta.SHA, meta.Repository, meta.Verified = body.Ref, sha, repository, true
		source, err = h.Store.ReadFile(WithGitSource(r.Context(), meta.GitSource), projectID, meta.SHA, def.Path)
		if err != nil {
			h.fail(w, r, ErrRefUnresolved)
			return
		}
	} else if def.SnapshotID != nil {
		source, err = h.Store.Documents.SnapshotSource(r.Context(), actor, projectID, *def.SnapshotID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
	}
	snapshot, err := h.Store.Documents.Lint(r.Context(), actor, projectID, source)
	if err != nil {
		h.fail(w, r, compiler.WithFile(err, def.Path))
		return
	}
	protected, reason, err := h.Store.PreviewTrust(r.Context(), actor, projectID, meta)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	view := launchPreview{
		DefinitionID: def.ID, Ref: meta.Ref, SHA: meta.SHA, Repository: meta.Repository,
		Protected: protected, TrustReason: reason, Inputs: snapshot.Inputs, Jobs: []previewJob{}, Resources: []previewResource{},
	}
	if snapshot.Inputs == nil {
		view.Inputs = []compiler.ResolvedInput{}
	}
	for _, job := range snapshot.Jobs {
		view.Jobs = append(view.Jobs, previewJob{Name: job.Name, Image: job.Image, Tags: nonNil(job.Tags)})
	}
	rows, err := h.Store.Pool.Query(r.Context(), `SELECT name FROM variables WHERE project_id = $1 AND is_secret ORDER BY name`, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			h.fail(w, r, err)
			return
		}
		view.Resources = append(view.Resources, previewResource{Name: name, Kind: "variable"})
	}
	if err := rows.Err(); err != nil {
		h.fail(w, r, err)
		return
	}
	if len(source) > 2000 {
		source = source[:2000]
	}
	view.Source = source
	httpx.WriteJSON(w, http.StatusOK, view)
}

// PreviewTrust evaluates the manual-launch rule without creating a run.
func (s *Store) PreviewTrust(ctx context.Context, actor, projectID uuid.UUID, meta RunMeta) (bool, string, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return false, "", err
	}
	meta.ActorRole = project.Role
	meta.ActorPermissions = project.Permissions
	meta.Trigger = "manual"
	meta.serverTrust = true
	var protected bool
	var reason string
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		protected, reason, err = s.protection(ctx, tx, projectID, meta)
		return err
	})
	return protected, reason, err
}
