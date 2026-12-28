package distribution

import (
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
)

var (
	packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]{1,40}$`)
	aptName     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,40}$`)
)

func validateUpdate(update Update, resolved Resolved) error {
	allowHTTP := resolved.Insecure
	if update.Insecure != nil {
		allowHTTP = *update.Insecure
	}
	distributionURL := resolved.DistributionURL.Value
	if update.DistributionURL != nil {
		distributionURL = strings.TrimSpace(*update.DistributionURL)
	}
	manifestURL := resolved.ManifestURL.Value
	if update.ManifestURL != nil {
		manifestURL = strings.TrimSpace(*update.ManifestURL)
	}
	if distributionURL != "" {
		if officialPublicDistributionURL(distributionURL) {
			return ErrInvalid
		}
		if _, err := parseDistribution(distributionURL, allowHTTP); err != nil {
			return ErrInvalid
		}
	}
	if manifestURL != "" {
		if distributionURL == "" {
			return ErrInvalid
		}
		if err := Allow(distributionURL, manifestURL, allowHTTP); err != nil {
			return ErrInvalid
		}
	}
	aptURL := resolved.APTURL.Value
	if update.APTURL != nil {
		aptURL = strings.TrimSpace(*update.APTURL)
	}
	if aptURL != "" {
		if _, err := parseDistribution(aptURL, allowHTTP); err != nil {
			return ErrInvalid
		}
	}
	keyURL := resolved.APTKeyURL.Value
	if update.APTKeyURL != nil {
		keyURL = strings.TrimSpace(*update.APTKeyURL)
	}
	if keyURL != "" {
		if aptURL == "" {
			return ErrInvalid
		}
		if err := Allow(aptURL, keyURL, allowHTTP); err != nil {
			return ErrInvalid
		}
	}
	if update.APTDistribution != nil && strings.TrimSpace(*update.APTDistribution) != "" && !aptName.MatchString(strings.TrimSpace(*update.APTDistribution)) {
		return ErrInvalid
	}
	if update.APTComponent != nil && strings.TrimSpace(*update.APTComponent) != "" && !aptName.MatchString(strings.TrimSpace(*update.APTComponent)) {
		return ErrInvalid
	}
	if update.APTPackage != nil && strings.TrimSpace(*update.APTPackage) != "" && !packageName.MatchString(strings.TrimSpace(*update.APTPackage)) {
		return ErrInvalid
	}
	fingerprint := resolved.APTFingerprint.Value
	if update.APTFingerprint != nil {
		fingerprint = strings.TrimSpace(*update.APTFingerprint)
	}
	if !validFingerprint(fingerprint) {
		return ErrInvalid
	}
	registry := resolved.Registry.Value
	if update.Registry != nil {
		registry = strings.TrimSpace(*update.Registry)
	}
	if !validRegistry(registry) {
		return ErrInvalid
	}
	image := resolved.Image.Value
	if update.Image != nil {
		image = strings.TrimSpace(*update.Image)
	}
	if !safeShellToken(image) {
		return ErrInvalid
	}
	if update.PublicCatalog != nil {
		switch strings.ToLower(strings.TrimSpace(*update.PublicCatalog)) {
		case "on", "off", "true", "false", "1", "0", "":
		default:
			return ErrInvalid
		}
	}
	return nil
}

func validFingerprint(value string) bool {
	if value == "" {
		return true
	}
	compact := strings.NewReplacer(" ", "", ":", "").Replace(value)
	if len(compact) != 40 && len(compact) != 64 {
		return false
	}
	_, err := hex.DecodeString(compact)
	return err == nil
}

func validRegistry(value string) bool {
	if value == "" {
		return true
	}
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return false
		}
		return !forbiddenHost(parsed.Hostname())
	}
	if strings.ContainsAny(value, " /@") || forbiddenHost(value) {
		return false
	}
	return safeShellToken(value)
}

func officialPublicDistributionURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.TrimSuffix(parsed.Path, "/")
	return host == officialGitHubHost && (path == "/"+officialGitHubRepo || strings.HasPrefix(path, "/"+officialGitHubRepo+"/"))
}

func safeShellToken(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 300 || strings.ContainsAny(value, " \t\r\n'\"`$;&|<>\\") {
		return false
	}
	return true
}
