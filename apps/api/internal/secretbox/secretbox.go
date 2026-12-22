// Package secretbox encrypts the few secrets the control plane has to keep, so
// that a copy of the database alone does not reveal them.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

// MinSecret is the shortest deployment secret accepted.
const MinSecret = 32

var (
	ErrNoSecret = errors.New("PULSE_SESSION_SECRET is missing or shorter than 32 characters")
	ErrOpen     = errors.New("the stored secret cannot be decrypted; PULSE_SESSION_SECRET has probably changed")
)

// Box seals values with AES-256-GCM.
type Box struct{ aead cipher.AEAD }

// New derives a key for one purpose from the deployment secret, which must be
// random: there is no password stretching here.
func New(secret, purpose string) (*Box, error) {
	if len(secret) < MinSecret {
		return nil, ErrNoSecret
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(purpose))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plain. The result only opens again with the same owner, so a
// value copied to another row is useless there.
func (b *Box) Seal(plain []byte, owner string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, []byte(owner)), nil
}

func (b *Box) Open(sealed []byte, owner string) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return nil, ErrOpen
	}
	plain, err := b.aead.Open(nil, sealed[:n], sealed[n:], []byte(owner))
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
