package ole

import (
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"
)

func TestOleErrorMethods(t *testing.T) {
	e1 := NewError(E_NOTIMPL)
	if e1.Code() != E_NOTIMPL {
		t.Errorf("Code() = 0x%X, want 0x%X", e1.Code(), E_NOTIMPL)
	}
	if e1.Description() != "" || e1.SubError() != nil || e1.Unwrap() != nil {
		t.Errorf("unexpected extra fields on plain OleError")
	}
	if e1.Error() != e1.String() {
		t.Errorf("Error() != String()")
	}

	e2 := NewErrorWithDescription(E_FAIL, "custom detail")
	if e2.Description() != "custom detail" {
		t.Errorf("Description() = %q", e2.Description())
	}
	if !strings.Contains(e2.String(), "(custom detail)") {
		t.Errorf("String() = %q, want (custom detail)", e2.String())
	}

	root := errors.New("inner")
	e3 := NewErrorWithSubError(E_INVALIDARG, "wrapped", root)
	if e3.SubError() != root || !errors.Is(e3, root) {
		t.Errorf("SubError/Unwrap mismatch")
	}
}

func TestVTString(t *testing.T) {
	cases := []struct {
		vt   VT
		want string
	}{
		{VT_EMPTY, "VT_EMPTY"},
		{VT_BSTR, "VT_BSTR"},
		{VT_I1, "VT_I1"},
		{VT_LPWSTR, "VT_LPWSTR"},
		{VT_RECORD, "VT_RECORD"},
		{VT_FILETIME, "VT_FILETIME"},
		{VT_BSTR_BLOB, "VT_BSTR_BLOB"},
		{VT_ARRAY, "VT_ARRAY"},
		{VT_BYREF, "VT_BYREF"},
		{VT_RESERVED, "VT_RESERVED"},
		{VT_ILLEGAL, "VT_ILLEGAL"},
		{VT(999), "VT(999)"},
	}
	for _, tc := range cases {
		if got := tc.vt.String(); got != tc.want {
			t.Errorf("VT(%d).String() = %q, want %q", tc.vt, got, tc.want)
		}
	}
}

func TestVariantValuesAndConversions(t *testing.T) {
	f32Bits := int64(math.Float32bits(3.5))
	f64Bits := int64(math.Float64bits(6.25))

	cases := []struct {
		name string
		v    VARIANT
		want any
	}{
		{"I1", NewVariant(VT_I1, -5), int8(-5)},
		{"UI1", NewVariant(VT_UI1, 7), uint8(7)},
		{"I2", NewVariant(VT_I2, -12), int16(-12)},
		{"UI2", NewVariant(VT_UI2, 12), uint16(12)},
		{"I4", NewVariant(VT_I4, -100), int32(-100)},
		{"UI4", NewVariant(VT_UI4, 100), uint32(100)},
		{"I8", NewVariant(VT_I8, -1000), int64(-1000)},
		{"UI8", NewVariant(VT_UI8, 1000), uint64(1000)},
		{"INT", NewVariant(VT_INT, 42), int(42)},
		{"UINT", NewVariant(VT_UINT, 42), uint(42)},
		{"INT_PTR", NewVariant(VT_INT_PTR, 16), uintptr(16)},
		{"UINT_PTR", NewVariant(VT_UINT_PTR, 32), uintptr(32)},
		{"R4", NewVariant(VT_R4, f32Bits), float32(3.5)},
		{"R8", NewVariant(VT_R8, f64Bits), float64(6.25)},
		{"BOOL_true", NewVariant(VT_BOOL, 0xffff), true},
		{"BOOL_false", NewVariant(VT_BOOL, 0), false},
		{"EMPTY", NewVariant(VT_EMPTY, 0), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.Value(); got != tc.want {
				t.Errorf("Value() = %#v (%T), want %#v (%T)", got, got, tc.want, tc.want)
			}
		})
	}

	// Non-matching conversions return nil / empty string.
	empty := NewVariant(VT_EMPTY, 0)
	if empty.ToIUnknown() != nil || empty.ToIDispatch() != nil || empty.ToArray() != nil || empty.ToString() != "" {
		t.Errorf("empty variant conversions should return zero values")
	}

	// Matching pointer conversions
	unk := &IUnknown{}
	vUnk := NewVariant(VT_UNKNOWN, int64(uintptr(unsafe.Pointer(unk))))
	if vUnk.ToIUnknown() != unk || vUnk.Value() != unk {
		t.Errorf("VT_UNKNOWN conversion mismatch")
	}
	disp := &IDispatch{}
	vDisp := NewVariant(VT_DISPATCH, int64(uintptr(unsafe.Pointer(disp))))
	if vDisp.ToIDispatch() != disp || vDisp.Value() != disp {
		t.Errorf("VT_DISPATCH conversion mismatch")
	}
	sa := &SafeArray{}
	vSA := NewVariant(VT_SAFEARRAY, int64(uintptr(unsafe.Pointer(sa))))
	if conv := vSA.ToArray(); conv == nil || conv.Array != sa {
		t.Errorf("VT_SAFEARRAY ToArray mismatch")
	}
	vArr := NewVariant(VT_ARRAY|VT_I4, int64(uintptr(unsafe.Pointer(sa))))
	if conv := vArr.ToArray(); conv == nil || conv.Array != sa {
		t.Errorf("VT_ARRAY ToArray mismatch")
	}
	vBstr := NewVariant(VT_BSTR, 0)
	if vBstr.Value() != "" {
		t.Errorf("VT_BSTR(0).Value() = %q, want empty", vBstr.Value())
	}
	if runtime.GOOS != "windows" {
		vDate := NewVariant(VT_DATE, 123)
		if got := vDate.Value(); got != float64(123) {
			t.Errorf("VT_DATE fallback on non-Windows = %#v, want 123.0", got)
		}
		if err := empty.Clear(); err == nil {
			t.Errorf("Clear on non-Windows expected E_NOTIMPL")
		}
	}
}

func TestUtilityStringAndHResultHelpers(t *testing.T) {
	cstr := append([]byte("hello-ole"), 0)
	if got := BytePtrToString(&cstr[0]); got != "hello-ole" {
		t.Errorf("BytePtrToString = %q, want hello-ole", got)
	}

	u16 := append(utf16.Encode([]rune("한글OK")), 0)
	if got := UTF16PtrToString(&u16[0]); got != "한글OK" {
		t.Errorf("UTF16PtrToString = %q, want 한글OK", got)
	}
	if got := LpOleStrToString(nil); got != "" {
		t.Errorf("LpOleStrToString(nil) = %q, want empty", got)
	}
	if got := lpOleStrLen(nil); got != 0 {
		t.Errorf("lpOleStrLen(nil) = %d, want 0", got)
	}
	if got := BstrToString(nil); got != "" {
		t.Errorf("BstrToString(nil) = %q, want empty", got)
	}
	if err := convertHresultToError(0, 0, nil); err != nil {
		t.Errorf("convertHresultToError(0) = %v, want nil", err)
	}
	if err := convertHresultToError(E_FAIL, 0, nil); err == nil {
		t.Errorf("convertHresultToError(E_FAIL) = nil, want error")
	}
}

func TestExcepInfoMethods(t *testing.T) {
	ex := EXCEPINFO{wCode: 0x12, scode: 0x80020009}
	if ex.WCode() != 0x12 || ex.SCODE() != 0x80020009 {
		t.Errorf("WCode=%#x SCODE=%#x", ex.WCode(), ex.SCODE())
	}
	if s := ex.String(); !strings.Contains(s, "wCode: 0x12") || !strings.Contains(s, "bstrSource: <nil>") {
		t.Errorf("EXCEPINFO.String() = %q", s)
	}
	if msg := ex.Error(); !strings.Contains(msg, "0x12") {
		t.Errorf("EXCEPINFO.Error() = %q", msg)
	}

	var ex2 EXCEPINFO
	if runtime.GOOS == "windows" {
		ex2 = EXCEPINFO{
			bstrSource:      (*uint16)(unsafe.Pointer(SysAllocString(""))),
			bstrDescription: (*uint16)(unsafe.Pointer(SysAllocString(""))),
			bstrHelpFile:    (*uint16)(unsafe.Pointer(SysAllocString(""))),
			scode:           0x80004005,
		}
	} else {
		u := uint16(0)
		ex2 = EXCEPINFO{bstrSource: &u, bstrDescription: &u, bstrHelpFile: &u, scode: 0x80004005}
	}
	ex2.renderStrings()
	if ex2.Error() != "" {
		t.Errorf("EXCEPINFO with empty bstrDescription = %q", ex2.Error())
	}
	ex2.Clear()
	if ex2.bstrSource != nil || ex2.bstrDescription != nil || ex2.bstrHelpFile != nil {
		t.Errorf("EXCEPINFO.Clear did not nil BSTR pointers")
	}
}

func TestNonWindowsStubContracts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows stub contract test")
	}

	// COM func stubs
	CoUninitialize()
	CoTaskMemFree(0)
	copyMemory(nil, nil, 0)
	_ = GetUserDefaultLCID()
	_ = DispatchMessage(&Msg{})
	if s := SysAllocString("a"); s == nil || *s != 0 {
		t.Errorf("SysAllocString stub unexpected")
	}
	if s := SysAllocStringLen("a"); s == nil || *s != 0 {
		t.Errorf("SysAllocStringLen stub unexpected")
	}
	if _, err := ClassIDFrom("Prog.ID"); err == nil {
		t.Error("ClassIDFrom expected error")
	}
	if _, err := StringFromCLSID(IID_NULL); err == nil {
		t.Error("StringFromCLSID expected error")
	}
	if _, err := IIDFromString("{00000000-0000-0000-0000-000000000000}"); err == nil {
		t.Error("IIDFromString expected error")
	}
	if _, err := StringFromIID(IID_NULL); err == nil {
		t.Error("StringFromIID expected error")
	}
	if _, err := CreateInstance(IID_NULL, IID_IUnknown); err == nil {
		t.Error("CreateInstance expected error")
	}
	if _, err := GetActiveObject(IID_NULL, IID_IUnknown); err == nil {
		t.Error("GetActiveObject expected error")
	}
	if err := VariantInit(&VARIANT{}); err == nil {
		t.Error("VariantInit expected error")
	}
	if _, err := CreateStdDispatch(&IUnknown{}, 0, nil); err == nil {
		t.Error("CreateStdDispatch expected error")
	}
	if _, err := CreateDispTypeInfo(&INTERFACEDATA{}); err == nil {
		t.Error("CreateDispTypeInfo expected error")
	}
	if _, err := GetMessage(&Msg{}, 0, 0, 0); err == nil {
		t.Error("GetMessage expected error")
	}

	// IUnknown / IDispatch / other COM interface wrappers
	vt := IUnknownVtbl{}
	unk := &IUnknown{RawVTable: (*interface{})(unsafe.Pointer(&vt))}
	_ = unk.VTable()
	_ = unk.AddRef()
	_ = unk.Release()
	if err := unk.PutQueryInterface(IID_IUnknown, nil); err == nil {
		t.Error("PutQueryInterface expected error")
	}
	if _, err := unk.IDispatch(IID_IDispatch); err == nil {
		t.Error("IDispatch expected error")
	}
	if _, err := unk.IEnumVARIANT(IID_IEnumVariant); err == nil {
		t.Error("IEnumVARIANT expected error")
	}
	if _, err := unk.QueryInterface(IID_IDispatch); err == nil {
		t.Error("QueryInterface expected error")
	}

	disp := &IDispatch{}
	_ = disp.VTable()
	if _, err := disp.GetIDsOfName([]string{"X"}); err == nil {
		t.Error("GetIDsOfName expected error")
	}
	if _, err := disp.Invoke(0, DISPATCH_METHOD); err == nil {
		t.Error("Invoke expected error")
	}
	if _, err := disp.GetTypeInfoCount(); err == nil {
		t.Error("GetTypeInfoCount expected error")
	}
	if _, err := disp.GetTypeInfo(); err == nil {
		t.Error("GetTypeInfo expected error")
	}
	if _, err := disp.CallMethod("M"); err == nil {
		t.Error("CallMethod expected error")
	}
	if _, err := disp.GetProperty("P"); err == nil {
		t.Error("GetProperty expected error")
	}
	if _, err := disp.PutProperty("P", 1); err == nil {
		t.Error("PutProperty expected error")
	}

	// Connection & Dispatch wrappers
	conn := &Connection{Object: unk}
	if err := conn.Initialize(); err == nil {
		t.Error("Connection.Initialize expected error")
	}
	conn.Uninitialize()
	if err := conn.Create("Prog.ID"); err == nil {
		t.Error("Connection.Create expected error")
	}
	conn.Release()
	_ = conn.Load("A", "B")
	if _, err := conn.Dispatch(); err == nil {
		t.Error("Connection.Dispatch expected error")
	}
	d := &Dispatch{Object: disp}
	if _, err := d.Call("M"); err == nil {
		t.Error("Dispatch.Call expected error")
	}
	if _, err := d.Get("P"); err == nil {
		t.Error("Dispatch.Get expected error")
	}
	if _, err := d.Set("P", 1); err == nil {
		t.Error("Dispatch.Set expected error")
	}
	if _, err := d.GetIds("A"); err == nil {
		t.Error("Dispatch.GetIds expected error")
	}
	d.Release()

	// Other COM interfaces & WinRT stubs
	ev := &IEnumVARIANT{}
	_ = ev.VTable()
	_, _ = ev.Clone()
	_ = ev.Reset()
	_ = ev.Skip(1)
	_, _, _ = ev.Next(1)

	cp := &IConnectionPoint{}
	_ = cp.VTable()
	_ = cp.GetConnectionInterface(nil)
	_, _ = cp.Advise(unk)
	_ = cp.Unadvise(0)
	_ = cp.EnumConnections(nil)

	cpc := &IConnectionPointContainer{}
	_ = cpc.VTable()
	_ = cpc.EnumConnectionPoints(nil)
	_ = cpc.FindConnectionPoint(IID_NULL, nil)

	insp := &IInspectable{}
	_ = insp.VTable()
	_, _ = insp.GetIids()
	_, _ = insp.GetRuntimeClassName()
	_, _ = insp.GetTrustLevel()

	pci := &IProvideClassInfo{}
	_ = pci.VTable()
	_, _ = pci.GetClassInfo()

	ti := &ITypeInfo{}
	_ = ti.VTable()
	_, _ = ti.GetTypeAttr()

	_ = RoInitialize(0)
	_, _ = RoActivateInstance("cls")
	_, _ = RoGetActivationFactory("cls", IID_NULL)
	h, _ := NewHString("abc")
	_ = h.String()
	_ = DeleteHString(h)
}
