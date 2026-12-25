package parser

import (
	"strings"
	"testing"
)

// serialToTime correctness: serial 1 is 1900-01-01, and the 1900 leap bug is
// corrected from serial 61 on (serial 60 maps to 1900-03-01 because Go has no
// 1900-02-29, a day Excel never actually had).
func TestSerialToTime(t *testing.T) {
	cases := []struct {
		serial float64
		layout string
		want   string
	}{
		{1, "2006-01-02", "1900-01-01"},
		{59, "2006-01-02", "1900-02-28"},
		{60, "2006-01-02", "1900-03-01"}, // Excel's phantom 1900-02-29
		{61, "2006-01-02", "1900-03-01"}, // corrected after the bug
		{44927.0, "2006-01-02", "2023-01-01"},
		{46099.545127314814, "2006-01-02 15:04", "2026-03-18 13:04"},
	}
	for _, c := range cases {
		got := serialToTime(c.serial).Format(c.layout)
		if got != c.want {
			t.Errorf("serialToTime(%v).Format(%q) = %q, want %q", c.serial, c.layout, got, c.want)
		}
	}
}

func TestIsDateFmt(t *testing.T) {
	cases := []struct {
		id   int
		code string
		want bool
	}{
		{14, "", true}, // built-in date
		{22, "", true}, // built-in date/time
		{0, "", false}, // General is not a date
		{0, "0.00", false},
		{0, "#,##0", false},
		{0, "yyyy-mm-dd", true},
		{0, "0%", false},
		{0, "hh:mm:ss", true},
		{0, "0.00E+00", false},
	}
	for _, c := range cases {
		if got := isDateFmt(c.id, c.code); got != c.want {
			t.Errorf("isDateFmt(%d, %q) = %v, want %v", c.id, c.code, got, c.want)
		}
	}
}

// cellXfs scope: only the <cellXfs> block's <xf> entries feed the style table,
// so a numeric column placed after a date column keeps its own format id.
func TestStyleCellXfsScope(t *testing.T) {
	src := `<styleSheet>
	  <numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy-mm-dd"/></numFmts>
	  <cellStyleXfs count="1"><xf numFmtId="164" applyNumberFormat="1"/></cellStyleXfs>
	  <cellXfs count="2">
	    <xf numFmtId="0"/>
	    <xf numFmtId="164" applyNumberFormat="1"/>
	  </cellXfs>
	</styleSheet>`
	var ss styleSheet
	ss.parse(strings.NewReader(src))
	if len(ss.cellFormats) != 2 {
		t.Fatalf("cellFormats = %d, want 2 (must skip cellStyleXfs)", len(ss.cellFormats))
	}
	if ss.cellFormats[0] != 0 || ss.cellFormats[1] != 164 {
		t.Errorf("cellFormats = %v, want [0 164]", ss.cellFormats)
	}
	if !ss.isDateStyle(1) {
		t.Error("cell style 1 should be a date style")
	}
	if ss.isDateStyle(0) {
		t.Error("cell style 0 (General) should not be a date style")
	}
}

// formatNumber: a date-styled cell renders a serial as a date while a
// General cell keeps the raw number; percent and thousands formats apply.
func TestFormatNumber(t *testing.T) {
	src := `<styleSheet>
	  <numFmts count="3">
	    <numFmt numFmtId="164" formatCode="yyyy-mm-dd"/>
	    <numFmt numFmtId="165" formatCode="0.0%"/>
	    <numFmt numFmtId="166" formatCode="#,##0"/>
	  </numFmts>
	  <cellXfs count="4">
	    <xf numFmtId="0"/>
	    <xf numFmtId="164" applyNumberFormat="1"/>
	    <xf numFmtId="165" applyNumberFormat="1"/>
	    <xf numFmtId="166" applyNumberFormat="1"/>
	  </cellXfs>
	</styleSheet>`
	var ss styleSheet
	ss.parse(strings.NewReader(src))

	if got := ss.formatNumber("46099.545127314814", 1); got != "2026-03-18" {
		t.Errorf("date cell = %q, want 2026-03-18", got)
	}
	if got := ss.formatNumber("100", 0); got != "100" {
		t.Errorf("general cell = %q, want 100", got)
	}
	if got := ss.formatNumber("0.425", 2); got != "42.5%" {
		t.Errorf("percent cell = %q, want 42.5%%", got)
	}
	if got := ss.formatNumber("1234567", 3); got != "1,234,567" {
		t.Errorf("thousands cell = %q, want 1,234,567", got)
	}
}
