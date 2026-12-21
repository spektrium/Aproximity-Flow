package secretprovider

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	TypeInfisical    = "infisical"
	AuthUniversal    = "universal_auth"
	DeployCloudUS    = "cloud_us"
	DeployCloudEU    = "cloud_eu"
	DeploySelfHosted = "self_hosted"
	CloudUSURL       = "https://app.infisical.com"
	CloudEUURL       = "https://eu.infisical.com"
	maxResponseBytes = 1 << 20
	defaultTimeout   = 10 * time.Second
	refreshSkew      = 60 * time.Second
	maxProviderConns = 8
	tokenCacheLimit  = 256
)

// Capabilities describes optional provider operations.
type Capabilities struct {
	BatchResolve     bool `json:"batch_resolve"`
	ListMetadata     bool `json:"list_metadata"`
	VersionPinning   bool `json:"version_pinning"`
	CustomCA         bool `json:"custom_ca"`
	PrivateEndpoints bool `json:"private_endpoints"`
}

// PublicConfig is the non-secret connection document.
type PublicConfig struct {
	Deployment       string `json:"deployment"`
	BaseURL          string `json:"base_url"`
	AuthMethod       string `json:"auth_method"`
	ClientID         string `json:"client_id"`
	OrganizationSlug string `json:"organization_slug,omitempty"`
	CAPEM            string `json:"ca_pem,omitempty"`
}

// Credentials holds confidential authentication material. It must not be logged.
type Credentials struct {
	ClientSecret string `json:"client_secret"`
}

func (c Credentials) String() string   { return "credentials{redacted}" }
func (c Credentials) GoString() string { return "credentials{redacted}" }

// Reference is a provider-agnostic secret locator.
type Reference struct {
	Project     string
	Environment string
	Path        string
	Key         string
	Version     *int
}

// Metadata is a secret listing without values.
type Metadata struct {
	Key         string `json:"key"`
	Path        string `json:"path"`
	Environment string `json:"environment"`
	Version     int    `json:"version,omitempty"`
}

// Resolved is a secret value held only in memory for delivery.
type Resolved struct {
	Value   string
	Version int
}

// Session is an authenticated provider client bound to one configuration revision.
type Session interface {
	ResolveSecret(ctx context.Context, ref Reference) (Resolved, error)
	ListSecretMetadata(ctx context.Context, project, environment, path string) ([]Metadata, error)
	ListProjects(ctx context.Context) ([]ExternalProject, error)
	ListFolders(ctx context.Context, project, environment, path string) ([]Folder, error)
	Ping(ctx context.Context) error
}

// ExternalProject is a provider project visible to the machine identity.
type ExternalProject struct {
	ID           string                `json:"id"`
	Name         string                `json:"name"`
	Slug         string                `json:"slug"`
	Environments []ExternalEnvironment `json:"environments"`
}

// ExternalEnvironment is one environment of an external project.
type ExternalEnvironment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Folder is a secret path entry without values.
type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Adapter is a typed, compiled-in provider. Arbitrary plugins are not loaded.
type Adapter interface {
	Type() string
	Capabilities() Capabilities
	ValidateConfiguration(cfg PublicConfig, creds Credentials) error
	Authenticate(ctx context.Context, cfg PublicConfig, creds Credentials, policy NetworkPolicy) (Session, Token, error)
}

// Token is an in-memory access token. It is never persisted.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
	MaxTTL      time.Duration
}

func (t Token) String() string   { return "token{redacted}" }
func (t Token) GoString() string { return "token{redacted}" }

// NetworkPolicy is the platform-level outbound policy.
type NetworkPolicy struct {
	Revision      int64    `json:"revision"`
	AllowPrivate  bool     `json:"allow_private"`
	AllowHTTP     bool     `json:"allow_http"`
	AllowLoopback bool     `json:"allow_loopback"`
	AllowedHosts  []string `json:"allowed_hosts"`
}

// Provider is the public management view. Credentials are never included.
type Provider struct {
	ID                   uuid.UUID    `json:"id"`
	OrganizationID       uuid.UUID    `json:"organization_id"`
	Name                 string       `json:"name"`
	ProviderType         string       `json:"provider_type"`
	Description          string       `json:"description"`
	Enabled              bool         `json:"enabled"`
	PublicConfig         PublicConfig `json:"public_config"`
	HasCredentials       bool         `json:"has_credentials"`
	ConfigRevision       int64        `json:"config_revision"`
	CreatedAt            time.Time    `json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`
	CredentialsRotatedAt *time.Time   `json:"credentials_rotated_at,omitempty"`
	LastTestAt           *time.Time   `json:"last_test_at,omitempty"`
	LastTestResult       string       `json:"last_test_result,omitempty"`
	LastTestCategory     string       `json:"last_test_category,omitempty"`
	LinkedProjects       int          `json:"linked_projects"`
	PendingRotation      bool         `json:"pending_rotation"`
}

// Mapping grants one Flow project a bounded external scope.
type Mapping struct {
	ID                  uuid.UUID `json:"id"`
	ProviderID          uuid.UUID `json:"provider_id"`
	ProjectID           uuid.UUID `json:"project_id"`
	ExternalProjectID   string    `json:"external_project_id"`
	AllowedEnvironments []string  `json:"allowed_environments"`
	AllowedPathPrefixes []string  `json:"allowed_path_prefixes"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	ProviderName        string    `json:"provider_name,omitempty"`
	ProviderType        string    `json:"provider_type,omitempty"`
	ProviderEnabled     bool      `json:"provider_enabled"`
}
