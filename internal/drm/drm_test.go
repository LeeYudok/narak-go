package drm

import (
	"errors"
	"testing"

	"narak/internal/detect"
)

const (
	fasooDoc  = "<!-- FasooSecureContainer --> body"
	drmoneDoc = "\x9B DRMONE  This Document"
	plainDoc  = "%PDF-1.7"
)

func TestCheckAndDecrypt(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		vendor  detect.Type
		ok      bool
		wantErr error
	}{
		{"fasoo", fasooDoc, detect.FasooDRM, true, ErrNotImplemented},
		{"drmone", drmoneDoc, detect.DRMONE, true, ErrNotImplemented},
		{"plain", plainDoc, detect.Unknown, false, ErrNotProtected},
		{"empty", "", detect.Unknown, false, ErrNotProtected},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if vendor, ok := Check([]byte(tc.data)); vendor != tc.vendor || ok != tc.ok {
				t.Errorf("Check = %v, %v, want %v, %v", vendor, ok, tc.vendor, tc.ok)
			}
			if out, err := Decrypt([]byte(tc.data)); out != nil || !errors.Is(err, tc.wantErr) {
				t.Errorf("Decrypt = %q, %v, want error %v", out, err, tc.wantErr)
			}
		})
	}
}

func TestEncrypt(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		vendor  detect.Type
		wantErr error
	}{
		{"fasoo", plainDoc, detect.FasooDRM, ErrNotImplemented},
		{"drmone", plainDoc, detect.DRMONE, ErrNotImplemented},
		{"not a vendor", plainDoc, detect.PDF, ErrUnknownVendor},
		{"already protected", fasooDoc, detect.DRMONE, ErrAlreadyProtected},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if out, err := Encrypt([]byte(tc.data), tc.vendor); out != nil || !errors.Is(err, tc.wantErr) {
				t.Errorf("Encrypt = %q, %v, want error %v", out, err, tc.wantErr)
			}
		})
	}
}
