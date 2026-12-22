//go:build infisical

package secretprovider

import (
	"context"
	"errors"
	"os"
	"testing"
)

// TestInfisicalLiveContract talks to a real self-hosted Infisical. It is not part of
// the default test set: start the pinned image and export AFLOW_INFISICAL_URL,
// AFLOW_INFISICAL_CLIENT_ID, AFLOW_INFISICAL_CLIENT_SECRET, AFLOW_INFISICAL_PROJECT_ID,
// and AFLOW_INFISICAL_SECRET_VALUE, then run go test -tags infisical.
func TestInfisicalLiveContract(t *testing.T) {
	base := os.Getenv("AFLOW_INFISICAL_URL")
	clientID := os.Getenv("AFLOW_INFISICAL_CLIENT_ID")
	clientSecret := os.Getenv("AFLOW_INFISICAL_CLIENT_SECRET")
	projectID := os.Getenv("AFLOW_INFISICAL_PROJECT_ID")
	want := os.Getenv("AFLOW_INFISICAL_SECRET_VALUE")
	if base == "" || clientID == "" || clientSecret == "" || projectID == "" || want == "" {
		t.Fatal("live Infisical environment is incomplete")
	}
	adapter := Infisical{}
	cfg := PublicConfig{Deployment: DeploySelfHosted, BaseURL: base, AuthMethod: AuthUniversal, ClientID: clientID}
	policy := NetworkPolicy{AllowHTTP: true, AllowLoopback: true}
	session, token, err := adapter.Authenticate(context.Background(), cfg, Credentials{ClientSecret: clientSecret}, policy)
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken == "" || token.ExpiresAt.IsZero() {
		t.Fatal("token missing expiry")
	}
	if err := session.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	projects, err := session.ListProjects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, project := range projects {
		if project.ID != projectID {
			continue
		}
		found = true
		var dev bool
		for _, env := range project.Environments {
			if env.Slug == "dev" {
				dev = true
			}
		}
		if !dev {
			t.Fatalf("dev environment missing: %+v", project.Environments)
		}
	}
	if !found {
		t.Fatal("machine identity cannot see the lab project")
	}
	resolved, err := session.ResolveSecret(context.Background(), Reference{Project: projectID, Environment: "dev", Path: "/", Key: "USED"})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Value != want || resolved.Version < 1 {
		t.Fatal("resolved value or version mismatch")
	}
	nested, err := session.ResolveSecret(context.Background(), Reference{Project: projectID, Environment: "dev", Path: "/deploy", Key: "FILEKEY"})
	if err != nil {
		t.Fatal(err)
	}
	if nested.Value != "line1\nline2\n" {
		t.Fatal("multiline value was not preserved")
	}
	items, err := session.ListSecretMetadata(context.Background(), projectID, "dev", "/")
	if err != nil {
		t.Fatal(err)
	}
	var sawUsed bool
	for _, item := range items {
		if item.Key == "USED" {
			sawUsed = true
		}
		if item.Key == "FILEKEY" {
			t.Fatal("root listing included a nested secret")
		}
	}
	if !sawUsed {
		t.Fatal("metadata listing missed USED")
	}
	folders, err := session.ListFolders(context.Background(), projectID, "dev", "/")
	if err != nil {
		t.Fatal(err)
	}
	var sawDeploy bool
	for _, folder := range folders {
		if folder.Name == "deploy" && folder.Path == "/deploy" {
			sawDeploy = true
		}
	}
	if !sawDeploy {
		t.Fatalf("deploy folder missing: %+v", folders)
	}
	_, err = session.ResolveSecret(context.Background(), Reference{Project: projectID, Environment: "dev", Path: "/", Key: "MISSING"})
	var typed *Error
	if !errors.As(err, &typed) || typed.Category != CategoryNotFound {
		t.Fatalf("missing secret: %v", err)
	}
	if denied := os.Getenv("AFLOW_INFISICAL_DENIED_PROJECT_ID"); denied != "" {
		_, err = session.ResolveSecret(context.Background(), Reference{Project: denied, Environment: "dev", Path: "/", Key: "USED"})
		if !errors.As(err, &typed) || (typed.Category != CategoryNotFound && typed.Category != CategoryPermissionDenied) {
			t.Fatalf("denied project: %v", err)
		}
	}
}
