package git

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func TestReadCommitTreePagination(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for _, test := range []struct {
		name, provider string
		pages          []string
		want           int
	}{
		{
			name: "forgejo total count closes a truncated paginated result", provider: "forgejo", want: 2,
			pages: []string{
				`{"sha":"` + sha + `","truncated":true,"total_count":2,"tree":[{"path":"old","mode":"100644","type":"blob","sha":"` + sha + `"}]}`,
				`{"sha":"` + sha + `","truncated":true,"total_count":2,"tree":[{"path":"new","mode":"100644","type":"blob","sha":"` + sha + `"}]}`,
			},
		},
		{
			name: "github empty tree", provider: "github",
			pages: []string{`{"sha":"` + sha + `","truncated":false,"tree":[]}`},
		},
		{
			name: "github truncated tree", provider: "github", want: -1,
			pages: []string{`{"sha":"` + sha + `","truncated":true,"tree":[]}`},
		},
		{
			name: "missing completeness metadata", provider: "github", want: -1,
			pages: []string{`{"sha":"` + sha + `","tree":[]}`},
		},
		{
			name: "forgejo incomplete pagination", provider: "forgejo", want: -1,
			pages: []string{`{"sha":"` + sha + `","truncated":false,"total_count":2,"tree":[]}`},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			page := 0
			tree, err := readCommitTree(test.provider, func(query string, dest *treePage) error {
				if page == len(test.pages) {
					return errors.New("unexpected page")
				}
				if !slices.Contains([]string{"?recursive=true", "?recursive=true&per_page=100&page=1", "?recursive=true&per_page=100&page=2"}, query) {
					t.Fatalf("unexpected query %q", query)
				}
				raw := test.pages[page]
				page++
				return json.Unmarshal([]byte(raw), dest)
			})
			if test.want < 0 {
				if err == nil || tree != nil {
					t.Fatalf("incomplete tree accepted: %v, %v", tree, err)
				}
			} else if err != nil || len(tree) != test.want || page != len(test.pages) {
				t.Fatalf("tree = %v, err = %v, pages = %d", tree, err, page)
			}
		})
	}
}

func TestTreeChangesIncludesBothSidesOfRenameAndModeChanges(t *testing.T) {
	before := map[string]treeEntry{
		"apps":          {Type: "tree", SHA: "tree-before"},
		"apps/old":      {Type: "blob", SHA: "content"},
		"apps/removed":  {Type: "blob", SHA: "removed"},
		"apps/tool":     {Type: "blob", SHA: "tool", Mode: "100644"},
		"apps/constant": {Type: "blob", SHA: "constant"},
	}
	after := map[string]treeEntry{
		"apps":          {Type: "tree", SHA: "tree-after"},
		"apps/new":      {Type: "blob", SHA: "content"},
		"apps/tool":     {Type: "blob", SHA: "tool", Mode: "100755"},
		"apps/constant": {Type: "blob", SHA: "constant"},
	}
	want := []string{"apps/new", "apps/old", "apps/removed", "apps/tool"}
	if got := treeChanges(before, after); !slices.Equal(got, want) {
		t.Fatalf("changes = %v, want %v", got, want)
	}
}
