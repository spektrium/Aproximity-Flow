package distribution

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const publicManifestSchema = 2

var (
	publicVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	publicCommit  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	publicDigest  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// PublicManifest is the GitHub Release integrity document. It is not the signed
// JFrog manifest and it is not verified with the distribution Ed25519 key.
type PublicManifest struct {
	Schema         int                          `json:"manifest_schema"`
	Version        string                       `json:"version"`
	Channel        string                       `json:"channel"`
	Source         string                       `json:"source"`
	Repository     string                       `json:"repository"`
	Commit         string                       `json:"commit"`
	Tag            string                       `json:"tag"`
	Created        string                       `json:"created"`
	Server         string                       `json:"server"`
	Runner         string                       `json:"runner"`
	CLI            string                       `json:"cli"`
	Platforms      []string                     `json:"platforms"`
	DatabaseSchema int                          `json:"database_schema"`
	RunnerProtocol int                          `json:"runner_protocol"`
	ModuleABI      []int                        `json:"module_abi"`
	License        string                       `json:"license"`
	Images         map[string]string            `json:"images"`
	ImagePlatforms map[string]map[string]string `json:"image_platforms"`
	Artifacts      map[string]string            `json:"artifacts"`
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

type catalogCache struct {
	mu       sync.Mutex
	fetched  time.Time
	releases []githubRelease
	manifest map[string]PublicManifest
	wait     map[string]*catalogWait
}

type catalogWait struct {
	done chan struct{}
	err  error
	man  PublicManifest
}

func (s *Service) cache() *catalogCache {
	s.catalogOnce.Do(func() {
		s.catalog = &catalogCache{manifest: map[string]PublicManifest{}, wait: map[string]*catalogWait{}}
	})
	return s.catalog
}

func (s *Service) publicClient() *http.Client {
	if s.PublicHTTP != nil {
		return s.PublicHTTP
	}
	return PublicClient(publicCatalogTimeout)
}

func (s *Service) publicEnabled(ctx context.Context, resolved Resolved) (bool, string, error) {
	if s.Env.PublicCatalogSet {
		if publicCatalogValue(s.Env.PublicCatalog) == "off" {
			return false, "environment", nil
		}
		return true, "environment", nil
	}
	if s.Pool == nil {
		return true, "default", nil
	}
	db, err := s.load(ctx)
	if err != nil {
		return false, "", err
	}
	if publicCatalogValue(db.PublicCatalog) == "off" {
		return false, "database", nil
	}
	_ = resolved
	return true, "default", nil
}

func validPublicVersion(version string) bool {
	return publicVersion.MatchString(strings.TrimPrefix(strings.TrimSpace(version), "v"))
}

func normalizeVersion(version string) string {
	return strings.TrimPrefix(strings.TrimSpace(version), "v")
}

func runnerDebName(version, arch string) string {
	return "aproximity-runner_" + version + "_" + arch + ".deb"
}

func runnerArchiveName(version, arch string) string {
	return "aproximity-runner_" + version + "_linux_" + arch + ".tar.gz"
}

func (m PublicManifest) Compatible(protocol, abiMax int) bool {
	if m.RunnerProtocol != protocol {
		return false
	}
	if len(m.ModuleABI) == 0 {
		return false
	}
	for _, abi := range m.ModuleABI {
		if abi < 1 || abi > abiMax {
			return false
		}
	}
	return true
}

func (m PublicManifest) Valid() error {
	if m.Schema != publicManifestSchema || !validPublicVersion(m.Version) || m.Channel != "stable" {
		return ErrInvalid
	}
	if m.Repository != officialGitHubRepo || m.Tag != "v"+m.Version {
		return ErrInvalid
	}
	if m.Source != "" && m.Source != "https://github.com/"+officialGitHubRepo {
		return ErrInvalid
	}
	if m.Commit != "" && !publicCommit.MatchString(m.Commit) {
		return ErrInvalid
	}
	if m.RunnerProtocol < 1 || m.DatabaseSchema < 1 {
		return ErrInvalid
	}
	if len(m.Artifacts) == 0 {
		return ErrInvalid
	}
	for name, sum := range m.Artifacts {
		if name == "" || strings.Contains(name, "/") || strings.Contains(name, "..") || !checksumOK(sum) {
			return ErrInvalid
		}
	}
	for _, arch := range []string{"amd64", "arm64"} {
		if !checksumOK(m.Artifacts[runnerDebName(m.Version, arch)]) || !checksumOK(m.Artifacts[runnerArchiveName(m.Version, arch)]) {
			return ErrInvalid
		}
	}
	if !checksumOK(m.Artifacts["compose.runner.yml"]) {
		return ErrInvalid
	}
	image := "ghcr.io/spektrium/aproximity-flow/runner:" + m.Version
	digest := m.Images[image]
	if !publicDigest.MatchString(digest) {
		return ErrInvalid
	}
	platforms := m.ImagePlatforms[image]
	if platforms["linux/amd64"] == "" || platforms["linux/arm64"] == "" {
		return ErrInvalid
	}
	if !publicDigest.MatchString(platforms["linux/amd64"]) || !publicDigest.MatchString(platforms["linux/arm64"]) {
		return ErrInvalid
	}
	return nil
}

func (s *Service) loadPublicReleases(ctx context.Context) ([]githubRelease, error) {
	cache := s.cache()
	cache.mu.Lock()
	if time.Since(cache.fetched) < publicCatalogCacheTTL && cache.releases != nil {
		out := append([]githubRelease(nil), cache.releases...)
		cache.mu.Unlock()
		return out, nil
	}
	if wait, ok := cache.wait["releases"]; ok {
		cache.mu.Unlock()
		select {
		case <-wait.done:
			if wait.err != nil {
				return nil, wait.err
			}
			cache.mu.Lock()
			out := append([]githubRelease(nil), cache.releases...)
			cache.mu.Unlock()
			return out, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	wait := &catalogWait{done: make(chan struct{})}
	cache.wait["releases"] = wait
	cache.mu.Unlock()

	payload, _, err := publicGET(ctx, s.publicClient(), officialReleasesAPI(), publicCatalogMaxBody)
	var releases []githubRelease
	if err == nil && json.Unmarshal(payload, &releases) != nil {
		err = ErrInvalid
	}
	cache.mu.Lock()
	if err == nil {
		cache.releases = releases
		cache.fetched = s.now()
	}
	wait.err = err
	delete(cache.wait, "releases")
	close(wait.done)
	cache.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return append([]githubRelease(nil), releases...), nil
}

func publishedStable(release githubRelease) bool {
	if release.Draft || release.Prerelease {
		return false
	}
	version := normalizeVersion(release.TagName)
	if !validPublicVersion(version) {
		return false
	}
	needed := map[string]bool{
		"release-manifest.json":             false,
		runnerDebName(version, "amd64"):     false,
		runnerDebName(version, "arm64"):     false,
		runnerArchiveName(version, "amd64"): false,
		runnerArchiveName(version, "arm64"): false,
		"compose.runner.yml":                false,
		"SHA256SUMS":                        false,
	}
	if len(release.Assets) == 0 {
		return false
	}
	for _, asset := range release.Assets {
		if _, ok := needed[asset.Name]; ok && asset.Size > 0 {
			needed[asset.Name] = true
		}
	}
	for _, ok := range needed {
		if !ok {
			return false
		}
	}
	return true
}

func (s *Service) loadPublicManifest(ctx context.Context, version string) (PublicManifest, error) {
	version = normalizeVersion(version)
	if !validPublicVersion(version) {
		return PublicManifest{}, ErrInvalid
	}
	cache := s.cache()
	cache.mu.Lock()
	if item, ok := cache.manifest[version]; ok && time.Since(cache.fetched) < publicCatalogCacheTTL {
		cache.mu.Unlock()
		return item, nil
	}
	if wait, ok := cache.wait[version]; ok {
		cache.mu.Unlock()
		select {
		case <-ctx.Done():
			return PublicManifest{}, ctx.Err()
		case <-wait.done:
			return wait.man, wait.err
		}
	}
	wait := &catalogWait{done: make(chan struct{})}
	cache.wait[version] = wait
	cache.mu.Unlock()

	payload, _, err := publicGET(ctx, s.publicClient(), officialManifestURL(version), publicCatalogMaxBody)
	var manifest PublicManifest
	if err == nil {
		if json.Unmarshal(payload, &manifest) != nil {
			err = ErrInvalid
		} else if manifest.Version != version {
			err = ErrMismatch
		} else if verr := manifest.Valid(); verr != nil {
			err = verr
		}
	}
	cache.mu.Lock()
	wait.man, wait.err = manifest, err
	if err == nil {
		cache.manifest[version] = manifest
	}
	delete(cache.wait, version)
	close(wait.done)
	cache.mu.Unlock()
	return manifest, err
}

func compatiblePublicVersions(releases []githubRelease, protocol, abiMax int, load func(string) (PublicManifest, error)) []string {
	var out []string
	for _, release := range releases {
		if !publishedStable(release) {
			continue
		}
		version := normalizeVersion(release.TagName)
		manifest, err := load(version)
		if err != nil || !manifest.Compatible(protocol, abiMax) {
			continue
		}
		out = append(out, version)
	}
	return out
}
