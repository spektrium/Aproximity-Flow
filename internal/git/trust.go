package git

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxProtectedRefs = 32

var protectedRefPattern = regexp.MustCompile(`^refs/(heads|tags)/[A-Za-z0-9][A-Za-z0-9._/-]{0,200}$`)

// ProtectedRefs returns the administrative protected ref list for the project's linked repository.
func (s *Store) ProtectedRefs(ctx context.Context, actor, projectID uuid.UUID) ([]string, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.readProtectedRefs(ctx, projectID)
}

// SetProtectedRefs replaces the protected ref policy. Only an organization owner or admin may change it.
// An empty list protects nothing. The pipeline file and a run request cannot set this.
func (s *Store) SetProtectedRefs(ctx context.Context, actor, projectID uuid.UUID, refs []string, requestID string) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if err := s.requireAdmin(ctx, actor, project.OrganizationID); err != nil {
		return err
	}
	normalized, err := normalizeProtectedRefs(refs)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE repositories SET protected_refs = $2::jsonb WHERE project_id = $1`, projectID, string(encoded))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		return s.audit(ctx, tx, actor, "git.protected_refs", projectID.String(), requestID, s.now())
	})
}

func (s *Store) readProtectedRefs(ctx context.Context, projectID uuid.UUID) ([]string, error) {
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT protected_refs FROM repositories WHERE project_id = $1`, projectID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	refs := []string{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &refs); err != nil {
			return nil, err
		}
	}
	if refs == nil {
		refs = []string{}
	}
	return refs, nil
}

func normalizeProtectedRefs(refs []string) ([]string, error) {
	if refs == nil {
		refs = []string{}
	}
	if len(refs) > maxProtectedRefs {
		return nil, ErrInvalid
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		if !validProtectedRef(ref) {
			return nil, ErrInvalid
		}
		if _, ok := seen[ref]; ok {
			return nil, ErrInvalid
		}
		seen[ref] = struct{}{}
		out = append(out, ref)
	}
	return out, nil
}

func validProtectedRef(ref string) bool {
	if strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") {
		return false
	}
	if strings.HasPrefix(ref, "refs/pull/") || strings.Contains(ref, "refs/pull/") {
		return false
	}
	return protectedRefPattern.MatchString(ref)
}
