package packaging

import (
	"os"
	"strings"
	"testing"
)

func TestMaintainerScriptsDoNotRegisterOrTrustBlindly(t *testing.T) {
	for _, name := range []string{"debian/postinst", "debian/prerm", "debian/postrm"} {
		payload, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(payload)
		for _, forbidden := range []string{"apt-key", "trusted=yes", "docker system prune", "enroll", "register", "curl"} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("%s contains %s", name, forbidden)
			}
		}
	}
	postinst, _ := os.ReadFile("debian/postinst")
	if !strings.Contains(string(postinst), "adduser") || strings.Contains(string(postinst), "systemctl enable") {
		t.Fatal("postinst should create the account and not enable the service")
	}
	if !strings.Contains(string(postinst), "sudo aproximity-runner") || strings.Contains(string(postinst), "read ") {
		t.Fatal("postinst should point at interactive setup and must not prompt")
	}
	postrm, _ := os.ReadFile("debian/postrm")
	if !strings.Contains(string(postrm), "execution.json") || !strings.Contains(string(postrm), "purge") {
		t.Fatal("purge does not check execution state")
	}
	unit, err := os.ReadFile("debian/aproximity-runner.service")
	if err != nil || !strings.Contains(string(unit), "ConditionPathExists=/etc/aflow/runner.json") || !strings.Contains(string(unit), "/usr/bin/aproximity-runner") || !strings.Contains(string(unit), "ProtectSystem=strict") || !strings.Contains(string(unit), "ReadWritePaths=/var/lib/aflow /etc/aflow") {
		t.Fatalf("unit %s", unit)
	}
}
