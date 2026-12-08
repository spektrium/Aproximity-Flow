// Package distribution verifies runner release manifests and serves them from a configured artifact repository.
package distribution

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"time"
)

const SchemaVersion = 1

var (
	ErrUntrusted   = errors.New("untrusted")
	ErrInvalid     = errors.New("invalid")
	ErrMismatch    = errors.New("mismatch")
	ErrUnavailable = errors.New("unavailable")
)

// Manifest is a signed description of one immutable runner release.
type Manifest struct {
	SchemaVersion      int         `json:"schema_version"`
	Version            string      `json:"version"`
	Channel            string      `json:"channel"`
	Commit             string      `json:"commit,omitempty"`
	ReleasedAt         time.Time   `json:"released_at"`
	ProtocolVersion    int         `json:"protocol_version"`
	ProtocolMin        int         `json:"protocol_min,omitempty"`
	ProtocolMax        int         `json:"protocol_max,omitempty"`
	ServerVersions     []string    `json:"server_versions"`
	SupportedLanguages []string    `json:"supported_languages,omitempty"`
	Requirements       []string    `json:"requirements,omitempty"`
	Notes              string      `json:"notes,omitempty"`
	Artifacts          []Artifact  `json:"artifacts"`
	Images             []Image     `json:"images"`
	Installers         []Installer `json:"installers"`
	Signature          *Signature  `json:"signature,omitempty"`
}

// Artifact is one immutable file included in a release.
type Artifact struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Image is an OCI reference pinned by digest.
type Image struct {
	Reference string `json:"reference"`
	Digest    string `json:"digest"`
}

// Installer is an optional companion archive. The runner binary remains the required artifact.
type Installer struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// Signature is an ed25519 signature over the canonical manifest without this field.
type Signature struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"key_id"`
	Value     string `json:"value"`
}

// Sign writes an ed25519 signature. The same canonical bytes are used to verify.
func Sign(key ed25519.PrivateKey, manifest Manifest) (Manifest, error) {
	if len(key) != ed25519.PrivateKeySize {
		return Manifest{}, ErrInvalid
	}
	manifest.Signature = nil
	payload, err := canonical(manifest)
	if err != nil {
		return Manifest{}, err
	}
	pub := key.Public().(ed25519.PublicKey)
	manifest.Signature = &Signature{
		Algorithm: "ed25519",
		KeyID:     keyID(pub),
		Value:     base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload)),
	}
	return manifest, nil
}

// Verify checks the signature against the trusted public key and the manifest fields.
func Verify(pub ed25519.PublicKey, manifest Manifest) error {
	if err := manifest.Valid(); err != nil {
		return err
	}
	if len(pub) != ed25519.PublicKeySize || manifest.Signature == nil || manifest.Signature.Algorithm != "ed25519" {
		return ErrUntrusted
	}
	sig, err := base64.StdEncoding.DecodeString(manifest.Signature.Value)
	if err != nil || manifest.Signature.KeyID != keyID(pub) {
		return ErrUntrusted
	}
	signed := manifest
	signed.Signature = nil
	payload, err := canonical(signed)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, payload, sig) {
		return ErrUntrusted
	}
	return nil
}

// Valid checks the manifest shape. It does not prove the signature.
func (m Manifest) Valid() error {
	if m.SchemaVersion != SchemaVersion || m.Version == "" || m.Version == "latest" || !ValidChannel(m.Channel) {
		return ErrInvalid
	}
	if m.ProtocolVersion < 1 || m.ReleasedAt.IsZero() || len(m.Artifacts) == 0 {
		return ErrInvalid
	}
	seen := map[string]struct{}{}
	for _, item := range m.Artifacts {
		if item.OS == "" || item.Arch == "" || item.Kind == "" || item.URL == "" || !checksumOK(item.SHA256) || item.Size < 0 {
			return ErrInvalid
		}
		key := item.OS + "/" + item.Arch + "/" + item.Kind
		if _, ok := seen[key]; ok {
			return ErrInvalid
		}
		seen[key] = struct{}{}
	}
	for _, item := range m.Images {
		if item.Reference == "" || !strings.HasPrefix(item.Digest, "sha256:") || !checksumOK(strings.TrimPrefix(item.Digest, "sha256:")) {
			return ErrInvalid
		}
	}
	return nil
}

// Binary returns the immutable binary for one platform.
func (m Manifest) Binary(osName, arch string) (Artifact, error) {
	return m.Of(osName, arch, "binary")
}

// Of returns one published artifact. kind is binary or deb.
func (m Manifest) Of(osName, arch, kind string) (Artifact, error) {
	if kind != "binary" && kind != "deb" {
		return Artifact{}, ErrInvalid
	}
	for _, item := range m.Artifacts {
		if item.OS == osName && item.Arch == arch && item.Kind == kind {
			return item, nil
		}
	}
	return Artifact{}, ErrInvalid
}

// Compatible reports whether this server and protocol may run the release.
func (m Manifest) Compatible(serverVersion string, protocol int) bool {
	if m.ProtocolVersion != protocol {
		return false
	}
	if len(m.ServerVersions) == 0 {
		return false
	}
	for _, item := range m.ServerVersions {
		if item == "*" || item == serverVersion {
			return true
		}
	}
	return false
}

// Sum matches raw bytes to a hex SHA-256.
func Sum(payload []byte, hexSum string) error {
	if !checksumOK(hexSum) {
		return ErrInvalid
	}
	sum := sha256.Sum256(payload)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), hexSum) {
		return ErrMismatch
	}
	return nil
}

func canonical(manifest Manifest) ([]byte, error) {
	if manifest.Artifacts == nil {
		manifest.Artifacts = []Artifact{}
	}
	if manifest.Images == nil {
		manifest.Images = []Image{}
	}
	if manifest.Installers == nil {
		manifest.Installers = []Installer{}
	}
	if manifest.ServerVersions == nil {
		manifest.ServerVersions = []string{}
	}
	manifest.Signature = nil
	return json.Marshal(manifest)
}

func checksumOK(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func keyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// ParsePrivateKey accepts a 64-byte ed25519 private key, its base64 form, or PKCS8 PEM.
func ParsePrivateKey(raw []byte) (ed25519.PrivateKey, error) {
	text := strings.TrimSpace(string(raw))
	if strings.Contains(text, "BEGIN PRIVATE KEY") {
		block, _ := pem.Decode(raw)
		if block == nil {
			return nil, ErrInvalid
		}
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, ErrInvalid
		}
		priv, ok := key.(ed25519.PrivateKey)
		if !ok {
			return nil, ErrInvalid
		}
		return priv, nil
	}
	if len(raw) == ed25519.PrivateKeySize {
		return ed25519.PrivateKey(raw), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(decoded) != ed25519.PrivateKeySize {
		return nil, ErrInvalid
	}
	return ed25519.PrivateKey(decoded), nil
}

// ParsePublicKey accepts a raw 32-byte key or a PEM PKIX public key.
func ParsePublicKey(raw []byte) (ed25519.PublicKey, error) {
	text := strings.TrimSpace(string(raw))
	if strings.Contains(text, "BEGIN PUBLIC KEY") {
		der, err := decodePEM(raw)
		if err != nil {
			return nil, ErrInvalid
		}
		if len(der) == ed25519.PublicKeySize {
			return ed25519.PublicKey(der), nil
		}
		// PKIX ed25519 ends with the raw key.
		if len(der) > ed25519.PublicKeySize {
			return ed25519.PublicKey(der[len(der)-ed25519.PublicKeySize:]), nil
		}
		return nil, ErrInvalid
	}
	if len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(decoded) != ed25519.PublicKeySize {
		return nil, ErrInvalid
	}
	return ed25519.PublicKey(decoded), nil
}
