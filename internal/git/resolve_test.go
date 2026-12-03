package git

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveTipUsesTheHostCommit(t *testing.T) {
	const tip = "0123456789abcdef0123456789abcdef01234567"
	const parent = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token secret" && r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/ada/flow/branches/main":
			_, _ = w.Write([]byte(`{"commit":{"id":"` + tip + `"}}`))
		case "/api/v1/repos/ada/flow/tags/v1.2.3":
			_, _ = w.Write([]byte(`{"commit":{"sha":"` + tip + `"}}`))
		case "/api/v1/repos/ada/flow/compare/" + tip + "..." + parent:
			_, _ = w.Write([]byte(`{"total_commits":1,"commits":[{}]}`))
		case "/api/v1/repos/ada/flow/compare/" + tip + "..." + tip[:40]:
			_, _ = w.Write([]byte(`{"total_commits":0,"commits":[]}`))
		case "/repos/ada/flow/branches/main":
			_, _ = w.Write([]byte(`{"commit":{"sha":"` + tip + `"}}`))
		case "/repos/ada/flow/git/ref/tags/v1":
			_, _ = w.Write([]byte(`{"object":{"sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","type":"tag"}}`))
		case "/repos/ada/flow/git/tags/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb":
			_, _ = w.Write([]byte(`{"object":{"sha":"` + tip + `","type":"commit"}}`))
		case "/repos/ada/flow/compare/" + tip + "..." + parent:
			_, _ = w.Write([]byte(`{"status":"ahead","ahead_by":2}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	base, err := authorizeURL(context.Background(), server.URL, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	sha, err := resolveTip(context.Background(), client, "gitea", base, "secret", "ada", "flow", "refs/heads/main")
	if err != nil || sha != tip {
		t.Fatalf("gitea branch %s %v", sha, err)
	}
	tag, err := resolveTip(context.Background(), client, "forgejo", base, "secret", "ada", "flow", "refs/tags/v1.2.3")
	if err != nil || tag != tip {
		t.Fatalf("forgejo tag %s %v", tag, err)
	}
	contained, err := commitContained(context.Background(), client, "gitea", base, "secret", "ada", "flow", tip, parent)
	if err != nil || contained {
		t.Fatalf("parent was treated as contained: %v %v", contained, err)
	}
	github, err := resolveTip(context.Background(), client, "github", base, "secret", "ada", "flow", "refs/tags/v1")
	if err != nil || github != tip {
		t.Fatalf("annotated tag %s %v", github, err)
	}
	ahead, err := commitContained(context.Background(), client, "github", base, "secret", "ada", "flow", tip, parent)
	if err != nil || ahead {
		t.Fatalf("diverged commit was contained: %v %v", ahead, err)
	}
	if _, err := resolveTip(context.Background(), client, "gitea", base, "secret", "ada", "flow", "refs/pull/1/head"); err == nil {
		t.Fatal("pull ref was resolved")
	}
}
