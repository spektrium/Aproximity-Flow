// Package runnerauth carries the runner incarnation associated with a protocol request.
package runnerauth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const SessionHeader = "Aflow-Runner-Session"
const SessionProtocol = 2

var ErrUnauthorized = errors.New("runner credential or session is no longer current")

type sessionKey struct{}

func WithSession(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, sessionKey{}, id)
}

func Session(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(sessionKey{}).(uuid.UUID)
	return id
}

func Matches(ctx context.Context, current *uuid.UUID) bool {
	if current == nil {
		return Session(ctx) == uuid.Nil
	}
	return Session(ctx) == *current
}

// Lock authenticates a log or artifact mutation against the same runner row used by enrollment and takeover.
func Lock(ctx context.Context, tx pgx.Tx, hash string, now func() time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	var current *uuid.UUID
	var protocol int
	err := tx.QueryRow(ctx, `SELECT r.id, r.session_id, r.protocol_floor FROM runners r
		JOIN runner_credentials c ON c.runner_id = r.id WHERE c.token_hash = $1 FOR SHARE OF r`, hash).Scan(&id, &current, &protocol)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrUnauthorized
	}
	if err != nil {
		return uuid.Nil, err
	}
	if !Matches(ctx, current) || (protocol >= SessionProtocol && current == nil) {
		return uuid.Nil, ErrUnauthorized
	}
	var expires *time.Time
	err = tx.QueryRow(ctx, `SELECT expires_at FROM runner_credentials WHERE runner_id = $1 AND token_hash = $2`, id, hash).Scan(&expires)
	if errors.Is(err, pgx.ErrNoRows) || (expires != nil && !expires.After(now())) {
		return uuid.Nil, ErrUnauthorized
	}
	return id, err
}
