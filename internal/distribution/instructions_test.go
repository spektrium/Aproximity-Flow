package distribution

import (
	"strings"
	"testing"
	"time"
)

func verifiedView() View {
	manifest := Manifest{
		SchemaVersion: SchemaVersion, Version: "0.3.0", Channel: "stable", ReleasedAt: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		ProtocolVersion: 2, ServerVersions: []string{"*"},
		Artifacts: []Artifact{
			{OS: "linux", Arch: "amd64", Kind: "binary", URL: "https://artifacts.example/flow/releases/0.3.0/binaries/linux-amd64/aproximity-runner", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Size: 10},
			{OS: "linux", Arch: "amd64", Kind: "deb", URL: "https://artifacts.example/flow/releases/0.3.0/deb/aproximity-runner_0.3.0_amd64.deb", SHA256: "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789", Size: 20},
		},
		Images: []Image{{Reference: "registry.example/flow/runner:0.3.0", Digest: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}},
	}
	return View{Available: true, Manifest: &manifest, Channel: "stable"}
}

func TestInstructionsUseTheVerifiedReleaseAndNoSecrets(t *testing.T) {
	resolved := Resolved{
		Channel:         Field{Value: "stable"},
		Image:           Field{Value: "registry.example/flow/runner:0.3.0"},
		APTURL:          Field{Value: "https://artifacts.example/artifactory/debian-local"},
		APTDistribution: Field{Value: "bookworm"},
		APTComponent:    Field{Value: "main"},
		APTKeyURL:       Field{Value: "https://artifacts.example/artifactory/debian-local/aproximity-flow.asc"},
		APTFingerprint:  Field{Value: "0123456789ABCDEF0123456789ABCDEF01234567"},
		APTPackage:      Field{Value: "aproximity-runner"},
	}
	doc := (&Service{}).Instructions(resolved, verifiedView(), "amd64")
	if !doc.Verified || doc.Version != "0.3.0" || !doc.Methods["apt"].Available || !doc.Methods["deb"].Available || !doc.Methods["compose"].Available || !doc.Methods["binary"].Available {
		t.Fatalf("%+v", doc.Methods)
	}
	joined := doc.Methods["apt"].Text + doc.Methods["deb"].Text + doc.Methods["compose"].Compose + doc.Methods["binary"].Text + doc.Methods["compose"].Env
	for _, forbidden := range []string{"trusted=yes", "apt-key", "enrollment", "BEGIN PRIVATE", "password-stdin"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("instructions contain %s", forbidden)
		}
	}
	if !strings.Contains(doc.Methods["apt"].Text, "signed-by=") || !strings.Contains(doc.Methods["apt"].Text, "0123456789ABCDEF0123456789ABCDEF01234567") {
		t.Fatal(doc.Methods["apt"].Text)
	}
	if !strings.Contains(doc.Methods["apt"].Text, "set -eu") {
		t.Fatal("apt instructions are not fail-closed")
	}
	if strings.Contains(doc.Methods["compose"].Compose, "build:") || !strings.Contains(doc.Methods["compose"].Compose, "@sha256:") {
		t.Fatal(doc.Methods["compose"].Compose)
	}
	if doc.Methods["deb"].Available && !strings.Contains(doc.Methods["deb"].Text, "abcdef0123456789") {
		t.Fatal("deb checksum missing")
	}
}

func TestInstructionsStayEmptyWithoutAVerifiedRelease(t *testing.T) {
	doc := (&Service{}).Instructions(Resolved{}, View{Detail: "distribution_unavailable"}, "amd64")
	for name, method := range doc.Methods {
		if method.Available || method.Text != "" || method.Compose != "" {
			t.Fatalf("%s published text without a release: %+v", name, method)
		}
	}
	if doc.Methods["apt"].Reason != "distribution_unavailable" {
		t.Fatalf("reason %s", doc.Methods["apt"].Reason)
	}
}

func TestTestingChannelIsAccepted(t *testing.T) {
	if !ValidChannel("testing") || !ValidChannel("beta") || ValidChannel("latest") {
		t.Fatal("channel policy")
	}
	manifest := Manifest{SchemaVersion: SchemaVersion, Version: "0.3.0", Channel: "testing", ReleasedAt: time.Now().UTC(), ProtocolVersion: 2, ServerVersions: []string{"*"}, Artifacts: []Artifact{{OS: "linux", Arch: "amd64", Kind: "binary", URL: "https://artifacts.example/runner", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Size: 1}}}
	if err := manifest.Valid(); err != nil {
		t.Fatal(err)
	}
}
