// Package drm checks documents for a DRM wrapper and is the place to add
// vendor encryption. Decrypt and Encrypt validate their input and dispatch by
// vendor, but no vendor cipher is implemented yet: both return
// ErrNotImplemented. The converters do not call this package.
package drm

import (
	"errors"
	"fmt"

	"narak/internal/detect"
)

var (
	// ErrNotImplemented reports a DRM vendor whose cipher is not written yet.
	ErrNotImplemented = errors.New("drm: not implemented")
	// ErrNotProtected reports a document without a DRM wrapper.
	ErrNotProtected = errors.New("drm: document is not DRM-protected")
	// ErrAlreadyProtected reports a document that already has a DRM wrapper.
	ErrAlreadyProtected = errors.New("drm: document is already DRM-protected")
	// ErrUnknownVendor reports a type that is not a DRM vendor.
	ErrUnknownVendor = errors.New("drm: unknown DRM vendor")
)

// Check reports the DRM vendor (detect.FasooDRM or detect.DRMONE) wrapping
// data. ok is false when data has no known DRM wrapper.
func Check(data []byte) (vendor detect.Type, ok bool) {
	t := detect.FromBytes(data, int64(len(data)))
	if t != detect.FasooDRM && t != detect.DRMONE {
		return detect.Unknown, false
	}
	return t, true
}

// Decrypt returns the original document inside the DRM-wrapped data.
func Decrypt(data []byte) ([]byte, error) {
	vendor, ok := Check(data)
	if !ok {
		return nil, ErrNotProtected
	}
	if vendor == detect.FasooDRM {
		return decryptFasoo(data)
	}
	return decryptDRMONE(data)
}

// Encrypt wraps the plain document data with the DRM of vendor.
func Encrypt(data []byte, vendor detect.Type) ([]byte, error) {
	if _, ok := Check(data); ok {
		return nil, ErrAlreadyProtected
	}
	switch vendor {
	case detect.FasooDRM:
		return encryptFasoo(data)
	case detect.DRMONE:
		return encryptDRMONE(data)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnknownVendor, vendor)
	}
}

// TODO(#21): the four functions below are placeholders for the vendor ciphers.

func decryptFasoo(_ []byte) ([]byte, error) {
	return nil, fmt.Errorf("decrypt %s: %w", detect.FasooDRM, ErrNotImplemented)
}

func encryptFasoo(_ []byte) ([]byte, error) {
	return nil, fmt.Errorf("encrypt %s: %w", detect.FasooDRM, ErrNotImplemented)
}

func decryptDRMONE(_ []byte) ([]byte, error) {
	return nil, fmt.Errorf("decrypt %s: %w", detect.DRMONE, ErrNotImplemented)
}

func encryptDRMONE(_ []byte) ([]byte, error) {
	return nil, fmt.Errorf("encrypt %s: %w", detect.DRMONE, ErrNotImplemented)
}
