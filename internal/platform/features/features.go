// Package features is the in-memory capability catalog for this build.
// Persistent feature administration belongs to a later phase. This catalog
// is the server-side gate: a capability that is not enabled here is not available.
package features

// Status is the implementation state of a capability.
type Status string

const (
	StatusImplemented Status = "implemented"
	StatusPlanned     Status = "planned"
)

// Feature is one capability exposed to the client.
type Feature struct {
	ID           string   `json:"id"`
	Status       Status   `json:"status"`
	Enabled      bool     `json:"enabled"`
	Dependencies []string `json:"dependencies"`
}

// List is the catalog response.
type List struct {
	Items []Feature `json:"items"`
}

// Catalog returns a copy of the capabilities in this build.
func Catalog() []Feature {
	out := make([]Feature, len(catalog))
	for i, feature := range catalog {
		out[i] = feature
		if len(feature.Dependencies) == 0 {
			out[i].Dependencies = []string{}
			continue
		}
		out[i].Dependencies = append([]string(nil), feature.Dependencies...)
	}
	return out
}

// Enabled reports whether a capability may be used.
func Enabled(id string) bool {
	for _, feature := range catalog {
		if feature.ID == id {
			return feature.Enabled && feature.Status == StatusImplemented
		}
	}
	return false
}

var catalog = []Feature{
	{ID: "platform.health", Status: StatusImplemented, Enabled: true, Dependencies: []string{}},
	{ID: "platform.database", Status: StatusImplemented, Enabled: true, Dependencies: []string{"platform.health"}},
	{ID: "platform.features", Status: StatusImplemented, Enabled: true, Dependencies: []string{"platform.health"}},
	{ID: "identity", Status: StatusImplemented, Enabled: true, Dependencies: []string{"platform.database"}},
	{ID: "organizations", Status: StatusImplemented, Enabled: true, Dependencies: []string{"identity"}},
	{ID: "projects", Status: StatusImplemented, Enabled: true, Dependencies: []string{"organizations"}},
	{ID: "variables", Status: StatusImplemented, Enabled: true, Dependencies: []string{"projects"}},
	{ID: "secret.providers", Status: StatusImplemented, Enabled: true, Dependencies: []string{"variables", "organizations"}},
	{ID: "pipelines", Status: StatusImplemented, Enabled: true, Dependencies: []string{"projects"}},
	{ID: "jobs", Status: StatusImplemented, Enabled: true, Dependencies: []string{"pipelines"}},
	{ID: "logs", Status: StatusImplemented, Enabled: true, Dependencies: []string{"jobs"}},
	{ID: "runners", Status: StatusImplemented, Enabled: true, Dependencies: []string{"identity"}},
	{ID: "runner.distribution", Status: StatusImplemented, Enabled: true, Dependencies: []string{"runners"}},
	{ID: "integrations", Status: StatusImplemented, Enabled: true, Dependencies: []string{"organizations"}},
	{ID: "registries", Status: StatusPlanned, Enabled: false, Dependencies: []string{"organizations"}},
	{ID: "artifacts", Status: StatusImplemented, Enabled: true, Dependencies: []string{"jobs"}},
	{ID: "storage.private_job_data", Status: StatusImplemented, Enabled: true, Dependencies: []string{"jobs"}},
	{ID: "infrastructure.states", Status: StatusImplemented, Enabled: true, Dependencies: []string{"projects"}},
	{ID: "deployments", Status: StatusImplemented, Enabled: true, Dependencies: []string{"projects"}},
	{ID: "schedules", Status: StatusImplemented, Enabled: true, Dependencies: []string{"projects"}},
	{ID: "queue", Status: StatusImplemented, Enabled: true, Dependencies: []string{"jobs"}},
	{ID: "configuration", Status: StatusImplemented, Enabled: true, Dependencies: []string{"projects"}},
	{ID: "modules", Status: StatusImplemented, Enabled: true, Dependencies: []string{"pipelines"}},
	{ID: "audit", Status: StatusImplemented, Enabled: true, Dependencies: []string{"identity"}},
	{ID: "analytics", Status: StatusPlanned, Enabled: false, Dependencies: []string{"projects"}},
}
