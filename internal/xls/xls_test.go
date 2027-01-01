package xls

import (
	"math"
	"testing"
	"time"
)

func encodeRKFloat(v float64, div100 bool) uint32 {
	if div100 {
		v *= 100
	}
	rk := uint32(math.Float64bits(v) >> 32)
	rk &^= 0x3
	if div100 {
		rk |= 0x1
	}
	return rk
}

func encodeRKInt(v int32, div100 bool) uint32 {
	rk := uint32(v<<2) | 0x2
	if div100 {
		rk |= 0x1
	}
	return rk
}

func TestDecodeRK(t *testing.T) {
	cases := []struct {
		name string
		rk   uint32
		want float64
	}{
		{"zero float", 0, 0},
		{"zero int", 2, 0},
		{"int 1", 6, 1},
		{"int 100", 402, 100},
		{"negative int", encodeRKInt(-42, false), -42},
		{"int div 100", encodeRKInt(12345, true), 123.45},
		{"negative int div 100", encodeRKInt(-50, true), -0.5},
		{"ieee float", encodeRKFloat(1.5, false), 1.5},
		{"negative ieee float", encodeRKFloat(-2.25, false), -2.25},
		{"ieee float div 100", encodeRKFloat(1.5, true), 1.5},
	}
	for _, c := range cases {
		if got := decodeRK(c.rk); got != c.want {
			t.Errorf("%s: decodeRK(0x%08x) = %v, want %v", c.name, c.rk, got, c.want)
		}
	}
}

func TestFormulaError(t *testing.T) {
	cases := []struct {
		code byte
		want string
	}{
		{0x00, "#NULL!"},
		{0x07, "#DIV/0!"},
		{0x0F, "#VALUE!"},
		{0x17, "#REF!"},
		{0x1D, "#NAME?"},
		{0x24, "#NUM!"},
		{0x2A, "#N/A"},
		{0x2B, "#GETTING_DATA"},
		{0x55, "#ERROR(0x55)!"},
	}
	for _, c := range cases {
		if got := formulaError(c.code); got != c.want {
			t.Errorf("formulaError(0x%02X) = %q, want %q", c.code, got, c.want)
		}
	}
}

func TestIsBuiltinDateFormat(t *testing.T) {
	cases := []struct {
		ifmt uint16
		want bool
	}{
		{14, true}, {22, true}, {27, true}, {36, true}, {45, true}, {47, true},
		{0, false}, {13, false}, {48, false},
	}
	for _, c := range cases {
		if got := isBuiltinDateFormat(c.ifmt); got != c.want {
			t.Errorf("isBuiltinDateFormat(%d) = %v, want %v", c.ifmt, got, c.want)
		}
	}
}

func TestIsDateFormatCode(t *testing.T) {
	cases := []struct {
		code string
		want bool
	}{
		{"yyyy-mm-dd", true},
		{"mm:ss", true},
		{"0.00", false},
		{"#,##0", false},
		{"0%", false},
		{"General", false},
		{"[$-412]yyyy\"년\" mm\"월\" dd\"일\";@", true},
		{"[Red]#,##0\"m\";-0", false},
		{"0\\m", false},
		{"General;yyyy-mm-dd", false},
	}
	for _, c := range cases {
		if got := isDateFormatCode(c.code); got != c.want {
			t.Errorf("isDateFormatCode(%q) = %v, want %v", c.code, got, c.want)
		}
	}
}

func TestExcelDateTime(t *testing.T) {
	f := &File{dateSystem1904: false}
	cases := []struct {
		serial float64
		want   string
	}{
		{1, "1900-01-01 00:00:00"},
		{59, "1900-02-28 00:00:00"},
		{61, "1900-03-01 00:00:00"},
		{46099.5, "2026-03-18 12:00:00"},
	}
	for _, c := range cases {
		got := f.excelDateTime(c.serial).Format("2006-01-02 15:04:05")
		if got != c.want {
			t.Errorf("excelDateTime(%v) = %s, want %s", c.serial, got, c.want)
		}
	}

	f1904 := &File{dateSystem1904: true}
	if got := f1904.excelDateTime(1.25).Format("2006-01-02 15:04:05"); got != "1904-01-02 06:00:00" {
		t.Errorf("1904 system serial 1.25 = %s, want 1904-01-02 06:00:00", got)
	}
}

func TestMakeColumnNameAndLabel(t *testing.T) {
	cases := []struct {
		col  int
		want string
	}{
		{0, "A"},
		{25, "Z"},
		{26, "AA"},
		{51, "AZ"},
		{52, "BA"},
		{255, "IV"},
		{256, "IW"},
		{701, "ZZ"},
		{702, "AAA"},
	}
	for _, c := range cases {
		if got := makeColumnName(c.col); got != c.want {
			t.Errorf("makeColumnName(%d) = %q, want %q", c.col, got, c.want)
		}
		if got := columnLabel(c.col); got != c.want {
			t.Errorf("columnLabel(%d) = %q, want %q", c.col, got, c.want)
		}
	}
}

func TestTrimFloat(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1234.5, "1234.5"},
		{100.0, "100"},
		{0.0, "0"},
		{-0.0, "0"},
		{-0.0000001, "0"},
	}
	for _, c := range cases {
		if got := trimFloat(c.in); got != c.want {
			t.Errorf("trimFloat(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCellText(t *testing.T) {
	now := time.Date(2026, 3, 18, 13, 4, 0, 0, time.UTC)
	cases := []struct {
		cell Cell
		want string
	}{
		{addCellString(0, "abc"), "abc"},
		{addCellBoolean(0, true), "TRUE"},
		{addCellBoolean(0, false), "FALSE"},
		{addCellNumeric(0, 1234.5), "1234.5"},
		{addCellDate(0, now), "2026-03-18"},
		{addCellBlank(0), ""},
		{addCellNumeric(0, 42), "42"},
	}
	for _, c := range cases {
		if got := cellText(c.cell); got != c.want {
			t.Errorf("cellText(%+v) = %q, want %q", c.cell, got, c.want)
		}
	}
}
