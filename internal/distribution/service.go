package distribution

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/identity"
)

// Service is the instance distribution catalog.
type Service struct {
	Pool          *pgxpool.Pool
	Env           Env
	Key           []byte
	PublicKey     ed25519.PublicKey
	PublicURL     string
	ServerVersion string
	Protocol      int
	ModuleABIMax  int
	Now           func() time.Time
	PublicHTTP    *http.Client
	catalogOnce   sync.Once
	catalog       *catalogCache
}

// View is the public catalog. Credentials are not included.
type View struct {
	Available            bool              `json:"available"`
	Detail               string            `json:"detail,omitempty"`
	DistributionURL      string            `json:"distribution_url,omitempty"`
	ManifestURL          string            `json:"manifest_url,omitempty"`
	Channel              string            `json:"channel"`
	Image                string            `json:"image,omitempty"`
	Registry             string            `json:"registry,omitempty"`
	APTURL               string            `json:"apt_url,omitempty"`
	APTDistribution      string            `json:"apt_distribution,omitempty"`
	APTComponent         string            `json:"apt_component,omitempty"`
	APTKeyURL            string            `json:"apt_key_url,omitempty"`
	APTFingerprint       string            `json:"apt_fingerprint,omitempty"`
	APTPackage           string            `json:"apt_package,omitempty"`
	Insecure             bool              `json:"insecure"`
	CredentialConfigured bool              `json:"credential_configured"`
	Sources              map[string]string `json:"sources"`
	Managed              map[string]bool   `json:"managed"`
	Manifest             *Manifest         `json:"manifest,omitempty"`
	Source               string            `json:"source,omitempty"`
	Policy               string            `json:"policy,omitempty"`
	Trust                string            `json:"trust,omitempty"`
	ServerVersion        string            `json:"server_version,omitempty"`
	RecommendedVersion   string            `json:"recommended_version,omitempty"`
	CompatibleVersions   []string          `json:"compatible_versions,omitempty"`
	PublicCatalog        string            `json:"public_catalog,omitempty"`
	Public               *PublicManifest   `json:"public_manifest,omitempty"`
}

// Update changes database settings. Environment-managed fields are rejected.
type Update struct {
	DistributionURL *string `json:"distribution_url"`
	ManifestURL     *string `json:"manifest_url"`
	Channel         *string `json:"channel"`
	Image           *string `json:"image"`
	Registry        *string `json:"registry"`
	APTURL          *string `json:"apt_url"`
	APTDistribution *string `json:"apt_distribution"`
	APTComponent    *string `json:"apt_component"`
	APTKeyURL       *string `json:"apt_key_url"`
	APTFingerprint  *string `json:"apt_fingerprint"`
	APTPackage      *string `json:"apt_package"`
	Insecure        *bool   `json:"insecure"`
	Token           *string `json:"token"`
	PublicCatalog   *string `json:"public_catalog"`
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) resolved(ctx context.Context) (Resolved, error) {
	db, err := s.load(ctx)
	if err != nil {
		return Resolved{}, err
	}
	return Resolve(s.Env, db), nil
}

func (s *Service) load(ctx context.Context) (DB, error) {
	var db DB
	if s.Pool == nil {
		return db, nil
	}
	rows, err := s.Pool.Query(ctx, `SELECT key, value FROM instance_settings`)
	if err != nil {
		return DB{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return DB{}, err
		}
		switch key {
		case "distribution_url":
			db.DistributionURL = value
		case "manifest_url":
			db.ManifestURL = value
		case "release_channel":
			db.Channel = value
		case "runner_image":
			db.Image = value
		case "runner_registry":
			db.Registry = value
		case "apt_url":
			db.APTURL = value
		case "apt_distribution":
			db.APTDistribution = value
		case "apt_component":
			db.APTComponent = value
		case "apt_key_url":
			db.APTKeyURL = value
		case "apt_fingerprint":
			db.APTFingerprint = value
		case "apt_package":
			db.APTPackage = value
		case "distribution_insecure":
			db.Insecure = value == "true"
		case "distribution_token":
			if len(s.Key) == 32 && value != "" {
				raw, err := base64.StdEncoding.DecodeString(value)
				if err != nil {
					return DB{}, ErrUnavailable
				}
				plain, err := open(s.Key, raw)
				if err != nil {
					return DB{}, err
				}
				db.Token = string(plain)
			}
		case "public_runner_catalog":
			db.PublicCatalog = value
		}
	}
	return db, rows.Err()
}

// Current loads and verifies the signed private release manifest.
// Runner updates keep using this path. A GitHub catalog is never substituted here.
func (s *Service) Current(ctx context.Context) (View, error) {
	resolved, err := s.resolved(ctx)
	if err != nil {
		return View{}, err
	}
	return s.currentCustom(ctx, resolved)
}

func (s *Service) currentCustom(ctx context.Context, resolved Resolved) (View, error) {
	view := s.view(resolved)
	view.Source = SourceCustom
	view.Policy = PolicyCustom
	view.Trust = TrustNone
	view.ServerVersion = s.ServerVersion
	view.PublicCatalog = resolved.PublicCatalog.Value
	if len(s.PublicKey) != ed25519.PublicKeySize {
		view.Detail = "signing_key_required"
		return view, nil
	}
	if resolved.DistributionURL.Value == "" || resolved.ManifestURL.Value == "" {
		view.Detail = "distribution_unconfigured"
		return view, nil
	}
	if err := Allow(resolved.DistributionURL.Value, resolved.ManifestURL.Value, resolved.Insecure); err != nil {
		view.Detail = "manifest_host"
		return view, nil
	}
	manifest, err := s.fetchManifest(ctx, resolved)
	if err != nil {
		view.Detail = "distribution_unavailable"
		return view, nil
	}
	if err := Verify(s.PublicKey, manifest); err != nil {
		if errors.Is(err, ErrUntrusted) {
			view.Detail = "invalid_signature"
		} else {
			view.Detail = "invalid_manifest"
		}
		return view, nil
	}
	view.Manifest = &manifest
	view.Trust = TrustSigned
	if !manifest.Compatible(s.ServerVersion, s.Protocol) {
		view.Detail = "incompatible"
		return view, nil
	}
	if _, err := manifest.Binary("linux", "amd64"); err != nil {
		if _, armErr := manifest.Binary("linux", "arm64"); armErr != nil && resolved.Image.Value == "" && resolved.APTURL.Value == "" {
			view.Detail = "missing_artifact"
			return view, nil
		}
	}
	view.Available = true
	view.RecommendedVersion = manifest.Version
	return view, nil
}

// InstallCatalog resolves installation metadata for the runner wizard.
// A configured private source fails closed. GitHub is used only when no custom
// source is configured and the public catalog is enabled.
func (s *Service) InstallCatalog(ctx context.Context, requested string) (View, error) {
	resolved, err := s.resolved(ctx)
	if err != nil {
		return View{}, err
	}
	if s.CustomConfigured(resolved) {
		return s.currentCustom(ctx, resolved)
	}
	view := s.view(resolved)
	view.ServerVersion = s.ServerVersion
	view.PublicCatalog = resolved.PublicCatalog.Value
	enabled, _, err := s.publicEnabled(ctx, resolved)
	if err != nil {
		return View{}, err
	}
	if !enabled {
		view.Source = SourceManual
		view.Policy = PolicyPublicDisabled
		view.Trust = TrustNone
		view.Detail = "public_catalog_disabled"
		return view, nil
	}
	return s.currentPublic(ctx, view, requested)
}

func (s *Service) currentPublic(ctx context.Context, view View, requested string) (View, error) {
	view.Source = SourceGitHub
	view.Policy = PolicyPublicEnabled
	view.Trust = TrustPublicChecksum
	releases, err := s.loadPublicReleases(ctx)
	if err != nil {
		view.Detail = "distribution_unavailable"
		return view, nil
	}
	abiMax := s.ModuleABIMax
	if abiMax == 0 {
		abiMax = 3
	}
	load := func(version string) (PublicManifest, error) {
		return s.loadPublicManifest(ctx, version)
	}
	compatible := compatiblePublicVersions(releases, s.Protocol, abiMax, load)
	view.CompatibleVersions = compatible
	want := normalizeVersion(requested)
	server := normalizeVersion(s.ServerVersion)
	if want == "" {
		if validPublicVersion(server) {
			for _, item := range compatible {
				if item == server {
					want = server
					break
				}
			}
		}
		if want == "" && validPublicVersion(server) {
			view.Detail = "server_release_unpublished"
			return view, nil
		}
		if want == "" {
			view.Detail = "dev_build"
			return view, nil
		}
	}
	if !validPublicVersion(want) {
		view.Detail = "incompatible"
		return view, nil
	}
	allowed := false
	for _, item := range compatible {
		if item == want {
			allowed = true
			break
		}
	}
	if !allowed {
		view.Detail = "incompatible"
		return view, nil
	}
	manifest, err := s.loadPublicManifest(ctx, want)
	if err != nil {
		view.Detail = "invalid_manifest"
		return view, nil
	}
	view.Public = &manifest
	view.Channel = manifest.Channel
	view.RecommendedVersion = want
	view.Available = true
	return view, nil
}

func (s *Service) view(resolved Resolved) View {
	sources := map[string]string{
		"distribution_url": resolved.DistributionURL.Source, "manifest_url": resolved.ManifestURL.Source,
		"channel": resolved.Channel.Source, "image": resolved.Image.Source, "insecure": resolved.InsecureSource, "token": resolved.TokenSource,
		"public_catalog": resolved.PublicCatalog.Source,
	}
	managed := map[string]bool{
		"distribution_url": resolved.Managed("distribution_url"), "manifest_url": resolved.Managed("manifest_url"),
		"channel": resolved.Managed("channel"), "image": resolved.Managed("image"), "insecure": resolved.Managed("insecure"),
		"token": resolved.Managed("token"), "public_catalog": resolved.Managed("public_catalog"),
	}
	for _, name := range []string{"registry", "apt_url", "apt_distribution", "apt_component", "apt_key_url", "apt_fingerprint", "apt_package"} {
		sources[name] = resolved.field(name).Source
		managed[name] = resolved.Managed(name)
	}
	return View{
		DistributionURL: resolved.DistributionURL.Value, ManifestURL: resolved.ManifestURL.Value,
		Channel: resolved.Channel.Value, Image: resolved.Image.Value, Registry: resolved.Registry.Value,
		APTURL: resolved.APTURL.Value, APTDistribution: resolved.APTDistribution.Value, APTComponent: resolved.APTComponent.Value,
		APTKeyURL: resolved.APTKeyURL.Value, APTFingerprint: resolved.APTFingerprint.Value, APTPackage: resolved.APTPackage.Value,
		Insecure: resolved.Insecure, CredentialConfigured: resolved.Token != "", Sources: sources, Managed: managed,
		PublicCatalog: resolved.PublicCatalog.Value, ServerVersion: s.ServerVersion,
	}
}

func (s *Service) fetchManifest(ctx context.Context, resolved Resolved) (Manifest, error) {
	ca, err := readCA(resolved.CAFile)
	if err != nil {
		return Manifest{}, err
	}
	client, _, err := Client(resolved.DistributionURL.Value, ca, resolved.Insecure, 20*time.Second)
	if err != nil {
		return Manifest{}, err
	}
	body, err := OpenGET(ctx, client, resolved.ManifestURL.Value, resolved.Token)
	if err != nil {
		return Manifest{}, err
	}
	defer body.Close()
	payload, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		return Manifest{}, ErrInvalid
	}
	var manifest Manifest
	if json.Unmarshal(payload, &manifest) != nil {
		return Manifest{}, ErrInvalid
	}
	return manifest, nil
}

// Save writes database settings that the environment does not already own.
func (s *Service) Save(ctx context.Context, actor uuid.UUID, update Update) error {
	if err := s.admin(ctx, actor); err != nil {
		return err
	}
	resolved, err := s.resolved(ctx)
	if err != nil {
		return err
	}
	if update.DistributionURL != nil && resolved.Managed("distribution_url") || update.ManifestURL != nil && resolved.Managed("manifest_url") ||
		update.Channel != nil && resolved.Managed("channel") || update.Image != nil && resolved.Managed("image") ||
		update.Registry != nil && resolved.Managed("registry") || update.APTURL != nil && resolved.Managed("apt_url") ||
		update.APTDistribution != nil && resolved.Managed("apt_distribution") || update.APTComponent != nil && resolved.Managed("apt_component") ||
		update.APTKeyURL != nil && resolved.Managed("apt_key_url") || update.APTFingerprint != nil && resolved.Managed("apt_fingerprint") ||
		update.APTPackage != nil && resolved.Managed("apt_package") ||
		update.Insecure != nil && resolved.Managed("insecure") || update.Token != nil && resolved.Managed("token") ||
		update.PublicCatalog != nil && resolved.Managed("public_catalog") {
		return ErrInvalid
	}
	if update.Channel != nil && !ValidChannel(*update.Channel) {
		return ErrInvalid
	}
	if err := validateUpdate(update, resolved); err != nil {
		return err
	}
	if update.Token != nil && *update.Token != "" && len(s.Key) != 32 {
		return ErrUnavailable
	}
	now := s.now()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	write := func(key, value string) error {
		if value == "" {
			_, err := tx.Exec(ctx, `DELETE FROM instance_settings WHERE key = $1`, key)
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO instance_settings (key, value, updated_at) VALUES ($1, $2, $3)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at`, key, value, now)
		return err
	}
	if update.DistributionURL != nil {
		if err := write("distribution_url", strings.TrimSpace(*update.DistributionURL)); err != nil {
			return err
		}
	}
	if update.ManifestURL != nil {
		if err := write("manifest_url", strings.TrimSpace(*update.ManifestURL)); err != nil {
			return err
		}
	}
	if update.Channel != nil {
		if err := write("release_channel", *update.Channel); err != nil {
			return err
		}
	}
	if update.Image != nil {
		if err := write("runner_image", strings.TrimSpace(*update.Image)); err != nil {
			return err
		}
	}
	if update.Registry != nil {
		if err := write("runner_registry", strings.TrimSpace(*update.Registry)); err != nil {
			return err
		}
	}
	if update.APTURL != nil {
		if err := write("apt_url", strings.TrimSpace(*update.APTURL)); err != nil {
			return err
		}
	}
	if update.APTDistribution != nil {
		if err := write("apt_distribution", strings.TrimSpace(*update.APTDistribution)); err != nil {
			return err
		}
	}
	if update.APTComponent != nil {
		if err := write("apt_component", strings.TrimSpace(*update.APTComponent)); err != nil {
			return err
		}
	}
	if update.APTKeyURL != nil {
		if err := write("apt_key_url", strings.TrimSpace(*update.APTKeyURL)); err != nil {
			return err
		}
	}
	if update.APTFingerprint != nil {
		if err := write("apt_fingerprint", strings.TrimSpace(*update.APTFingerprint)); err != nil {
			return err
		}
	}
	if update.APTPackage != nil {
		if err := write("apt_package", strings.TrimSpace(*update.APTPackage)); err != nil {
			return err
		}
	}
	if update.Insecure != nil {
		value := ""
		if *update.Insecure {
			value = "true"
		}
		if err := write("distribution_insecure", value); err != nil {
			return err
		}
	}
	if update.Token != nil {
		stored := ""
		if *update.Token != "" {
			sealed, err := seal(s.Key, []byte(*update.Token))
			if err != nil {
				return err
			}
			stored = base64.StdEncoding.EncodeToString(sealed)
		}
		if err := write("distribution_token", stored); err != nil {
			return err
		}
	}
	if update.PublicCatalog != nil {
		value := publicCatalogValue(*update.PublicCatalog)
		if value == "on" {
			value = ""
		}
		if err := write("public_runner_catalog", value); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at) VALUES ($1, $2, 'distribution.update', 'instance', 'ok', '', $3)`, uuid.New(), actor, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Grant creates a short-lived Flow download credential for one verified artifact.
func (s *Service) Grant(ctx context.Context, actor uuid.UUID, osName, arch, kind string) (string, string, time.Time, error) {
	if err := s.admin(ctx, actor); err != nil {
		return "", "", time.Time{}, err
	}
	view, err := s.Current(ctx)
	if err != nil {
		return "", "", time.Time{}, err
	}
	if !view.Available || view.Manifest == nil {
		return "", "", time.Time{}, ErrUnavailable
	}
	if kind == "" {
		kind = "binary"
	}
	artifact, err := view.Manifest.Of(osName, arch, kind)
	if err != nil {
		return "", "", time.Time{}, err
	}
	command, err := InstallCommand(s.PublicURL, osName, arch, kind, artifact.SHA256)
	if err != nil {
		return "", "", time.Time{}, err
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return "", "", time.Time{}, err
	}
	expires := s.now().Add(15 * time.Minute)
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO distribution_grants (id, token_hash, os, arch, version, kind, sha256, source, expires_at, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		uuid.New(), identity.TokenHash(token), osName, arch, view.Manifest.Version, kind, artifact.SHA256, SourceCustom, expires, actor, s.now())
	if err != nil {
		return "", "", time.Time{}, err
	}
	return token, command, expires, nil
}

// Open streams one artifact after a download grant or an administrator session is checked by the caller.
func (s *Service) Open(ctx context.Context, osName, arch, kind, version string) (io.ReadCloser, Artifact, error) {
	view, err := s.Current(ctx)
	if err != nil || !view.Available || view.Manifest == nil {
		return nil, Artifact{}, ErrUnavailable
	}
	if version != "" && view.Manifest.Version != version {
		return nil, Artifact{}, ErrMismatch
	}
	if kind == "" {
		kind = "binary"
	}
	artifact, err := view.Manifest.Of(osName, arch, kind)
	if err != nil {
		return nil, Artifact{}, err
	}
	resolved, err := s.resolved(ctx)
	if err != nil {
		return nil, Artifact{}, err
	}
	if err := Allow(resolved.DistributionURL.Value, artifact.URL, resolved.Insecure); err != nil {
		return nil, Artifact{}, err
	}
	ca, err := readCA(resolved.CAFile)
	if err != nil {
		return nil, Artifact{}, err
	}
	client, _, err := Client(resolved.DistributionURL.Value, ca, resolved.Insecure, 10*time.Minute)
	if err != nil {
		return nil, Artifact{}, err
	}
	body, err := OpenGET(ctx, client, artifact.URL, resolved.Token)
	if err != nil {
		return nil, Artifact{}, err
	}
	return body, artifact, nil
}

// Consume checks a download grant once per request and does not delete it before expiry, so a retry can finish.
// The grant is bound to os, arch, kind, checksum and the custom source snapshot.
func (s *Service) Consume(ctx context.Context, token, osName, arch, kind string) (string, error) {
	if token == "" {
		return "", ErrInvalid
	}
	if kind == "" {
		kind = "binary"
	}
	if kind != "binary" && kind != "deb" {
		return "", ErrInvalid
	}
	var version, storedKind, sha, source string
	var expires time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT version, kind, sha256, source, expires_at FROM distribution_grants
		WHERE token_hash = $1 AND os = $2 AND arch = $3`, identity.TokenHash(token), osName, arch).Scan(&version, &storedKind, &sha, &source, &expires)
	if err != nil {
		return "", ErrInvalid
	}
	if storedKind != kind || source != SourceCustom || !checksumOK(sha) {
		return "", ErrInvalid
	}
	if !expires.After(s.now()) {
		return "", ErrInvalid
	}
	view, err := s.Current(ctx)
	if err != nil || !view.Available || view.Manifest == nil || view.Manifest.Version != version {
		return "", ErrInvalid
	}
	artifact, err := view.Manifest.Of(osName, arch, kind)
	if err != nil || artifact.SHA256 != sha {
		return "", ErrMismatch
	}
	return version, nil
}

func (s *Service) admin(ctx context.Context, actor uuid.UUID) error {
	var role, status string
	err := s.Pool.QueryRow(ctx, `SELECT platform_role, status FROM users WHERE id = $1`, actor).Scan(&role, &status)
	if err != nil {
		return identity.ErrForbidden
	}
	if role != "admin" || status != "active" {
		return identity.ErrForbidden
	}
	return nil
}

func readCA(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	payload, err := os.ReadFile(path)
	if err != nil || len(payload) == 0 || len(payload) > 1<<20 {
		return "", ErrInvalid
	}
	return string(payload), nil
}
