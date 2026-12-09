package modules

import "testing"

func TestBuiltinCatalogIsPinned(t *testing.T) {
	items := Builtin()
	if len(items) < 40 {
		t.Fatalf("catalog %d", len(items))
	}
	seen := map[string]struct{}{}
	for _, item := range items {
		if item.Version != Version {
			t.Fatalf("%s version %s", item.ID(), item.Version)
		}
		if _, ok := seen[item.ID()]; ok {
			t.Fatalf("duplicate %s", item.ID())
		}
		seen[item.ID()] = struct{}{}
		if item.Pin() == "" {
			t.Fatal(item.ID())
		}
	}
	for _, id := range []string{"ssh.session", "ssh.exec", "docker.build", "compose.up", "ansible.playbook", "tofu.plan", "tofu.apply", "terraform.apply", "fs.mkdir", "http.request", "git.push", "artifact.upload"} {
		if _, ok := Find(id); !ok {
			t.Fatalf("missing %s", id)
		}
	}
}

func TestDockerBuildRejectsEmptyTags(t *testing.T) {
	module, ok := Find("docker.build")
	if !ok {
		t.Fatal("docker.build missing")
	}
	err := Check(module, map[string]any{"tags": []any{}})
	invalid, ok := err.(*Error)
	if !ok || invalid.Field != "tags" || invalid.Code != "required" {
		t.Fatalf("unexpected validation result %v", err)
	}
}

func TestGalaxyCollectionRequiresServerIDForPrivateToken(t *testing.T) {
	module, ok := Find("ansible.collection_install")
	if !ok {
		t.Fatal("ansible.collection_install missing")
	}
	inputs := map[string]any{"token": map[string]any{"$secret": "GALAXY_TOKEN"}}
	err := Check(module, inputs)
	invalid, ok := err.(*Error)
	if !ok || invalid.Field != "server_id" || invalid.Code != "required" {
		t.Fatalf("unexpected validation result %v", err)
	}
	inputs["server_id"] = "internal"
	if err := Check(module, inputs); err != nil {
		t.Fatal(err)
	}
}
