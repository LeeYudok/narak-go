package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/cmd/internal/imgocr"
)

func TestRunDetectAndConvert(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(src, []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runDetect([]string{src}); err != nil {
		t.Fatalf("runDetect failed: %v", err)
	}

	txt := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(txt, []byte("심사팀 승인신청서 테스트 본문입니다."), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runConvert([]string{"-o", outDir, "-m", txt}); err != nil {
		t.Fatalf("runConvert failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(outDir, "note.txt.md"))
	if err != nil {
		t.Fatalf("read output md: %v", err)
	}
	if !strings.Contains(string(got), "taxonomy_version:") {
		t.Fatalf("expected frontmatter in output:\n%s", string(got))
	}
}

func TestPAE_NK_FormatsAndCheck(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(src, []byte("# 제목\n\n본문 테스트입니다.\n\n|A|B|\n|---|---|\n|1|2|\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format  string
		outFile string
		want    string
	}{
		{"html", "sample.txt.html", "<h1>제목</h1>"},
		{"text", "sample.txt.txt", "A\tB"},
		{"chunks", "sample.txt.chunks.json", `"id": "c-1"`},
	} {
		if err := runConvert([]string{"-o", outDir, "-F", tc.format, src}); err != nil {
			t.Fatalf("runConvert(%s) failed: %v", tc.format, err)
		}
		b, err := os.ReadFile(filepath.Join(outDir, tc.outFile))
		if err != nil {
			t.Fatalf("read %s: %v", tc.outFile, err)
		}
		if !strings.Contains(string(b), tc.want) {
			t.Fatalf("%s missing %q:\n%s", tc.outFile, tc.want, string(b))
		}
	}
	if err := runCheck([]string{src}); err != nil {
		t.Fatalf("runCheck failed: %v", err)
	}
}

func TestPAE_NK_Manifest(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(src, []byte("심사팀 승인신청서 본문"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "manifest.jsonl")
	if err := runConvert([]string{"-o", outDir, "-manifest", manifest, src}); err != nil {
		t.Fatalf("runConvert(-manifest) failed: %v", err)
	}
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !strings.Contains(string(b), `"DocType":"approval_request"`) {
		t.Fatalf("unexpected manifest:\n%s", string(b))
	}
}

// TestPAE_NK_ConvertMultiArgs_Spec pins #11: every path argument is converted
// (not only the first), files and directories can be mixed, and a missing -o
// directory is created.
func TestPAE_NK_ConvertMultiArgs_Spec(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(sub, "c.txt")
	for _, p := range []string{a, b, c} {
		if err := os.WriteFile(p, []byte("본문 "+filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outDir := filepath.Join(dir, "out", "nested")
	if err := runConvert([]string{"-o", outDir, a, b, sub}); err != nil {
		t.Fatalf("runConvert failed: %v", err)
	}
	for _, name := range []string{"a.txt.md", "b.txt.md", "c.txt.md"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Errorf("missing output %s: %v", name, err)
		}
	}
	if err := runConvert([]string{"-t", filepath.Join(dir, "x.hwpx"), a, b}); err == nil {
		t.Errorf("-t with two inputs: want error, got nil")
	}
}

// TestPAE_NK_ConvertFailures_Spec pins failure reporting for multi-file
// convert: nk returned only the first error, so with two broken files one
// went unreported. Every failure must be listed, in path order, the good
// file must still convert, and a single-file failure keeps its plain error.
func TestPAE_NK_ConvertFailures_Spec(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	// A truncated HWP 3.0 file: valid signature, no document after it.
	broken := append([]byte("HWP Document File V3.00 \x1a\x01\x02\x03\x04\x05"), make([]byte, 20)...)
	for name, body := range map[string][]byte{"ok.txt": []byte("본문"), "b1.hwp": broken, "b2.hwp": broken} {
		if err := os.WriteFile(filepath.Join(in, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out")
	err := runConvert([]string{"-o", out, in})
	var cf *convertFailures
	if !errors.As(err, &cf) {
		t.Fatalf("runConvert error = %v, want *convertFailures", err)
	}
	msg := err.Error()
	lines := strings.Split(msg, "\n")
	if lines[0] != "2 of 3 files failed:" || len(lines) != 3 {
		t.Fatalf("report =\n%s", msg)
	}
	if !strings.Contains(lines[1], "b1.hwp") || !strings.Contains(lines[2], "b2.hwp") || !strings.HasPrefix(lines[1], "  - ") {
		t.Fatalf("failures not listed in path order:\n%s", msg)
	}
	if _, serr := os.Stat(filepath.Join(out, "ok.txt.md")); serr != nil {
		t.Fatalf("good file not converted: %v", serr)
	}

	err = runConvert([]string{"-o", out, filepath.Join(in, "b1.hwp")})
	if err == nil || errors.As(err, &cf) || strings.Contains(err.Error(), "files failed") {
		t.Fatalf("single-file error = %v, want the plain per-file error", err)
	}
}

func TestPAE_NK_CheckScannedContentChars_Spec(t *testing.T) {
	scanned := "<!-- Page 1 -->\n\n![이미지 1](3. (sample)_document_img_1.jpg)\n\n<!-- Page 2 -->\n\n![이미지 2](3. (sample)_document_img_2.jpg)\n"
	if got := countContentChars(scanned); got != 0 {
		t.Fatalf("countContentChars(scanned) = %d, want 0", got)
	}
	withText := scanned + "\n## 1. 보안성 검토 여부\n자체 보안성심의 대상\n"
	if got := countContentChars(withText); got == 0 {
		t.Fatalf("countContentChars(withText) = 0, want > 0")
	}
}

func TestPAE_NK_MergePDFOCR_Spec(t *testing.T) {
	base := "<!-- Page 1 -->\n\n![이미지 1](doc_img_1.jpg)\n\n<!-- Page 2 -->\n\n![이미지 2](doc_img_2.jpg)\n"
	pages := []imgocr.PageInput{{Page: 1}, {Page: 2}}
	texts := []string{"첫 페이지 본문", "둘째 페이지 본문"}
	got := mergePDFOCR(base, pages, texts)
	p1Idx := strings.Index(got, "첫 페이지 본문")
	p2Marker := strings.Index(got, "<!-- Page 2 -->")
	p2Idx := strings.Index(got, "둘째 페이지 본문")
	if p1Idx < 0 || p2Marker < 0 || p2Idx < 0 || !(p1Idx < p2Marker && p2Marker < p2Idx) {
		t.Fatalf("mergePDFOCR out of order:\n%s", got)
	}
}
