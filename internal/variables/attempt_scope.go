package variables

import (
	"context"

	"github.com/google/uuid"
)

// AttemptScope limits resolution to the aliases an authorized attempt actually needs.
// A zero value keeps the legacy behavior of resolving every eligible secret.
type AttemptScope struct {
	Filter   bool
	Only     map[string]struct{}
	LeaseID  uuid.UUID
	Epoch    int64
	RunnerID uuid.UUID
}

type attemptScopeKey struct{}

// WithAttemptScope attaches the server-side resolution scope to the attempt context.
func WithAttemptScope(ctx context.Context, scope AttemptScope) context.Context {
	return context.WithValue(ctx, attemptScopeKey{}, scope)
}

func scopeFrom(ctx context.Context) AttemptScope {
	scope, _ := ctx.Value(attemptScopeKey{}).(AttemptScope)
	return scope
}

func scopeSelects(scope AttemptScope, name string) bool {
	if !scope.Filter {
		return true
	}
	_, ok := scope.Only[name]
	return ok
}
