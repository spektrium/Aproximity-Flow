// Package release builds the signed release manifest and checksums.
package release

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"aproximity.dev/flow/internal/distribution"
)

// File is one release artifact on disk.
type File struct {
	Path   string
	OS     string
	Arch   string
	Kind   string
	URL    string
	SHA256 string
	Size   int64
}

// Input is the release identity and the files that were actually built.
type Input struct {
	Version            string
	Channel            string
	Commit             string
	Notes              string
	Protocol           int
	ServerVersions     []string
	SupportedLanguages []string
	Requirements       []string
	BaseURL            string
	Files              []File
	Images             []distribution.Image
	ImagePlatforms     []string
	ModuleABI          bool
	ReleasedAt         time.Time
}

var immutableVersion = regexp.MustCompile(`^v?[0-9][0-9A-Za-z.+~-]{0,62}$`)

// Build checks the files and returns a manifest that lists only those files.
func Build(in Input) (distribution.Manifest, error) {
	if !immutableVersion.MatchString(in.Version) || !distribution.ValidChannel(in.Channel) {
		return distribution.Manifest{}, distribution.ErrInvalid
	}
	if in.Protocol < 1 || strings.TrimSpace(in.BaseURL) == "" || len(in.Files) == 0 {
		return distribution.Manifest{}, distribution.ErrInvalid
	}
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	released := in.ReleasedAt.UTC()
	if released.IsZero() {
		released = time.Now().UTC()
	}
	manifest := distribution.Manifest{
		SchemaVersion: distribution.SchemaVersion, Version: in.Version, Channel: in.Channel,
		Commit: in.Commit, ReleasedAt: released, ProtocolVersion: in.Protocol,
		ProtocolMin: 1, ProtocolMax: in.Protocol, ServerVersions: in.ServerVersions,
		SupportedLanguages: in.SupportedLanguages, Requirements: in.Requirements, Notes: in.Notes,
	}
	if len(manifest.ServerVersions) == 0 {
		manifest.ServerVersions = []string{in.Version}
	}
	if len(manifest.SupportedLanguages) == 0 {
		manifest.SupportedLanguages = []string{"1", "2", "3"}
	}
	if len(manifest.Requirements) == 0 {
		manifest.Requirements = []string{"Docker is required to execute jobs", "PostgreSQL is required by the server"}
	}
	if in.ModuleABI {
		manifest.Requirements = append(manifest.Requirements, "Module ABI: 1-3")
	}
	if len(in.ImagePlatforms) > 0 {
		manifest.Requirements = append(manifest.Requirements, "OCI platforms: "+strings.Join(in.ImagePlatforms, ", "))
	}
	seen := map[string]struct{}{}
	for _, file := range in.Files {
		relative, err := ArtifactPath(in.Version, file.OS, file.Arch, file.Kind)
		if err != nil {
			return distribution.Manifest{}, err
		}
		payload, err := os.ReadFile(file.Path)
		if err != nil {
			return distribution.Manifest{}, err
		}
		sum := sha256.Sum256(payload)
		file.SHA256 = hex.EncodeToString(sum[:])
		file.Size = int64(len(payload))
		key := file.OS + "/" + file.Arch + "/" + file.Kind
		if _, ok := seen[key]; ok {
			return distribution.Manifest{}, distribution.ErrInvalid
		}
		seen[key] = struct{}{}
		url := file.URL
		if url == "" {
			url = base + "/releases/" + in.Version + "/" + filepath.ToSlash(relative)
		}
		manifest.Artifacts = append(manifest.Artifacts, distribution.Artifact{
			OS: file.OS, Arch: file.Arch, Kind: file.Kind, URL: url, SHA256: file.SHA256, Size: file.Size,
		})
	}
	manifest.Images = in.Images
	if err := manifest.Valid(); err != nil {
		return distribution.Manifest{}, err
	}
	return manifest, nil
}

// ArtifactPath maps the release manifest and Debian package version to the build tree.
func ArtifactPath(version, osName, arch, kind string) (string, error) {
	if !immutableVersion.MatchString(version) || osName != "linux" {
		return "", distribution.ErrInvalid
	}
	if arch == "any" {
		switch kind {
		case "deployment-server":
			return filepath.Join("deployment", "server", "aflow-server-deploy-"+version+".tar.gz"), nil
		case "deployment-runner":
			return filepath.Join("deployment", "runner", "aflow-runner-deploy-"+version+".tar.gz"), nil
		case "sbom":
			return "sbom.spdx.json", nil
		case "release-notes":
			return "release-notes.md", nil
		}
	}
	if arch != "amd64" && arch != "arm64" {
		return "", distribution.ErrInvalid
	}
	switch kind {
	case "binary":
		return filepath.Join("binaries", "linux-"+arch, "aproximity-runner"), nil
	case "deb":
		return filepath.Join("deb", "aproximity-runner_"+strings.TrimPrefix(version, "v")+"_"+arch+".deb"), nil
	default:
		return "", distribution.ErrInvalid
	}
}

// Checksums returns SHA256SUMS lines for the built files.
func Checksums(root string, files []File) (string, error) {
	var builder strings.Builder
	for _, file := range files {
		relative, err := filepath.Rel(root, file.Path)
		if err != nil || !filepath.IsLocal(relative) {
			return "", distribution.ErrInvalid
		}
		payload, err := os.ReadFile(file.Path)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(payload)
		builder.WriteString(hex.EncodeToString(sum[:]))
		builder.WriteString("  ")
		builder.WriteString(filepath.ToSlash(relative))
		builder.WriteByte('\n')
	}
	return builder.String(), nil
}

// Sign writes the embedded signature. The private key is not returned.
func Sign(manifest distribution.Manifest, raw []byte) (distribution.Manifest, error) {
	key, err := distribution.ParsePrivateKey(raw)
	if err != nil {
		return distribution.Manifest{}, err
	}
	return distribution.Sign(key, manifest)
}

// PublicPEM returns the PKIX public key for a private key.
func PublicPEM(raw []byte) ([]byte, error) {
	key, err := distribution.ParsePrivateKey(raw)
	if err != nil {
		return nil, err
	}
	pub, ok := key.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("not an ed25519 key")
	}
	der, err := x509Marshal(pub)
	if err != nil {
		return nil, err
	}
	return der, nil
}

// WriteJSON writes a manifest without a trailing secret.
func WriteJSON(path string, manifest distribution.Manifest) error {
	payload, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	return os.WriteFile(path, payload, 0o644)
}
