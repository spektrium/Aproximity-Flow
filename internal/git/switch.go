package git

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/httpx"
)

type switchRequest struct {
	Binding      uuid.UUID `json:"binding_id"`
	Target       uuid.UUID `json:"integration_id"`
	External     string    `json:"external_id"`
	Confirmation string    `json:"confirmation,omitempty"`
	Approve      bool      `json:"approve_trust,omitempty"`
}

type switchPreview struct {
	From         string            `json:"from"`
	To           string            `json:"to"`
	Protected    []string          `json:"protected_refs"`
	Tips         map[string]string `json:"tips"`
	Confirmation string            `json:"confirmation"`
}

type switchPlan struct {
	switchPreview
	actor, project, org uuid.UUID
	from, to            *repoCatalog
	src, dst            Repo
	revision            string
	oldHook             string
	schedules           []string
}

var (
	errBusy = errors.New("unfinished project work")
	errTips = errors.New("repository refs differ")
)

func (h *Handler) sourceSwitch(preview bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.gate(w, r) {
			return
		}
		actor, ok := h.actor(w, r)
		if !ok {
			return
		}
		project, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var in switchRequest
		if !readJSON(w, r, &in) {
			return
		}
		if in.Binding == uuid.Nil || in.Target == uuid.Nil || in.External == "" || (!preview && (!in.Approve || in.Confirmation == "")) {
			h.fail(w, r, ErrInvalid)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		p, err := h.Store.planSwitch(ctx, actor, project, in)
		if err == nil && preview {
			httpx.WriteJSON(w, 200, p.switchPreview)
			return
		}
		if err == nil && !hmac.Equal([]byte(in.Confirmation), []byte(p.Confirmation)) {
			err = ErrConflict
		}
		if err == nil {
			pending, e := h.Store.applySwitch(ctx, p, in, httpx.RequestID(ctx))
			if e == nil {
				httpx.WriteJSON(w, 200, map[string]bool{"switched": true, "cleanup_required": pending})
				return
			}
			err = e
		}
		switch {
		case errors.Is(err, errBusy):
			httpx.WriteError(w, r, 409, "project_busy", "Finish pending work and approvals first.")
		case errors.Is(err, errTips):
			httpx.WriteError(w, r, 409, "source_mismatch", "Check default, protected and scheduled refs on both hosts.")
		default:
			h.fail(w, r, err)
		}
	}
}

// A hook created for a new activation cannot authenticate an old delivery
// simply by changing the URL. Rotating the integration also rotates this key.
func epochSecret(secret string, epoch uuid.UUID) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("flow/source-hook/" + epoch.String()))
	return hex.EncodeToString(mac.Sum(nil))
}

type switchReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func idleProject(ctx context.Context, q switchReader, id uuid.UUID) error {
	var busy bool
	err := q.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM pipeline_runs p WHERE p.project_id=$1 AND (
 p.status NOT IN ('succeeded','failed','canceled') OR p.finished_at IS NULL
 OR EXISTS(SELECT FROM approvals a WHERE a.pipeline_id=p.id AND a.status='pending')
 OR EXISTS(SELECT FROM job_runs j WHERE j.pipeline_id=p.id AND (
 j.status NOT IN ('succeeded','failed','canceled','skipped','approval_rejected','approval_expired')
 OR EXISTS(SELECT FROM job_attempts a LEFT JOIN leases l ON l.attempt_id=a.id
 WHERE a.job_id=j.id AND (a.status IN ('leased','running') OR (l.id IS NOT NULL AND l.released_at IS NULL AND l.expires_at>now())))))
 ))`, id).Scan(&busy)
	if err != nil {
		return err
	}
	if busy {
		return errBusy
	}
	return nil
}

func scheduledRefs(ctx context.Context, q switchReader, id uuid.UUID) ([]string, error) {
	var refs []string
	err := q.QueryRow(ctx, `SELECT ARRAY(SELECT DISTINCT git_ref FROM pipeline_schedules
 WHERE project_id=$1 AND active AND git_ref<>'' ORDER BY git_ref)`, id).Scan(&refs)
	return refs, err
}

func (s *Store) planSwitch(ctx context.Context, actor, project uuid.UUID, in switchRequest) (*switchPlan, error) {
	item, err := s.Accounts.GetProject(ctx, actor, project)
	if err != nil {
		return nil, err
	}
	if err = s.requireAdmin(ctx, actor, item.OrganizationID); err != nil {
		return nil, err
	}
	if !item.Allows(identity.PermPipelineWrite) || !item.Allows(identity.PermPipelineRunProtected) {
		return nil, ErrForbidden
	}
	p := &switchPlan{actor: actor, project: project, org: item.OrganizationID}
	var source uuid.UUID
	var external, clone string
	var policy []byte
	err = s.Pool.QueryRow(ctx, `SELECT r.integration_id,r.external_id,r.clone_url,r.xmin::text,r.protected_refs,coalesce(w.external_hook_id,'')
 FROM repositories r LEFT JOIN webhook_registrations w ON w.repository_id=r.id
 WHERE r.project_id=$1 AND r.id=$2 AND r.binding='integration' AND NOT r.archived AND r.removed_at IS NULL`, project, in.Binding).Scan(&source, &external, &clone, &p.revision, &policy, &p.oldHook)
	if errors.Is(err, pgx.ErrNoRows) || source == in.Target {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	var targetProvider string
	err = s.Pool.QueryRow(ctx, `SELECT provider FROM git_integrations WHERE id=$1 AND organization_id=$2 AND status='active'`, in.Target, p.org).Scan(&targetProvider)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// On return only the exact reserved repository is eligible. Neither an
	// occupied target nor a reservation for another project is disclosed.
	var reserved, eligible, occupied bool
	err = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM repositories WHERE reserved_project_id=$1),
 EXISTS(SELECT FROM repositories WHERE integration_id=$2 AND external_id=$3 AND reserved_project_id=$1),
 EXISTS(SELECT FROM repositories WHERE integration_id=$2 AND external_id=$3)`, project, in.Target, in.External).Scan(&reserved, &eligible, &occupied)
	if err != nil {
		return nil, err
	}
	if (reserved || occupied) && !eligible || !reserved && targetProvider != "github" {
		return nil, ErrConflict
	}
	if err = idleProject(ctx, s.Pool, project); err != nil {
		return nil, err
	}
	if p.schedules, err = scheduledRefs(ctx, s.Pool, project); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(policy, &p.Protected); err != nil {
		return nil, err
	}
	if p.from, err = s.catalog(ctx, actor, source); err != nil {
		return nil, err
	}
	if p.from.conn.OrganizationID != p.org || (p.from.conn.Provider == "github") == (targetProvider == "github") {
		return nil, ErrConflict
	}
	if p.to, err = s.catalog(ctx, actor, in.Target); err != nil {
		return nil, err
	}
	p.src, p.dst = p.from.byID[external], p.to.byID[in.External]
	if p.src.CloneURL != clone || p.src.Archived || p.dst.Archived || p.dst.ExternalID == "" || p.src.CloneURL == p.dst.CloneURL {
		return nil, ErrConflict
	}
	if _, err = authorizeURL(ctx, p.dst.CloneURL, s.Allow); err != nil {
		return nil, err
	}
	if p.src.DefaultBranch == "" || p.src.DefaultBranch != p.dst.DefaultBranch {
		return nil, errTips
	}
	p.From, p.To = p.src.CloneURL, p.dst.CloneURL
	p.Tips = map[string]string{"refs/heads/" + p.src.DefaultBranch: ""}
	for _, ref := range append(slices.Clone(p.Protected), p.schedules...) {
		p.Tips[ref] = ""
	}
	if len(p.Tips) > 64 {
		return nil, ErrInvalid
	}
	if err = s.checkTips(ctx, p.from, p.src, p.Tips, true); err != nil {
		return nil, err
	}
	if err = s.checkTips(ctx, p.to, p.dst, p.Tips, false); err != nil {
		return nil, err
	}
	// Bind consent to the actor, both credential generations, current binding,
	// complete policy and the exact Git snapshot displayed in the preview.
	mac := hmac.New(sha256.New, s.Key)
	mac.Write([]byte("flow/source-switch/v1"))
	err = json.NewEncoder(mac).Encode([]any{actor, project, in.Binding, source, in.Target, p.src, p.dst, p.from.version, p.to.version, p.revision, p.schedules, p.switchPreview})
	if err != nil {
		return nil, err
	}
	p.Confirmation = hex.EncodeToString(mac.Sum(nil))
	return p, nil
}

func (s *Store) checkTips(ctx context.Context, c *repoCatalog, repo Repo, tips map[string]string, first bool) error {
	client, token, err := s.switchClient(ctx, c)
	if err != nil {
		return err
	}
	defer clear(token)
	if err = verifyRepo(ctx, client.client, client.base, client.provider, string(token), repo.Owner, repo.Name, repo.ExternalID, repo.CloneURL); err != nil {
		return err
	}
	for ref, want := range tips {
		if !validProtectedRef(ref) {
			return errTips
		}
		got, err := resolveTip(ctx, client.client, client.provider, client.base, string(token), repo.Owner, repo.Name, ref)
		if errors.Is(err, ErrNotFound) {
			return errTips
		}
		if err != nil {
			return err
		}
		if !exactSHA(got) || zeroSHA(got) || !first && got != want {
			return errTips
		}
		if first {
			tips[ref] = got
		}
	}
	return nil
}

func (s *Store) switchClient(ctx context.Context, c *repoCatalog) (projectRemote, []byte, error) {
	base, client, err := s.remote(ctx, c.conn)
	if err != nil {
		return projectRemote{}, nil, err
	}
	token, err := s.token(ctx, c.conn.ID)
	return projectRemote{provider: c.conn.Provider, base: base, client: client}, token, err
}

func (s *Store) applySwitch(ctx context.Context, p *switchPlan, in switchRequest, requestID string) (bool, error) {
	public, err := url.Parse(s.PublicURL)
	if err != nil || public.Scheme != "https" || public.Host == "" || public.User != nil || public.RawQuery != "" || public.Fragment != "" {
		return false, ErrUnavailable
	}
	epoch := uuid.New()
	target := strings.TrimRight(s.PublicURL, "/") + "/hooks/" + in.Target.String() + "/" + epoch.String()
	_, secret, err := s.webhookSecret(ctx, in.Target)
	if err != nil {
		return false, err
	}
	remote, token, err := s.switchClient(ctx, p.to)
	if err != nil {
		return false, err
	}
	defer clear(token)
	// Nothing can be dispatched from the staged hook until the DB commit.
	hook, err := createProviderHook(ctx, remote.client, remote.provider, remote.base, string(token), p.dst.Owner, p.dst.Name, target, epochSecret(secret, epoch))
	if err != nil {
		return false, ErrUnavailable
	}
	if err = s.checkTips(ctx, p.from, p.src, p.Tips, false); err == nil {
		err = s.checkTips(ctx, p.to, p.dst, p.Tips, false)
	}
	if err == nil {
		err = s.tx(ctx, func(tx pgx.Tx) error { return s.swapBinding(ctx, tx, p, in, epoch, hook, requestID) })
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	if err != nil {
		// A lost COMMIT acknowledgement is ambiguous. Never delete a live hook.
		var active bool
		if e := s.Pool.QueryRow(cleanup, "SELECT EXISTS(SELECT FROM repositories WHERE source_epoch=$1)", epoch).Scan(&active); e != nil {
			return false, ErrUnavailable
		}
		if !active {
			if e := deleteProviderHook(cleanup, remote.client, remote.provider, remote.base, string(token), p.dst.Owner, p.dst.Name, hook); e != nil && !errors.Is(e, ErrNotFound) {
				return false, ErrUnavailable
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return false, ErrConflict
			}
			return false, err
		}
	}
	if p.oldHook == "" {
		return false, nil
	}
	old, raw, err := s.switchClient(cleanup, p.from)
	if err != nil {
		return true, nil
	}
	defer clear(raw)
	if err = verifyRepo(cleanup, old.client, old.base, old.provider, string(raw), p.src.Owner, p.src.Name, p.src.ExternalID, p.src.CloneURL); err != nil {
		return true, nil
	}
	err = deleteProviderHook(cleanup, old.client, old.provider, old.base, string(raw), p.src.Owner, p.src.Name, p.oldHook)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return true, nil
	}
	_, err = s.Pool.Exec(cleanup, `DELETE FROM webhook_registrations w USING repositories r WHERE w.repository_id=r.id AND r.id=$1 AND r.reserved_project_id=$2 AND w.external_hook_id=$3`, in.Binding, p.project, p.oldHook)
	return err != nil, nil
}

func (s *Store) swapBinding(ctx context.Context, tx pgx.Tx, p *switchPlan, in switchRequest, epoch uuid.UUID, hook, requestID string) error {
	// Same project lock as engine.createRun. Lock integrations in UUID order,
	// then the binding before the final drain check (including concurrent retry).
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT p.id FROM projects p JOIN memberships m ON m.organization_id=p.organization_id JOIN users u ON u.id=m.user_id
 WHERE p.id=$1 AND p.organization_id=$2 AND m.user_id=$3 AND m.role IN ('owner','admin') AND u.status='active'
 FOR NO KEY UPDATE OF p FOR SHARE OF m,u`, p.project, p.org, p.actor).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	a, b := p.from, p.to
	if a.conn.ID.String() > b.conn.ID.String() {
		a, b = b, a
	}
	for _, c := range []*repoCatalog{a, b} {
		if err = c.lock(ctx, tx); err != nil {
			return err
		}
	}
	var revision, oldHook string
	err = tx.QueryRow(ctx, `SELECT r.xmin::text,coalesce(w.external_hook_id,'') FROM repositories r LEFT JOIN webhook_registrations w ON w.repository_id=r.id WHERE r.project_id=$1 AND r.id=$2 FOR UPDATE OF r`, p.project, in.Binding).Scan(&revision, &oldHook)
	if errors.Is(err, pgx.ErrNoRows) || revision != p.revision || oldHook != p.oldHook {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if err = idleProject(ctx, tx, p.project); err != nil {
		return err
	}
	schedules, err := scheduledRefs(ctx, tx, p.project)
	if err != nil {
		return err
	}
	if !slices.Equal(schedules, p.schedules) {
		return ErrConflict
	}
	now := s.now()
	// Release the reservation first. Uncommitted intermediate states are never
	// visible to dispatch, and both uniqueness constraints stay immediate.
	if _, err = tx.Exec(ctx, `UPDATE repositories SET reserved_project_id=NULL WHERE reserved_project_id=$1 AND integration_id=$2 AND external_id=$3`, p.project, in.Target, in.External); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE repositories SET project_id=NULL,reserved_project_id=$1,updated_at=$3 WHERE id=$2`, p.project, in.Binding, now); err != nil {
		return err
	}
	d := p.dst
	err = tx.QueryRow(ctx, `INSERT INTO repositories(id,integration_id,project_id,external_id,owner,name,clone_url,default_branch,created_at,private,html_url,full_name,updated_at,protected_refs,source_epoch,pipeline_path)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$9,protected_refs,$13,pipeline_path FROM repositories WHERE id=$14
 ON CONFLICT(integration_id,external_id) DO UPDATE SET project_id=excluded.project_id,source_epoch=excluded.source_epoch,
 owner=excluded.owner,name=excluded.name,clone_url=excluded.clone_url,default_branch=excluded.default_branch,private=excluded.private,
 html_url=excluded.html_url,full_name=excluded.full_name,updated_at=excluded.updated_at,protected_refs=excluded.protected_refs,archived=false,removed_at=NULL
 WHERE repositories.project_id IS NULL AND repositories.reserved_project_id IS NULL
 RETURNING id`, uuid.New(), in.Target, p.project, d.ExternalID, d.Owner, d.Name, d.CloneURL, d.DefaultBranch, now, d.Private, d.HTMLURL, d.FullName, epoch, in.Binding).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO webhook_registrations(id,repository_id,integration_id,external_hook_id,status,created_at,updated_at)
 VALUES($1,$2,$3,$4,'active',$5,$5) ON CONFLICT(repository_id) DO UPDATE SET external_hook_id=excluded.external_hook_id,status='active',last_error='',updated_at=excluded.updated_at`, uuid.New(), id, in.Target, hook, now)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE git_integrations SET updated_at=$3 WHERE id IN ($1,$2)`, p.from.conn.ID, in.Target, now); err != nil {
		return err
	}
	target := p.project.String() + "/" + in.Binding.String() + "/" + id.String() + "/" + epoch.String()
	_, err = tx.Exec(ctx, `INSERT INTO audit_events(id,actor_id,action,target,result,request_id,created_at,project_id,organization_id)
 VALUES($1,$2,'git.repository.switch',$3,'ok',$4,$5,$6,$7)`, uuid.New(), p.actor, target, requestID, now, p.project, p.org)
	return err
}
