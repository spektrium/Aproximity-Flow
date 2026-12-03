package distribution

import (
	"fmt"
	"strings"
)

// InstallCommand is a shell snippet that downloads one binary from Flow.
// The download grant is read from AFLOW_DOWNLOAD_TOKEN and is not embedded.
func InstallCommand(publicURL, osName, arch, sha string) (string, error) {
	publicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	if publicURL == "" || strings.Contains(publicURL, "'") || osName == "" || arch == "" || !checksumOK(sha) {
		return "", ErrInvalid
	}
	if strings.Contains(osName, "/") || strings.Contains(arch, "/") {
		return "", ErrInvalid
	}
	quoted := "'" + publicURL + "/api/v1/distribution/artifacts/" + osName + "/" + arch + "'"
	return fmt.Sprintf("curl -fsSL -H \"Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN\" -o aproximity-runner %s\necho '%s  aproximity-runner' | sha256sum -c -\nchmod 0755 aproximity-runner\n", quoted, sha), nil
}
