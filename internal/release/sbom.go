package release

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// Module is one module reported by the toolchain.
type Module struct {
	Path    string
	Version string
}

// SPDX builds a minimal SPDX 2.3 document from Go modules and direct npm packages.
// It is the bill of materials the Go and npm toolchains can report. It is not a container scan.
func SPDX(name, version, revision string, modules []Module, npm []Module) ([]byte, error) {
	type pkg struct {
		SPDXID           string `json:"SPDXID"`
		Name             string `json:"name"`
		VersionInfo      string `json:"versionInfo,omitempty"`
		DownloadLocation string `json:"downloadLocation"`
		FilesAnalyzed    bool   `json:"filesAnalyzed"`
		LicenseDeclared  string `json:"licenseDeclared,omitempty"`
	}
	type rel struct {
		Element string `json:"spdxElementId"`
		Type    string `json:"relationshipType"`
		Related string `json:"relatedSpdxElement"`
	}
	packages := []pkg{{
		SPDXID: "SPDXRef-Package-flow", Name: name, VersionInfo: version,
		DownloadLocation: "NOASSERTION", FilesAnalyzed: false, LicenseDeclared: "AGPL-3.0-only",
	}}
	relations := []rel{{Element: "SPDXRef-DOCUMENT", Type: "DESCRIBES", Related: "SPDXRef-Package-flow"}}
	add := func(prefix string, items []Module) {
		for i, item := range items {
			if item.Path == "" || item.Path == name {
				continue
			}
			id := prefix + "-" + itoa(i+1)
			packages = append(packages, pkg{SPDXID: "SPDXRef-Package-" + id, Name: item.Path, VersionInfo: item.Version, DownloadLocation: "NOASSERTION", FilesAnalyzed: false})
			relations = append(relations, rel{Element: "SPDXRef-Package-flow", Type: "DEPENDS_ON", Related: "SPDXRef-Package-" + id})
		}
	}
	add("go", modules)
	add("npm", npm)
	doc := map[string]any{
		"spdxVersion": "SPDX-2.3", "dataLicense": "CC0-1.0", "SPDXID": "SPDXRef-DOCUMENT",
		"name": name, "documentNamespace": "https://aproximity.dev/flow/spdx/" + version + "/" + revision,
		"creationInfo": map[string]any{
			"created":  sbomCreated().Format(time.RFC3339),
			"creators": []string{"Tool: aproximity-flow-release"},
		},
		"packages":      packages,
		"relationships": relations,
	}
	return json.MarshalIndent(doc, "", "  ")
}

// sbomCreated uses the release clock when the build exported one.
// CREATED is the commit timestamp in RFC3339. SOURCE_DATE_EPOCH is the same instant as a Unix second.
// A local sbom without either value records the wall clock and is not a release checksum input.
func sbomCreated() time.Time {
	if value := os.Getenv("CREATED"); value != "" {
		if parsed, err := time.Parse(time.RFC3339, value); err == nil {
			return parsed.UTC()
		}
	}
	if value := os.Getenv("SOURCE_DATE_EPOCH"); value != "" {
		if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
			return time.Unix(seconds, 0).UTC()
		}
	}
	return time.Now().UTC()
}

// GoModules runs `go list -m all` in the module root.
func GoModules(root string) ([]Module, error) {
	cmd := exec.Command("go", "list", "-m", "-json", "all")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	var modules []Module
	for dec.More() {
		var row struct {
			Path    string
			Version string
			Main    bool
		}
		if err := dec.Decode(&row); err != nil {
			return nil, err
		}
		if row.Main {
			continue
		}
		modules = append(modules, Module{Path: row.Path, Version: row.Version})
	}
	return modules, nil
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits [16]byte
	i := len(digits)
	for value > 0 {
		i--
		digits[i] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[i:])
}
