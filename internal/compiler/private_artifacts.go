package compiler

import (
	"path"
	"slices"
	"strings"
)

// PrivateArtifactPath rejects known state and saved plan paths. This check is not
// a general detector for credentials in arbitrary artifacts.
func PrivateArtifactPath(job Job, filename string) bool {
	lower := strings.ToLower(filename)
	if strings.HasSuffix(lower, ".tfplan") || strings.HasSuffix(lower, ".tfstate") ||
		strings.HasSuffix(lower, ".tfstate.backup") || slices.Contains(strings.Split(lower, "/"), ".terraform") {
		return true
	}
	var privatePlan func([]Step) bool
	privatePlan = func(steps []Step) bool {
		for _, step := range steps {
			switch step.Uses {
			case "tofu.plan", "tofu.destroy_plan", "terraform.plan", "terraform.destroy_plan":
				name, _ := step.With["out"].(string)
				dir, _ := step.With["directory"].(string)
				workdir := step.Workdir
				if workdir == "" {
					workdir = job.Workdir
				}
				if name != "" && path.Join(workdir, dir, name) == filename {
					return true
				}
			}
			if privatePlan(step.Children) {
				return true
			}
		}
		return false
	}
	return privatePlan(job.Steps)
}
