package distribution

import (
	"fmt"
	"strings"
)

// Method is one installation procedure generated from instance settings.
// Text is omitted when the method is not backed by a verified release.
type Method struct {
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
	Text       string `json:"text,omitempty"`
	Compose    string `json:"compose,omitempty"`
	Env        string `json:"env_example,omitempty"`
	Download   string `json:"download_url,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	NeedsGrant bool   `json:"needs_grant,omitempty"`
}

// Instructions is the installation text for one architecture.
type Instructions struct {
	Arch               string            `json:"arch"`
	Version            string            `json:"version,omitempty"`
	Channel            string            `json:"channel,omitempty"`
	Verified           bool              `json:"verified"`
	Detail             string            `json:"detail,omitempty"`
	Source             string            `json:"source,omitempty"`
	Policy             string            `json:"policy,omitempty"`
	Trust              string            `json:"trust,omitempty"`
	ServerVersion      string            `json:"server_version,omitempty"`
	Protocol           int               `json:"protocol,omitempty"`
	ReleaseURL         string            `json:"release_url,omitempty"`
	CompatibleVersions []string          `json:"compatible_versions,omitempty"`
	Methods            map[string]Method `json:"methods"`
}

// Instructions builds installation text from the verified catalog.
// It does not embed enrollment tokens or repository passwords.
func (s *Service) Instructions(resolved Resolved, view View, arch string) Instructions {
	if arch != "amd64" && arch != "arm64" {
		arch = ""
	}
	out := Instructions{
		Arch: arch, Channel: view.Channel, Verified: view.Available, Detail: view.Detail,
		Source: view.Source, Policy: view.Policy, Trust: view.Trust, ServerVersion: s.ServerVersion,
		Protocol: s.Protocol, CompatibleVersions: view.CompatibleVersions,
		Methods: map[string]Method{},
	}
	if out.Channel == "" {
		out.Channel = resolved.Channel.Value
	}
	if view.Manifest != nil {
		out.Version = view.Manifest.Version
	}
	if view.Public != nil {
		out.Version = view.Public.Version
		out.ReleaseURL = officialReleaseURL(view.Public.Version)
	}
	if view.Source == SourceGitHub {
		out.Methods["apt"] = Method{Reason: "github_no_apt"}
		out.Methods["deb"] = publicDebMethod(view, arch)
		out.Methods["compose"] = publicComposeMethod(view)
		out.Methods["binary"] = publicBinaryMethod(view, arch)
		return out
	}
	out.Methods["apt"] = aptMethod(resolved, view)
	out.Methods["deb"] = debMethod(view, arch)
	out.Methods["compose"] = composeMethod(resolved, view)
	out.Methods["binary"] = binaryMethod(view, arch)
	return out
}

func aptMethod(resolved Resolved, view View) Method {
	if !view.Available || view.Manifest == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	if resolved.APTURL.Value == "" || resolved.APTDistribution.Value == "" || resolved.APTKeyURL.Value == "" || resolved.APTFingerprint.Value == "" {
		return Method{Reason: "not_configured"}
	}
	if !safeShellToken(resolved.APTURL.Value) || !safeShellToken(resolved.APTDistribution.Value) || !safeShellToken(resolved.APTComponent.Value) || !safeShellToken(resolved.APTPackage.Value) || !safeShellToken(resolved.APTKeyURL.Value) || strings.Contains(resolved.APTFingerprint.Value, "'") {
		return Method{Reason: "not_configured"}
	}
	component := resolved.APTComponent.Value
	if component == "" {
		component = "main"
	}
	pkg := resolved.APTPackage.Value
	if pkg == "" {
		pkg = "aproximity-runner"
	}
	version := debianVersion(view.Manifest.Version)
	if version == "" {
		return Method{Reason: "incompatible"}
	}
	text := failClosed(
		"sudo install -d -m 0755 /etc/apt/keyrings",
		fmt.Sprintf("curl -fsSL '%s' -o /tmp/aproximity-flow.asc", resolved.APTKeyURL.Value),
		"gpg --show-keys --with-fingerprint /tmp/aproximity-flow.asc",
		"sudo install -m 0644 /tmp/aproximity-flow.asc /etc/apt/keyrings/aproximity-flow.asc",
		fmt.Sprintf("echo 'deb [signed-by=/etc/apt/keyrings/aproximity-flow.asc] %s %s %s' | sudo tee /etc/apt/sources.list.d/aproximity-flow.list", resolved.APTURL.Value, resolved.APTDistribution.Value, component),
		"sudo apt-get update",
		fmt.Sprintf("sudo apt-get install '%s=%s'", pkg, version),
	)
	text += fmt.Sprintf(`# Expected fingerprint: %s
# Compare the fingerprint with the published key before trusting it.
# A private repository keeps the read-only credential in /etc/apt/auth.conf.d/aproximity-flow.conf mode 0600.
# Do not put the password in the repository URL.
# After installation run sudo aproximity-runner for interactive setup,
# or use aproximity-runner enroll --token-stdin.
# Then: sudo systemctl enable --now aproximity-runner
`, resolved.APTFingerprint.Value)
	return Method{Available: true, Text: text}
}

func debMethod(view View, arch string) Method {
	if arch == "" {
		return Method{Reason: "unsupported_arch"}
	}
	if !view.Available || view.Manifest == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	artifact, err := view.Manifest.Of("linux", arch, "deb")
	if err != nil {
		return Method{Reason: "missing_artifact"}
	}
	text := fmt.Sprintf(`# Download the package with the generated command. It uses a short-lived Flow grant, not the artifact repository credential.
# Expected SHA-256: %s
# Then register with sudo aproximity-runner or enroll --token-stdin.
# After registration: sudo systemctl enable --now aproximity-runner
`, artifact.SHA256)
	return Method{Available: true, Text: text, SHA256: artifact.SHA256, NeedsGrant: true}
}

func binaryMethod(view View, arch string) Method {
	if arch == "" {
		return Method{Reason: "unsupported_arch"}
	}
	if !view.Available || view.Manifest == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	artifact, err := view.Manifest.Binary("linux", arch)
	if err != nil {
		return Method{Reason: "missing_artifact"}
	}
	text := fmt.Sprintf(`# Download the binary with the generated command and check this SHA-256 before installing it.
# %s
sudo install -m 0755 aproximity-runner /usr/local/bin/aproximity-runner
# Create the aflow account if the package did not, then register.
# Do not start the service until /etc/aflow/runner.json exists.
sudo /usr/local/bin/aproximity-runner service install
sudo systemctl enable --now aproximity-runner
`, artifact.SHA256)
	return Method{Available: true, Text: text, SHA256: artifact.SHA256, NeedsGrant: true}
}

func composeMethod(resolved Resolved, view View) Method {
	if !view.Available || view.Manifest == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	configured := stripTag(resolved.Image.Value)
	if configured == "" {
		return Method{Reason: "not_configured"}
	}
	ref := ""
	for _, image := range view.Manifest.Images {
		if image.Reference == "" || !strings.HasPrefix(image.Digest, "sha256:") || strings.Contains(image.Reference, "@") {
			continue
		}
		if stripTag(image.Reference) == configured || image.Reference == resolved.Image.Value {
			ref = image.Reference + "@" + image.Digest
			break
		}
	}
	if ref == "" || !safeShellToken(ref) {
		return Method{Reason: "missing_artifact"}
	}
	return composeText(ref)
}

func publicDebMethod(view View, arch string) Method {
	if arch == "" {
		return Method{Reason: "unsupported_arch"}
	}
	if !view.Available || view.Public == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	name := runnerDebName(view.Public.Version, arch)
	sha := view.Public.Artifacts[name]
	command, err := publicDebCommand(view.Public.Version, arch, sha)
	if err != nil {
		return Method{Reason: "missing_artifact"}
	}
	text := command + `# Register after the package is installed. Do not start the service before /etc/aflow/runner.json exists.
# Interactive: sudo aproximity-runner
# Automated: printf '%s' "$TOKEN" | sudo aproximity-runner register --token-stdin --server SERVER --config /etc/aflow/runner.json --data-dir /var/lib/aflow
# After registration:
# sudo systemctl enable --now aproximity-runner
# systemctl status aproximity-runner --no-pager
# sudo aproximity-runner doctor --config /etc/aflow/runner.json --data-dir /var/lib/aflow
# journalctl -u aproximity-runner -e
`
	return Method{Available: true, Text: text, Download: officialDownloadURL(view.Public.Version, name), SHA256: sha}
}

func publicBinaryMethod(view View, arch string) Method {
	if arch == "" {
		return Method{Reason: "unsupported_arch"}
	}
	if !view.Available || view.Public == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	name := runnerArchiveName(view.Public.Version, arch)
	sha := view.Public.Artifacts[name]
	if !validPublicVersion(view.Public.Version) || !checksumOK(sha) {
		return Method{Reason: "missing_artifact"}
	}
	archive := runnerArchiveName(view.Public.Version, arch)
	url := officialDownloadURL(view.Public.Version, archive)
	if !safeShellToken(url) || !safeShellToken(archive) {
		return Method{Reason: "missing_artifact"}
	}
	text := failClosed(
		fmt.Sprintf("curl -fsSL -o %s '%s'", archive, url),
		fmt.Sprintf("echo '%s  %s' | sha256sum -c -", sha, archive),
		fmt.Sprintf("tar -tzf %s | grep -qx aproximity-runner", archive),
		fmt.Sprintf("tar -xzf %s --no-same-owner aproximity-runner", archive),
		"test -f aproximity-runner && test ! -L aproximity-runner",
		"chmod 0755 aproximity-runner",
		"sudo install -m 0755 aproximity-runner /usr/local/bin/aproximity-runner",
		"sudo /usr/local/bin/aproximity-runner service install",
	) + `# The archive contains aproximity-runner, LICENSE and THIRD_PARTY_NOTICES.md.
# service install creates the aflow account and directories if they are missing. It does not replace an existing identity.
# Register with the wizard command. Do not start the service until /etc/aflow/runner.json exists.
# After registration: sudo systemctl enable --now aproximity-runner
`
	return Method{Available: true, Text: text, Download: url, SHA256: sha}
}

func publicComposeMethod(view View) Method {
	if !view.Available || view.Public == nil {
		return Method{Reason: unverifiedReason(view)}
	}
	image := "ghcr.io/spektrium/aproximity-flow/runner:" + view.Public.Version
	digest := view.Public.Images[image]
	if !publicDigest.MatchString(digest) {
		return Method{Reason: "missing_artifact"}
	}
	ref := image + "@" + digest
	composeURL := officialDownloadURL(view.Public.Version, "compose.runner.yml")
	sha := view.Public.Artifacts["compose.runner.yml"]
	if !checksumOK(sha) || !safeShellToken(ref) || !safeShellToken(composeURL) {
		return Method{Reason: "missing_artifact"}
	}
	text := failClosed(
		fmt.Sprintf("curl -fsSL -o compose.runner.yml '%s'", composeURL),
		fmt.Sprintf("echo '%s  compose.runner.yml' | sha256sum -c -", sha),
	) + `# Save .env with the pinned image. Do not use latest. Do not put an enrollment token in Compose or .env.
# The Docker socket gives this runner host-level control. It is not mounted into job containers.
# Set AFLOW_RUNNER_IMAGE to the digest below and AFLOW_RUNNER_SERVER to this Flow URL.
read -rsp 'Enrollment token ' TOKEN
printf '%s' "$TOKEN" | docker compose -f compose.runner.yml run --rm -T runner register --server "$AFLOW_RUNNER_SERVER" --token-stdin --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
unset TOKEN
docker compose -f compose.runner.yml up -d
docker compose -f compose.runner.yml logs --tail=100
`
	return Method{
		Available: true, Text: text, Download: composeURL, SHA256: sha,
		Env: "AFLOW_RUNNER_IMAGE=" + ref + "\nAFLOW_RUNNER_SERVER=\n",
	}
}

func composeText(ref string) Method {
	compose := fmt.Sprintf(`services:
  runner:
    image: %s
    restart: unless-stopped
    stop_grace_period: 75s
    group_add:
      - "${AFLOW_DOCKER_GID}"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - runner-state:/var/lib/aflow
      - runner-config:/etc/aflow
volumes:
  runner-state:
  runner-config:
`, ref)
	env := "AFLOW_DOCKER_GID=\nAFLOW_RUNNER_SERVER=\nAFLOW_RUNNER_IMAGE=" + ref + "\n"
	text := `Save compose.runner.yml and .env. The image is pinned by digest. The Docker socket gives this runner host-level control; it is not mounted into job containers.
Set AFLOW_DOCKER_GID to the host docker group id. Register into the runner-config volume before starting the service. Do not put an enrollment token in the Compose file.
read -rsp 'Enrollment token ' TOKEN
printf '%s' "$TOKEN" | docker compose -f compose.runner.yml run --rm -T runner register --server "$AFLOW_RUNNER_SERVER" --token-stdin --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
unset TOKEN
docker compose -f compose.runner.yml up -d
docker compose -f compose.runner.yml logs --tail=100
`
	return Method{Available: true, Text: text, Compose: compose, Env: env}
}

func unverifiedReason(view View) string {
	if view.Detail != "" {
		return view.Detail
	}
	return "unverified"
}

func aptHost(raw string) string {
	parsed, err := parseDistribution(raw, true)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func stripTag(image string) string {
	slash := strings.LastIndex(image, "/")
	colon := strings.LastIndex(image, ":")
	if colon > slash {
		return image[:colon]
	}
	return image
}

func debianVersion(version string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" || version == "dev" || version == "latest" {
		return ""
	}
	for _, r := range version {
		if !(r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '.' || r == '+' || r == '-' || r == '~') {
			return ""
		}
	}
	if version[0] < '0' || version[0] > '9' {
		return ""
	}
	return version
}
