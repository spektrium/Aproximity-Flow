// Package config loads process configuration from the environment.
package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"aproximity.dev/flow/internal/distribution"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// Config is the server process configuration.
type Config struct {
	HTTPAddr                                                     string
	DatabaseURL                                                  string
	MigrationsDir                                                string
	AutoMigrate                                                  bool
	ShutdownTimeout                                              time.Duration
	RequestTimeout                                               time.Duration
	ReadHeaderTimeout                                            time.Duration
	ReadTimeout                                                  time.Duration
	WriteTimeout                                                 time.Duration
	StreamTimeout                                                time.Duration
	IdleTimeout                                                  time.Duration
	ReadyTimeout                                                 time.Duration
	WebDir                                                       string
	Environment                                                  string
	LogLevel                                                     string
	BootstrapToken                                               string
	SessionTTL                                                   time.Duration
	RememberTTL                                                  time.Duration
	CredentialKey                                                []byte
	StateEncryptionKey                                           []byte
	PreviousStateKeys                                            [][]byte
	GitAllow                                                     []string
	PublicURL                                                    string
	SourceURL                                                    string
	ArtifactDir                                                  string
	ArtifactMaxBytes                                             int64
	ArtifactQuota                                                int64
	CacheKeep, PrivateKeep, ProjectHistoryKeep, StateHistoryKeep time.Duration
	StorageBackend                                               string
	S3Endpoint                                                   string
	S3Bucket                                                     string
	S3Region                                                     string
	S3Prefix                                                     string
	S3AccessKey                                                  string
	S3SecretKey                                                  string
	S3CAFile                                                     string
	S3PathStyle                                                  bool
	S3AllowHTTP                                                  bool
	RunnerAllowHTTP                                              bool
	RunnerMaintenance                                            bool
	TrustedProxies                                               []netip.Prefix
	RunnerHeartbeatInterval                                      time.Duration
	RunnerHeartbeatTTL                                           time.Duration
	RunnerLeaseTTL                                               time.Duration
	RunnerDistributionURL                                        string
	RunnerManifestURL                                            string
	RunnerReleaseChannel                                         string
	RunnerImage                                                  string
	RunnerRegistry                                               string
	RunnerAPTURL                                                 string
	RunnerAPTDistribution                                        string
	RunnerAPTComponent                                           string
	RunnerAPTKeyURL                                              string
	RunnerAPTFingerprint                                         string
	RunnerAPTPackage                                             string
	RunnerDistributionCA                                         string
	RunnerDistributionToken                                      string
	RunnerDistributionHTTP                                       bool
	RunnerDistributionHTTPSet                                    bool
	RunnerSigningKey                                             []byte
	PublicRunnerCatalog                                          string
	PublicRunnerCatalogSet                                       bool
}

// Load reads configuration from environ entries in KEY=VALUE form.
// An empty or missing value falls back to the default. Invalid values
// return an error that does not include the database URL.
func Load(environ []string) (Config, error) {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		env[key] = value
	}

	cfg := Config{
		HTTPAddr:       lookup(env, "AFLOW_HTTP_ADDR", ":8080"),
		DatabaseURL:    lookup(env, "AFLOW_DATABASE_URL", ""),
		MigrationsDir:  lookup(env, "AFLOW_MIGRATIONS_DIR", ""),
		WebDir:         lookup(env, "AFLOW_WEB_DIR", ""),
		Environment:    lookup(env, "AFLOW_ENV", EnvDevelopment),
		LogLevel:       strings.ToLower(lookup(env, "AFLOW_LOG_LEVEL", "info")),
		BootstrapToken: lookup(env, "AFLOW_BOOTSTRAP_TOKEN", ""),
		PublicURL:      strings.TrimRight(lookup(env, "AFLOW_PUBLIC_URL", ""), "/"),
		SourceURL:      strings.TrimRight(lookup(env, "AFLOW_SOURCE_URL", ""), "/"),
		GitAllow:       splitList(lookup(env, "AFLOW_GIT_ALLOWLIST", "")),
		ArtifactDir:    lookup(env, "AFLOW_ARTIFACT_DIR", "data/artifacts"),
		StorageBackend: lookup(env, "AFLOW_STORAGE_BACKEND", "local"),
		S3Endpoint:     lookup(env, "AFLOW_S3_ENDPOINT", ""),
		S3Bucket:       lookup(env, "AFLOW_S3_BUCKET", ""),
		S3Region:       lookup(env, "AFLOW_S3_REGION", "us-east-1"),
		S3Prefix:       lookup(env, "AFLOW_S3_PREFIX", ""),
		S3AccessKey:    lookup(env, "AFLOW_S3_ACCESS_KEY", ""),
		S3SecretKey:    lookup(env, "AFLOW_S3_SECRET_KEY", ""),
		S3CAFile:       lookup(env, "AFLOW_S3_CA_FILE", ""),
	}
	if raw := lookup(env, "AFLOW_CREDENTIAL_KEY", ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != 32 {
			return Config{}, fmt.Errorf("AFLOW_CREDENTIAL_KEY must be 32 bytes")
		}
		cfg.CredentialKey = key
	}

	if raw := lookup(env, "AFLOW_STATE_ENCRYPTION_KEY", ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != 32 {
			return Config{}, fmt.Errorf("AFLOW_STATE_ENCRYPTION_KEY must be 32 bytes")
		}
		cfg.StateEncryptionKey = key
	}
	previous := splitList(env["AFLOW_STATE_PREVIOUS_KEYS"])
	if len(previous) > 16 {
		return Config{}, fmt.Errorf("AFLOW_STATE_PREVIOUS_KEYS accepts at most 16 keys")
	}
	for _, raw := range previous {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != 32 {
			return Config{}, fmt.Errorf("AFLOW_STATE_PREVIOUS_KEYS entries must be 32 bytes")
		}
		cfg.PreviousStateKeys = append(cfg.PreviousStateKeys, key)
	}

	var err error
	if cfg.AutoMigrate, err = lookupBool(env, "AFLOW_AUTO_MIGRATE", false); err != nil {
		return Config{}, err
	}
	if cfg.RunnerAllowHTTP, err = lookupBool(env, "AFLOW_RUNNER_ALLOW_HTTP", false); err != nil {
		return Config{}, err
	}
	if cfg.RunnerMaintenance, err = lookupBool(env, "AFLOW_RUNNER_MAINTENANCE", false); err != nil {
		return Config{}, err
	}
	if cfg.S3PathStyle, err = lookupBool(env, "AFLOW_S3_PATH_STYLE", true); err != nil {
		return Config{}, err
	}
	if cfg.S3AllowHTTP, err = lookupBool(env, "AFLOW_S3_ALLOW_HTTP", false); err != nil {
		return Config{}, err
	}
	if cfg.StorageBackend != "local" && cfg.StorageBackend != "s3" {
		return Config{}, fmt.Errorf("AFLOW_STORAGE_BACKEND must be local or s3")
	}
	if cfg.StorageBackend == "s3" || cfg.S3Endpoint != "" {
		if cfg.S3Endpoint == "" || cfg.S3Bucket == "" || cfg.S3AccessKey == "" || cfg.S3SecretKey == "" {
			return Config{}, fmt.Errorf("AFLOW_S3_ENDPOINT, AFLOW_S3_BUCKET, AFLOW_S3_ACCESS_KEY, and AFLOW_S3_SECRET_KEY are required")
		}
		endpoint, err := url.Parse(cfg.S3Endpoint)
		if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" ||
			endpoint.ForceQuery || endpoint.Fragment != "" || (endpoint.Scheme != "https" && !(cfg.S3AllowHTTP && endpoint.Scheme == "http")) {
			return Config{}, fmt.Errorf("AFLOW_S3_ENDPOINT must be a storage origin using HTTPS")
		}
	}
	for _, raw := range splitList(env["AFLOW_TRUSTED_PROXIES"]) {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return Config{}, fmt.Errorf("AFLOW_TRUSTED_PROXIES must contain CIDR prefixes")
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix.Masked())
	}
	if cfg.ShutdownTimeout, err = lookupDuration(env, "AFLOW_SHUTDOWN_TIMEOUT", 15*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.RequestTimeout, err = lookupDuration(env, "AFLOW_REQUEST_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ReadHeaderTimeout, err = lookupDuration(env, "AFLOW_READ_HEADER_TIMEOUT", 5*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ReadTimeout, err = lookupDuration(env, "AFLOW_READ_TIMEOUT", 15*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.WriteTimeout, err = lookupDuration(env, "AFLOW_WRITE_TIMEOUT", 30*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.StreamTimeout, err = lookupDuration(env, "AFLOW_STREAM_TIMEOUT", 15*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.IdleTimeout, err = lookupDuration(env, "AFLOW_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ReadyTimeout, err = lookupDuration(env, "AFLOW_READY_TIMEOUT", 2*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.RunnerHeartbeatInterval, err = lookupDuration(env, "AFLOW_RUNNER_HEARTBEAT_INTERVAL", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.RunnerHeartbeatTTL, err = lookupDuration(env, "AFLOW_RUNNER_HEARTBEAT_TTL", 45*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.RunnerLeaseTTL, err = lookupDuration(env, "AFLOW_RUNNER_LEASE_TTL", 120*time.Second); err != nil {
		return Config{}, err
	}
	cfg.RunnerDistributionURL = lookup(env, "AFLOW_RUNNER_DISTRIBUTION_URL", "")
	cfg.RunnerManifestURL = lookup(env, "AFLOW_RUNNER_MANIFEST_URL", "")
	cfg.RunnerReleaseChannel = lookup(env, "AFLOW_RUNNER_RELEASE_CHANNEL", "")
	cfg.RunnerImage = lookup(env, "AFLOW_RUNNER_IMAGE", "")
	cfg.RunnerRegistry = lookup(env, "AFLOW_RUNNER_REGISTRY", "")
	cfg.RunnerAPTURL = lookup(env, "AFLOW_RUNNER_APT_URL", "")
	cfg.RunnerAPTDistribution = lookup(env, "AFLOW_RUNNER_APT_DISTRIBUTION", "")
	cfg.RunnerAPTComponent = lookup(env, "AFLOW_RUNNER_APT_COMPONENT", "")
	cfg.RunnerAPTKeyURL = lookup(env, "AFLOW_RUNNER_APT_KEY_URL", "")
	cfg.RunnerAPTFingerprint = lookup(env, "AFLOW_RUNNER_APT_KEY_FINGERPRINT", "")
	cfg.RunnerAPTPackage = lookup(env, "AFLOW_RUNNER_APT_PACKAGE", "")
	cfg.RunnerDistributionCA = lookup(env, "AFLOW_RUNNER_DISTRIBUTION_CA_FILE", "")
	cfg.RunnerDistributionToken = lookup(env, "AFLOW_RUNNER_DISTRIBUTION_TOKEN", "")
	if raw, ok := env["AFLOW_RUNNER_DISTRIBUTION_INSECURE"]; ok && raw != "" {
		cfg.RunnerDistributionHTTP, err = strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("AFLOW_RUNNER_DISTRIBUTION_INSECURE must be a boolean")
		}
		cfg.RunnerDistributionHTTPSet = true
	}
	if raw, ok := env["AFLOW_PUBLIC_RUNNER_CATALOG"]; ok && raw != "" {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "on", "off", "true", "false", "1", "0":
			cfg.PublicRunnerCatalog = raw
			cfg.PublicRunnerCatalogSet = true
		default:
			return Config{}, fmt.Errorf("AFLOW_PUBLIC_RUNNER_CATALOG must be on or off")
		}
	}
	if raw := lookup(env, "AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE", ""); raw != "" {
		payload, err := os.ReadFile(raw)
		if err != nil {
			return Config{}, fmt.Errorf("AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE could not be read")
		}
		cfg.RunnerSigningKey, err = distribution.ParsePublicKey(payload)
		if err != nil {
			return Config{}, fmt.Errorf("AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE is not an ed25519 public key")
		}
	}
	if cfg.RunnerReleaseChannel != "" && !distribution.ValidChannel(cfg.RunnerReleaseChannel) {
		return Config{}, fmt.Errorf("AFLOW_RUNNER_RELEASE_CHANNEL must be stable, beta, or testing")
	}
	for _, policy := range []struct {
		key    string
		period time.Duration
		target *time.Duration
	}{
		{"AFLOW_CACHE_RETENTION", 7 * 24 * time.Hour, &cfg.CacheKeep},
		{"AFLOW_PRIVATE_DATA_RETENTION", 14 * 24 * time.Hour, &cfg.PrivateKeep},
		{"AFLOW_PROJECT_STORAGE_RETENTION", 90 * 24 * time.Hour, &cfg.ProjectHistoryKeep},
		{"AFLOW_STATE_HISTORY_RETENTION", 90 * 24 * time.Hour, &cfg.StateHistoryKeep},
	} {
		if *policy.target, err = lookupDuration(env, policy.key, policy.period); err != nil {
			return Config{}, err
		}
	}

	if cfg.ArtifactMaxBytes, err = lookupBytes(env, "AFLOW_ARTIFACT_MAX_BYTES"); err != nil {
		return Config{}, err
	}
	if cfg.ArtifactQuota, err = lookupBytes(env, "AFLOW_ARTIFACT_QUOTA"); err != nil {
		return Config{}, err
	}
	if cfg.SessionTTL, err = lookupDuration(env, "AFLOW_SESSION_TTL", 12*time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.RememberTTL, err = lookupDuration(env, "AFLOW_REMEMBER_TTL", 14*24*time.Hour); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks the configuration. It never includes the database URL in an error.
func (c Config) Validate() error {
	if _, _, err := net.SplitHostPort(c.HTTPAddr); err != nil {
		return fmt.Errorf("AFLOW_HTTP_ADDR must be host:port")
	}
	if c.DatabaseURL == "" {
		return fmt.Errorf("AFLOW_DATABASE_URL is required")
	}
	if c.PublicURL != "" {
		public, err := url.Parse(c.PublicURL)
		if err != nil || public.Host == "" || public.User != nil || public.RawQuery != "" || public.ForceQuery || strings.Contains(c.PublicURL, "#") || (public.Scheme != "http" && public.Scheme != "https") {
			return fmt.Errorf("AFLOW_PUBLIC_URL must be an http or https URL")
		}
	}
	if c.SourceURL != "" {
		offered, parseErr := url.Parse(c.SourceURL)
		if parseErr != nil || offered.Host == "" || offered.User != nil || offered.RawQuery != "" || offered.ForceQuery || strings.Contains(c.SourceURL, "#") || offered.Scheme != "https" {
			return fmt.Errorf("AFLOW_SOURCE_URL must be an https URL without credentials, query, or fragment")
		}
	}
	if c.RunnerHeartbeatInterval < time.Second || c.RunnerHeartbeatInterval > time.Minute || c.RunnerHeartbeatInterval%time.Second != 0 ||
		c.RunnerHeartbeatTTL < 3*c.RunnerHeartbeatInterval || c.RunnerHeartbeatTTL > 5*time.Minute ||
		c.RunnerLeaseTTL <= c.RunnerHeartbeatTTL || c.RunnerLeaseTTL > 10*time.Minute || c.RunnerLeaseTTL%time.Second != 0 {
		return fmt.Errorf("runner lease TTL must exceed a heartbeat TTL of at least three whole-second heartbeat intervals")
	}
	parsed, err := url.Parse(c.DatabaseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return fmt.Errorf("AFLOW_DATABASE_URL must be a postgres URL")
	}
	switch c.Environment {
	case EnvDevelopment, EnvProduction:
	default:
		return fmt.Errorf("AFLOW_ENV must be development or production")
	}
	if c.StreamTimeout <= 0 || c.StreamTimeout > time.Hour {
		return fmt.Errorf("AFLOW_STREAM_TIMEOUT must be greater than zero and at most 1h")
	}
	if c.Environment == EnvProduction && !productionSSL(parsed) {
		return fmt.Errorf("AFLOW_DATABASE_URL in production must set sslmode to require, verify-ca, or verify-full")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("AFLOW_LOG_LEVEL must be debug, info, warn, or error")
	}
	for _, item := range []struct {
		name string
		d    time.Duration
	}{
		{"AFLOW_SHUTDOWN_TIMEOUT", c.ShutdownTimeout},
		{"AFLOW_REQUEST_TIMEOUT", c.RequestTimeout},
		{"AFLOW_READ_HEADER_TIMEOUT", c.ReadHeaderTimeout},
		{"AFLOW_READ_TIMEOUT", c.ReadTimeout},
		{"AFLOW_WRITE_TIMEOUT", c.WriteTimeout},
		{"AFLOW_STREAM_TIMEOUT", c.StreamTimeout},
		{"AFLOW_IDLE_TIMEOUT", c.IdleTimeout},
		{"AFLOW_READY_TIMEOUT", c.ReadyTimeout},
		{"AFLOW_SESSION_TTL", c.SessionTTL},
		{"AFLOW_REMEMBER_TTL", c.RememberTTL},
	} {
		if item.d <= 0 {
			return fmt.Errorf("%s must be greater than zero", item.name)
		}
	}
	return nil
}

// RedactDatabaseURL returns the database URL with userinfo removed.
func RedactDatabaseURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "invalid-database-url"
	}
	parsed.User = nil
	return parsed.String()
}

func productionSSL(u *url.URL) bool {
	mode := strings.ToLower(u.Query().Get("sslmode"))
	switch mode {
	case "require", "verify-ca", "verify-full":
		return true
	default:
		return false
	}
}

func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func lookup(env map[string]string, key, fallback string) string {
	value, ok := env[key]
	if !ok || value == "" {
		return fallback
	}
	return value
}

func lookupBool(env map[string]string, key string, fallback bool) (bool, error) {
	value, ok := env[key]
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	return parsed, nil
}

func lookupBytes(env map[string]string, key string) (int64, error) {
	value, ok := env[key]
	if !ok || value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 1 || parsed > 8<<30 {
		return 0, fmt.Errorf("%s must be a byte count", key)
	}
	return parsed, nil
}

func lookupDuration(env map[string]string, key string, fallback time.Duration) (time.Duration, error) {
	value, ok := env[key]
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration", key)
	}
	return parsed, nil
}
