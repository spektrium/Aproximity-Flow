package engine

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
)

func TestPlanEnvDoesNotOverrideProjectVariables(t *testing.T) {
	store := &Store{Environment: func(context.Context, uuid.UUID) (map[string]string, error) {
		return map[string]string{"TOKEN": "secret", "COLOR": "blue"}, nil
	}}
	grant := &Grant{Steps: []compiler.Step{{Env: map[string]string{"TOKEN": "from-yaml", "TAG": "1"}}}}
	if err := store.attachEnv(context.Background(), grant); err != nil {
		t.Fatal(err)
	}
	if grant.Env["TOKEN"] != "secret" || grant.Env["COLOR"] != "blue" || grant.Env["TAG"] != "1" {
		t.Fatalf("%v", grant.Env)
	}
}

func TestStepEnvDoesNotJoinTheJobEnvironment(t *testing.T) {
	store := &Store{}
	grant := &Grant{Steps: []compiler.Step{
		{Env: map[string]string{"COLOR": "blue"}},
		{Env: map[string]string{"COLOR": "red", "EXTRA": "no"}},
	}}
	if err := store.attachEnv(context.Background(), grant); err != nil {
		t.Fatal(err)
	}
	if grant.Env["COLOR"] != "blue" || grant.Env["EXTRA"] != "" {
		t.Fatalf("%v", grant.Env)
	}
}
