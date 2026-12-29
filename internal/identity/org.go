package identity

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CreateOrganization makes the caller the owner.
func (s *Service) CreateOrganization(ctx context.Context, actor uuid.UUID, name, requestID string) (Organization, error) {
	name = trimName(name)
	slug := slugify(name)
	if slug == "" || utf8.RuneCountInString(name) > 80 {
		return Organization{}, &Invalid{Fields: []FieldFailure{{Field: "name", Code: "invalid", Message: "Enter an organization name."}}}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Organization{}, err
	}
	defer tx.Rollback(ctx)
	org := Organization{ID: uuid.New(), Name: name, Slug: slug, Role: "owner", CreatedAt: s.now()}
	if _, err := tx.Exec(ctx, `INSERT INTO organizations (id, name, slug, created_at) VALUES ($1, $2, $3, $4)`, org.ID, org.Name, org.Slug, org.CreatedAt); err != nil {
		if isUnique(err) {
			return Organization{}, ErrConflict
		}
		return Organization{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, org.ID, actor, org.CreatedAt); err != nil {
		return Organization{}, err
	}
	if err := insertAudit(ctx, tx, &actor, "identity.organization.create", org.ID.String(), "ok", requestID, org.CreatedAt); err != nil {
		return Organization{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Organization{}, err
	}
	return org, nil
}

// ListOrganizations returns organizations the user belongs to.
func (s *Service) ListOrganizations(ctx context.Context, actor uuid.UUID) ([]Organization, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT o.id, o.name, o.slug, m.role, o.created_at,
			(m.role IN ('owner','admin') OR EXISTS (
				SELECT 1 FROM access_bindings b
				WHERE b.user_id = $1 AND b.organization_id = o.id AND b.builtin = 'manager'
			) OR EXISTS (
				SELECT 1 FROM effective_project_memberships pm
				JOIN projects p ON p.id = pm.project_id
				WHERE pm.user_id = $1 AND p.organization_id = o.id
				  AND coalesce(pm.permissions, ARRAY[]::text[]) && ARRAY['group.manage']
			))
		FROM organizations o JOIN memberships m ON m.organization_id = o.id
		WHERE m.user_id = $1 ORDER BY o.name`, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Organization{}
	for rows.Next() {
		var item Organization
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug, &item.Role, &item.CreatedAt, &item.TeamAccess); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) orgRole(ctx context.Context, orgID, actor uuid.UUID) (string, error) {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}

// Members lists an organization the caller belongs to.
func (s *Service) Members(ctx context.Context, actor, orgID uuid.UUID) (Organization, []Member, error) {
	role, err := s.orgRole(ctx, orgID, actor)
	if err != nil {
		return Organization{}, nil, err
	}
	var org Organization
	if err := s.Pool.QueryRow(ctx, `SELECT id, name, slug, created_at FROM organizations WHERE id = $1`, orgID).Scan(&org.ID, &org.Name, &org.Slug, &org.CreatedAt); err != nil {
		return Organization{}, nil, err
	}
	org.Role = role
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id, u.username, u.email, u.display_name, m.role
		FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 ORDER BY u.username`, orgID)
	if err != nil {
		return Organization{}, nil, err
	}
	defer rows.Close()
	members := []Member{}
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.UserID, &member.Username, &member.Email, &member.DisplayName, &member.Role); err != nil {
			return Organization{}, nil, err
		}
		members = append(members, member)
	}
	return org, members, rows.Err()
}

// AddMember grants an existing user a role in the organization.
func (s *Service) AddMember(ctx context.Context, actor, orgID uuid.UUID, username, role, requestID string) error {
	tx, actorRole, err := s.membershipTx(ctx, actor, orgID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if !CanAssignRole(actorRole, role) {
		return ErrForbidden
	}
	account, err := scanAccount(tx.QueryRow(ctx, accountSelect+" WHERE username=$1", normalize(username)))
	if err != nil {
		return err
	}
	now := s.now()
	tag, err := tx.Exec(ctx, `
		INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, orgID, account.ID, role, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return s.commitMembership(ctx, tx, actor, "identity.member.add", orgID.String()+":"+account.ID.String(), requestID)
}

// SetMemberRole changes a membership without removing the last owner.
func (s *Service) SetMemberRole(ctx context.Context, actor, orgID, memberID uuid.UUID, role, requestID string) error {
	if role != "owner" && role != "admin" && role != "member" {
		return &Invalid{Fields: []FieldFailure{{Field: "role", Code: "invalid", Message: "Role must be owner, admin, or member."}}}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockOrg(ctx, tx, orgID); err != nil {
		return err
	}
	actorRole, actorStatus, err := lockedMembership(ctx, tx, orgID, actor)
	if err != nil {
		return err
	}
	if actorStatus != "active" {
		return ErrForbidden
	}
	if !CanAssignRole(actorRole, role) {
		return ErrForbidden
	}
	current, memberStatus, err := lockedMembership(ctx, tx, orgID, memberID)
	if err != nil {
		return err
	}
	if !CanAssignRole(actorRole, current) && actor != memberID {
		return ErrForbidden
	}
	owners, err := activeOwners(ctx, tx, orgID)
	if err != nil {
		return err
	}
	if memberStatus == "active" && !OwnerChangeDecision(current, role, owners) {
		return ErrLastOwner
	}
	if _, err := tx.Exec(ctx, `UPDATE memberships SET role = $3 WHERE organization_id = $1 AND user_id = $2`, orgID, memberID, role); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, &actor, "identity.member.role", orgID.String()+":"+memberID.String(), "ok", requestID, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RemoveMember deletes a membership.
func (s *Service) RemoveMember(ctx context.Context, actor, orgID, memberID uuid.UUID, requestID string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockOrg(ctx, tx, orgID); err != nil {
		return err
	}
	actorRole, actorStatus, err := lockedMembership(ctx, tx, orgID, actor)
	if err != nil {
		return err
	}
	if actorStatus != "active" {
		return ErrForbidden
	}
	current, memberStatus, err := lockedMembership(ctx, tx, orgID, memberID)
	if err != nil {
		return err
	}
	if !CanAssignRole(actorRole, current) && !(actor == memberID && current != "owner") {
		return ErrForbidden
	}
	owners, err := activeOwners(ctx, tx, orgID)
	if err != nil {
		return err
	}
	if memberStatus == "active" && current == "owner" && !OwnerChangeDecision(current, "member", owners) {
		return ErrLastOwner
	}
	if _, err := tx.Exec(ctx, `DELETE FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, memberID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM project_memberships WHERE user_id = $1 AND project_id IN (SELECT id FROM projects WHERE organization_id = $2)`, memberID, orgID); err != nil {
		return err
	}
	if err := revokeEnvironmentAccess(ctx, tx, memberID, orgID, uuid.Nil); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, &actor, "identity.member.remove", orgID.String()+":"+memberID.String(), "ok", requestID, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func trimName(name string) string {
	return strings.TrimSpace(name)
}

// CreateProject adds a project when the caller manages the organization.
func (s *Service) CreateProject(ctx context.Context, actor, orgID uuid.UUID, name, requestID string) (Project, error) {
	tx, role, err := s.membershipTx(ctx, actor, orgID)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback(ctx)
	if !CanManageOrgMembers(role) {
		return Project{}, ErrForbidden
	}
	project, err := s.insertProject(ctx, tx, orgID, name, role)
	if err != nil {
		return Project{}, err
	}
	return project, s.commitMembership(ctx, tx, actor, "identity.project.create", project.ID.String(), requestID)
}

// CreateProjectTx lets an integration create and bind a project in one commit.
func (s *Service) CreateProjectTx(ctx context.Context, tx pgx.Tx, actor, orgID uuid.UUID, name, requestID string) (Project, error) {
	if err := lockOrg(ctx, tx, orgID); err != nil {
		return Project{}, err
	}
	var role string
	if err := tx.QueryRow(ctx, `SELECT role FROM memberships JOIN users ON users.id=user_id WHERE organization_id=$1 AND user_id=$2 AND status='active'`, orgID, actor).Scan(&role); err != nil {
		return Project{}, err
	}
	if !CanManageOrgMembers(role) {
		return Project{}, ErrForbidden
	}
	project, err := s.insertProject(ctx, tx, orgID, name, role)
	if err != nil {
		return Project{}, err
	}
	return project, insertAudit(ctx, tx, &actor, "identity.project.create", project.ID.String(), "ok", requestID, s.now())
}

func (s *Service) insertProject(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, name, role string) (Project, error) {
	name = trimName(name)
	slug := slugify(name)
	if slug == "" || utf8.RuneCountInString(name) > 80 {
		return Project{}, &Invalid{Fields: []FieldFailure{{Field: "name", Code: "invalid", Message: "Enter a project name."}}}
	}
	var orgName string
	if err := tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, orgID).Scan(&orgName); err != nil {
		return Project{}, err
	}
	project := Project{ID: uuid.New(), OrganizationID: orgID, OrganizationName: orgName, Name: name, Slug: slug, Role: role, CreatedAt: s.now()}
	if _, err := tx.Exec(ctx, `INSERT INTO projects (id, organization_id, name, slug, created_at) VALUES ($1, $2, $3, $4, $5)`, project.ID, orgID, name, slug, project.CreatedAt); err != nil {
		if isUnique(err) {
			return Project{}, ErrConflict
		}
		return Project{}, err
	}
	return project, nil
}

// ListProjects returns projects the caller can read.
func (s *Service) ListProjects(ctx context.Context, actor uuid.UUID) ([]Project, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT p.id, p.organization_id, o.name, p.name, p.slug, p.created_at,
			CASE WHEN m.role IN ('owner', 'admin') THEN m.role ELSE pm.role END, CASE WHEN current_setting('aflow.hierarchy',true)='on' AND
 (m.role IN ('owner','admin') OR EXISTS (
 SELECT FROM access_bindings b LEFT JOIN group_tree t ON t.ancestor=b.group_id AND t.id=p.group_id
 WHERE b.user_id=m.user_id AND b.organization_id=p.organization_id AND (b.scope='organization' OR t.id IS NOT NULL)))
 THEN p.group_id END,pm.permissions,coalesce(m.role,'')
		FROM projects p JOIN users active ON active.id=$1 AND active.status='active'
		JOIN organizations o ON o.id = p.organization_id
		LEFT JOIN memberships m ON m.organization_id = p.organization_id AND m.user_id = $1
		LEFT JOIN effective_project_memberships pm ON pm.project_id = p.id AND pm.user_id = $1
		WHERE m.role IN ('owner', 'admin') OR pm.user_id IS NOT NULL
		ORDER BY o.name, p.name`, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Project{}
	for rows.Next() {
		var item Project
		var orgRole string
		if err := rows.Scan(&item.ID, &item.OrganizationID, &item.OrganizationName, &item.Name, &item.Slug, &item.CreatedAt, &item.Role, &item.GroupID, &item.Permissions, &orgRole); err != nil {
			return nil, err
		}
		item.resolve()
		if CanManageOrgMembers(orgRole) {
			item.Permissions = appendOrgManage(item.Permissions)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) visibleProject(ctx context.Context, actor, projectID uuid.UUID) (Project, string, error) {
	var project Project
	var orgRole *string
	var projectRole *string
	err := s.Pool.QueryRow(ctx, `
		SELECT p.id, p.organization_id, o.name, p.name, p.slug, p.created_at, m.role, pm.role,CASE WHEN current_setting('aflow.hierarchy',true)='on' AND
 (m.role IN ('owner','admin') OR EXISTS (
 SELECT FROM access_bindings b LEFT JOIN group_tree t ON t.ancestor=b.group_id AND t.id=p.group_id
 WHERE b.user_id=m.user_id AND b.organization_id=p.organization_id AND (b.scope='organization' OR t.id IS NOT NULL)))
 THEN p.group_id END,pm.permissions
		FROM projects p
		JOIN organizations o ON o.id = p.organization_id
		LEFT JOIN memberships m ON m.organization_id = p.organization_id AND m.user_id = $2
		LEFT JOIN effective_project_memberships pm ON pm.project_id = p.id AND pm.user_id = $2
		WHERE p.id = $1 AND EXISTS(SELECT FROM users WHERE id=$2 AND status='active')`, projectID, actor).Scan(
		&project.ID, &project.OrganizationID, &project.OrganizationName, &project.Name, &project.Slug, &project.CreatedAt, &orgRole, &projectRole, &project.GroupID, &project.Permissions,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, "", ErrNotFound
	}
	if err != nil {
		return Project{}, "", err
	}
	org := ""
	grant := ""
	if orgRole != nil {
		org = *orgRole
	}
	if projectRole != nil {
		grant = *projectRole
	}
	if !CanReadProject(org, grant) {
		return Project{}, "", ErrNotFound
	}
	project.Role = ProjectRole(org, grant)
	project.resolve()
	if CanManageOrgMembers(org) {
		project.Permissions = appendOrgManage(project.Permissions)
	}
	return project, org, nil
}

// GetProject returns a project inside the caller's scope.
func (s *Service) GetProject(ctx context.Context, actor, projectID uuid.UUID) (Project, error) {
	project, _, err := s.visibleProject(ctx, actor, projectID)
	return project, err
}

// ProjectMembers lists explicit grants. Organization managers can see them.
func (s *Service) ProjectMembers(ctx context.Context, actor, projectID uuid.UUID) (Project, []ProjectMember, error) {
	project, orgRole, err := s.visibleProject(ctx, actor, projectID)
	if err != nil {
		return Project{}, nil, err
	}
	if !CanManageOrgMembers(orgRole) {
		return project, []ProjectMember{}, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id, u.username, pm.role
		FROM project_memberships pm JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = $1 ORDER BY u.username`, projectID)
	if err != nil {
		return Project{}, nil, err
	}
	defer rows.Close()
	items := []ProjectMember{}
	for rows.Next() {
		var item ProjectMember
		if err := rows.Scan(&item.UserID, &item.Username, &item.Role); err != nil {
			return Project{}, nil, err
		}
		items = append(items, item)
	}
	return project, items, rows.Err()
}

// GrantProject adds or replaces a project role for an organization member.
func (s *Service) GrantProject(ctx context.Context, actor, projectID uuid.UUID, username, role, requestID string) error {
	if role != "admin" && role != "write" && role != "read" {
		return &Invalid{Fields: []FieldFailure{{Field: "role", Code: "invalid", Message: "Role must be admin, write, or read."}}}
	}
	var org uuid.UUID
	if err := s.Pool.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id=$1", projectID).Scan(&org); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	tx, orgRole, err := s.membershipTx(ctx, actor, org)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if !CanManageOrgMembers(orgRole) {
		var visible bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM effective_project_memberships WHERE user_id=$1 AND project_id=$2)", actor, projectID).Scan(&visible); err != nil {
			return err
		}
		if !visible {
			return ErrNotFound
		}
		return ErrForbidden
	}
	account, err := scanAccount(tx.QueryRow(ctx, accountSelect+" WHERE username=$1", normalize(username)))
	if err != nil {
		return err
	}
	var member string
	err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, org, account.ID).Scan(&member)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO project_memberships (project_id, user_id, role, created_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (project_id, user_id) DO UPDATE SET role = EXCLUDED.role`, projectID, account.ID, role, s.now())
	if err != nil {
		return err
	}
	return s.commitMembership(ctx, tx, actor, "identity.project.grant", projectID.String()+":"+account.ID.String(), requestID)
}

// RevokeProject removes an explicit project grant.
func (s *Service) RevokeProject(ctx context.Context, actor, projectID, memberID uuid.UUID, requestID string) error {
	var org uuid.UUID
	if err := s.Pool.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id=$1", projectID).Scan(&org); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	tx, orgRole, err := s.membershipTx(ctx, actor, org)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if !CanManageOrgMembers(orgRole) {
		var visible bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM effective_project_memberships WHERE user_id=$1 AND project_id=$2)", actor, projectID).Scan(&visible); err != nil {
			return err
		}
		if !visible {
			return ErrNotFound
		}
		return ErrForbidden
	}
	tag, err := tx.Exec(ctx, `DELETE FROM project_memberships WHERE project_id = $1 AND user_id = $2`, projectID, memberID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := revokeEnvironmentAccess(ctx, tx, memberID, uuid.Nil, projectID); err != nil {
		return err
	}
	return s.commitMembership(ctx, tx, actor, "identity.project.revoke", projectID.String()+":"+memberID.String(), requestID)
}

func revokeEnvironmentAccess(ctx context.Context, tx pgx.Tx, userID, orgID, projectID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM environment_access
		WHERE subject_kind = 'user' AND subject_id = $1
		  AND environment_id IN (
			SELECT e.id FROM environments e
			JOIN projects p ON p.id = e.project_id
			WHERE ($2::uuid IS NULL OR p.organization_id = $2)
			  AND ($3::uuid IS NULL OR p.id = $3)
		  )`, userID.String(), nullableUUID(orgID), nullableUUID(projectID))
	return err
}

func nullableUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func lockedMembership(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID) (string, string, error) {
	var role, status string
	err := tx.QueryRow(ctx, `
		SELECT m.role, u.status
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.user_id = $2
		FOR UPDATE OF m, u`, orgID, userID).Scan(&role, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return role, status, err
}

func activeOwners(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (int, error) {
	var owners int
	err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.role = 'owner' AND u.status = 'active'`, orgID).Scan(&owners)
	return owners, err
}

func lockOrg(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var locked uuid.UUID
	err := tx.QueryRow(ctx, "SELECT id FROM organizations WHERE id=$1 FOR UPDATE", id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// membershipTx serializes grants and removals on the same organization.
// The actor is checked again after the lock, before any target lookup.
func (s *Service) membershipTx(ctx context.Context, actor, org uuid.UUID) (pgx.Tx, string, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	var role string
	if err = lockOrg(ctx, tx, org); err == nil {
		err = tx.QueryRow(ctx, `SELECT role FROM memberships JOIN users ON users.id=user_id WHERE organization_id=$1 AND user_id=$2 AND status='active'`, org, actor).Scan(&role)
	}
	if err != nil {
		tx.Rollback(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", ErrNotFound
		}
		return nil, "", err
	}
	return tx, role, nil
}

func (s *Service) commitMembership(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, target, requestID string) error {
	if err := insertAudit(ctx, tx, &actor, action, target, "ok", requestID, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
