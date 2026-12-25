package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFromBytes(t *testing.T) {
	// utf8BOM 은 테스트에서 BOM 류 케이스를 만들기 위해 재사용한다.
	cases := []struct {
		name string
		data []byte
		want Type
	}{
		{"zip", []byte{0x50, 0x4B, 0x03, 0x04, 0x00}, Zip},
		{"cfb", []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, CFB},
		{"pdf", []byte("%PDF-1.4"), PDF},
		{"gzip", []byte{0x1F, 0x8B, 0x08, 0x00}, Gzip},
		{"fasoo", []byte("<!-- FasooSecureContainer..."), FasooDRM},
		{"drmone", []byte("DRMONE marker at start"), DRMONE},
		{"rtf", []byte(`{\rtf1\ansi\deff0`), RTF},
		{"html_doctype", []byte("<!DOCTYPE html>\n<html>"), HTML},
		{"html_root", []byte("<html lang=\"ko\">"), HTML},
		{"xml", []byte(`<?xml version="1.0" encoding="utf-8"?>`), XML},
		{"unknown", []byte("plain text data"), Unknown},
	}
	for _, c := range cases {
		got := FromBytes(c.data, int64(len(c.data)))
		if got != c.want {
			t.Errorf("%s: FromBytes = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestFromBytes_imageTypes 는 PNG/JPEG/GIF/BMP/WebP/TIFF 의 이미지 매직바이트를
// Image 로 감지하는지 검증한다. 이미지는 이진 형식이라 BOM 과 충돌하지 않는다.
func TestFromBytes_imageTypes(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want Type
	}{
		{"png", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, Image},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, Image},
		{"gif87a", []byte("GIF87a"), Image},
		{"gif89a", []byte("GIF89a"), Image},
		{"bmp", []byte("BM\x06\x00"), Image},
		{"webp", []byte("RIFF\x24\x00\x00\x00WEBPVP8 "), Image},
		{"tiff_le", []byte{0x49, 0x49, 0x2A, 0x00}, Image},
		{"tiff_be", []byte{0x4D, 0x4D, 0x00, 0x2A}, Image},
	}
	for _, c := range cases {
		got := FromBytes(c.data, int64(len(c.data)))
		if got != c.want {
			t.Errorf("%s: FromBytes = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestFromBytes_BOMPrefix 는 UTF-8 BOM(EF BB BF) 이 앞에 붙어도 텍스트 계열
// 포맷(RTF/HTML/XML/플레인)이 여전히 감지되는지 검증한다. Windows 편집기에서
// 저장한 파일이 BOM 과 함께 오는 흔한 상황을 반영한다.
func TestFromBytes_BOMPrefix(t *testing.T) {
	cases := []struct {
		name string
		body []byte
		want Type
	}{
		{"rtf", []byte(`{\rtf1\ansi`), RTF},
		{"html", []byte("<!DOCTYPE html>"), HTML},
		{"xml", []byte(`<?xml version="1.0"?>`), XML},
	}
	for _, c := range cases {
		data := append(append([]byte{}, utf8BOM...), c.body...)
		got := FromBytes(data, int64(len(data)))
		if got != c.want {
			t.Errorf("BOM+%s: FromBytes = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestFromBytes_DRMONE_noBOM 은 BOM 이 앞에 붙은 DRMONE 마커도 잡는지, 그리고
// 첫 64바이트 밖의 본문에서 "DRMONE" 문자열이 나타나도 오탐하지 않는지 검증한다.
func TestFromBytes_DRMONE(t *testing.T) {
	// BOM + 시작부에 DRMONE → 감지되어야 한다.
	withBOM := append(append([]byte{}, utf8BOM...), []byte("PK DRMONE marker at start...")...)
	if got := FromBytes(withBOM, int64(len(withBOM))); got != DRMONE {
		t.Errorf("BOM+시작 DRMONE = %v, want %v", got, DRMONE)
	}

	// 본문(앞 100바이트) 에 DRMONE 문자열만 있고 마커가 아님 → 오탐 금지.
	body := make([]byte, 100)
	copy(body, "This is a document body.")
	copy(body[70:], "DRMONE") // 앞 64바이트 밖
	if got := FromBytes(body, int64(len(body))); got == DRMONE {
		t.Error("본문 DRMONE 문자열을 DRMONE 으로 오탐 (거짓 양성)")
	}
}

// TestFromBytes_leggyZip 은 PK 메직바이트의 레거시 변형(empty)도 Zip 으로
// 처리되는지 확인한다. 현행 로직은 03/05/07 만 허용하므로 00 은 Zip 이 아니다.
func TestFromBytes_leggyZip(t *testing.T) {
	// empty zip 헤더(PK 00) — 실제로는 Zip 아카이브로 다루기 어렵지만 Zip 으로
	// 분류되는지 여부를 문서화한다. 00 은 현재 로직에서 미지원이다.
	data := []byte{0x50, 0x4B, 0x00, 0x00, 0x00, 0x00}
	got := FromBytes(data, int64(len(data)))
	// 00 은 현재 지원 범위(03/05/07)에 없으므로 Unknown 이 기대값이다.
	if got != Unknown {
		t.Errorf("PK 00 = %v, want %v (미지원 레거시)", got, Unknown)
	}
}

// TestFromBytes_caseInsensitiveHTML 은 HTML 매직바이트가 대소문자를 구분하지
// 않고 감지되는지 검증한다.
func TestFromBytes_caseInsensitiveHTML(t *testing.T) {
	cases := []string{
		"<!DOCTYPE HTML>",
		"<!doctype html>",
		"<HTML lang=\"en\">",
		"<html>",
	}
	for _, c := range cases {
		if got := FromBytes([]byte(c), int64(len(c))); got != HTML {
			t.Errorf("%q = %v, want %v", c, got, HTML)
		}
	}
}

// TestFromFile 이 실제 파일을 읽어서 감지하는지 검증한다. BOM 이 붙은 RTF 파일을
// 임시로 만들어 FromFile 이 RTF 로 감지하는지 확인한다.
func TestFromFile_BOMRTF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.unknownext")
	data := append(append([]byte{}, utf8BOM...), []byte(`{\rtf1\ansi\deff0 Hello}`)...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("임시 파일 생성 실패: %v", err)
	}
	got, err := FromFile(path)
	if err != nil {
		t.Fatalf("FromFile 오류: %v", err)
	}
	if got != RTF {
		t.Errorf("FromFile(BOM RTF) = %v, want %v", got, RTF)
	}
}

// TestFromFile_notFound 는 존재하지 않는 파일 오류를 검증한다.
func TestFromFile_notFound(t *testing.T) {
	if _, err := FromFile(filepath.Join(t.TempDir(), "없음.bin")); err == nil {
		t.Error("없는 파일인데 오류 없음")
	}
}

// stripBOM 이 BOM 을 제거하고, BOM 이 없는 입력은 그대로 두는지 검증한다.
func TestStripBOM(t *testing.T) {
	// BOM 있는 경우
	with := append([]byte{}, utf8BOM...)
	with = append(with, []byte("abc")...)
	rest, ok := stripBOM(with)
	if !ok || string(rest) != "abc" {
		t.Errorf("stripBOM(BOM) = %q, %v; want %q, true", rest, ok, "abc")
	}
	// BOM 없는 경우
	plain := []byte("abc")
	rest, ok = stripBOM(plain)
	if ok || string(rest) != "abc" {
		t.Errorf("stripBOM(plain) = %q, %v; want %q, false", rest, ok, "abc")
	}
}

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

// TestFindEmbedded 는 Fasoo/DRMONE 래퍼 헤더 뒤에 실제 본문 시그니처가 있으면
// 그 오프셋과 종류를, 래퍼가 아니거나 발견 못하면 ok=false 를 돌려주는지 검증한다.
func TestFindEmbedded(t *testing.T) {
	fasooHdr := []byte(`<!-- FasooSecureContainer - Ver FSN 1.1 -->`)
	cases := []struct {
		name     string
		data     []byte
		wantKind Type
		wantOK   bool
	}{
		{
			"fasoo_zip",
			concat(fasooHdr, []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x00, 0x01, 0x02, 0x03}, []byte{0x50, 0x4B, 0x03, 0x04, 0x14, 0x00}),
			Zip, true,
		},
		{
			"drmone_pdf",
			concat([]byte(`PK DRMONE marker at start...`), []byte("%PDF-1.5\x00(header) 1 0 obj")),
			PDF, true,
		},
		{
			"fasoo_jpeg",
			concat(fasooHdr, []byte{0x11, 0x11, 0x11, 0x11, 0x11}, []byte{0xFF, 0xD8, 0xFF, 0xE0}),
			Image, true,
		},
		{"plain_pdf", []byte("%PDF-1.4 abc"), PDF, false},
		{"plain_zip", []byte{0x50, 0x4B, 0x03, 0x04, 0x00}, Zip, false},
		{"empty", nil, Unknown, false},
	}
	for _, c := range cases {
		off, kind, ok := FindEmbedded(c.data)
		if ok != c.wantOK {
			t.Errorf("%s: ok=%v, want %v", c.name, ok, c.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if kind != c.wantKind {
			t.Errorf("%s: kind=%v, want %v", c.name, kind, c.wantKind)
		}
		if off <= 0 {
			t.Errorf("%s: offset=%d, want >0", c.name, off)
		}
	}
}

// TestFindEmbedded_offset 는 Fasoo 래퍼 뒤 본문이 실제 시작하는 정확한 오프셋을
// 반환하는지 검증한다. docs/narak-notes.md 의 "내부 오프셋 실제 zip" 사례와 연결된다.
func TestFindEmbedded_offset(t *testing.T) {
	hdr := []byte(`<!-- FasooSecureContainer - Ver FSN 1.1 -->`)
	body := []byte{0x50, 0x4B, 0x03, 0x04, 0x14, 0x00}
	dst := make([]byte, 0, len(hdr)+len(body))
	dst = append(dst, hdr...)
	dst = append(dst, body...)
	off, kind, ok := FindEmbedded(dst)
	if !ok {
		t.Fatal("임베디드 미발견")
	}
	want := len(hdr) // 본문이 헤더 바로 뒤부터 시작하므로 헤더 길이와 같아야 한다
	if off != want {
		t.Errorf("offset=%d, want %d (헤더 길이 뒤)", off, want)
	}
	if kind != Zip {
		t.Errorf("kind=%v, want %v", kind, Zip)
	}
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// TestFromFile_realSamples 는 samples-docs 의 실제 파일로 감지가 올바른지
// 통합 검증한다. BOM 이 붙은 텍스트 계열 파일(hml/txt) 이 포함되어 있어
// BOM 처리 회귀를 잡는다. samples-docs 가 없으면 skip 한다.
func TestFromFile_realSamples(t *testing.T) {
	cases := []struct {
		rel  string // 모듈 루트 기준 samples-docs 경로
		want Type
	}{
		{"samples-docs/hml/formatting_table.hml", XML}, // BOM + <?xml
		{"samples-docs/txt/보고서.txt", Unknown},          // BOM + 플레인 → 시그니처 없음
		{"samples-docs/rtf/보고서.rtf", RTF},              // {\rtf
		{"samples-docs/html/보고서.html", HTML},           // <!DOCTYPE html
		{"samples-docs/csv/실적.csv", Unknown},           // 플레인 CSV → 시그니처 없음
		{"samples-docs/pdf/보고서.pdf", PDF},
		{"samples-docs/xlsx/실적.xlsx", Zip},
		{"samples-docs/xls/실적.xls", CFB},
	}
	for _, c := range cases {
		abs := filepath.Join(moduleRoot(t), c.rel)
		if _, err := os.Stat(abs); err != nil {
			t.Skipf("샘플 없음(samples-docs 미포함 환경): %s", abs)
		}
		got, err := FromFile(abs)
		if err != nil {
			t.Errorf("%s: FromFile 오류: %v", c.rel, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: %v, want %v", c.rel, got, c.want)
		}
	}
}
