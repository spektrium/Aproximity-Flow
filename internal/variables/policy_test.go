package variables

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSecretPolicy(t *testing.T) {
	lab := uuid.New()
	for _, tc := range []struct {
		name   string
		policy Policy
		access jobAccess
		want   bool
	}{
		{"verified ordinary ref and runner", Policy{}, jobAccess{trustReason: "ref_not_protected"}, true},
		{"pull request", Policy{}, jobAccess{trustReason: "pull_request"}, false},
		{"unverified source", Policy{}, jobAccess{trustReason: "webhook_unverified"}, false},
		{"production ordinary ref", defaultPolicy(), jobAccess{runnerProtected: true, trustReason: "ref_not_protected"}, false},
		{"production ordinary runner", defaultPolicy(), jobAccess{refProtected: true}, false},
		{"production", defaultPolicy(), jobAccess{refProtected: true, runnerProtected: true}, true},
		{"only refs", Policy{ProtectedRefsOnly: true}, jobAccess{refProtected: true}, true},
		{"only runners", Policy{ProtectedRunnersOnly: true}, jobAccess{runnerProtected: true, trustReason: "ref_not_protected"}, true},
		{"allowed environment", Policy{Environments: []uuid.UUID{lab}}, jobAccess{trustReason: "ref_not_protected", environment: lab}, true},
		{"missing environment", Policy{Environments: []uuid.UUID{lab}}, jobAccess{trustReason: "ref_not_protected"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.policy.denial(tc.access) == ""; got != tc.want {
				t.Fatalf("permits = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestSecretStoragePreservesMultilineBytes(t *testing.T) {
	store := Store{Key: bytes.Repeat([]byte{1}, 32)}
	value := "first line\r\n\r\nsecond line\n"
	for _, delivery := range []string{"env", "file"} {
		clear, sealed, key, err := store.encodeValue(value, true, delivery)
		if clear != "" || key == "" || err != nil || bytes.Contains(sealed, []byte(value)) {
			t.Fatalf("unsafe storage or encoding error %v", err)
		}
		decoded, err := open(store.Key, sealed)
		if err != nil || string(decoded) != value {
			t.Fatal("secret bytes changed")
		}
	}
	for _, name := range []string{"TF_VAR_proxmox_api_token", "Name", "name"} {
		if !nameOK(name) {
			t.Fatalf("rejected shell identifier %s", name)
		}
	}
	for _, name := range []string{"AFLOW_SHA", "A B", "NAME=VALUE", "2NAME", strings.Repeat("x", 65)} {
		if nameOK(name) {
			t.Fatalf("accepted invalid or reserved identifier %s", name)
		}
	}
}

func TestStreamMasksCredentialsAcrossBoundaries(t *testing.T) {
	var output bytes.Buffer
	r := NewRedactor(&output, []string{"private-token", "token-value", "first line\r\nsecond line\n"})
	for _, chunk := range []string{"before pri", "vate-", "token-val", "ue after\nfirst", " line\r\nsecond", " line\nend"} {
		if _, err := r.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "before *** after\n***end"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
	if matched, err := ContainsSecret(strings.NewReader("second line"), []string{"first line\nsecond line\n"}); err != nil || !matched {
		t.Fatalf("standalone credential line was not detected: %v", err)
	}
}
