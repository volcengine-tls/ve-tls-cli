package securestore

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

const protectionKeySize = 32

var (
	ErrKeyMissing        = errors.New("credential encryption key is missing")
	ErrKeyLocked         = errors.New("macOS Keychain requires user authorization")
	ErrKeyUnavailable    = errors.New("credential encryption key is unavailable")
	ErrCiphertextInvalid = errors.New("invalid encrypted credential data")
)

// Protector encrypts and authenticates local credential records.
type Protector interface {
	Prepare(context.Context) error
	Seal(aad, data []byte) ([]byte, error)
	Open(aad, data []byte) ([]byte, error)
}

type ProtectionOptions struct {
	Namespace       string
	KeychainService string
}

// Protector selects the platform backend for this store. Namespace scopes
// the file-key lock and KeychainService scopes the macOS item.
func (s *Store) Protector(options ProtectionOptions) (Protector, error) {
	if s.rootErr != nil {
		return nil, s.rootErr
	}
	return newProtector(s, options), nil
}

// aesProtector uses the same format with a file key or a macOS Keychain key.
type aesProtector struct {
	key func(context.Context, bool) ([]byte, error)
}

func (p aesProtector) Prepare(ctx context.Context) error {
	key, err := p.key(ctx, true)
	clear(key)
	return err
}

func (p aesProtector) Seal(aad, data []byte) ([]byte, error) {
	aead, err := p.aead(true)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, data, aad), nil
}

func (p aesProtector) Open(aad, data []byte) ([]byte, error) {
	aead, err := p.aead(false)
	if err != nil {
		return nil, err
	}
	size := aead.NonceSize()
	if len(data) < size+aead.Overhead() {
		return nil, ErrCiphertextInvalid
	}
	plain, err := aead.Open(nil, data[:size], data[size:], aad)
	if err != nil {
		return nil, ErrCiphertextInvalid
	}
	return plain, nil
}

func (p aesProtector) aead(create bool) (cipher.AEAD, error) {
	key, err := p.key(context.Background(), create)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.Join(ErrKeyUnavailable, err)
	}
	return cipher.NewGCM(block)
}
