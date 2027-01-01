package detect

import "testing"

func TestPAE_Detect_BareExcel_Spec(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Format
	}{
		{"Excel 3.0", "\x09\x02\x06\x00\x00\x00\x10\x00\xf2\x15", FormatXLS},
		{"Excel 4.0", "\x09\x04\x06\x00\x00\x00\x10\x00\xd3\x10", FormatXLS},
		{"tab text", "\x09a\x06\x00\x00\x00\x10\x00", FormatUnknown},
		{"short", "\x09\x04\x06\x00", FormatUnknown},
	}
	for _, tt := range tests {
		if got := ProbeBytes([]byte(tt.in)).Format; got != tt.want {
			t.Errorf("%s: format = %v, want %v", tt.name, got, tt.want)
		}
	}
}
