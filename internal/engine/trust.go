package engine

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

// requestedRef is the only ref shape a caller may ask the server to resolve.
// A pull-request ref is not a form of this pattern.
var requestedRef = regexp.MustCompile(`^refs/(heads|tags)/[A-Za-z0-9][A-Za-z0-9._/-]{0,200}$`)

// trustFacts is the evidence protection collected. The client does not fill it.
type trustFacts struct {
	Trigger            string
	Original           string
	Ref                string
	SHA                string
	Repository         string
	Clone              string
	Status             string
	Refs               []string
	Bound              bool
	Verified           bool
	ScheduleAuthorized bool
	ActorCanProtect    bool
	TagMoved           bool
}

// protection decides whether jobs in this run may receive protected variables
// and a trusted Docker socket. The client's protected flag is not an input
// when the HTTP handler sets serverTrust, or when the trigger is a webhook,
// schedule, or rerun. An in-process caller can still pass Protected for a
// harness that does not set serverTrust.
func (s *Store) protection(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, meta RunMeta) (bool, string, error) {
	if meta.Trigger == "pull_request" || strings.HasPrefix(meta.Ref, "refs/pull/") || meta.OriginalTrigger == "pull_request" {
		return false, "pull_request", nil
	}
	if meta.Trigger != "schedule" && meta.Trigger != "webhook" && meta.Trigger != "rerun" && meta.Trigger != "rollback" && !meta.serverTrust {
		if meta.Protected {
			return true, "in_process", nil
		}
		return false, "untrusted", nil
	}
	facts := trustFacts{
		Trigger:            meta.Trigger,
		Original:           meta.OriginalTrigger,
		Ref:                meta.Ref,
		SHA:                meta.SHA,
		Repository:         meta.Repository,
		Verified:           meta.Verified,
		ScheduleAuthorized: meta.ScheduleAuthorized,
		ActorCanProtect:    canProtect(meta.ActorRole),
		TagMoved:           meta.TagMoved,
	}
	if err := s.loadTrustPolicy(ctx, tx, projectID, &facts); err != nil {
		return false, "", err
	}
	protected, reason := trustDecision(facts)
	return protected, reason, nil
}

func (s *Store) loadTrustPolicy(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, facts *trustFacts) error {
	var clone, status string
	var raw []byte
	err := tx.QueryRow(ctx, `
		SELECT r.clone_url, coalesce(i.status, ''), r.protected_refs
		FROM repositories r
		LEFT JOIN git_integrations i ON i.id = r.integration_id
		WHERE r.project_id = $1 AND r.removed_at IS NULL`, projectID).Scan(&clone, &status, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	facts.Bound = true
	facts.Clone = clone
	facts.Status = status
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &facts.Refs); err != nil {
			facts.Refs = nil
		}
	}
	return nil
}

// trustDecision is the whole rule. A missing proof is denied.
func trustDecision(in trustFacts) (bool, string) {
	if in.Trigger == "pull_request" || in.Original == "pull_request" || strings.HasPrefix(in.Ref, "refs/pull/") {
		return false, "pull_request"
	}
	switch in.Trigger {
	case "schedule":
		if in.Ref == "" {
			return false, "schedule_without_ref"
		}
		if !in.Verified {
			return false, "ref_unresolved"
		}
		if !in.ScheduleAuthorized || !in.ActorCanProtect {
			return false, "schedule_actor"
		}
	case "manual":
		if in.Ref == "" {
			return false, "manual_without_ref"
		}
		if !in.Verified {
			return false, "ref_unresolved"
		}
		if !in.ActorCanProtect {
			return false, "actor_not_authorized"
		}
	case "rerun", "rollback":
		if in.Ref == "" || !in.Verified {
			return false, "commit_not_verified"
		}
		if !in.ActorCanProtect {
			return false, "actor_not_authorized"
		}
	case "webhook":
		if !in.Verified {
			return false, "webhook_unverified"
		}
	default:
		return false, "untrusted_trigger"
	}
	if !in.Bound {
		return false, "unbound"
	}
	if in.Status != "active" {
		return false, "integration_inactive"
	}
	if in.Clone == "" || in.Clone != in.Repository || !exactSHA(in.SHA) {
		return false, "repository_mismatch"
	}
	// A moved or force-updated tag is not a production proof, even when the name is listed.
	if strings.HasPrefix(in.Ref, "refs/tags/") && in.TagMoved {
		return false, "tag_moved"
	}
	for _, item := range in.Refs {
		if item == in.Ref {
			return true, in.Trigger + "_protected_ref"
		}
	}
	return false, "ref_not_protected"
}

func canProtect(role string) bool {
	return identity.RoleAllows(role, identity.PermPipelineRunProtected)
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

func validRequestedRef(ref string) bool {
	if strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") {
		return false
	}
	if strings.HasPrefix(ref, "refs/pull/") || strings.Contains(ref, "refs/pull/") {
		return false
	}
	return requestedRef.MatchString(ref)
}
