package features

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCatalogInvariants(t *testing.T) {
	items := Catalog()
	if len(items) == 0 {
		t.Fatal("empty catalog")
	}
	index := make(map[string]Feature, len(items))
	for _, feature := range items {
		if feature.ID == "" {
			t.Fatal("empty id")
		}
		if _, ok := index[feature.ID]; ok {
			t.Fatalf("duplicate %s", feature.ID)
		}
		index[feature.ID] = feature
		if feature.Dependencies == nil {
			t.Fatalf("%s dependencies encoded as null", feature.ID)
		}
		if feature.Enabled && feature.Status != StatusImplemented {
			t.Fatalf("%s enabled but not implemented", feature.ID)
		}
	}
	for _, feature := range items {
		inStack := map[string]struct{}{}
		var walk func(string)
		walk = func(id string) {
			if _, ok := inStack[id]; ok {
				t.Fatalf("cycle involving %s", id)
			}
			current, ok := index[id]
			if !ok {
				t.Fatalf("%s depends on unknown %s", feature.ID, id)
			}
			if feature.Enabled && !current.Enabled {
				t.Fatalf("enabled %s depends on disabled %s", feature.ID, id)
			}
			inStack[id] = struct{}{}
			for _, dep := range current.Dependencies {
				walk(dep)
			}
			delete(inStack, id)
		}
		walk(feature.ID)
	}
	if !Enabled("platform.health") {
		t.Fatal("health should be enabled")
	}
	if !Enabled("identity") || !Enabled("organizations") || !Enabled("projects") || !Enabled("configuration") || !Enabled("pipelines") || !Enabled("runners") || !Enabled("jobs") || !Enabled("logs") || !Enabled("integrations") || !Enabled("variables") || !Enabled("artifacts") {
		t.Fatal("identity scope should be enabled")
	}
	if !Enabled("schedules") || !Enabled("queue") || !Enabled("audit") {
		t.Fatal("implemented schedule, queue, and audit capabilities should be enabled")
	}
	if Enabled("analytics") || Enabled("missing") {
		t.Fatal("planned or unknown capability must stay disabled")
	}
}

func TestListHandler(t *testing.T) {
	res := httptest.NewRecorder()
	Handler{}.List(res, httptest.NewRequest(http.MethodGet, "/api/v1/features", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("status %d", res.Code)
	}
	var body List
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != len(Catalog()) {
		t.Fatalf("items %d", len(body.Items))
	}
	for _, feature := range body.Items {
		if feature.ID == "schedules" && (!feature.Enabled || feature.Status != StatusImplemented) {
			t.Fatalf("schedules gate %+v", feature)
		}
	}
}
