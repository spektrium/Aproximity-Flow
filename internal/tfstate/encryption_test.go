package tfstate

import (
	"bytes"
	"testing"

	"aproximity.dev/flow/internal/variables"
)

func TestStateKeyRotationReadsLegacyAndDerivedVersions(t *testing.T) {
	old := bytes.Repeat([]byte{1}, 32)
	next := bytes.Repeat([]byte{2}, 32)
	s := &Store{Key: old}
	type version struct {
		id         string
		ciphertext []byte
	}
	var stored []version
	for _, id := range []string{variables.KeyID(old), stateKeyID(old)} {
		aead, err := s.stateAEAD(id)
		if err != nil {
			t.Fatal(err)
		}
		stored = append(stored, version{id, aead.Seal(nil, nil, []byte("state"), []byte("version-1"))})
	}
	legacy, _ := stateCipher(old)
	if _, err := legacy.Open(nil, nil, stored[1].ciphertext, []byte("version-1")); err == nil {
		t.Fatal("derived ciphertext decrypted with raw credential key")
	}
	s.Key, s.EncryptionKey, s.PreviousEncryptionKeys = next, next, [][]byte{old}
	for _, item := range stored {
		aead, err := s.stateAEAD(item.id)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := aead.Open(nil, nil, item.ciphertext, []byte("version-1"))
		if err != nil || string(raw) != "state" {
			t.Fatalf("read stored %s: %v", item.id, err)
		}
		if _, err := aead.Open(nil, nil, item.ciphertext, []byte("version-2")); err == nil {
			t.Fatal("ciphertext accepted for another version")
		}
	}
}
