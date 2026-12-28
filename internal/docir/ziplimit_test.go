package docir

import (
	"archive/zip"
	"errors"
	"testing"
)

func TestCheckZipLimits(t *testing.T) {
	entry := func(name string, packed, size uint64) *zip.File {
		return &zip.File{FileHeader: zip.FileHeader{Name: name, CompressedSize64: packed, UncompressedSize64: size}}
	}
	for _, tc := range []struct {
		name  string
		files []*zip.File
		want  ZipLimitKind // 0 when the package is accepted
	}{
		{"ordinary", []*zip.File{entry("word/document.xml", 1<<10, 1<<20)}, 0},
		{"at the entry limit", []*zip.File{entry("a.xml", 1, MaxZipXMLEntryBytes)}, 0},
		{"entry too big", []*zip.File{entry("a.XML", 1, MaxZipXMLEntryBytes+1)}, ZipLimitEntrySize},
		{"total too big", []*zip.File{entry("a.xml", 1, 400<<20), entry("b.xml", 1, 400<<20), entry("c.rels", 1, 400<<20)}, ZipLimitTotalSize},
		{"long video", []*zip.File{entry("ppt/media/v.mp4", 1900<<20, 2000<<20)}, 0},
		{"media bomb", []*zip.File{entry("ppt/media/i.png", 1<<20, 1000<<20)}, ZipLimitEntrySize},
		{"too many entries", make([]*zip.File, MaxZipDocEntries+1), ZipLimitEntries},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckZipLimits(&zip.Reader{File: tc.files})
			var le *ZipLimitError
			if got := errors.As(err, &le); got != (tc.want != 0) {
				t.Fatalf("err = %v, want kind %d", err, tc.want)
			}
			if le != nil && (le.Kind != tc.want || le.Error() == "") {
				t.Errorf("kind = %d, want %d", le.Kind, tc.want)
			}
		})
	}
}
