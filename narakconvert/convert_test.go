package narakconvert

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/detect"
)

// samplesRoot 는 Go 모듈 루트(go.mod) 아래의 샘플 문서 폴더다.
// 참고: samples-docs 는 .gitignore 로 제외된 개발용 샘플 폴더다.
// 리포지토리 클론만 받은 환경(samples-docs 부재)에서는 테스트를 Skip 한다.
const samplesRoot = "samples-docs"

// moduleRoot 는 현재 디렉토리에서 go.mod 를 찾아 모듈 루트를 돌려준다.
// go test 는 패키지 디렉토리에서 실행되므로 부모로 올라가며 go.mod 를 찾는다.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("작업 디렉토리 조회 실패: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Skip("go.mod 를 찾지 못해 모듈 루트를 결정할 수 없음")
		}
		dir = parent
	}
}

// samplePath 는 모듈 루트의 samplesRoot 아래 rel 경로를 절대경로로 돌려준다.
// rel 은 samplesRoot 를 포함한 저장소-루트 기준 경로여야 한다.
func samplePath(t *testing.T, rel string) string {
	t.Helper()
	abs, err := filepath.Abs(rel)
	if err != nil {
		t.Fatalf("경로 해석 실패 %q: %v", rel, err)
	}
	// go test 는 패키지 디렉토리에서 실행되지만 상대경로는 저장소 루트에서
	// 해석해야 하므로, 모듈 루트가 있으면 그 아래 samples-docs 로 재해석한다.
	root := moduleRoot(t)
	rootRel := filepath.Join(root, rel)
	if _, err := os.Stat(rootRel); err == nil {
		abs = rootRel
	}
	if _, err := os.Stat(abs); err != nil {
		if os.IsNotExist(err) {
			t.Skipf("샘플 없음(samples-docs 미포함 환경): %s", abs)
		}
		t.Fatalf("샘플 접근 실패 %q: %v", abs, err)
	}
	return abs
}

// TestConvertToMarkdown_supportedFormats 는 narak 가 지원하는 대표 포맷 샘플이
// 마크다운 문자열로 변환되는지 검증한다. 이 패키지가 mcp-servers 등 외부에서
// 어떤 포맷을 제공하는지(사용 범위)를 테스트로 명시한다.
func TestConvertToMarkdown_supportedFormats(t *testing.T) {
	cases := []struct {
		name string
		rel  string // samples-docs 기준 경로
	}{
		{"xlsx", filepath.Join(samplesRoot, "xlsx", "실적.xlsx")},
		{"xlsm", filepath.Join(samplesRoot, "실적.xlsm")},
		{"xls", filepath.Join(samplesRoot, "xls", "실적.xls")},
		{"csv", filepath.Join(samplesRoot, "실적.csv")},
		{"txt", filepath.Join(samplesRoot, "보고서.txt")},
		{"html", filepath.Join(samplesRoot, "html", "보고서.html")},
		{"docx", filepath.Join(samplesRoot, "보고서.docx")},
		{"docm", filepath.Join(samplesRoot, "보고서.docm")},
		{"odt", filepath.Join(samplesRoot, "보고서.odt")},
		{"odp", filepath.Join(samplesRoot, "발표.odp")},
		{"rtf", filepath.Join(samplesRoot, "보고서.rtf")},
		{"ppt", filepath.Join(samplesRoot, "발표.ppt")},
		{"pptx", filepath.Join(samplesRoot, "발표.pptx")},
		{"pptm", filepath.Join(samplesRoot, "발표.pptm")},
		{"pdf", filepath.Join(samplesRoot, "pdf", "보고서.pdf")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			abs := samplePath(t, tc.rel)
			res, err := ConvertToMarkdown(abs, "")
			if err != nil {
				t.Fatalf("ConvertToMarkdown(%q) 오류: %v", tc.rel, err)
			}
			if res == nil {
				t.Fatalf("ConvertToMarkdown(%q) 가 nil 결과 반환", tc.rel)
			}
			if strings.TrimSpace(res.Markdown) == "" {
				t.Errorf("마크다운 결과가 비어 있음: %s", tc.rel)
			}
			if res.Format != "markdown" {
				t.Errorf("Format = %q, want %q", res.Format, "markdown")
			}
			if res.Source != abs {
				t.Errorf("Source = %q, want %q", res.Source, abs)
			}
			t.Logf("OK %-6s markdown %d bytes", tc.name, len(res.Markdown))
		})
	}
}

// TestConvertToMarkdown_plainFormats 는 플레인(비-오피스) 확장자(.txt/.csv/.html/.sh)
// 가 플레인 처리 경로로 변환되는지 검증한다.
func TestConvertToMarkdown_plainFormats(t *testing.T) {
	files := []string{
		filepath.Join(samplesRoot, "보고서.txt"),
		filepath.Join(samplesRoot, "실적.csv"),
		filepath.Join(samplesRoot, "html", "보고서.html"),
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			abs := samplePath(t, f)
			res, err := ConvertToMarkdown(abs, "")
			if err != nil {
				t.Fatalf("ConvertToMarkdown(%s) 오류: %v", filepath.Base(f), err)
			}
			if strings.TrimSpace(res.Markdown) == "" {
				t.Errorf("플레인 변환 결과 비어 있음: %s", f)
			}
			t.Logf("OK %-16s markdown %d bytes", filepath.Base(f), len(res.Markdown))
		})
	}
}

// TestConvertToMarkdown_withOutputDir 는 outDir 을 지정하면 원본명.확장자.md
// 파일이 생성되고 Result.Output 에 경로가 채워지는지 검증한다.
func TestConvertToMarkdown_withOutputDir(t *testing.T) {
	abs := samplePath(t, filepath.Join(samplesRoot, "실적.csv"))
	dir := t.TempDir()
	res, err := ConvertToMarkdown(abs, dir)
	if err != nil {
		t.Fatalf("ConvertToMarkdown(outDir) 오류: %v", err)
	}
	if res.Output == "" {
		t.Fatal("Output 경로가 비어 있음")
	}
	if !strings.HasPrefix(res.Output, dir) {
		t.Errorf("Output(%q) 이 outDir(%q) 밖", res.Output, dir)
	}
	b, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatalf("생성된 MD 읽기 실패: %v", err)
	}
	if strings.TrimSpace(string(b)) == "" {
		t.Errorf("생성된 MD 파일이 비어 있음: %s", res.Output)
	}
	t.Logf("Output: %s", res.Output)
}

// TestConvertZip 는 zip 아카이브 안의 지원 문서를 일괄 변환하고 결과 목록을
// 돌려주는지 검증한다. 샘플 txt/csv 로 zip 을 구성해 실제 변환 성공 문서가
// 있는 경우와 DRM 문서가 skip 되는 경우를 함께 확인한다.
func TestConvertZip(t *testing.T) {
	dir := t.TempDir()

	// 대상 파일: 변환 가능한 텍스트/CSV 를 임시 폴더에 만든다.
	txtSrc := filepath.Join(dir, "샘플.txt")
	if err := os.WriteFile(txtSrc, []byte("NARAK 변환 테스트 문서입니다.\n두 번째 줄."), 0o644); err != nil {
		t.Fatalf("임시 txt 생성 실패: %v", err)
	}
	csvSrc := filepath.Join(dir, "샘플.csv")
	if err := os.WriteFile(csvSrc, []byte("이름,점수\n홍길동,90\n김철수,80"), 0o644); err != nil {
		t.Fatalf("임시 csv 생성 실패: %v", err)
	}
	// 미지원 파일(이미지) 은 이 zip 에서 건너뛰어야 한다.
	imgSrc := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(imgSrc, []byte{0x89, 0x50, 0x4e, 0x47}, 0o644); err != nil {
		t.Fatalf("임시 이미지 생성 실패: %v", err)
	}

	zipPath := filepath.Join(dir, "mix.zip")
	if err := zipImagesToFile(zipPath, txtSrc, csvSrc, imgSrc); err != nil {
		t.Fatalf("테스트 zip 생성 실패: %v", err)
	}

	results, err := ConvertZip(zipPath, "")
	if err != nil {
		t.Fatalf("ConvertZip 오류: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("ConvertZip 결과가 비어 있음")
	}

	// 변환 성공 문서와 건너뛴(미지원) 문서를 분류한다.
	var ok int
	for _, r := range results {
		if r.Format == "error" {
			t.Errorf("의도한 변환 실패 없음: %s (%s)", r.Source, r.Markdown)
			continue
		}
		ok++
		if strings.TrimSpace(r.Markdown) == "" {
			t.Errorf("zip 내부 %q 마크다운 비어 있음", r.Source)
		}
		t.Logf("OK zip 내부 %-10s markdown %d bytes", filepath.Base(r.Source), len(r.Markdown))
	}
	if ok == 0 {
		t.Fatal("zip 내부에 변환 성공 문서 없음")
	}
	if ok != 2 { // txt, csv 두 개만 변환되어야 함 (png 는 지원 안 함)
		t.Errorf("변환 성공 문서 수 = %d, want 2", ok)
	}
}

// TestConvertDownloadError 는 존재하지 않는 파일/디렉토리에 대한 오류를 검증한다.
func TestConvertToMarkdown_notFound(t *testing.T) {
	_, err := ConvertToMarkdown(filepath.Join(t.TempDir(), "없는파일.xlsx"), "")
	if err == nil {
		t.Fatal("없는 파일인데 오류 없음")
	}
	if !strings.Contains(err.Error(), "찾을 수") {
		t.Errorf("오류 메시지에 '찾을 수' 없음: %v", err)
	}
}

// TestConvertToMarkdown_unsupportedContent 는 확장자도 내용도 형식을 정하지 못하는
// 파일이 KindUnsupported 오류로 끝나는지 검증한다. 텍스트는 확장자와 무관하게
// 텍스트로 변환된다.
func TestConvertToMarkdown_unsupportedContent(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "파일.xyz")
	if err := os.WriteFile(bad, []byte{0x00, 0x01, 0x02, 0x03, 0xFE}, 0o644); err != nil {
		t.Fatalf("임시 파일 생성 실패: %v", err)
	}
	_, err := ConvertToMarkdown(bad, "")
	if !errors.Is(err, &detect.Error{Kind: detect.KindUnsupported}) {
		t.Fatalf("미지원 내용 오류 = %v, want KindUnsupported", err)
	}

	txt := filepath.Join(dir, "메모.xyz")
	if err := os.WriteFile(txt, []byte("dummy text"), 0o644); err != nil {
		t.Fatalf("임시 파일 생성 실패: %v", err)
	}
	res, err := ConvertToMarkdown(txt, "")
	if err != nil {
		t.Fatalf("텍스트 내용 변환 오류: %v", err)
	}
	if !strings.Contains(res.Markdown, "dummy text") {
		t.Errorf("텍스트 본문 누락: %q", res.Markdown)
	}
}

// TestConvertZip_emptyZip 는 변환 가능한 문서가 없는 zip(빈/이미지만)에
// 대한 오류를 검증한다.
func TestConvertZip_noDocs(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(img, []byte{0x89, 0x50, 0x4e, 0x47}, 0o644); err != nil {
		t.Fatalf("임시 이미지 생성 실패: %v", err)
	}
	badZip := filepath.Join(dir, "empty.zip")
	if err := zipImagesToFile(badZip, img); err != nil {
		t.Fatalf("테스트 zip 생성 실패: %v", err)
	}
	_, err := ConvertZip(badZip, "")
	if err == nil {
		t.Fatal("지원 문서 없는 zip 인데 오류 없음")
	}
	if !strings.Contains(err.Error(), "변환 가능한 문서가 없습니다") {
		t.Errorf("오류 메시지에 '변환 가능한 문서가 없습니다' 없음: %v", err)
	}
}

// zipImagesToFile 은 주어진 파일들을 zip 아카이브로 묶어 zipPath 에 쓴다.
func zipImagesToFile(zipPath string, files ...string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for _, src := range files {
		w, err := zw.Create(filepath.Base(src))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return zw.Close()
}

// TestWriteMarkdownFile 는 outDir 과 원본 경로로 마크다운 파일 명명 규칙
// (원본명.확장자.md) 을 검증한다.
func TestWriteMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	out, err := writeMarkdownFile(dir, filepath.Join("/tmp", "샘플.xlsx"), "# md")
	if err != nil {
		t.Fatalf("writeMarkdownFile 오류: %v", err)
	}
	want := filepath.Join(dir, "샘플.xlsx.md")
	if out != want {
		t.Errorf("Output = %q, want %q", out, want)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("작성된 파일 읽기 실패: %v", err)
	}
	if string(b) != "# md" {
		t.Errorf("내용 = %q, want %q", string(b), "# md")
	}
}
