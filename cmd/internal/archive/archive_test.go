package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectAndExtract(t *testing.T) {
	dir := t.TempDir()

	t.Run("zip", func(t *testing.T) {
		zp := filepath.Join(dir, "sample.zip")
		f, err := os.Create(zp)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, err := zw.Create("sub/hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("hello zip"))
		zw.Close()
		f.Close()

		if got := Detect(zp); got != KindZip {
			t.Fatalf("Detect(zip) = %v, want KindZip", got)
		}
		outDir := filepath.Join(dir, "out-zip")
		files, err := Extract(zp, outDir, 0)
		if err != nil {
			t.Fatalf("Extract(zip) = %v", err)
		}
		if len(files) != 1 || !strings.HasSuffix(files[0], filepath.Join("sub", "hello.txt")) {
			t.Fatalf("unexpected extracted files: %v", files)
		}
	})

	t.Run("zip path traversal rejected", func(t *testing.T) {
		zp := filepath.Join(dir, "evil.zip")
		f, err := os.Create(zp)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, _ := zw.Create("../evil.txt")
		_, _ = w.Write([]byte("nope"))
		zw.Close()
		f.Close()

		if _, err := Extract(zp, filepath.Join(dir, "out-evil"), 0); err == nil {
			t.Fatal("expected path traversal error")
		}
	})

	t.Run("xlsx is not KindZip", func(t *testing.T) {
		xp := filepath.Join(dir, "book.xlsx")
		f, err := os.Create(xp)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, _ := zw.Create("[Content_Types].xml")
		_, _ = w.Write([]byte(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`))
		zw.Close()
		f.Close()

		if got := Detect(xp); got != KindNone {
			t.Fatalf("Detect(xlsx) = %v, want KindNone", got)
		}
	})

	t.Run("tar", func(t *testing.T) {
		tp := filepath.Join(dir, "sample.tar")
		f, err := os.Create(tp)
		if err != nil {
			t.Fatal(err)
		}
		tw := tar.NewWriter(f)
		body := []byte("hello tar")
		_ = tw.WriteHeader(&tar.Header{Name: "doc.txt", Mode: 0o644, Size: int64(len(body))})
		_, _ = tw.Write(body)
		tw.Close()
		f.Close()

		if got := Detect(tp); got != KindTar {
			t.Fatalf("Detect(tar) = %v, want KindTar", got)
		}
		files, err := Extract(tp, filepath.Join(dir, "out-tar"), 0)
		if err != nil || len(files) != 1 {
			t.Fatalf("Extract(tar) = (%v, %v)", files, err)
		}
	})

	t.Run("tgz", func(t *testing.T) {
		tp := filepath.Join(dir, "sample.tgz")
		f, err := os.Create(tp)
		if err != nil {
			t.Fatal(err)
		}
		gw := gzip.NewWriter(f)
		tw := tar.NewWriter(gw)
		body := []byte("hello tgz")
		_ = tw.WriteHeader(&tar.Header{Name: "doc.txt", Mode: 0o644, Size: int64(len(body))})
		_, _ = tw.Write(body)
		tw.Close()
		gw.Close()
		f.Close()

		if got := Detect(tp); got != KindTarGz {
			t.Fatalf("Detect(tgz) = %v, want KindTarGz", got)
		}
		files, err := Extract(tp, filepath.Join(dir, "out-tgz"), 0)
		if err != nil || len(files) != 1 {
			t.Fatalf("Extract(tgz) = (%v, %v)", files, err)
		}
	})

	t.Run("gzip", func(t *testing.T) {
		gp := filepath.Join(dir, "note.txt.gz")
		f, err := os.Create(gp)
		if err != nil {
			t.Fatal(err)
		}
		gw := gzip.NewWriter(f)
		_, _ = gw.Write([]byte("hello gz"))
		gw.Close()
		f.Close()

		if got := Detect(gp); got != KindGzip {
			t.Fatalf("Detect(gz) = %v, want KindGzip", got)
		}
		files, err := Extract(gp, filepath.Join(dir, "out-gz"), 0)
		if err != nil || len(files) != 1 || filepath.Base(files[0]) != "note.txt" {
			t.Fatalf("Extract(gz) = (%v, %v)", files, err)
		}
	})

	t.Run("7z magic", func(t *testing.T) {
		p := filepath.Join(dir, "arc.7z")
		if err := os.WriteFile(p, append([]byte{}, magic7z...), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Detect(p); got != Kind7z {
			t.Fatalf("Detect(7z) = %v, want Kind7z", got)
		}
	})

	t.Run("maxBytes limit", func(t *testing.T) {
		gp := filepath.Join(dir, "big.txt.gz")
		f, _ := os.Create(gp)
		gw := gzip.NewWriter(f)
		_, _ = gw.Write([]byte("1234567890"))
		gw.Close()
		f.Close()

		if _, err := Extract(gp, filepath.Join(dir, "out-big"), 5); err == nil {
			t.Fatal("expected maxBytes error")
		}
	})
}

func TestPAE_Archive_DotEntryAndCP949(t *testing.T) {
	dir := t.TempDir()

	t.Run("tar root dot entry skipped", func(t *testing.T) {
		tp := filepath.Join(dir, "dot.tar")
		f, err := os.Create(tp)
		if err != nil {
			t.Fatal(err)
		}
		tw := tar.NewWriter(f)
		_ = tw.WriteHeader(&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755})
		body := []byte("hello dot")
		_ = tw.WriteHeader(&tar.Header{Name: "./doc.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
		_, _ = tw.Write(body)
		tw.Close()
		f.Close()

		files, err := Extract(tp, filepath.Join(dir, "out-dot"), 0)
		if err != nil || len(files) != 1 || filepath.Base(files[0]) != "doc.txt" {
			t.Fatalf("Extract(dot.tar) = (%v, %v)", files, err)
		}
	})

	t.Run("zip cp949 filename decoded", func(t *testing.T) {
		zp := filepath.Join(dir, "cp949.zip")
		f, err := os.Create(zp)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		// CP949 bytes for "한글.txt"
		w, _ := zw.Create("\xc7\xd1\xb1\xdb.txt")
		_, _ = w.Write([]byte("ok"))
		zw.Close()
		f.Close()

		files, err := Extract(zp, filepath.Join(dir, "out-cp949"), 0)
		if err != nil || len(files) != 1 || filepath.Base(files[0]) != "한글.txt" {
			t.Fatalf("Extract(cp949.zip) = (%v, %v)", files, err)
		}
	})
}
