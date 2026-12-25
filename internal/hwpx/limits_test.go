package hwpx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func buildTestZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zw.Create(%s): %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("w.Write(%s): %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zw.Close: %v", err)
	}
	return buf.Bytes()
}

func TestReadZipEntryLimitedBoundaries(t *testing.T) {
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
			raw := buildTestZip(t, map[string][]byte{
				"Contents/section0.xml": bytes.Repeat([]byte("X"), tc.size),
			})
			zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				t.Fatalf("zip.NewReader: %v", err)
			}
			got, err := readZipEntryLimited(zr.File[0], limit)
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

func TestCheckZipEntryCountBoundaries(t *testing.T) {
	const maxEntries = 3
	for _, count := range []int{2, 3, 4} {
		entries := make(map[string][]byte, count)
		for i := 0; i < count; i++ {
			entries[fmt.Sprintf("e%d.xml", i)] = []byte("<ok/>")
		}
		raw := buildTestZip(t, entries)
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatalf("zip.NewReader: %v", err)
		}
		err = checkZipEntryCount(zr, maxEntries)
		if count > maxEntries {
			if !errors.Is(err, ErrDecompressLimit) {
				t.Fatalf("count=%d: expected ErrDecompressLimit, got %v", count, err)
			}
		} else if err != nil {
			t.Fatalf("count=%d: unexpected error: %v", count, err)
		}
	}
}

func TestCodecDecodeDecompressLimit(t *testing.T) {
	entries := make(map[string][]byte, MaxZipEntries+1)
	for i := 0; i <= MaxZipEntries; i++ {
		entries[fmt.Sprintf("BinData/img%d.png", i)] = []byte("x")
	}
	raw := buildTestZip(t, entries)
	_, err := (Codec{}).Decode(raw)
	if !errors.Is(err, ErrDecompressLimit) {
		t.Fatalf("expected ErrDecompressLimit for entry count > %d, got %v", MaxZipEntries, err)
	}
}
