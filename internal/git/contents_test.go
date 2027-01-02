package git

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDiscoveryDoesNotEraseProviderErrors(t *testing.T) {
	const sha = "abcdef0123456789abcdef0123456789abcdef01"
	for _, provider := range []string{"github", "gitea", "forgejo"} {
		t.Run(provider, func(t *testing.T) {
			for _, tc := range []struct {
				name, body string
				valid      bool
			}{
				{"empty", `{"type":"file","encoding":"base64","content":"","path":".flow.yaml","size":0,"sha":"e69de29bb2d1d6434b8b29ae775ad8c2e48c5391","extra":"ok"}`, true},
				{"malformed", `{"type":`, false},
				{"directory", `{"type":"dir"}`, false},
				{"encoding", `{"type":"file","encoding":"hex","content":"Zm9v"}`, false},
				{"base64", `{"type":"file","encoding":"base64","content":"@@"}`, false},
				{"overflow", `{"type":"file","encoding":"base64","content":"Zm9v"}` + strings.Repeat(" ", 1<<20), false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
					defer srv.Close()
					u, _ := url.Parse(srv.URL)
					_, err := readPipelineFile(context.Background(), projectRemote{provider: provider, base: u, client: srv.Client()}, "fixture", "org", "repo", sha, ".flow.yaml", "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391")
					if tc.valid != (err == nil) {
						t.Fatalf("valid=%v err=%v", tc.valid, err)
					}
				})
			}
		})
	}
}

func TestCommitTreeMustProveAbsence(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	const root = "1111111111111111111111111111111111111111"
	for _, provider := range []string{"github", "gitea", "forgejo"} {
		t.Run(provider, func(t *testing.T) {
			for _, tc := range []struct {
				name   string
				status int
				want   error
			}{
				{"absent", 200, nil}, {"commit-not-readable", 404, ErrIncomplete}, {"unauthorized", 401, ErrUnauthenticated},
				{"forbidden", 403, ErrForbidden}, {"rate", 429, ErrUnavailable}, {"down", 503, ErrUnavailable}, {"listed-but-gone", 200, ErrIncomplete},
				{"bad-tree", 200, ErrContent}, {"wrong-tree", 200, ErrIncomplete}, {"response-cut", 200, ErrUnavailable}, {"timeout", 200, ErrUnavailable},
			} {
				t.Run(tc.name, func(t *testing.T) {
					srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if tc.status != 200 {
							w.WriteHeader(tc.status)
							return
						}
						switch {
						case strings.Contains(r.URL.Path, "/git/commits/"):
							if tc.name == "response-cut" {
								w.Header().Set("Content-Length", "1000")
							}
							_, _ = fmt.Fprintf(w, `{"sha":"%s","tree":{"sha":"%s"},"commit":{"tree":{"sha":"%s"}}}`, sha, root, root)
						case strings.HasSuffix(r.URL.Path, "/git/trees/"+root):
							switch tc.name {
							case "bad-tree":
								_, _ = w.Write([]byte("{"))
							case "wrong-tree":
								_, _ = fmt.Fprintf(w, `{"sha":"%s","truncated":false,"total_count":0,"tree":[]}`, sha)
							case "listed-but-gone":
								_, _ = fmt.Fprintf(w, `{"sha":"%s","truncated":false,"total_count":1,"tree":[{"type":"blob","mode":"100644","path":".flow/pipelines/test.yaml","sha":"%s"}]}`, root, sha)
							default:
								_, _ = fmt.Fprintf(w, `{"sha":"%s","truncated":false,"total_count":0,"tree":[]}`, root)
							}
						default:
							w.WriteHeader(404)
						}
					}))
					defer srv.Close()
					base, _ := url.Parse(srv.URL)
					ctx := t.Context()
					if tc.name == "timeout" {
						expired, cancel := context.WithDeadline(ctx, time.Unix(0, 0))
						defer cancel()
						ctx = expired
					}
					files, err := discoverFiles(ctx, projectRemote{provider: provider, client: srv.Client(), base: base}, "fixture", "owner", "name", sha, "")
					if !errors.Is(err, tc.want) || len(files) != 0 {
						t.Fatalf("files=%d err=%v want=%v", len(files), err, tc.want)
					}
				})
			}
		})
	}
}
