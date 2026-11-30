package ai

import (
	"bytes"
	"testing"
)

func TestCredentialCipherEncryptDecrypt(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)

	cipher, err := NewCredentialCipher(key)
	if err != nil {
		t.Fatalf("create cipher: %v", err)
	}

	original := []byte("test-provider-api-key")

	encrypted, nonce, err := cipher.Encrypt(original)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	if bytes.Equal(encrypted, original) {
		t.Fatal("ciphertext should not equal plaintext")
	}

	decrypted, err := cipher.Decrypt(encrypted, nonce)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}

	if !bytes.Equal(decrypted, original) {
		t.Fatal("decrypted value does not match original")
	}
}

func TestCredentialCipherUsesDifferentNonces(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)

	cipher, err := NewCredentialCipher(key)
	if err != nil {
		t.Fatalf("create cipher: %v", err)
	}

	_, nonce1, err := cipher.Encrypt([]byte("same-key"))
	if err != nil {
		t.Fatal(err)
	}

	_, nonce2, err := cipher.Encrypt([]byte("same-key"))
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(nonce1, nonce2) {
		t.Fatal("expected different nonces")
	}
}

func TestCredentialCipherRejectsInvalidKey(t *testing.T) {
	_, err := NewCredentialCipher([]byte("too-short"))
	if err != ErrInvalidEncryptionKey {
		t.Fatalf("expected ErrInvalidEncryptionKey, got %v", err)
	}
}

func TestCredentialCipherRejectsTamperedCiphertext(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)

	cipher, err := NewCredentialCipher(key)
	if err != nil {
		t.Fatal(err)
	}

	encrypted, nonce, err := cipher.Encrypt([]byte("provider-key"))
	if err != nil {
		t.Fatal(err)
	}

	encrypted[0] ^= 0xff

	_, err = cipher.Decrypt(encrypted, nonce)
	if err != ErrDecryptionFailed {
		t.Fatalf("expected ErrDecryptionFailed, got %v", err)
	}
}
