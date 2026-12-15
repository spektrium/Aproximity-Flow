package release

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"aproximity.dev/flow/internal/distribution"
)

func TestBuildListsOnlyFilesThatExist(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "aproximity-runner")
	if err := os.WriteFile(binary, []byte("runner-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, err := Build(Input{
		Version: "0.3.0", Channel: "stable", Commit: "abc", Protocol: 2,
		BaseURL: "https://artifacts.example/flow",
		Files:   []File{{Path: binary, OS: "linux", Arch: "amd64", Kind: "binary"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Artifacts) != 1 || manifest.Artifacts[0].URL != "https://artifacts.example/flow/releases/0.3.0/binaries/linux-amd64/aproximity-runner" {
		t.Fatalf("%+v", manifest.Artifacts)
	}
	if err := distribution.Sum([]byte("runner-bytes"), manifest.Artifacts[0].SHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(Input{Version: "latest", Channel: "stable", Protocol: 2, BaseURL: "https://artifacts.example/flow", Files: []File{{Path: binary, OS: "linux", Arch: "amd64", Kind: "binary"}}}); err == nil {
		t.Fatal("latest was accepted")
	}
}

func TestDeploymentBundleIsCoveredBySignatureAndChecksums(t *testing.T) {
	root := t.TempDir()
	path, err := ArtifactPath("0.3.0", "linux", "any", "deployment-server")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("deployment", "server", "aflow-server-deploy-0.3.0.tar.gz"); path != want {
		t.Fatalf("path %q, want %q", path, want)
	}
	fullPath := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("bundle payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := []File{{Path: fullPath, OS: "linux", Arch: "any", Kind: "deployment-server"}}
	m, err := Build(Input{
		Version: "0.3.0", Channel: "testing", Protocol: 2, ModuleABI: true,
		BaseURL: "https://artifacts.example/flow", Files: files, ImagePlatforms: []string{"linux/amd64"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Requirements, "Module ABI: 1-3") ||
		!slices.Contains(m.Requirements, "OCI platforms: linux/amd64") || m.Artifacts[0].Size != 14 {
		t.Fatalf("unexpected metadata: %+v", m)
	}
	sums, err := Checksums(root, files)
	if err != nil || sums != m.Artifacts[0].SHA256+"  "+filepath.ToSlash(path)+"\n" {
		t.Fatalf("checksums %q: %v", sums, err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m, err = distribution.Sign(private, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := distribution.Verify(public, m); err != nil {
		t.Fatal(err)
	}
	m.Artifacts[0].Size++
	if err := distribution.Verify(public, m); err == nil {
		t.Fatal("tampered bundle metadata was accepted")
	}
}
