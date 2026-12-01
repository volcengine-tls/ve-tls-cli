//go:build !darwin && !windows

package securestore

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

func newProtector(store *Store, options ProtectionOptions) Protector {
	path := filepath.Join(store.root, "master.key")
	return aesProtector{key: func(ctx context.Context, create bool) ([]byte, error) {
		key, err := readProtectionKey(path)
		if !create || !errors.Is(err, ErrKeyMissing) {
			return key, err
		}

		// Different sessions can be created concurrently in the same directory.
		// Keep the directory key stable across every process that writes them.
		err = store.WithLock(ctx, options.Namespace, "master.key", func() error {
			key, err = readProtectionKey(path)
			if !errors.Is(err, ErrKeyMissing) {
				return err
			}
			key = make([]byte, protectionKeySize)
			if _, err := rand.Read(key); err != nil {
				return err
			}
			return UpdateFile(path, 0o600, func([]byte) ([]byte, error) {
				return key, nil
			})
		})
		if err != nil {
			return nil, errors.Join(ErrKeyUnavailable, err)
		}
		return key, nil
	}}
}

func readProtectionKey(path string) ([]byte, error) {
	if err := ValidatePrivateFile(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrKeyMissing
		}
		return nil, errors.Join(ErrKeyUnavailable, err)
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Join(ErrKeyUnavailable, err)
	}
	if len(key) != protectionKeySize {
		return nil, ErrKeyUnavailable
	}
	return key, nil
}
