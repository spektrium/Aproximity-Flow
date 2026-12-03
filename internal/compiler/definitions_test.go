package compiler

import "testing"

func TestValidPipelinePath(t *testing.T) {
	accepted := []string{".flow.yaml", ".flow/pipeline.yaml", ".flow/pipelines/release.yaml", ".flow/pipelines/a.yaml"}
	for _, path := range accepted {
		if !ValidPipelinePath(path) {
			t.Fatalf("accepted path rejected: %s", path)
		}
	}
	rejected := []string{
		"", "flow.yaml", ".flow.yml", ".flow/pipelines/nested/release.yaml",
		".flow/pipelines/../secret.yaml", ".flow/pipelines/.yaml", "refs/heads/main",
	}
	for _, path := range rejected {
		if ValidPipelinePath(path) {
			t.Fatalf("rejected path accepted: %s", path)
		}
	}
}
