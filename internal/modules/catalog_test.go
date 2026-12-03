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
