package console

import (
	"errors"

	"github.com/volcengine-tls/ve-tls-cli/internal/securestore"
)

const cacheHeader = "volclog-console-cache\x00\x01"

var (
	ErrLegacyCache         = errors.New("legacy plaintext console login cache")
	errCacheKeyMissing     = securestore.ErrKeyMissing
	errCacheKeyLocked      = securestore.ErrKeyLocked
	errCacheKeyUnavailable = securestore.ErrKeyUnavailable
	errCacheInvalid        = securestore.ErrCiphertextInvalid
)

// CacheRecovery describes a local cache failure without rendering secret data.
// An empty state means the caller should use its existing generic diagnostic.
func CacheRecovery(err error) (state, action string) {
	switch {
	case errors.Is(err, ErrLegacyCache):
		return "legacy_plaintext", "Run volclog login with this profile to upgrade the session"
	case errors.Is(err, errCacheKeyMissing):
		return "key_missing", "Run volclog logout for this profile, then volclog login"
	case errors.Is(err, errCacheKeyLocked):
		return "key_locked", "Unlock the macOS login Keychain and authorize this executable"
	case errors.Is(err, errCacheKeyUnavailable):
		return "key_unavailable", "Check the cache key permissions or unlock the system credential store"
	case errors.Is(err, errCacheInvalid):
		return "cache_invalid", "Run volclog logout for this profile, then volclog login"
	default:
		return "", ""
	}
}
