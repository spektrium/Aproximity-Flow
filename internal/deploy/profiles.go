package deploy

// Profile is an administrative network policy. A pipeline file may request a
// name. It does not grant the profile to itself.
type Profile struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Enforcement string `json:"enforcement"`
	// Enforced is true only when this server and runner actually apply the control.
	Enforced bool `json:"enforced"`
	// UntrustedPR is true when an untrusted pull request may request the profile.
	// Protected secrets are never issued because of a profile.
	UntrustedPR bool `json:"untrusted_pull_request"`
	// Enabled is the organization grant. It is separate from Enforced.
	Enabled bool `json:"enabled"`
}

// Profiles are the built-in set. Restricted is visible and not enforced.
func Profiles() []Profile {
	return []Profile{
		{Name: "isolated", Description: "Job and service containers share one Docker network with external routing disabled.", Enforcement: "docker-internal-network", Enforced: true, UntrustedPR: true},
		{Name: "services-only", Description: "The attempt network is internal. The job can resolve service names and cannot route outside that network.", Enforcement: "docker-internal-network", Enforced: true, UntrustedPR: true},
		{Name: "restricted", Description: "An allowlist was requested. This build does not install an egress proxy or firewall, so the profile is not enforced.", Enforcement: "not-enforced", Enforced: false, UntrustedPR: false},
		{Name: "standard", Description: "The runner's existing network policy applies. That is bridge when the runner allows it, and none when it does not.", Enforcement: "runner-policy", Enforced: true, UntrustedPR: false},
		{Name: "internal", Description: "Same Docker internal network as isolated. The runner-to-server connection stays on the host network.", Enforcement: "docker-internal-network", Enforced: true, UntrustedPR: true},
		{Name: "deployment", Description: "A protected deployment may use the runner policy. The profile is not an isolation boundary.", Enforcement: "runner-policy", Enforced: true, UntrustedPR: false},
	}
}

func ProfileByName(name string) (Profile, bool) {
	for _, profile := range Profiles() {
		if profile.Name == name {
			return profile, true
		}
	}
	return Profile{}, false
}

// DefaultEnabled reports the profiles a project may request before an administrator changes the grant.
func DefaultEnabled(name string) bool {
	switch name {
	case "isolated", "services-only", "internal", "standard", "deployment":
		return true
	default:
		return false
	}
}

// NetworkMode is what the runner applies. An empty mode leaves the runner policy unchanged.
func NetworkMode(name string) string {
	switch name {
	case "isolated", "services-only", "internal":
		return "internal"
	case "standard", "deployment":
		return "standard"
	default:
		return ""
	}
}
