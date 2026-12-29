package git

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestCatalogPagination(t *testing.T) {
	for _, provider := range []string{"github", "forgejo", "gitea"} {
		for _, count := range []int{999, 1000, 1001, -1, -2} {
			t.Run(fmt.Sprintf("%s/%d", provider, count), func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					q := r.URL.Query()
					page, _ := strconv.Atoi(q.Get("page"))
					limit, _ := strconv.Atoi(q.Get("limit") + q.Get("per_page"))
					if limit == 0 || page < 1 {
						w.WriteHeader(400)
						return
					}
					if count == -2 && page > 1 {
						w.WriteHeader(500)
						return
					}
					batch := []map[string]any{}
					for i := 0; i < limit; i++ {
						id := (page-1)*limit + i + 1
						if count < 0 {
							id = i + 1
						} else if id > count {
							break
						}
						batch = append(batch, map[string]any{"id": id, "name": "repo", "owner": map[string]string{"login": "owner"}, "clone_url": "https://example.org/repo.git", "login": strconv.Itoa(id)})
					}
					_ = json.NewEncoder(w).Encode(batch)
				}))
				defer server.Close()
				base, _ := url.Parse(server.URL)
				repos, err := listProviderRepos(t.Context(), server.Client(), provider, base, "")
				if count < 0 && err == nil || count > 0 && (err != nil || len(repos) != count) {
					t.Errorf("repos: %d, %v", len(repos), err)
				}
				orgs, err := listProviderOrgs(t.Context(), server.Client(), provider, base, "")
				if count < 0 && err == nil || count > 0 && (err != nil || len(orgs) != count) {
					t.Errorf("orgs: %d, %v", len(orgs), err)
				}
			})
		}
	}
}
