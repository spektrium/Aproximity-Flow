package distribution

import (
	"fmt"
	"strings"
)

// InstallCommand is a fail-closed shell snippet that downloads one artifact.
// Custom grants read AFLOW_DOWNLOAD_TOKEN from the environment. Public GitHub
// downloads use the official release URL and a published SHA-256.
func InstallCommand(publicURL, osName, arch, kind, sha string) (string, error) {
	return customInstallCommand(publicURL, osName, arch, kind, sha)
}

func customInstallCommand(publicURL, osName, arch, kind, sha string) (string, error) {
	publicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	if publicURL == "" || strings.Contains(publicURL, "'") || osName == "" || arch == "" || !checksumOK(sha) {
		return "", ErrInvalid
	}
	if kind != "binary" && kind != "deb" {
		return "", ErrInvalid
	}
	if strings.Contains(osName, "/") || strings.Contains(arch, "/") || strings.Contains(kind, "/") {
		return "", ErrInvalid
	}
	path := publicURL + "/api/v1/distribution/artifacts/" + osName + "/" + arch
	name := "aproximity-runner"
	if kind == "deb" {
		path += "?kind=deb"
		name = "aproximity-runner.deb"
	}
	quoted := "'" + path + "'"
	if kind == "deb" {
		return failClosed(
			fmt.Sprintf("curl -fsSL -H \"Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN\" -o %s %s", name, quoted),
			fmt.Sprintf("echo '%s  %s' | sha256sum -c -", sha, name),
			fmt.Sprintf("sudo apt-get install ./%s", name),
		), nil
	}
	return failClosed(
		fmt.Sprintf("curl -fsSL -H \"Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN\" -o %s %s", name, quoted),
		fmt.Sprintf("echo '%s  %s' | sha256sum -c -", sha, name),
		fmt.Sprintf("chmod 0755 %s", name),
	), nil
}

func publicDebCommand(version, arch, sha string) (string, error) {
	if !validPublicVersion(version) || (arch != "amd64" && arch != "arm64") || !checksumOK(sha) {
		return "", ErrInvalid
	}
	name := runnerDebName(version, arch)
	url := officialDownloadURL(version, name)
	if !safeShellToken(url) || !safeShellToken(name) {
		return "", ErrInvalid
	}
	return failClosed(
		fmt.Sprintf("curl -fsSL -o %s '%s'", name, url),
		fmt.Sprintf("echo '%s  %s' | sha256sum -c -", sha, name),
		fmt.Sprintf("sudo apt-get install ./%s", name),
	), nil
}

func publicArchiveCommand(version, arch, sha string) (string, error) {
	if !validPublicVersion(version) || (arch != "amd64" && arch != "arm64") || !checksumOK(sha) {
		return "", ErrInvalid
	}
	name := runnerArchiveName(version, arch)
	url := officialDownloadURL(version, name)
	if !safeShellToken(url) || !safeShellToken(name) {
		return "", ErrInvalid
	}
	return failClosed(
		fmt.Sprintf("curl -fsSL -o %s '%s'", name, url),
		fmt.Sprintf("echo '%s  %s' | sha256sum -c -", sha, name),
		fmt.Sprintf("tar -tzf %s | grep -qx aproximity-runner", name),
		fmt.Sprintf("tar -xzf %s --no-same-owner aproximity-runner", name),
		"test -f aproximity-runner && test ! -L aproximity-runner",
		"chmod 0755 aproximity-runner",
	), nil
}

func failClosed(steps ...string) string {
	var b strings.Builder
	b.WriteString("(\n  set -eu\n")
	for _, step := range steps {
		b.WriteString("  ")
		b.WriteString(step)
		b.WriteByte('\n')
	}
	b.WriteString(")\n")
	return b.String()
}
