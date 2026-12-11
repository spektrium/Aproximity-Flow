package modules

import (
	"strings"
	"testing"
)

func TestInventorySummaryOmitsHostVariables(t *testing.T) {
	raw := []byte(`{
		"_meta": {"hostvars": {"app.example": {"ansible_password": "secret-value"}}},
		"all": {"hosts": ["app.example"], "vars": {"ansible_password": "secret-value"}},
		"app": {"hosts": ["app.example"]}
	}`)
	summary, hosts, err := inventorySummary(raw)
	if err != nil {
		t.Fatal(err)
	}
	if hosts != 2 || strings.Contains(summary, "secret-value") || strings.Contains(summary, "app.example") {
		t.Fatalf("summary leaked inventory data: %d %q", hosts, summary)
	}
	if !strings.Contains(summary, "all: 1") || !strings.Contains(summary, "app: 1") {
		t.Fatalf("summary %q", summary)
	}
}

func TestRequirePlayHosts(t *testing.T) {
	mixed := []byte("\n  play #1 (web): web\n    hosts (1):\n      app\n\n  play #2 (db): db\n    hosts (0):\n")
	if err := requirePlayHosts(mixed, ""); err != nil {
		t.Fatal(err)
	}
	if err := requirePlayHosts(mixed, "any"); err != nil {
		t.Fatal(err)
	}
	err := requirePlayHosts(mixed, "all")
	if err == nil || !strings.Contains(err.Error(), "play with no matching hosts") {
		t.Fatalf("strict mode: %v", err)
	}
	none := []byte("\n    hosts (0):\n")
	if err := requirePlayHosts(none, "any"); err == nil {
		t.Fatal("empty playbook was accepted")
	}
	if err := requirePlayHosts(mixed, "maybe"); err == nil {
		t.Fatal("unknown mode was accepted")
	}
}
