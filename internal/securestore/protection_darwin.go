//go:build cgo

package securestore

/*
#cgo LDFLAGS: -framework CoreFoundation -framework Security
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>
#include <stdlib.h>

static OSStatus findCredentialKey(const char *path, const char *service, const char *account, const UInt8 *key, CFIndex keyLength, CFTypeRef *result) {
	SecKeychainRef keychain = NULL;
	#pragma clang diagnostic push
	#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	OSStatus status = SecKeychainOpen(path, &keychain);
	#pragma clang diagnostic pop
	if (status != errSecSuccess) {
		return status;
	}
	CFStringRef name = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFStringRef serviceName = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFMutableDictionaryRef query = CFDictionaryCreateMutable(NULL, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(query, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(query, kSecAttrService, serviceName);
	CFDictionarySetValue(query, kSecAttrAccount, name);
	// Request non-interactive SecItem behavior when supported by the Keychain.
	#pragma clang diagnostic push
	#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	CFDictionarySetValue(query, kSecUseAuthenticationUI, kSecUseAuthenticationUIFail);
	#pragma clang diagnostic pop
	CFRelease(name);
	CFRelease(serviceName);

	if (key == NULL) {
		const void *items[] = {keychain};
		CFArrayRef search = CFArrayCreate(NULL, items, 1, &kCFTypeArrayCallBacks);
		CFDictionarySetValue(query, kSecMatchSearchList, search);
		CFRelease(search);
		CFDictionarySetValue(query, kSecReturnData, kCFBooleanTrue);
		status = SecItemCopyMatching(query, result);
	} else {
		CFDictionarySetValue(query, kSecUseKeychain, keychain);
		CFDataRef data = CFDataCreate(NULL, key, keyLength);
		CFDictionarySetValue(query, kSecValueData, data);
		CFRelease(data);
		status = SecItemAdd(query, NULL);
	}
	CFRelease(query);
	CFRelease(keychain);
	return status;
}

*/
import "C"

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"unsafe"
)

func newProtector(store *Store, options ProtectionOptions) Protector {
	account := DigestKey(store.root)
	return aesProtector{key: func(_ context.Context, create bool) ([]byte, error) {
		// Resolve the login keychain from the macOS user record so a shell's
		// HOME override cannot send Security.framework into keychain setup.
		owner, err := user.Current()
		if err != nil {
			return nil, errors.Join(ErrKeyUnavailable, err)
		}
		keychainPath := filepath.Join(owner.HomeDir, "Library", "Keychains", "login.keychain-db")
		if _, err := os.Stat(keychainPath); err != nil {
			return nil, errors.Join(ErrKeyUnavailable, err)
		}
		path := C.CString(keychainPath)
		defer C.free(unsafe.Pointer(path))
		keyService := C.CString(options.KeychainService)
		defer C.free(unsafe.Pointer(keyService))
		name := C.CString(account)
		defer C.free(unsafe.Pointer(name))

		var result C.CFTypeRef
		status := C.findCredentialKey(path, keyService, name, nil, 0, &result)
		if status == C.errSecItemNotFound && create {
			key := make([]byte, protectionKeySize)
			if _, err := rand.Read(key); err != nil {
				return nil, err
			}
			status = C.findCredentialKey(path, keyService, name, (*C.UInt8)(unsafe.Pointer(&key[0])), protectionKeySize, nil)
			if status == C.errSecSuccess {
				return key, nil
			}
			clear(key)
			if status == C.errSecDuplicateItem {
				status = C.findCredentialKey(path, keyService, name, nil, 0, &result)
			}
		}
		switch status {
		case C.errSecItemNotFound:
			return nil, ErrKeyMissing
		case C.errSecInteractionNotAllowed:
			return nil, ErrKeyLocked
		case C.errSecSuccess:
			defer C.CFRelease(result)
			data := C.CFDataRef(result)
			if C.CFDataGetLength(data) != protectionKeySize {
				return nil, ErrKeyUnavailable
			}
			return C.GoBytes(unsafe.Pointer(C.CFDataGetBytePtr(data)), protectionKeySize), nil
		default:
			return nil, fmt.Errorf("%w (Keychain status %d)", ErrKeyUnavailable, status)
		}
	}}
}
