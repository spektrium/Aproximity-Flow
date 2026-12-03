package distribution

import (
	"fmt"
	"strings"
)

// Method is one installation procedure generated from instance settings.
// Text is omitted when the method is not backed by a verified release.
type Method struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Text      string `json:"text,omitempty"`
	Compose   string `json:"compose,omitempty"`
	Env       string `json:"env_example,omitempty"`
}

// Instructions is the installation text for one architecture.
type Instructions struct {
	Arch     string            `json:"arch"`
	Version  string            `json:"version,omitempty"`
	Channel  string            `json:"channel,omitempty"`
	Verified bool              `json:"verified"`
	Detail   string            `json:"detail,omitempty"`
	Methods  map[string]Method `json:"methods"`
}

// Instructions builds installation text from the verified catalog.
// It does not embed enrollment tokens or repository passwords.
func (s *Service) Instructions(resolved Resolved, view View, arch string) Instructions {
	if arch != "amd64" && arch != "arm64" {
		arch = ""
	}
	out := Instructions{
		Arch: arch, Channel: resolved.Channel.Value, Verified: view.Available, Detail: view.Detail,
		Methods: map[string]Method{},
	}
	if view.Manifest != nil {
		out.Version = view.Manifest.Version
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
	text := fmt.Sprintf(`# Debian or Ubuntu. Docker is a prerequisite for job execution and is not installed by this package.
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL '%s' -o /tmp/aproximity-flow.asc
# Compare the fingerprint below with the key before trusting it.
# Expected fingerprint: %s
gpg --show-keys --with-fingerprint /tmp/aproximity-flow.asc
sudo install -m 0644 /tmp/aproximity-flow.asc /etc/apt/keyrings/aproximity-flow.asc
echo 'deb [signed-by=/etc/apt/keyrings/aproximity-flow.asc] %s %s %s' | sudo tee /etc/apt/sources.list.d/aproximity-flow.list
sudo apt-get update
sudo apt-get install '%s=%s'
# A private repository keeps the read-only credential in /etc/apt/auth.conf.d/aproximity-flow.conf mode 0600.
# Do not put the password in the repository URL.
# machine %s
# login READ_ONLY_USER
# password READ_ONLY_PASSWORD
# Register with the command from the runner wizard. The token is read from stdin.
sudo systemctl enable --now aproximity-runner
systemctl status aproximity-runner --no-pager
sudo apt-get install --only-upgrade '%s'
`, resolved.APTKeyURL.Value, resolved.APTFingerprint.Value, resolved.APTURL.Value, resolved.APTDistribution.Value, component, pkg, version, aptHost(resolved.APTURL.Value), pkg)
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
# Then:
sudo apt-get install ./aproximity-runner.deb
# Register with the command from the runner wizard before enabling the service.
sudo systemctl enable --now aproximity-runner
`, artifact.SHA256)
	return Method{Available: true, Text: text}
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
sudo install -d -o aflow -m 0700 /etc/aflow /var/lib/aflow
# Create the aflow account if it does not exist, then register with the wizard command.
# Do not start the service until /etc/aflow/runner.json exists.
sudo /usr/local/bin/aproximity-runner service install
sudo systemctl enable --now aproximity-runner
`, artifact.SHA256)
	return Method{Available: true, Text: text}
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
	compose := fmt.Sprintf(`services:
  runner:
    image: %s
    command: ["run", "--config", "/etc/aflow/runner.json", "--data-dir", "/var/lib/aflow/state"]
    restart: "on-failure:5"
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
	env := "AFLOW_DOCKER_GID=\nAFLOW_RUNNER_SERVER=\n"
	text := "Save compose.yaml and .env. The image is pinned by digest. Register into the runner-config volume before starting the service. Do not put an enrollment token in the Compose file.\n"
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
