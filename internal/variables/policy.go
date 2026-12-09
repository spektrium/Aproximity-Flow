package variables

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Policy applies to encrypted project secrets. Unverified sources are always denied.
type Policy struct {
	ProtectedRefsOnly    bool        `json:"protected_refs_only"`
	ProtectedRunnersOnly bool        `json:"protected_runners_only"`
	Environments         []uuid.UUID `json:"environments"`
	Sources              []string    `json:"sources,omitempty"`
}

func defaultPolicy() Policy {
	return Policy{ProtectedRefsOnly: true, ProtectedRunnersOnly: true, Environments: []uuid.UUID{}}
}

// PolicyPatch changes only the supplied policy fields.
type PolicyPatch struct {
	ProtectedRefsOnly    *bool        `json:"protected_refs_only"`
	ProtectedRunnersOnly *bool        `json:"protected_runners_only"`
	Environments         *[]uuid.UUID `json:"environments"`
	Sources              *[]string    `json:"sources"`
}

func (p PolicyPatch) apply(policy Policy) Policy {
	if p.ProtectedRefsOnly != nil {
		policy.ProtectedRefsOnly = *p.ProtectedRefsOnly
	}
	if p.ProtectedRunnersOnly != nil {
		policy.ProtectedRunnersOnly = *p.ProtectedRunnersOnly
	}
	if p.Environments != nil {
		policy.Environments = *p.Environments
	}
	if p.Sources != nil {
		policy.Sources = *p.Sources
	}
	return policy
}

type jobAccess struct {
	refProtected, runnerProtected bool
	trustReason, source           string
	environment                   uuid.UUID
}

func (p Policy) denial(job jobAccess) string {
	switch {
	case job.source == "pull_request" || job.trustReason == "pull_request" || !job.refProtected && job.trustReason != "ref_not_protected":
		return "the launch source is not verified for secret delivery"
	case len(p.Sources) > 0 && !slices.Contains(p.Sources, job.source):
		return "the secret is unavailable for this launch source"
	case p.ProtectedRefsOnly && !job.refProtected:
		return "the secret requires a protected ref"
	case p.ProtectedRunnersOnly && !job.runnerProtected:
		return "the secret requires a protected runner"
	case len(p.Environments) > 0 && !slices.Contains(p.Environments, job.environment):
		return "the secret is unavailable in this environment"
	default:
		return ""
	}
}

func validatePolicy(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, policy Policy) error {
	seen := map[string]bool{}
	for _, source := range policy.Sources {
		if !slices.Contains([]string{"manual", "webhook", "schedule", "rerun", "rollback"}, source) || seen[source] {
			return ErrInvalid
		}
		seen[source] = true
	}
	if len(policy.Environments) > 50 {
		return ErrInvalid
	}
	if len(policy.Environments) == 0 {
		return nil
	}
	var count int
	err := tx.QueryRow(ctx, `
		SELECT count(*) FROM environments
		WHERE project_id = $1 AND archived_at IS NULL AND id = ANY($2::uuid[])`,
		projectID, policy.Environments).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(policy.Environments) {
		return ErrInvalid
	}
	return nil
}
