package securestore

import (
	"bytes"
	"context"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

func newProtector(_ *Store, _ ProtectionOptions) Protector {
	return dpapiProtector{}
}

// DPAPI binds ciphertext to the current Windows user and uses AAD as optional
// entropy. It stores no separate key file.
type dpapiProtector struct{}

func (p dpapiProtector) Prepare(context.Context) error {
	_, err := p.Seal([]byte("prepare"), []byte("volclog"))
	return err
}

func (dpapiProtector) Seal(aad, data []byte) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(data)), Data: unsafe.SliceData(data)}
	entropy := windows.DataBlob{Size: uint32(len(aad)), Data: unsafe.SliceData(aad)}
	var output windows.DataBlob
	if err := windows.CryptProtectData(&input, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return nil, errors.Join(ErrKeyUnavailable, err)
	}
	return copyDPAPIResult(output), nil
}

func (dpapiProtector) Open(aad, data []byte) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(data)), Data: unsafe.SliceData(data)}
	entropy := windows.DataBlob{Size: uint32(len(aad)), Data: unsafe.SliceData(aad)}
	var output windows.DataBlob
	if err := windows.CryptUnprotectData(&input, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return nil, errors.Join(ErrCiphertextInvalid, err)
	}
	return copyDPAPIResult(output), nil
}

func copyDPAPIResult(blob windows.DataBlob) []byte {
	data := unsafe.Slice(blob.Data, blob.Size)
	result := bytes.Clone(data)
	clear(data)
	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(blob.Data)))
	return result
}
