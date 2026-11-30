package ai

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
)

var (
	ErrInvalidEncryptionKey = errors.New("AI encryption key must be exactly 32 bytes")
	ErrInvalidNonce         = errors.New("invalid encryption nonce")
	ErrDecryptionFailed     = errors.New("failed to decrypt provider credential")
)

type CredentialCipher struct {
	aead cipher.AEAD
}

func NewCredentialCipher(key []byte) (*CredentialCipher, error) {
	if len(key) != 32 {
		return nil, ErrInvalidEncryptionKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM cipher: %w", err)
	}

	return &CredentialCipher{aead: aead}, nil
}

// Encrypt encrypts a provider API key and returns ciphertext and its nonce.
// Store both values in the database. Never reuse a nonce with the same key.
func (c *CredentialCipher) Encrypt(plaintext []byte) (ciphertext, nonce []byte, err error) {
	if c == nil || c.aead == nil {
		return nil, nil, errors.New("credential cipher is not initialized")
	}

	nonce = make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("generate encryption nonce: %w", err)
	}

	ciphertext = c.aead.Seal(nil, nonce, plaintext, nil)
	return ciphertext, nonce, nil
}

// Decrypt authenticates and decrypts a stored provider API key.
func (c *CredentialCipher) Decrypt(ciphertext, nonce []byte) ([]byte, error) {
	if c == nil || c.aead == nil {
		return nil, errors.New("credential cipher is not initialized")
	}

	if len(nonce) != c.aead.NonceSize() {
		return nil, ErrInvalidNonce
	}

	plaintext, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrDecryptionFailed
	}

	return plaintext, nil
}
