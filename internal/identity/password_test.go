package identity

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("correct horse battery", hash) {
		t.Fatal("expected match")
	}
	if VerifyPassword("correct horse battery!", hash) {
		t.Fatal("expected mismatch")
	}
	if VerifyPassword("correct horse battery", "not-a-hash") {
		t.Fatal("malformed hash matched")
	}
}

func TestSameSecretIgnoresLength(t *testing.T) {
	if !SameSecret("local-bootstrap-token", "local-bootstrap-token") {
		t.Fatal("equal secrets")
	}
	if SameSecret("local-bootstrap-token", "local-bootstrap-token-x") {
		t.Fatal("unequal secrets")
	}
	if SameSecret("", "x") {
		t.Fatal("empty matched")
	}
}

func TestTemporaryPasswordLength(t *testing.T) {
	password, err := TemporaryPassword()
	if err != nil {
		t.Fatal(err)
	}
	if len(password) != 20 {
		t.Fatalf("length %d", len(password))
	}
}
