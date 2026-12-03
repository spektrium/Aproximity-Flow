package distribution

import (
	"crypto/ed25519"
	"testing"
	"time"
)

func sample(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, Manifest) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		SchemaVersion: SchemaVersion, Version: "1.2.3", Channel: "stable", ReleasedAt: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		ProtocolVersion: 2, ServerVersions: []string{"*"}, Notes: "homelab",
		Artifacts: []Artifact{{OS: "linux", Arch: "amd64", Kind: "binary", URL: "https://artifacts.example/stable/1.2.3/linux-amd64/aproximity-runner", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Size: 10}},
		Images:    []Image{{Reference: "registry.example/flow/runner:1.2.3", Digest: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}},
	}
	return pub, priv, manifest
}

func TestManifestSignatureRejectsATamperedChecksum(t *testing.T) {
	pub, priv, manifest := sample(t)
	signed, err := Sign(priv, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(pub, signed); err != nil {
		t.Fatal(err)
	}
	signed.Artifacts[0].SHA256 = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	if err := Verify(pub, signed); err != ErrUntrusted {
		t.Fatalf("tampered checksum: %v", err)
	}
	signed, _ = Sign(priv, manifest)
	other, _, _ := ed25519.GenerateKey(nil)
	if err := Verify(other, signed); err != ErrUntrusted {
		t.Fatalf("other key: %v", err)
	}
	if _, err := manifest.Binary("linux", "arm64"); err != ErrInvalid {
		t.Fatalf("missing artifact: %v", err)
	}
	if manifest.Version = "latest"; manifest.Valid() == nil {
		t.Fatal("latest was accepted as a version")
	}
}

func TestChecksumIsNotEnoughWithoutTheManifestKey(t *testing.T) {
	body := []byte("runner")
	sum := "6c8917b1b1b0b0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0"
	if err := Sum(body, sum); err != ErrMismatch && err != ErrInvalid {
		t.Fatalf("unrelated checksum: %v", err)
	}
	if err := Sum([]byte("abc"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"); err != nil {
		t.Fatal(err)
	}
}
