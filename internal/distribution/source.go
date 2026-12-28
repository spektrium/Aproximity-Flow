package distribution

import (
	"crypto/ed25519"
	"strings"
)

const (
	SourceCustom = "custom"
	SourceGitHub = "github"
	SourceManual = "manual"

	TrustSigned          = "signed"
	TrustPublicChecksum  = "public_checksum"
	TrustNone            = "none"
	PolicyPublicEnabled  = "public_enabled"
	PolicyPublicDisabled = "public_disabled"
	PolicyCustom         = "custom"
)

// CustomConfigured reports whether an administrator pointed this instance at a
// private artifact source. A signing key without URLs is still custom intent.
func (s *Service) CustomConfigured(resolved Resolved) bool {
	if len(s.PublicKey) == ed25519.PublicKeySize {
		return true
	}
	return resolved.customIntent()
}

func (r Resolved) customIntent() bool {
	if r.DistributionURL.Value != "" || r.APTURL.Value != "" || r.Image.Value != "" || r.Registry.Value != "" || r.Token != "" {
		return true
	}
	if r.ManifestURL.Value != "" && r.ManifestURL.Source != "derived" {
		return true
	}
	return false
}

func publicCatalogValue(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "false", "0", "disabled", "manual":
		return "off"
	case "on", "true", "1", "enabled", "":
		return "on"
	default:
		return "on"
	}
}
