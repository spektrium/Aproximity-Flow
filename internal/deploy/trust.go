package deploy

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/url"
	"strings"
)

// Trust is the administrator's bundle. Proxy credentials are rejected so they
// cannot be copied into a job log. TLS verification is not disabled.
type Trust struct {
	CA            string `json:"ca_pem"`
	HTTPProxy     string `json:"http_proxy"`
	HTTPSProxy    string `json:"https_proxy"`
	NoProxy       string `json:"no_proxy"`
	RegistryCA    string `json:"registry_ca_pem"`
	GitCA         string `json:"git_ca_pem"`
	JobCA         string `json:"job_ca_pem"`
	SSHKnownHosts string `json:"ssh_known_hosts"`
	PrivateDNS    string `json:"private_dns"`
}

// ValidateTrust checks the shapes the server is willing to store.
func ValidateTrust(in Trust) error {
	for _, pemText := range []string{in.CA, in.RegistryCA, in.GitCA, in.JobCA} {
		if err := validatePEM(pemText); err != nil {
			return err
		}
	}
	for _, proxy := range []string{in.HTTPProxy, in.HTTPSProxy} {
		if err := validateProxy(proxy); err != nil {
			return err
		}
	}
	if in.NoProxy != "" && len(in.NoProxy) > 1024 {
		return errInvalid
	}
	if in.PrivateDNS != "" && net.ParseIP(in.PrivateDNS) == nil {
		return errInvalid
	}
	if len(in.SSHKnownHosts) > 64<<10 {
		return errInvalid
	}
	return nil
}

func validatePEM(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if len(text) > 64<<10 {
		return errInvalid
	}
	rest := []byte(text)
	found := false
	for len(rest) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			if !found {
				return errInvalid
			}
			break
		}
		if block.Type != "CERTIFICATE" {
			return errInvalid
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return errInvalid
		}
		found = true
	}
	if !found {
		return errInvalid
	}
	return nil
}

func validateProxy(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return errInvalid
	}
	if parsed.User != nil {
		return errInvalid
	}
	switch parsed.Scheme {
	case "http", "https":
	default:
		return errInvalid
	}
	return nil
}
