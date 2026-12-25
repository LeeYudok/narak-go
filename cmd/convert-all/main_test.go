package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"narak/cmd/internal/testhttp"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/cmd/internal/imgocr"
	"narak/internal/docir"
	"narak/internal/docx"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeDocxWithImage(t *testing.T, text string, imgBytes []byte) []byte {
	t.Helper()
	doc := &docir.Document{
		Sections: []docir.Section{{
			Name: "section0",
			Blocks: []docir.Block{{
				Paragraph: &docir.Paragraph{Text: text},
			}},
		}},
	}
	base, err := (docx.Codec{}).Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var data bytes.Buffer
		if _, err := data.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	w, err := zw.Create("word/media/image1.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(imgBytes); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestConvertAllFrontmatterArchiveImagesAndOCR(t *testing.T) {
	ocrSrv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response": "OCR line 1\nOCR line 2",
		})
	}))
	defer ocrSrv.Close()

	inDir := t.TempDir()
	outDir := t.TempDir()

	// 1. Supported DOCX with embedded image
	docxBytes := makeDocxWithImage(t, "문서 본문 내용입니다", makeTinyPNG(t))
	if err := os.WriteFile(filepath.Join(inDir, "sample.docx"), docxBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Valid ZIP archive containing a supported txt file
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, err := zw.Create("nested/inside.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("zip inner text\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "pack.zip"), zipBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Unsupported extension (should be skipped)
	if err := os.WriteFile(filepath.Join(inDir, "skip.bin"), []byte{1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}

	ocrCfg := imgocr.OCRConfig{URL: ocrSrv.URL + "/api/generate", Model: "test-vision"}
	if err := run(inDir, outDir, "", true, true, ocrCfg); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	// Verify DOCX output has YAML frontmatter, attached image link, and OCR blockquote.
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "sample.docx.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(mdBytes)
	for _, want := range []string{"---", "doc_id:", "## 첨부 이미지", "![image1.png](assets/sample/image1.png)", "> [OCR] OCR line 1"} {
		if !strings.Contains(md, want) {
			t.Errorf("sample.docx.md missing %q:\n%s", want, md)
		}
	}

	// Verify nested zip text was converted with frontmatter.
	innerMD, err := os.ReadFile(filepath.Join(outDir, "inside.txt.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(innerMD), "zip inner text") || !strings.Contains(string(innerMD), "pack.zip::nested/inside.txt") {
		t.Errorf("inside.txt.md unexpected:\n%s", string(innerMD))
	}

	// Verify report lists skipped file and successes.
	repBytes, err := os.ReadFile(filepath.Join(outDir, "_convert-report.md"))
	if err != nil {
		t.Fatal(err)
	}
	rep := string(repBytes)
	if !strings.Contains(rep, "건너뜀(비지원 확장자): **1**") || !strings.Contains(rep, "`skip.bin`") {
		t.Errorf("report missing skip info:\n%s", rep)
	}
}

func TestConvertAllDRMAndBadArchive(t *testing.T) {
	inDir := t.TempDir()
	outDir := t.TempDir()

	// Fasoo DRM wrapped file with .docx extension
	if err := os.WriteFile(filepath.Join(inDir, "drm.docx"), []byte("<!-- FasooSecureContainer -->encrypted"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Broken zip archive
	if err := os.WriteFile(filepath.Join(inDir, "broken.zip"), []byte("PK\x03\x04corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := run(inDir, outDir, "", false, false, imgocr.OCRConfig{})
	if err == nil {
		t.Fatal("expected error for DRM and corrupt zip files")
	}

	drmErr, err := os.ReadFile(filepath.Join(outDir, "drm.docx.er"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(drmErr), "FasooSecure DRM") {
		t.Errorf("drm.docx.er = %q, want FasooSecure DRM notice", string(drmErr))
	}
	zipErr, err := os.ReadFile(filepath.Join(outDir, "broken.zip.er"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(zipErr), "아카이브 해제 실패") {
		t.Errorf("broken.zip.er = %q, want archive extraction failure", string(zipErr))
	}
	if isFasoo(filepath.Join(inDir, "nonexistent")) {
		t.Error("isFasoo(nonexistent) = true, want false")
	}
	if _, err := fileSHA256(filepath.Join(inDir, "nonexistent")); err == nil {
		t.Error("fileSHA256(nonexistent) expected error")
	}
}

func TestPAE_ConvertAll_FailurePreservesOutput_Spec(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	for path, body := range map[string]string{
		filepath.Join(in, "a.txt"):     " \n",
		filepath.Join(in, "b.txt"):     "successful conversion",
		filepath.Join(out, "a.txt.md"): "old document",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(in, out, "", false, false, imgocr.OCRConfig{}); err == nil {
		t.Fatal("batch with one failed conversion must return an error")
	}
	for file, want := range map[string]string{"a.txt.md": "old document", "b.txt.md": "successful conversion\n"} {
		got, err := os.ReadFile(filepath.Join(out, file))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", file, got, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "a.txt.er")); err != nil {
		t.Fatal(err)
	}
}
