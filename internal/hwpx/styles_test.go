package hwpx

import (
	"strconv"
	"testing"

	"narak/internal/docir"
)

func TestPAE_HWPX_StylesInjectionAndParse(t *testing.T) {
	reg := newStyleRegistry()
	cs := &docir.CharStyle{SizePt: 16, Bold: true, Italic: true, Underline: true, Color: "#1F4E79"}
	ps := &docir.ParaStyle{Align: "center", LineSpacing: 180}

	cid := reg.registerChar(cs)
	pid := reg.registerPara(ps)
	// Custom entries follow the template's own IDs without a gap.
	if cid != reg.charBase || pid != reg.paraBase {
		t.Fatalf("expected first custom IDs %d/%d, got %d/%d", reg.charBase, reg.paraBase, cid, pid)
	}
	// Re-registering identical styles must be idempotent.
	if reg.registerChar(cs) != cid || reg.registerPara(ps) != pid {
		t.Fatalf("style registry is not idempotent")
	}

	hdr := injectHeaderStyles(headerXML, reg)
	chars, paras := parseHeaderStyles(hdr)
	gotC := chars[strconv.Itoa(cid)]
	if gotC == nil || *gotC != *cs {
		t.Fatalf("parsed CharStyle = %+v, want %+v", gotC, cs)
	}
	gotP := paras[strconv.Itoa(pid)]
	if gotP == nil || *gotP != *ps {
		t.Fatalf("parsed ParaStyle = %+v, want %+v", gotP, ps)
	}

	bfID := reg.registerBorderFill("solid", "#D9E2F3")
	if bfID != reg.bfBase || reg.registerBorderFill("solid", "#D9E2F3") != bfID {
		t.Fatalf("borderFill registry not idempotent: got %d", bfID)
	}
	if reg.registerBorderFill("none", "") != 1 || reg.registerBorderFill("", "") != 2 {
		t.Fatalf("default borderFill IDs mismatch")
	}
}
