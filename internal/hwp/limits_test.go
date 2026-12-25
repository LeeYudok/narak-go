package hwp

import (
	"bytes"
	"compress/flate"
	"errors"
	"testing"
)

func compressForTest(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	fw, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		t.Fatalf("flate.NewWriter: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatalf("fw.Write: %v", err)
	}
	if err := fw.Close(); err != nil {
		t.Fatalf("fw.Close: %v", err)
	}
	return buf.Bytes()
}

func TestInflateLimitedBoundaries(t *testing.T) {
	const limit int64 = 1024
	cases := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{name: "below_limit", size: int(limit - 1), wantErr: false},
		{name: "at_limit", size: int(limit), wantErr: false},
		{name: "above_limit", size: int(limit + 1), wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := compressForTest(t, bytes.Repeat([]byte("A"), tc.size))
			got, err := inflateLimited(raw, "BodyText/Section0", limit)
			if tc.wantErr {
				if !errors.Is(err, ErrDecompressLimit) {
					t.Fatalf("expected ErrDecompressLimit, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tc.size {
				t.Fatalf("got len=%d, want %d", len(got), tc.size)
			}
		})
	}
}
