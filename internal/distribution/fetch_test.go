package distribution

import "testing"

func TestArtifactURLMustStayOnTheDistributionHost(t *testing.T) {
	if err := Allow("https://artifacts.example/flow", "https://artifacts.example/flow/stable/1/linux-amd64/aproximity-runner", false); err != nil {
		t.Fatal(err)
	}
	if err := Allow("https://artifacts.example/flow", "https://evil.example/aproximity-runner", false); err == nil {
		t.Fatal("foreign host accepted")
	}
	if err := Allow("https://artifacts.example/flow", "http://artifacts.example/runner", false); err == nil {
		t.Fatal("downgrade accepted")
	}
	if err := Allow("http://artifacts.internal/flow", "http://artifacts.internal/runner", false); err == nil {
		t.Fatal("cleartext accepted without the insecure opt-in")
	}
	if err := Allow("http://artifacts.internal/flow", "http://artifacts.internal/runner", true); err != nil {
		t.Fatal(err)
	}
	if err := Allow("https://169.254.169.254/latest", "https://169.254.169.254/latest", false); err == nil {
		t.Fatal("metadata address accepted")
	}
	if err := Allow("https://artifacts.example/flow", "https://user:pass@artifacts.example/runner", false); err == nil {
		t.Fatal("credential in URL accepted")
	}
}
