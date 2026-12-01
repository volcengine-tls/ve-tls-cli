//go:build darwin && !cgo

package securestore

import (
	"context"
	"fmt"
)

func newProtector(_ *Store, _ ProtectionOptions) Protector {
	return aesProtector{key: func(context.Context, bool) ([]byte, error) {
		return nil, fmt.Errorf("%w: use a macOS build with Keychain support (CGO_ENABLED=1)", ErrKeyUnavailable)
	}}
}
