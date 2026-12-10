package git

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"aproximity.dev/flow/internal/compiler"
)

// Comparing the two commit trees also covers force pushes and merge commits.
// Neither a webhook commit list nor the provider's current branch tip is needed.
func (s *Store) compareDiff(ctx context.Context, conn connection, owner, name, before, after string) compiler.Diff {
	diff := compiler.Diff{Base: before, Head: after, Source: "git-trees"}
	if !exactSHA(before) || !exactSHA(after) {
		return diff
	}
	token, err := s.token(ctx, conn.ID)
	if err != nil {
		return diff
	}
	defer clear(token)
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return diff
	}
	callTree := call
	path := "/api/v1/repos/"
	if conn.Provider == "github" {
		callTree = callBearer
		path = "/repos/"
	}
	path += url.PathEscape(owner) + "/" + url.PathEscape(name) + "/git/trees/"
	load := func(commit string) (map[string]treeEntry, error) {
		return readCommitTree(conn.Provider, func(query string, dest *treePage) error {
			return callTree(ctx, client, http.MethodGet, base, string(token), path+commit+query, nil, dest)
		})
	}
	oldTree, err := load(before)
	if err != nil {
		return diff
	}
	newTree, err := load(after)
	if err != nil {
		return diff
	}
	diff.Known = true
	diff.Files = treeChanges(oldTree, newTree)
	return diff
}

type treeEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

type treePage struct {
	SHA       string      `json:"sha"`
	Truncated *bool       `json:"truncated"`
	Total     *int        `json:"total_count"`
	Entries   []treeEntry `json:"tree"`
}

// GitHub reports truncation without supporting further tree pages. Forgejo
// and Gitea report the total entry count and may mark every page truncated.
func readCommitTree(provider string, fetch func(string, *treePage) error) (map[string]treeEntry, error) {
	const maxPages = 32
	entries := make(map[string]treeEntry)
	var treeSHA string
	var total int
	for number := 1; number <= maxPages; number++ {
		query := "?recursive=true"
		if provider != "github" {
			query += "&per_page=100&page=" + strconv.Itoa(number)
		}
		var page treePage
		if err := fetch(query, &page); err != nil {
			return nil, err
		}
		if !exactSHA(page.SHA) || page.Truncated == nil {
			return nil, ErrInvalid
		}
		if number == 1 {
			treeSHA = page.SHA
			if page.Total != nil {
				total = *page.Total
			}
		}
		if page.SHA != treeSHA || (provider != "github" && (page.Total == nil || *page.Total != total)) {
			return nil, ErrInvalid
		}
		for _, entry := range page.Entries {
			if entry.Path == "" || entry.Mode == "" || !exactSHA(entry.SHA) ||
				(entry.Type != "blob" && entry.Type != "tree" && entry.Type != "commit") {
				return nil, ErrInvalid
			}
			if _, duplicate := entries[entry.Path]; duplicate {
				return nil, ErrInvalid
			}
			entries[entry.Path] = entry
		}
		if provider == "github" {
			if *page.Truncated || page.Entries == nil {
				return nil, ErrInvalid
			}
			return entries, nil
		}
		if len(entries) == total {
			return entries, nil
		}
		if len(entries) > total || len(page.Entries) == 0 || !*page.Truncated {
			return nil, ErrInvalid
		}
	}
	return nil, ErrInvalid
}

func treeChanges(before, after map[string]treeEntry) []string {
	var files []string
	for path, entry := range before {
		if entry.Type != "tree" && after[path] != entry {
			files = append(files, path)
		}
	}
	for path, entry := range after {
		if previous := before[path]; entry.Type != "tree" && (previous == (treeEntry{}) || previous.Type == "tree") {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return files
}

func encodeDiff(diff compiler.Diff) json.RawMessage {
	encoded, err := json.Marshal(diff)
	if err != nil {
		return nil
	}
	return encoded
}
