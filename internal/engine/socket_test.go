package engine

import "testing"

func TestSocketRequiresAnAdminCapability(t *testing.T) {
	cases := []struct {
		name    string
		job     bool
		runner  bool
		tags    []string
		trigger string
		ref     string
		want    bool
	}{
		{name: "trusted protected branch", job: true, runner: true, tags: []string{"linux", trustedDockerTag}, trigger: "manual", ref: "refs/heads/main", want: true},
		{name: "yaml tag is not a capability", job: true, runner: true, tags: []string{"linux", dockerSocketTag}, trigger: "manual", ref: "refs/heads/main"},
		{name: "unprotected job", job: false, runner: true, tags: []string{trustedDockerTag}, trigger: "manual", ref: "refs/heads/main"},
		{name: "unprotected runner", job: true, runner: false, tags: []string{trustedDockerTag}, trigger: "manual", ref: "refs/heads/main"},
		{name: "pull request trigger", job: true, runner: true, tags: []string{trustedDockerTag}, trigger: "pull_request", ref: "refs/heads/main"},
		{name: "pull ref", job: true, runner: true, tags: []string{trustedDockerTag}, trigger: "manual", ref: "refs/pull/4/head"},
		{name: "schedule on protected ref", job: true, runner: true, tags: []string{trustedDockerTag}, trigger: "schedule", ref: "", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := socketAllowed(tc.job, tc.runner, tc.tags, tc.trigger, tc.ref); got != tc.want {
				t.Fatalf("allowed %v", got)
			}
		})
	}
}
