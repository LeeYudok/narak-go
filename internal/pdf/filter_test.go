package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"testing"
)

func TestApplyFilters(t *testing.T) {
	raw := []byte("Hello, world!")
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		filter any
		input  []byte
		want   []byte
		codec  string
		err    bool
	}{
		{"unfiltered", nil, raw, raw, "", false},
		{"ASCIIHex odd nibble", Name("AHx"), []byte("41 4>"), []byte{'A', '@'}, "", false},
		{"ASCIIHex invalid digit", Name("AHx"), []byte("4x>"), nil, "", true},
		{"ASCII85 groups and tail", Name("A85"), []byte("z 87cURD_*#TDfTZ)+T~>"), append([]byte{0, 0, 0, 0}, raw...), "", false},
		{"ASCII85 invalid character", Name("A85"), []byte("v~>"), nil, "", true},
		{"hex then flate", []any{Name("ASCIIHexDecode"), Name("FlateDecode")}, []byte(hex.EncodeToString(compressed.Bytes()) + ">"), raw, "", false},
		{"JPEG passthrough", Name("DCTDecode"), raw, raw, "jpg", false},
		{"JPEG must be last", []any{Name("DCTDecode"), Name("ASCIIHexDecode")}, raw, nil, "", true},
		{"malformed filter name", true, raw, nil, "", true},
		{"unknown filter", Name("Unknown"), raw, nil, "", true},
		{"invalid zlib", Name("FlateDecode"), raw, nil, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, codec, err := applyFilters(&Document{}, Dict{"Filter": tc.filter}, tc.input)
			if (err != nil) != tc.err || !bytes.Equal(data, tc.want) || codec != tc.codec {
				t.Fatalf("decoded = %q, %q, %v, want %q, %q, error=%v", data, codec, err, tc.want, tc.codec, tc.err)
			}
		})
	}
}

func TestFlatePNGPredictor(t *testing.T) {
	wireRows := []byte{
		0, 10, 20, 40,
		1, 20, 5, 10,
		2, 5, 7, 5,
		3, 8, 5, 15,
		4, 1, 7, 2,
	}
	want := []byte{
		10, 20, 40,
		20, 25, 35,
		25, 32, 40,
		20, 31, 50,
		21, 38, 52,
	}
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write(wireRows); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	got, _, err := applyFilters(&Document{}, Dict{
		"Filter": []any{Name("FlateDecode")},
		"DecodeParms": []any{Dict{
			"Predictor": float64(15),
			"Columns":   float64(3),
		}},
	}, compressed.Bytes())
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("decoded rows = %v (%v), want %v", got, err, want)
	}
}
