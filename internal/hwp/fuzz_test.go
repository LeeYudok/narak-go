package hwp

import (
	"bytes"
	"errors"
	"testing"

	"narak/internal/docir"
)

func hwpFuzzSeed(t testing.TB) []byte {
	t.Helper()
	doc := docir.FromMarkdown("# 본문\n\n| 항목 | 값 |\n| --- | --- |\n| 상태 | 정상 |\n")
	data, err := (Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func FuzzDecode(f *testing.F) {
	seed := hwpFuzzSeed(f)
	f.Add(seed)
	f.Add(seed[:len(seed)/2])
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			t.Skip("small-container fuzz corpus")
		}
		doc, err := (Codec{}).Decode(data)
		if err == nil && doc == nil {
			t.Fatal("decode returned neither document nor error")
		}
	})
}

func TestPAE_HWP_DefensiveErrors_Spec(t *testing.T) {
	seed := hwpFuzzSeed(t)
	encrypted := bytes.Clone(seed)
	header := bytes.Index(encrypted, []byte(signature))
	if header < 0 || len(encrypted)-header < 40 {
		t.Fatal("missing HWP FileHeader in generated fixture")
	}
	encrypted[header+36] |= 2
	for _, tc := range []struct {
		name string
		data []byte
		want error
	}{
		{"truncated CFB", seed[:64], ErrNotHWP},
		{"encrypted HWP", encrypted, ErrEncrypted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := (Codec{}).Decode(tc.data)
			if doc != nil || !errors.Is(err, tc.want) {
				t.Fatalf("Decode = document %t, %v; want %v", doc != nil, err, tc.want)
			}
		})
	}
}
