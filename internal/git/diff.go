package git

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"aproximity.dev/flow/internal/compiler"
)

type pushCommit struct {
	Added    []string `json:"added"`
	Removed  []string `json:"removed"`
	Modified []string `json:"modified"`
}

// diffFromPush uses every commit in a complete push payload.
// A force push, a new branch, or a truncated commit list is not treated as complete.
func diffFromPush(before, after string, forced bool, size int, commits []pushCommit) compiler.Diff {
	diff := compiler.Diff{Base: before, Head: after, Source: "push"}
	complete := !forced && exactSHA(before) && exactSHA(after) && size > 0 && size == len(commits) && size <= 20
	if !complete {
		diff.Truncated = size > len(commits) || size > 20
		return diff
	}
	seen := map[string]struct{}{}
	for _, commit := range commits {
		for _, path := range append(append(append([]string{}, commit.Added...), commit.Removed...), commit.Modified...) {
			if path != "" {
				seen[path] = struct{}{}
			}
		}
	}
	diff.Files = make([]string, 0, len(seen))
	for path := range seen {
		diff.Files = append(diff.Files, path)
	}
	sort.Strings(diff.Files)
	diff.Known = true
	diff.Source = "push-payload"
	return diff
}

func (s *Store) compareDiff(ctx context.Context, conn connection, owner, name, before, after string) (compiler.Diff, error) {
	diff := compiler.Diff{Base: before, Head: after, Source: "compare"}
	if !exactSHA(before) || !exactSHA(after) || owner == "" || name == "" {
		return diff, ErrInvalid
	}
	if err := s.ready(); err != nil {
		return diff, err
	}
	var ciphertext []byte
	if err := s.Pool.QueryRow(ctx, `SELECT ciphertext FROM git_credentials WHERE integration_id = $1`, conn.ID).Scan(&ciphertext); err != nil {
		return diff, err
	}
	token, err := open(s.Key, ciphertext)
	if err != nil {
		return diff, err
	}
	defer clear(token)
	base, err := authorizeURL(ctx, conn.BaseURL, s.Allow)
	if err != nil {
		return diff, err
	}
	client, err := newClient(s.Allow, conn.CAPEM)
	if err != nil {
		return diff, err
	}
	var page struct {
		Files []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
		} `json:"files"`
	}
	path := comparePath(conn.Provider, owner, name, before, after)
	var errCall error
	if conn.Provider == "github" {
		errCall = callBearer(ctx, client, http.MethodGet, base, string(token), path, nil, &page)
	} else {
		errCall = call(ctx, client, http.MethodGet, base, string(token), path, nil, &page)
	}
	if errCall != nil {
		return diff, errCall
	}
	seen := map[string]struct{}{}
	for _, file := range page.Files {
		if file.Filename != "" {
			seen[file.Filename] = struct{}{}
		}
		if file.PreviousFilename != "" {
			seen[file.PreviousFilename] = struct{}{}
		}
	}
	if len(page.Files) >= 300 {
		diff.Truncated = true
		return diff, nil
	}
	diff.Files = make([]string, 0, len(seen))
	for item := range seen {
		diff.Files = append(diff.Files, item)
	}
	sort.Strings(diff.Files)
	diff.Known = true
	return diff, nil
}

func comparePath(provider, owner, name, before, after string) string {
	base := url.PathEscape(before) + "..." + url.PathEscape(after)
	if provider == "github" {
		return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/compare/" + base
	}
	return "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/compare/" + base
}

func encodeDiff(diff compiler.Diff) json.RawMessage {
	encoded, err := json.Marshal(diff)
	if err != nil {
		return nil
	}
	return encoded
}

func splitFullName(full string) (string, string) {
	owner, name, ok := strings.Cut(full, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", ""
	}
	return owner, name
}
