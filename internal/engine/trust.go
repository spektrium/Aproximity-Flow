package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// protection decides whether jobs in this run may receive protected variables
// and a trusted Docker socket. The client's protected flag is not an input.
// Manual requests that set serverTrust, webhooks, and reruns are evaluated
// from the linked repository. Schedules and pull requests are never protected:
// a schedule has no verified commit, and a pull request is untrusted code.
func (s *Store) protection(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, meta RunMeta) (bool, error) {
	if meta.Trigger == "schedule" || meta.Trigger == "pull_request" || strings.HasPrefix(meta.Ref, "refs/pull/") {
		return false, nil
	}
	if meta.Trigger == "webhook" || meta.Trigger == "rerun" || meta.serverTrust {
		return s.protectedByPolicy(ctx, tx, projectID, meta)
	}
	return meta.Protected, nil
}

func (s *Store) protectedByPolicy(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, meta RunMeta) (bool, error) {
	if !exactSHA(meta.SHA) || meta.Repository == "" || meta.Ref == "" || strings.HasPrefix(meta.Ref, "refs/pull/") {
		return false, nil
	}
	var clone, status string
	var raw []byte
	err := tx.QueryRow(ctx, `
		SELECT r.clone_url, i.status, r.protected_refs
		FROM repositories r
		JOIN git_integrations i ON i.id = r.integration_id
		WHERE r.project_id = $1`, projectID).Scan(&clone, &status, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "active" || clone != meta.Repository {
		return false, nil
	}
	var refs []string
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &refs); err != nil {
			return false, nil
		}
	}
	for _, item := range refs {
		if item == meta.Ref {
			return true, nil
		}
	}
	return false, nil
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
