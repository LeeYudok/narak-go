package oleutil

import (
	"errors"
	"runtime"
	"testing"

	ole "narak/cmd/internal/ole"
)

func assertNotImpl(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: got nil error, want E_NOTIMPL on non-Windows", name)
	}
	var oleErr *ole.OleError
	if !errors.As(err, &oleErr) {
		t.Fatalf("%s: error type = %T (%v), want *ole.OleError", name, err, err)
	}
	if oleErr.Code() != ole.E_NOTIMPL {
		t.Errorf("%s: code = 0x%X, want E_NOTIMPL (0x%X)", name, oleErr.Code(), ole.E_NOTIMPL)
	}
}

func assertPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("%s: expected panic, did not panic", name)
		}
	}()
	fn()
}

func TestOleutilNonWindowsContracts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows stub contract test")
	}

	if _, err := ClassIDFrom("Scripting.FileSystemObject"); err != nil {
		assertNotImpl(t, "ClassIDFrom", err)
	} else {
		t.Fatal("ClassIDFrom unexpectedly succeeded on non-Windows")
	}

	_, err := CreateObject("Scripting.FileSystemObject")
	assertNotImpl(t, "CreateObject", err)

	_, err = GetActiveObject("Scripting.FileSystemObject")
	assertNotImpl(t, "GetActiveObject", err)

	disp := &ole.IDispatch{}

	_, err = CallMethod(disp, "Ping", 1)
	assertNotImpl(t, "CallMethod", err)

	_, err = GetProperty(disp, "Count")
	assertNotImpl(t, "GetProperty", err)

	_, err = PutProperty(disp, "Visible", true)
	assertNotImpl(t, "PutProperty", err)

	_, err = PutPropertyRef(disp, "Target", disp)
	assertNotImpl(t, "PutPropertyRef", err)

	assertPanics(t, "MustCallMethod", func() { MustCallMethod(disp, "Ping") })
	assertPanics(t, "MustGetProperty", func() { MustGetProperty(disp, "Count") })
	assertPanics(t, "MustPutProperty", func() { MustPutProperty(disp, "Visible", true) })
	assertPanics(t, "MustPutPropertyRef", func() { MustPutPropertyRef(disp, "Target", disp) })

	err = ForEach(disp, func(v *ole.VARIANT) error { return nil })
	assertNotImpl(t, "ForEach", err)

	cookie, err := ConnectObject(disp, ole.IID_IDispatch, struct{}{})
	if cookie != 0 {
		t.Errorf("ConnectObject cookie = %d, want 0", cookie)
	}
	assertNotImpl(t, "ConnectObject", err)
}
