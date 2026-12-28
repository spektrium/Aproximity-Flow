package identity

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User is the public account record. It never includes a password hash.
type User struct {
	Capabilities []string   `json:"capabilities,omitempty"`
	ID           uuid.UUID  `json:"id"`
	Username     string     `json:"username"`
	Email        string     `json:"email"`
	DisplayName  string     `json:"display_name"`
	PlatformRole string     `json:"platform_role"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

// SessionInfo is one session without its secret.
type SessionInfo struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

// Organization is one access boundary.
type Organization struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	Role       string    `json:"role"`
	TeamAccess bool      `json:"team_access"`
	CreatedAt  time.Time `json:"created_at"`
}

// Member is a user inside an organization.
type Member struct {
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
}

// Project is a named scope inside one organization.
type Project struct {
	GroupID          *uuid.UUID `json:"group_id,omitempty"`
	Permissions      []string   `json:"permissions"`
	ID               uuid.UUID  `json:"id"`
	OrganizationID   uuid.UUID  `json:"organization_id"`
	OrganizationName string     `json:"organization_name"`
	Name             string     `json:"name"`
	Slug             string     `json:"slug"`
	Role             string     `json:"role"`
	CreatedAt        time.Time  `json:"created_at"`
}

// ProjectMember is an explicit project grant.
type ProjectMember struct {
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Role     string    `json:"role"`
}

// IssuedSession is a new session secret and the user it belongs to.
type IssuedSession struct {
	Token   string
	User    User
	Expires time.Time
}

type account struct {
	User
	PasswordHash string
	UpdatedAt    time.Time
}

// Service implements identity use cases.
type Service struct {
	Pool           *pgxpool.Pool
	BootstrapToken string
	SessionTTL     time.Duration
	RememberTTL    time.Duration
	Now            func() time.Time
	Limiter        *Limiter
	dummyHash      string
}

// NewService prepares password verification. Hashing the dummy password is intentional.
func NewService(pool *pgxpool.Pool, bootstrapToken string, sessionTTL, rememberTTL time.Duration) (*Service, error) {
	dummy, err := HashPassword("dummy-password-not-a-credential")
	if err != nil {
		return nil, err
	}
	if sessionTTL <= 0 {
		sessionTTL = 12 * time.Hour
	}
	if rememberTTL <= 0 {
		rememberTTL = 14 * 24 * time.Hour
	}
	return &Service{
		Pool:           pool,
		BootstrapToken: bootstrapToken,
		SessionTTL:     sessionTTL,
		RememberTTL:    rememberTTL,
		Limiter:        NewLimiter(8, 15*time.Minute),
		dummyHash:      dummy,
	}, nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// BootstrapRequired reports whether the first administrator still has to be created.
func (s *Service) BootstrapRequired(ctx context.Context) (bool, error) {
	var completed *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT completed_at FROM bootstrap_state WHERE id = 1`).Scan(&completed)
	if err != nil {
		return false, err
	}
	return completed == nil, nil
}

// Bootstrap creates the only first administrator. A second caller waits and then conflicts.
func (s *Service) Bootstrap(ctx context.Context, username, email, displayName, password, requestID string) (IssuedSession, error) {
	fields := validateIdentity(username, email, displayName, password)
	if len(fields) > 0 {
		return IssuedSession{}, &Invalid{Fields: fields}
	}
	username = normalize(username)
	email = normalize(email)
	displayName = strings.TrimSpace(displayName)
	hash, err := HashPassword(password)
	if err != nil {
		return IssuedSession{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return IssuedSession{}, err
	}
	defer tx.Rollback(ctx)

	var completed *time.Time
	if err := tx.QueryRow(ctx, `SELECT completed_at FROM bootstrap_state WHERE id = 1 FOR UPDATE`).Scan(&completed); err != nil {
		return IssuedSession{}, err
	}
	if completed != nil {
		return IssuedSession{}, ErrBootstrapClosed
	}
	now := s.now()
	user, err := insertUser(ctx, tx, username, email, displayName, hash, "admin", now)
	if err != nil {
		return IssuedSession{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE bootstrap_state SET completed_at = $2, admin_user_id = $1 WHERE id = 1 AND completed_at IS NULL`, user.ID, now); err != nil {
		return IssuedSession{}, err
	}
	issued, err := insertSession(ctx, tx, user, now, s.SessionTTL)
	if err != nil {
		return IssuedSession{}, err
	}
	if err := insertAudit(ctx, tx, &user.ID, "identity.bootstrap", user.ID.String(), "ok", requestID, now); err != nil {
		return IssuedSession{}, err
	}
	if err := insertDefaultOrganization(ctx, tx, user.ID, now); err != nil {
		return IssuedSession{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return IssuedSession{}, err
	}
	return issued, nil
}

// Login checks the password and opens a session. Unknown users and bad passwords look the same.
func (s *Service) Login(ctx context.Context, username, password string, remember bool, remote, requestID string) (IssuedSession, error) {
	username = normalize(username)
	if !s.Limiter.Allow(remote+"\n"+username, s.now()) {
		return IssuedSession{}, ErrRateLimited
	}
	account, err := s.accountByUsername(ctx, username)
	hash := s.dummyHash
	if err == nil {
		hash = account.PasswordHash
	} else if !errors.Is(err, ErrNotFound) {
		return IssuedSession{}, err
	}
	if !VerifyPassword(password, hash) || err != nil || account.Status != "active" {
		_ = s.writeAudit(ctx, nil, "identity.login", username, "denied", requestID)
		return IssuedSession{}, ErrInvalidCredentials
	}
	ttl := s.SessionTTL
	if remember {
		ttl = s.RememberTTL
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return IssuedSession{}, err
	}
	defer tx.Rollback(ctx)
	now := s.now()
	if _, err := tx.Exec(ctx, `UPDATE users SET last_login_at = $2, updated_at = $2 WHERE id = $1`, account.ID, now); err != nil {
		return IssuedSession{}, err
	}
	account.LastLoginAt = &now
	issued, err := insertSession(ctx, tx, account.User, now, ttl)
	if err != nil {
		return IssuedSession{}, err
	}
	if err := insertAudit(ctx, tx, &account.ID, "identity.login", account.ID.String(), "ok", requestID, now); err != nil {
		return IssuedSession{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return IssuedSession{}, err
	}
	return issued, nil
}

// LookupSession returns the user for a raw cookie token.
func (s *Service) LookupSession(ctx context.Context, token string) (User, uuid.UUID, error) {
	var user User
	var sessionID uuid.UUID
	var expires time.Time
	var revoked *time.Time
	var status string
	err := s.Pool.QueryRow(ctx, `
		SELECT s.id, s.expires_at, s.revoked_at, u.id, u.username, u.email, u.display_name, u.platform_role, u.status, u.created_at, u.last_login_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1`, TokenHash(token)).Scan(
		&sessionID, &expires, &revoked, &user.ID, &user.Username, &user.Email, &user.DisplayName, &user.PlatformRole, &status, &user.CreatedAt, &user.LastLoginAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return User{}, uuid.Nil, err
	}
	user.Status = status
	if revoked != nil || !expires.After(s.now()) || status != "active" {
		return User{}, uuid.Nil, ErrNotFound
	}
	return user, sessionID, nil
}

// Logout revokes the current session.
func (s *Service) Logout(ctx context.Context, sessionID, userID uuid.UUID, requestID string) error {
	now := s.now()
	tag, err := s.Pool.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, sessionID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return s.writeAudit(ctx, &userID, "identity.logout", sessionID.String(), "ok", requestID)
}

// UpdateProfile changes the display name.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName, requestID string) (User, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || len([]rune(displayName)) > 80 {
		return User{}, &Invalid{Fields: []FieldFailure{{Field: "display_name", Code: "invalid", Message: "Enter a display name up to 80 characters."}}}
	}
	user, err := s.userByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE users SET display_name = $2, updated_at = $3 WHERE id = $1`, userID, displayName, s.now()); err != nil {
		return User{}, err
	}
	user.DisplayName = displayName
	if err := s.writeAudit(ctx, &userID, "identity.profile", userID.String(), "ok", requestID); err != nil {
		return User{}, err
	}
	return user, nil
}

// ChangePassword verifies the current password, stores a new one, and rotates sessions.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, current, next, requestID string) (IssuedSession, error) {
	account, err := s.accountByID(ctx, userID)
	if err != nil {
		return IssuedSession{}, err
	}
	if !VerifyPassword(current, account.PasswordHash) {
		return IssuedSession{}, ErrInvalidCredentials
	}
	if !validPassword(next, account.Username) {
		return IssuedSession{}, &Invalid{Fields: []FieldFailure{{Field: "new_password", Code: "invalid", Message: "Use 12–128 characters, and do not repeat the username."}}}
	}
	hash, err := HashPassword(next)
	if err != nil {
		return IssuedSession{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return IssuedSession{}, err
	}
	defer tx.Rollback(ctx)
	now := s.now()
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = $3 WHERE id = $1`, userID, hash, now); err != nil {
		return IssuedSession{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, now); err != nil {
		return IssuedSession{}, err
	}
	issued, err := insertSession(ctx, tx, account.User, now, s.SessionTTL)
	if err != nil {
		return IssuedSession{}, err
	}
	if err := insertAudit(ctx, tx, &userID, "identity.password", userID.String(), "ok", requestID, now); err != nil {
		return IssuedSession{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return IssuedSession{}, err
	}
	return issued, nil
}

// Sessions lists the caller's open sessions.
func (s *Service) Sessions(ctx context.Context, userID, current uuid.UUID) ([]SessionInfo, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, created_at, expires_at FROM sessions
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > $2
		ORDER BY created_at DESC`, userID, s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []SessionInfo
	for rows.Next() {
		var item SessionInfo
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		item.Current = item.ID == current
		items = append(items, item)
	}
	if items == nil {
		items = []SessionInfo{}
	}
	return items, rows.Err()
}

// RevokeSession revokes one of the caller's sessions.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID, requestID string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE sessions SET revoked_at = $3 WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, sessionID, userID, s.now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return s.writeAudit(ctx, &userID, "identity.session.revoke", sessionID.String(), "ok", requestID)
}

// Hold the actor's active platform grant through the write and its audit event.
func lockPlatformAdmin(ctx context.Context, tx pgx.Tx, actor uuid.UUID) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 AND status='active' AND platform_role='admin' FOR SHARE", actor).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

// CreateUser adds an account and returns a one-time password.
func (s *Service) CreateUser(ctx context.Context, actor uuid.UUID, username, email, displayName, role, requestID string) (User, string, error) {
	if role != "admin" && role != "member" {
		return User{}, "", &Invalid{Fields: []FieldFailure{{Field: "platform_role", Code: "invalid", Message: "Role must be admin or member."}}}
	}
	password, err := TemporaryPassword()
	if err != nil {
		return User{}, "", err
	}
	fields := validateIdentity(username, email, displayName, password)
	if len(fields) > 0 {
		return User{}, "", &Invalid{Fields: fields}
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, "", err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return User{}, "", err
	}
	defer tx.Rollback(ctx)
	if err := lockPlatformAdmin(ctx, tx, actor); err != nil {
		return User{}, "", err
	}
	user, err := insertUser(ctx, tx, normalize(username), normalize(email), strings.TrimSpace(displayName), hash, role, s.now())
	if err != nil {
		return User{}, "", err
	}
	if err := insertAudit(ctx, tx, &actor, "identity.user.create", user.ID.String(), "ok", requestID, s.now()); err != nil {
		return User{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, "", err
	}
	return user, password, nil
}

// ListUsers returns accounts for a platform admin.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, username, email, display_name, platform_role, status, created_at, last_login_at
		FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []User{}
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.PlatformRole, &user.Status, &user.CreatedAt, &user.LastLoginAt); err != nil {
			return nil, err
		}
		items = append(items, user)
	}
	return items, rows.Err()
}

// DisableUser deactivates an account and revokes its sessions.
func (s *Service) DisableUser(ctx context.Context, actor, target uuid.UUID, requestID string) error {
	return s.setStatus(ctx, actor, target, "disabled", requestID)
}

// EnableUser reactivates an account.
func (s *Service) EnableUser(ctx context.Context, actor, target uuid.UUID, requestID string) error {
	return s.accountChange(ctx, actor, target, requestID, "identity.user.enable", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET status = 'active', updated_at = $2 WHERE id = $1 AND status = 'disabled'`, target, s.now())
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// RevokeUserSessions revokes every session for a user.
func (s *Service) RevokeUserSessions(ctx context.Context, actor, target uuid.UUID, requestID string) error {
	return s.accountChange(ctx, actor, target, requestID, "identity.user.sessions.revoke", func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM users WHERE id=$1)", target).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, target, s.now())
		return err
	})
}

func (s *Service) accountChange(ctx context.Context, actor, target uuid.UUID, requestID, action string, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockPlatformAdmin(ctx, tx, actor); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = insertAudit(ctx, tx, &actor, action, target.String(), "ok", requestID, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) setStatus(ctx context.Context, actor, target uuid.UUID, status, requestID string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if status != "active" {
		// Lock owner organizations before user rows. Membership changes take the
		// same order, so disabling the last owner cannot race a demotion.
		orgs, err := tx.Query(ctx, `
			SELECT o.id FROM organizations o
			JOIN memberships m ON m.organization_id = o.id
			WHERE m.user_id = $1 AND m.role = 'owner'
			ORDER BY o.id
			FOR UPDATE OF o`, target)
		if err != nil {
			return err
		}
		for orgs.Next() {
			var id uuid.UUID
			if err := orgs.Scan(&id); err != nil {
				orgs.Close()
				return err
			}
		}
		orgs.Close()
		if err := orgs.Err(); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `
		SELECT id, platform_role, status FROM users
		WHERE id = $1 OR (platform_role = 'admin' AND status = 'active')
		ORDER BY id FOR UPDATE`, target)
	if err != nil {
		return err
	}
	var others int
	actorActiveAdmin := false
	targetFound := false
	targetActiveAdmin := false
	for rows.Next() {
		var id uuid.UUID
		var role, st string
		if err := rows.Scan(&id, &role, &st); err != nil {
			rows.Close()
			return err
		}
		if id == actor && role == "admin" && st == "active" {
			actorActiveAdmin = true
		}
		if id == target {
			targetFound = true
			targetActiveAdmin = role == "admin" && st == "active"
			continue
		}
		if role == "admin" && st == "active" {
			others++
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !actorActiveAdmin {
		return ErrForbidden
	}
	if !targetFound {
		return ErrNotFound
	}
	switch DecideDisable(actor.String(), target.String(), targetActiveAdmin, others) {
	case DisableLast:
		return ErrLastAdmin
	case DisableSelf:
		return ErrSelf
	}
	if status != "active" {
		var sole bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM memberships m
				JOIN users u ON u.id = m.user_id
				WHERE m.user_id = $1 AND m.role = 'owner' AND u.status = 'active'
				AND (
					SELECT count(*)
					FROM memberships o
					JOIN users ou ON ou.id = o.user_id
					WHERE o.organization_id = m.organization_id AND o.role = 'owner' AND ou.status = 'active'
				) = 1
			)`, target).Scan(&sole); err != nil {
			return err
		}
		if sole {
			return ErrLastOwner
		}
	}
	now := s.now()
	if _, err := tx.Exec(ctx, `UPDATE users SET status = $2, updated_at = $3 WHERE id = $1`, target, status, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, target, now); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, &actor, "identity.user.disable", target.String(), "ok", requestID, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RecoverPassword replaces a password from the local CLI and revokes sessions.
func (s *Service) RecoverPassword(ctx context.Context, username string) (string, error) {
	account, err := s.accountByUsername(ctx, normalize(username))
	if err != nil {
		return "", err
	}
	password, err := TemporaryPassword()
	if err != nil {
		return "", err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	now := s.now()
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = $3, status = 'active' WHERE id = $1`, account.ID, hash, now); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, account.ID, now); err != nil {
		return "", err
	}
	if err := insertAudit(ctx, tx, nil, "identity.recover", account.ID.String(), "ok", "cli", now); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return password, nil
}

func (s *Service) accountByUsername(ctx context.Context, username string) (account, error) {
	return scanAccount(s.Pool.QueryRow(ctx, accountSelect+` WHERE username = $1`, username))
}

func (s *Service) accountByID(ctx context.Context, id uuid.UUID) (account, error) {
	return scanAccount(s.Pool.QueryRow(ctx, accountSelect+` WHERE id = $1`, id))
}

func (s *Service) userByID(ctx context.Context, id uuid.UUID) (User, error) {
	account, err := s.accountByID(ctx, id)
	return account.User, err
}

func (s *Service) writeAudit(ctx context.Context, actor *uuid.UUID, action, target, result, requestID string) error {
	return insertAudit(ctx, s.Pool, actor, action, target, result, requestID, s.now())
}

const accountSelect = `SELECT id, username, email, display_name, password_hash, platform_role, status, created_at, updated_at, last_login_at FROM users`

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func scanAccount(row pgx.Row) (account, error) {
	var item account
	err := row.Scan(&item.ID, &item.Username, &item.Email, &item.DisplayName, &item.PasswordHash, &item.PlatformRole, &item.Status, &item.CreatedAt, &item.UpdatedAt, &item.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account{}, ErrNotFound
	}
	return item, err
}

func insertUser(ctx context.Context, q queryer, username, email, displayName, hash, role string, now time.Time) (User, error) {
	user := User{ID: uuid.New(), Username: username, Email: email, DisplayName: displayName, PlatformRole: role, Status: "active", CreatedAt: now}
	_, err := q.Exec(ctx, `
		INSERT INTO users (id, username, email, display_name, password_hash, platform_role, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $7, $7)`,
		user.ID, username, email, displayName, hash, role, now)
	if isUnique(err) {
		return User{}, ErrConflict
	}
	return user, err
}

func insertSession(ctx context.Context, q queryer, user User, now time.Time, ttl time.Duration) (IssuedSession, error) {
	token, err := RandomToken(32)
	if err != nil {
		return IssuedSession{}, err
	}
	expires := now.Add(ttl)
	_, err = q.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5)`, uuid.New(), user.ID, TokenHash(token), expires, now)
	if err != nil {
		return IssuedSession{}, err
	}
	return IssuedSession{Token: token, User: user, Expires: expires}, nil
}

func insertAudit(ctx context.Context, q queryer, actor *uuid.UUID, action, target, result, requestID string, now time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, uuid.New(), actor, action, target, result, requestID, now)
	return err
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
