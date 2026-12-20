package identity

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type AccessChange struct {
	Action      string     `json:"action"`
	ID          *uuid.UUID `json:"id"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description string     `json:"description"`
	Scope       string     `json:"scope"`
	Permissions []string   `json:"permissions"`
	Group       *uuid.UUID `json:"group_id"`
	Project     *uuid.UUID `json:"project_id"`
	User        *uuid.UUID `json:"user_id"`
	Subject     *uuid.UUID `json:"subject_group"`
	Role        *uuid.UUID `json:"role_id"`
	Builtin     *string    `json:"builtin"`
	Confirm     string     `json:"confirm"`
}

func (s *Service) hierarchy() bool {
	return s.Pool.Config().ConnConfig.RuntimeParams["aflow.hierarchy"] == "on"
}

// AccessDirectory exposes private bindings only to the organization's managers.
func (s *Service) AccessDirectory(ctx context.Context, actor, org uuid.UUID) (map[string]any, error) {
	if !s.hierarchy() {
		return nil, ErrNotFound
	}
	var groups, roles, bindings, activity json.RawMessage
	var manager bool
	err := s.Pool.QueryRow(ctx, `
 WITH viewer AS (
 SELECT role IN ('admin','owner') AS manage FROM memberships WHERE user_id=$1 AND organization_id=$2
 ), visible AS (
 SELECT g.*,v.manage OR EXISTS(
   SELECT FROM group_tree t JOIN access_bindings b ON t.ancestor=b.group_id
   WHERE t.id=g.id AND b.user_id=$1 AND b.builtin='manager'
 ) AS can_edit
 FROM access_groups g CROSS JOIN viewer v WHERE organization_id=$2 AND
 (v.manage OR EXISTS(SELECT FROM group_tree t JOIN access_bindings b ON t.ancestor=b.group_id WHERE t.id=g.id AND b.user_id=$1)
 OR EXISTS(SELECT FROM access_bindings b WHERE b.user_id=$1 AND b.organization_id=$2 AND b.scope='organization')))
 SELECT manage,
 (SELECT coalesce(jsonb_agg(to_jsonb(g) || jsonb_build_object('parent_id',p.id) ORDER BY g.slug),'[]')
 FROM visible g LEFT JOIN visible p ON p.id=g.parent_id),
 CASE WHEN manage THEN (SELECT coalesce(jsonb_agg(r ORDER BY name),'[]') FROM access_roles r WHERE organization_id=$2) ELSE '[]' END,
 CASE WHEN manage THEN (SELECT coalesce(jsonb_agg(b ORDER BY id),'[]') FROM access_bindings b WHERE organization_id=$2) ELSE '[]' END,
 CASE WHEN manage THEN (
   SELECT coalesce(jsonb_agg(a ORDER BY created_at DESC,id),'[]') FROM (
     SELECT id,created_at,actor_id,action,split_part(target,'/',2) AS object_id
     FROM audit_events WHERE action LIKE 'access.%' AND result='ok'
       AND split_part(target,'/',1)=($2::uuid)::text
     ORDER BY created_at DESC,id LIMIT 50
   ) a
 ) ELSE '[]' END
 FROM viewer`, actor, org).Scan(&manager, &groups, &roles, &bindings, &activity)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"manage": manager, "groups": groups, "roles": roles, "bindings": bindings, "activity": activity, "catalog": delegated}, nil
}

// The preview runs the exact mutation and rolls it back. Recompute under
// the same tenant lock, including the old assignments, before committing.
func (s *Service) ChangeAccess(ctx context.Context, actor, org uuid.UUID, c AccessChange, request string) (map[string]any, error) {
	if !s.hierarchy() {
		return nil, ErrNotFound
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = lockOrg(ctx, tx, org); err != nil {
		return nil, err
	}
	var role string
	err = tx.QueryRow(ctx, "SELECT role FROM memberships JOIN users ON users.id=user_id WHERE organization_id=$1 AND user_id=$2 AND status='active'", org, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !CanManageOrgMembers(role) {
		// Metadata and child creation cannot change anyone's grants.
		var node *uuid.UUID
		switch c.Action {
		case "group.edit":
			node = c.ID
		case "group.create":
			node = c.Group
		default:
			return nil, ErrForbidden
		}
		var allowed bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM group_tree t JOIN access_bindings b ON t.ancestor=b.group_id WHERE b.organization_id=$1 AND t.id=$2 AND b.user_id=$3 AND b.builtin='manager')`, org, node, actor).Scan(&allowed)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
	}
	if c.ID == nil {
		return nil, &Invalid{}
	}
	confirm := c.Confirm
	c.Confirm = ""
	var state []byte
	err = tx.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(g ORDER BY id) FROM access_groups g WHERE organization_id=$1),
 (SELECT jsonb_agg(r ORDER BY id) FROM access_roles r WHERE organization_id=$1),
 (SELECT jsonb_agg(b ORDER BY id) FROM access_bindings b WHERE organization_id=$1),
 (SELECT jsonb_agg(m ORDER BY user_id) FROM memberships m WHERE organization_id=$1),
 (SELECT jsonb_agg(ARRAY[id,group_id] ORDER BY id) FROM projects WHERE organization_id=$1))`, org).Scan(&state)
	if err != nil {
		return nil, err
	}
	var before snapshotResult
	// Only managers may see a tenant-wide impact comparison.
	if CanManageOrgMembers(role) {
		before, err = snapshot(ctx, tx, org)
	}
	if err != nil {
		return nil, err
	}
	if err = c.apply(ctx, tx, org); err != nil {
		return nil, accessError(err)
	}
	var after snapshotResult
	if CanManageOrgMembers(role) {
		after, err = snapshot(ctx, tx, org)
	}
	if err != nil {
		return nil, err
	}
	diff := map[string]any{}
	for key, v := range before.sample {
		if after.sample[key] != v {
			diff[key] = [2]string{v, after.sample[key]}
		}
	}
	for key, v := range after.sample {
		if before.sample[key] == "" {
			diff[key] = [2]string{"", v}
		}
	}
	payload, err := json.Marshal([]any{actor, org, c, state, before.digest, after.digest, before.pairs, after.pairs})
	if err != nil {
		return nil, err
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(payload))
	if confirm == "" {
		return map[string]any{"confirm": fingerprint, "impact": diff, "impact_pairs": after.pairs, "impact_truncated": before.truncated || after.truncated}, nil
	}
	if confirm != fingerprint {
		return nil, ErrConflict
	}
	if err = insertAudit(ctx, tx, &actor, "access."+c.Action, org.String()+"/"+c.ID.String(), "ok", request, s.now()); err != nil {
		return nil, err
	}
	if err = revokeOrphanEnvironmentAccess(ctx, tx, org); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, accessError(err)
	}
	return map[string]any{"applied": true}, nil
}

func accessError(err error) error {
	var e *pgconn.PgError
	if errors.As(err, &e) {
		switch e.Code {
		case "23505", "23503", "40001", "40P01":
			return ErrConflict
		case "23514", "23502":
			return &Invalid{}
		}
	}
	return err
}

type snapshotResult struct {
	digest    string
	pairs     int
	truncated bool
	sample    map[string]string
}

func snapshot(ctx context.Context, tx pgx.Tx, org uuid.UUID) (snapshotResult, error) {
	rows, err := tx.Query(ctx, `SELECT p.id,p.name,u.id,u.username,pm.role,pm.permissions
 FROM effective_project_memberships pm JOIN projects p ON p.id=pm.project_id JOIN users u ON u.id=pm.user_id
 JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=u.id
 WHERE p.organization_id=$1 AND m.role='member'
 ORDER BY p.id,u.id`, org)
	if err != nil {
		return snapshotResult{}, err
	}
	defer rows.Close()
	hash := sha256.New()
	out := snapshotResult{sample: map[string]string{}}
	for rows.Next() {
		var p, u uuid.UUID
		var projectName, username string
		var item Project
		if err = rows.Scan(&p, &projectName, &u, &username, &item.Role, &item.Permissions); err != nil {
			return snapshotResult{}, err
		}
		item.resolve()
		line := p.String() + "/" + u.String() + " " + item.Role + " " + strings.Join(item.Permissions, ", ")
		if _, err = hash.Write([]byte(line + "\n")); err != nil {
			return snapshotResult{}, err
		}
		out.pairs++
		if len(out.sample) < 200 {
			out.sample[projectName+" / "+username] = item.Role + " " + strings.Join(item.Permissions, ", ")
		} else {
			out.truncated = true
		}
	}
	out.digest = fmt.Sprintf("%x", hash.Sum(nil))
	return out, rows.Err()
}

func (c AccessChange) apply(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	var tag pgconn.CommandTag
	var err error
	name := strings.TrimSpace(c.Name)
	switch c.Action {
	case "group.create":
		tag, err = tx.Exec(ctx, "INSERT INTO access_groups(id,organization_id,parent_id,name,slug,description) VALUES($1,$2,$3,$4,$5,$6)", c.ID, org, c.Group, name, c.Slug, c.Description)
	case "group.edit":
		tag, err = tx.Exec(ctx, "UPDATE access_groups SET name=$3,slug=$4,description=$5 WHERE id=$1 AND organization_id=$2", c.ID, org, name, c.Slug, c.Description)
	case "group.move":
		tag, err = tx.Exec(ctx, "UPDATE access_groups SET parent_id=$3 WHERE id=$1 AND organization_id=$2", c.ID, org, c.Group)
	case "project.move":
		tag, err = tx.Exec(ctx, "UPDATE projects SET group_id=$3 WHERE id=$1 AND organization_id=$2", c.ID, org, c.Group)
	case "group.delete":
		tag, err = tx.Exec(ctx, "DELETE FROM access_groups WHERE id=$1 AND organization_id=$2", c.ID, org)
	case "role.create", "role.edit":
		for _, key := range c.Permissions {
			if !slices.Contains(delegated, key) {
				return &Invalid{}
			}
		}
		if c.Action == "role.create" {
			tag, err = tx.Exec(ctx, "INSERT INTO access_roles(id,organization_id,name,description,scope,permissions) VALUES($1,$2,$3,$4,$5,$6)", c.ID, org, name, c.Description, c.Scope, c.Permissions)
		} else {
			tag, err = tx.Exec(ctx, "UPDATE access_roles SET name=$3,description=$4,scope=$5,permissions=$6 WHERE id=$1 AND organization_id=$2", c.ID, org, name, c.Description, c.Scope, c.Permissions)
		}
	case "role.delete":
		tag, err = tx.Exec(ctx, "DELETE FROM access_roles WHERE id=$1 AND organization_id=$2", c.ID, org)
	case "grant":
		tag, err = tx.Exec(ctx, `INSERT INTO access_bindings(id,organization_id,user_id,subject_group,group_id,project_id,builtin,role_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, c.ID, org, c.User, c.Subject, c.Group, c.Project, c.Builtin, c.Role)
	case "revoke":
		tag, err = tx.Exec(ctx, "DELETE FROM access_bindings WHERE id=$1 AND organization_id=$2", c.ID, org)
	default:
		return &Invalid{}
	}
	if err == nil && tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return err
}

// revokeOrphanEnvironmentAccess drops user environment grants that no longer
// have a project source. Organization owners and admins keep theirs.
func revokeOrphanEnvironmentAccess(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM environment_access ea
		USING environments e, projects p
		WHERE ea.environment_id = e.id AND e.project_id = p.id AND p.organization_id = $1
		  AND ea.subject_kind = 'user'
		  AND NOT EXISTS (
			SELECT 1 FROM effective_project_memberships pm
			WHERE pm.project_id = p.id AND pm.user_id::text = ea.subject_id
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM memberships m
			WHERE m.organization_id = p.organization_id AND m.user_id::text = ea.subject_id
			  AND m.role IN ('owner', 'admin')
		  )`, org)
	return err
}
