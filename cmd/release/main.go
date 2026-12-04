// Command release builds checksums, an SPDX document, and a signed release manifest.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/release"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: release manifest|sbom|keygen|verify")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "manifest":
		os.Exit(manifest(os.Args[2:]))
	case "sbom":
		os.Exit(sbom(os.Args[2:]))
	case "keygen":
		os.Exit(keygen(os.Args[2:]))
	case "verify":
		os.Exit(verify(os.Args[2:]))
	default:
		fmt.Fprintln(os.Stderr, "unknown release command")
		os.Exit(2)
	}
}

func manifest(args []string) int {
	flags := map[string]string{}
	var images []string
	var servers []string
	var platforms []string
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") || i+1 >= len(args) {
			fmt.Fprintln(os.Stderr, "invalid release arguments")
			return 2
		}
		key := strings.TrimPrefix(args[i], "--")
		value := args[i+1]
		i++
		switch key {
		case "image":
			images = append(images, value)
		case "server-version":
			servers = append(servers, value)
		case "image-platform":
			platforms = append(platforms, value)
		default:
			flags[key] = value
		}
	}
	root := flags["root"]
	if root == "" {
		root = "dist/release"
	}
	files, err := collect(root, flags["version"])
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "no release files were found")
		return 1
	}
	var oci []distribution.Image
	for _, item := range images {
		ref, digest, ok := strings.Cut(item, "@")
		if !ok || !strings.HasPrefix(digest, "sha256:") {
			fmt.Fprintln(os.Stderr, "image must be reference@sha256:digest")
			return 2
		}
		oci = append(oci, distribution.Image{Reference: ref, Digest: digest})
	}
	notes := ""
	if path := flags["notes"]; path != "" {
		payload, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "could not read release notes")
			return 1
		}
		notes = string(payload)
	}
	var releasedAt time.Time
	if flags["released-at"] != "" {
		releasedAt, err = time.Parse(time.RFC3339, flags["released-at"])
		if err != nil {
			fmt.Fprintln(os.Stderr, "released-at must be RFC3339")
			return 2
		}
	}
	protocol := 2
	if flags["protocol"] != "" && flags["protocol"] != "2" {
		fmt.Fprintln(os.Stderr, "protocol must be 2")
		return 2
	}
	built, err := release.Build(release.Input{
		Version: flags["version"], Channel: flags["channel"], Commit: flags["commit"], Notes: notes,
		Protocol: protocol, ServerVersions: servers, BaseURL: flags["base-url"], Files: files, Images: oci, ReleasedAt: releasedAt,
		ImagePlatforms: platforms, ModuleABI: flags["module-abi"] == "1",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	if path := flags["key"]; path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "could not read the signing key")
			return 1
		}
		built, err = release.Sign(built, raw)
		if err != nil {
			fmt.Fprintln(os.Stderr, "could not sign the manifest")
			return 1
		}
	}
	out := flags["out"]
	if out == "" {
		out = "dist/release"
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "could not create the release directory")
		return 1
	}
	if err := release.WriteJSON(filepath.Join(out, "manifest.json"), built); err != nil {
		fmt.Fprintln(os.Stderr, "could not write the manifest")
		return 1
	}
	sums, err := release.Checksums(root, files)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not hash the release files")
		return 1
	}
	if err := os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "could not write checksums")
		return 1
	}
	fmt.Println(filepath.Join(out, "manifest.json"))
	return 0
}

func collect(root, version string) ([]release.File, error) {
	var files []release.File
	for _, platform := range []struct {
		arch  string
		kinds []string
	}{
		{"amd64", []string{"binary", "deb"}},
		{"arm64", []string{"binary", "deb"}},
		{"any", []string{"deployment-server", "deployment-runner", "sbom", "release-notes"}},
	} {
		arch := platform.arch
		for _, kind := range platform.kinds {
			relative, err := release.ArtifactPath(version, "linux", arch, kind)
			if err != nil {
				return nil, err
			}
			path := filepath.Join(root, relative)
			if _, err := os.Stat(path); err == nil {
				files = append(files, release.File{Path: path, OS: "linux", Arch: arch, Kind: kind})
			} else if !os.IsNotExist(err) {
				return nil, err
			}
		}
	}
	return files, nil
}

func sbom(args []string) int {
	version, revision, out := "dev", "unknown", "dist/release/sbom.spdx.json"
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			return 2
		}
		switch args[i] {
		case "--version":
			version = args[i+1]
		case "--revision":
			revision = args[i+1]
		case "--out":
			out = args[i+1]
		default:
			fmt.Fprintln(os.Stderr, "invalid sbom arguments")
			return 2
		}
		i++
	}
	modules, err := release.GoModules(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not list Go modules")
		return 1
	}
	npm := npmModules("web/package-lock.json")
	payload, err := release.SPDX("aproximity.dev/flow", version, revision, modules, npm)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not build the SBOM")
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return 1
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(out, payload, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "could not write the SBOM")
		return 1
	}
	fmt.Println(out)
	return 0
}

func npmModules(path string) []release.Module {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if json.Unmarshal(payload, &lock) != nil {
		return nil
	}
	var modules []release.Module
	for name, item := range lock.Packages {
		if name == "" || !strings.HasPrefix(name, "node_modules/") {
			continue
		}
		modules = append(modules, release.Module{Path: strings.TrimPrefix(name, "node_modules/"), Version: item.Version})
	}
	return modules
}

func verify(args []string) int {
	var manifestPath, keyPath, root, version, channel string
	list := false
	for i := 0; i < len(args); i++ {
		if args[i] == "--list" {
			list = true
			continue
		}
		if i+1 >= len(args) {
			return 2
		}
		switch args[i] {
		case "--manifest":
			manifestPath = args[i+1]
		case "--key":
			keyPath = args[i+1]
		case "--root":
			root = args[i+1]
		case "--version":
			version = args[i+1]
		case "--channel":
			channel = args[i+1]
		default:
			fmt.Fprintln(os.Stderr, "invalid verify arguments")
			return 2
		}
		i++
	}
	if manifestPath == "" || keyPath == "" {
		fmt.Fprintln(os.Stderr, "verify needs --manifest and --key")
		return 2
	}
	payload, err := os.ReadFile(manifestPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not read the manifest")
		return 1
	}
	var manifest distribution.Manifest
	if json.Unmarshal(payload, &manifest) != nil {
		fmt.Fprintln(os.Stderr, "could not read the manifest")
		return 1
	}
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not read the public key")
		return 1
	}
	pub, err := distribution.ParsePublicKey(raw)
	if err != nil {
		private, keyErr := distribution.ParsePrivateKey(raw)
		if keyErr != nil {
			fmt.Fprintln(os.Stderr, "could not read the public key")
			return 1
		}
		pub = private.Public().(ed25519.PublicKey)
	}
	if distribution.Verify(pub, manifest) != nil {
		fmt.Fprintln(os.Stderr, "manifest signature was not accepted")
		return 1
	}
	if (version != "" && manifest.Version != version) || (channel != "" && manifest.Channel != channel) {
		fmt.Fprintln(os.Stderr, "the manifest version or channel does not match")
		return 1
	}
	if list && root == "" {
		fmt.Fprintln(os.Stderr, "--list needs --root")
		return 2
	}
	if root != "" {
		for _, artifact := range manifest.Artifacts {
			relative, err := release.ArtifactPath(manifest.Version, artifact.OS, artifact.Arch, artifact.Kind)
			if err != nil {
				fmt.Fprintln(os.Stderr, "the manifest contains an unsupported artifact")
				return 1
			}
			body, err := os.ReadFile(filepath.Join(root, relative))
			if err != nil || int64(len(body)) != artifact.Size || distribution.Sum(body, artifact.SHA256) != nil {
				fmt.Fprintln(os.Stderr, "artifact does not match the manifest:", relative)
				return 1
			}
			if list {
				fmt.Println(filepath.ToSlash(relative))
			}
		}
	}
	if !list {
		fmt.Println("signature ok")
	}
	return 0
}

func keygen(args []string) int {
	out := "keys"
	for i := 0; i < len(args); i++ {
		if args[i] == "--out" && i+1 < len(args) {
			out = args[i+1]
			i++
			continue
		}
		fmt.Fprintln(os.Stderr, "invalid keygen arguments")
		return 2
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "could not create the key directory")
		return 1
	}
	privatePath := filepath.Join(out, "release-private.pem")
	publicPath := filepath.Join(out, "release-public.pem")
	if _, err := os.Stat(privatePath); err == nil {
		fmt.Fprintln(os.Stderr, "refusing to overwrite the signing key")
		return 1
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return 1
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return 1
	}
	if err := os.WriteFile(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		return 1
	}
	public, err := release.PublicPEM(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil {
		return 1
	}
	if err := os.WriteFile(publicPath, public, 0o644); err != nil {
		return 1
	}
	fmt.Println(publicPath)
	return 0
}
