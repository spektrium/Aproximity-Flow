package identity

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	defaultOrganizationName = "Default"
	defaultOrganizationSlug = "default"
)

// EnsureDefaultOrganization creates the instance default organization when setup
// finished and the database still has none. Existing organizations are left unchanged.
func (s *Service) EnsureDefaultOrganization(ctx context.Context) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := ensureDefaultOrganization(ctx, tx, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ensureDefaultOrganization(ctx context.Context, tx pgx.Tx, now time.Time) error {
	var completed *time.Time
	var admin *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT completed_at, admin_user_id FROM bootstrap_state WHERE id = 1 FOR UPDATE`).Scan(&completed, &admin); err != nil {
		return err
	}
	if completed == nil || admin == nil {
		return nil
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM organizations`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	orgID := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO organizations (id, name, slug, created_at) VALUES ($1, $2, $3, $4)`, orgID, defaultOrganizationName, defaultOrganizationSlug, now); err != nil {
		if isUnique(err) {
			return nil
		}
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, orgID, *admin, now); err != nil {
		return err
	}
	return insertAudit(ctx, tx, admin, "identity.organization.default", orgID.String(), "ok", "ensure-default", now)
}

func insertDefaultOrganization(ctx context.Context, tx pgx.Tx, owner uuid.UUID, now time.Time) error {
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM organizations`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	orgID := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO organizations (id, name, slug, created_at) VALUES ($1, $2, $3, $4)`, orgID, defaultOrganizationName, defaultOrganizationSlug, now); err != nil {
		if isUnique(err) {
			return err
		}
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, orgID, owner, now); err != nil {
		return err
	}
	return insertAudit(ctx, tx, &owner, "identity.organization.default", orgID.String(), "ok", "bootstrap", now)
}
