package rtf

import "testing"

func TestPAE_RTF_Encodings_Spec(t *testing.T) {
	const fonts = `{\fonttbl{\f0\fcharset0 A;}{\f1\fcharset128 B;}{\f2\fcharset204 C;}{\f3\fcharset129 D;}}`
	tests := []struct{ name, in, want string }{
		{"font charset", `{\rtf1\ansi` + fonts + `\f1\'93\'fa\f2 \'cf\f3\'c7\'d1}`, "日П한\n"},
		{"font ends with its group", `{\rtf1\ansi` + fonts + `{\f2\'cf}\'e9}`, "Пé\n"},
		{"trail byte as a plain character", `{\rtf1\ansi` + fonts + `\f1\'83A}`, "ア\n"},
		{"default font", `{\rtf1\ansi\deff2` + fonts + `\'cf}`, "П\n"},
		{"surrogate pair", `{\rtf1\uc1\u-10240?\u-9216?}`, "\U00010000\n"},
		{"uc0 has no fallback", `{\rtf1\uc0\u44032 b}`, "가b\n"},
		{"uc is scoped to its group", `{\rtf1\uc1{\uc0\u44032 b}\u44032 ?c}`, "가b가c\n"},
		{"binary data", `{\rtf1 a\bin3 }{\b}`, "ab\n"},
		{"backslash newline is a paragraph", "{\\rtf1 a\\\nb}", "a\nb\n"},
		{"bytes after the document", "{\\rtf1 Body}\x00\xff junk", "Body\n"},
		{"symbol bullet", `{\rtf1\uc1\u-3913?x}`, "•x\n"},
		{"lone bullet under a double-byte page", `{\rtf1\ansi\ansicpg932\'95 x}`, "• x\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extract(tt.in); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// A row that repeats \trowd before \row used to lose the cells read so far,
// and deep groups used to copy a strings.Builder and panic.
func TestPAE_RTF_TableRowAndNesting_Spec(t *testing.T) {
	got := extract(`{\rtf1\trowd\cellx1\cellx2\intbl a\cell b\cell\trowd\cellx1\cellx2\row\pard x}`)
	if want := "|a|b|\n|---|---|\nx\n"; got != want && got != "|a|b|\n|---|---|\n\nx\n" {
		t.Errorf("got %q, want %q", got, want)
	}
	in := "{\\rtf1 "
	for range 200 {
		in += "{a"
	}
	for range 200 {
		in += "}"
	}
	if got := extract(in + "}"); len(got) != 201 {
		t.Errorf("nested groups gave %d bytes", len(got))
	}
}
