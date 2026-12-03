package distribution

import (
	"fmt"
	"strings"
)

// InstallCommand is a shell snippet that downloads one binary from Flow.
// The download grant is read from AFLOW_DOWNLOAD_TOKEN and is not embedded.
func InstallCommand(publicURL, osName, arch, kind, sha string) (string, error) {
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
		return fmt.Sprintf("curl -fsSL -H \"Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN\" -o %s %s\necho '%s  %s' | sha256sum -c -\nsudo apt-get install ./%s\n", name, quoted, sha, name, name), nil
	}
	return fmt.Sprintf("curl -fsSL -H \"Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN\" -o %s %s\necho '%s  %s' | sha256sum -c -\nchmod 0755 %s\n", name, quoted, sha, name, name), nil
}
