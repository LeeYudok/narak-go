package pdf

import "testing"

func FuzzPDFObjects(f *testing.F) {
	// Valid small object dictionary containing array, names, refs, numbers, null
	validDict := []byte("<</Type/Page\n/Contents[4 0 R]\n/Parent 2 0 R\n/Resources<<>>\n/MediaBox[0 0 612 792]\n/Title(fuzz test)/Keywords null\n/Count 42/Offset -1.5>>")
	// Truncated dict
	truncatedDict := []byte("<</Type/Page\n/Contents[4")
	// Empty input
	empty := []byte("")

	f.Add(validDict)
	f.Add(truncatedDict)
	f.Add(empty)
	f.Add([]byte{0xff})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}

		// Check the declared stream length, including negative lengths.
		if len(data) > 0 {
			d := Document{data: data}
			length := int(int8(data[0]))
			_, err := d.readStream(&lexer{b: data}, Dict{"Length": numberObject(float64(length))})
			if length < 0 && err == nil {
				t.Fatal("accepted negative stream length")
			}
		}
		// First parse
		lx1 := &lexer{b: data}
		v1, err1 := lx1.parseValue()

		// Second parse (same input, should produce same result)
		lx2 := &lexer{b: data}
		v2, err2 := lx2.parseValue()

		// Compare error states
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("inconsistent error state: err1=%v, err2=%v", err1, err2)
		}

		// Verify consumed offset bounds
		if lx1.i < 0 || lx1.i > len(data) {
			t.Fatalf("lexer offset out of bounds: %d > %d", lx1.i, len(data))
		}
		if lx2.i < 0 || lx2.i > len(data) {
			t.Fatalf("lexer offset out of bounds: %d > %d", lx2.i, len(data))
		}

		if lx1.i != lx2.i || v1.kind != v2.kind {
			t.Fatal("inconsistent value or offset")
		}
	})
}
