// Package encryption encrypts short strings (tokens, ids, personal data) with a key shared
// through the environment, so any service that has the same key can decrypt them.
//
// The format is fixed, so a value encrypted by one project decrypts in another, and in
// other languages:
//
//	key   = HKDF-SHA256(secret = ENCRYPTION_KEY, salt = none, info = "pkg/encryption:aes-256-gcm:v1", length = 32)
//	value = base64url-without-padding( 0x01 || nonce (12 bytes) || AES-256-GCM ciphertext and tag (16 bytes) )
//
// Every call uses a new random nonce, so encrypting the same text twice gives different
// values. Encrypted values therefore cannot be compared or searched in a database.
package encryption

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

const (
	// MinKeyLength is the shortest ENCRYPTION_KEY accepted, in bytes. `openssl rand -hex 32`
	// prints 64 characters.
	MinKeyLength = 32

	version1 byte = 1
	// hkdfInfo must never change: it is part of the key, so changing it makes every value
	// encrypted so far unreadable. It must also stay the same in every project.
	hkdfInfo = "pkg/encryption:aes-256-gcm:v1"
	keySize  = 32 // AES-256
)

var (
	// ErrKeyTooShort is returned by New when the key is shorter than MinKeyLength.
	ErrKeyTooShort = fmt.Errorf("encryption: key must be at least %d bytes", MinKeyLength)
	// ErrInvalidValue is returned by Decrypt when the value is malformed, was encrypted
	// with another key, or was changed after encryption.
	ErrInvalidValue = errors.New("encryption: invalid or tampered value")
)

var encoding = base64.RawURLEncoding

// Encryptor encrypts and decrypts with one key. It is safe for concurrent use.
type Encryptor struct {
	aead cipher.AEAD
}

// New returns an Encryptor for key, normally the value of ENCRYPTION_KEY. Every service
// that must read the values needs the same key.
func New(key string) (*Encryptor, error) {
	if len(key) < MinKeyLength {
		return nil, ErrKeyTooShort
	}

	derived, err := hkdf.Key(sha256.New, []byte(key), nil, hkdfInfo, keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &Encryptor{aead: aead}, nil
}

// Encrypt returns plaintext encrypted and encoded as URL-safe base64, safe to put in a URL,
// a header, JSON or a VARCHAR/TEXT column. A plaintext of n bytes becomes
// ceil((n + 29) * 4 / 3) characters, e.g. 15 bytes -> 59 characters.
func (e *Encryptor) Encrypt(plaintext string) (string, error) {
	nonceSize := e.aead.NonceSize()
	out := make([]byte, 1+nonceSize, 1+nonceSize+len(plaintext)+e.aead.Overhead())
	out[0] = version1
	if _, err := rand.Read(out[1:]); err != nil {
		return "", err
	}

	// The version byte is authenticated too, so it cannot be changed without Decrypt noticing.
	out = e.aead.Seal(out, out[1:], []byte(plaintext), out[:1])
	return encoding.EncodeToString(out), nil
}

// Decrypt reverses Encrypt. It returns ErrInvalidValue when value is not valid base64, was
// encrypted with another key, or was modified.
func (e *Encryptor) Decrypt(value string) (string, error) {
	raw, err := encoding.DecodeString(value)
	if err != nil {
		return "", ErrInvalidValue
	}

	nonceSize := e.aead.NonceSize()
	if len(raw) < 1+nonceSize+e.aead.Overhead() || raw[0] != version1 {
		return "", ErrInvalidValue
	}

	plaintext, err := e.aead.Open(nil, raw[1:1+nonceSize], raw[1+nonceSize:], raw[:1])
	if err != nil {
		return "", ErrInvalidValue
	}
	return string(plaintext), nil
}
