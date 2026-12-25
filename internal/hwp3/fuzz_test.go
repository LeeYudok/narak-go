package hwp3

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func FuzzDecode(f *testing.F) {
	for _, name := range fixtures {
		data, err := os.ReadFile(filepath.Join("testdata", name+".hwp"))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
		f.Add(data[:signatureSize+docInfoSize])
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			t.Skip("small-container fuzz corpus")
		}
		doc, err := Decode(data)
		if err == nil {
			if doc == nil {
				t.Fatal("decode returned neither document nor error")
			}
			return
		}
		var parseErr *Error
		if !errors.As(err, &parseErr) {
			t.Fatalf("decode returned an unclassified error: %T: %v", err, err)
		}
	})
}
