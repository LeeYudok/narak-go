//go:build windows
// +build windows

package ole

import (
	"errors"
	"testing"
)

func TestIUnknown(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Error(r)
		}
	}()

	var err error

	err = CoInitialize(0)
	if err != nil {
		t.Fatal(err)
	}

	defer CoUninitialize()

	var unknown *IUnknown

	// oleutil.CreateObject()
	unknown, err = CreateInstance(CLSID_COMEchoTestObject, IID_IUnknown)
	if err != nil {
		var oleErr *OleError
		if errors.As(err, &oleErr) && oleErr.Code() == 0x80040154 {
			t.Skipf("COM test server not registered: %v", err)
		}
		t.Fatal(err)
		return
	}
	unknown.Release()
}
