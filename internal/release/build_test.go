package release

import (
	"os"
	"path/filepath"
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
