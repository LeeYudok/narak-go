package pdf

import "testing"

func TestPAE_PDF_ToUnicode_CMap_Spec(t *testing.T) {
	tests := []struct {
		name    string
		cmap    string
		encoded string
		want    string
	}{
		{
			name: "array and scalar ranges in the same block",
			cmap: `
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
3 beginbfrange
<0001> <0003> [
  <C744> <B97C> % <003F> endbfrange
  <D560>
]
<0004> <0005> <AC00>
<0006> <0007> [<ACBDC6B0> <C9C0C6D0>]
endbfrange`,
			encoded: "<0001000200030004000500060007>",
			want:    "을를할가각경우지원",
		},
		{
			name: "UTF-16BE character sequences and supplementary characters",
			cmap: `
1 begincodespacerange <00> <FF> endcodespacerange
2 beginbfchar
<10> <D840DC3E>
<11> <D074 B9AD>
endbfchar
2 beginbfrange
<12> <13> <D83DDE00>
<14> <15> <AC00ACFF>
endbfrange`,
			encoded: "<101112131415>",
			want:    "𠀾클릭😀😁가곿가관",
		},
		{
			name: "mixed widths preserve leading zeros and one-byte boundaries",
			cmap: `
2 begincodespacerange
<40> <7F>
<0000> <00FF>
endcodespacerange
4 beginbfchar
<41> <D574>
<42> <D569>
<0041> <C744>
<4142> <003F>
endbfchar`,
			encoded: "<4142004143>",
			want:    "해합을C",
		},
		{
			name: "unmapped two-byte CID consumes both bytes",
			cmap: `
2 begincodespacerange <20> <7E> <8140> <9FFC> endcodespacerange
1 beginbfchar <8141> <D569> endbfchar`,
			encoded: "<8142814141>",
			want:    "�합A",
		},
		{
			name: "mixed-width ranges have per-byte bounds",
			cmap: `
2 begincodespacerange <40> <7F> <8140> <9FFC> endcodespacerange
2 beginbfchar <8200> <003F> <41> <C744> endbfchar`,
			encoded: "<820041>",
			want:    "\u0082을",
		},
		{
			name: "short and surplus arrays keep the next range aligned",
			cmap: `
1 begincodespacerange <0000> <FFFF> endcodespacerange
3 beginbfrange
<0001> <0002> [<C744>]
<0003> <0003> [<B97C> <003F>]
<0004> <0004> <D560>
endbfrange`,
			encoded: "<0001000200030004>",
			want:    "을�를할",
		},
		{
			name: "longest mapped code without a declared code space",
			cmap: `
3 beginbfchar
<41> <AC00>
<0041> <B098>
<4142> <B2E4>
endbfchar`,
			encoded: "<4142410041>",
			want:    "다가나",
		},
		{
			name: "four-byte source codes",
			cmap: `
1 begincodespacerange <90000000> <90FFFFFF> endcodespacerange
1 beginbfrange <900000FE> <900000FF> <D569> endbfrange`,
			encoded: "<900000FE900000FF>",
			want:    "합핪",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmap := &Stream{Data: []byte(tt.cmap)}
			page := Dict{"Resources": dictObject(Dict{"Font": dictObject(Dict{"F1": dictObject(Dict{
				"Subtype": nameObject("Type0"), "ToUnicode": streamObject(cmap),
			})})})}
			m := contentMachine{d: &Document{}, page: page}
			m.process([]byte("BT /F1 12 Tf " + tt.encoded + " Tj ET"))
			if len(m.runs) != 1 {
				t.Fatalf("got %d text runs, want 1", len(m.runs))
			}
			if got := m.runs[0].Text; got != tt.want {
				t.Fatalf("extracted text = %q, want %q", got, tt.want)
			}
		})
	}
}
