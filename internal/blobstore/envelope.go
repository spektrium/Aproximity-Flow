package blobstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// ClassKeyID identifies the key and its domain without disclosing key material.
func ClassKeyID(class string, master []byte) string {
	sum := sha256.Sum256(master)
	return class + ":" + hex.EncodeToString(sum[:8])
}

func ClassCipher(class string, master []byte) (cipher.AEAD, error) {
	if len(master) != 32 {
		return nil, errors.New("storage encryption key unavailable")
	}
	key, err := hkdf.Key(sha256.New, master, nil, "aproximity/blob/"+class, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
