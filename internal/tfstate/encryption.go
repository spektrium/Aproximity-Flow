package tfstate

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"

	"aproximity.dev/flow/internal/variables"
)

func (s *Store) currentEncryptionKey() []byte {
	if len(s.EncryptionKey) != 0 {
		return s.EncryptionKey
	}
	return s.Key
}

func stateKeyID(master []byte) string { return "state-v2:" + variables.KeyID(master) }

func (s *Store) stateAEAD(id string) (cipher.AEAD, error) {
	masters := append([][]byte{s.currentEncryptionKey(), s.Key}, s.PreviousEncryptionKeys...)
	for _, master := range masters {
		if len(master) != 32 {
			continue
		}
		switch id {
		case stateKeyID(master):
			key, err := hkdf.Key(sha256.New, master, nil, "aproximity/blob/infrastructure-state/v2", 32)
			if err != nil {
				return nil, err
			}
			return stateCipher(key)
		case variables.KeyID(master):
			return stateCipher(master)
		}
	}
	return nil, ErrUnavailable
}

func stateCipher(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
