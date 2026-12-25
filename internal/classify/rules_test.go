package classify

import (
	"os"
	"path/filepath"
	"testing"

	"narak/internal/detect"
)

// TestDefaultRules_Folder 는 내장 기본 규칙이 기대한 폴더명 매핑을 만드는지
// 검증한다. 규칙(접두어 계열 + 번호)을 바꾸면 이 테스트 기대값도 함께 갱신해
// 규칙 변경을 테스트로 고정한다.
func TestDefaultRules_Folder(t *testing.T) {
	if got := DefaultRules().Format.Unclassified; got != "00_unclassified" {
		t.Errorf("Unclassified = %q, want 00_unclassified", got)
	}
	if got := DefaultRules().Format.OutputRoot; got != "_format" {
		t.Errorf("OutputRoot = %q, want _format", got)
	}
	fr := DefaultRules().Format
	checks := map[detectKey]string{
		{detect.DRMONE, ""}:      "X01_drmone",
		{detect.FasooDRM, ""}:    "X02_fasoo",
		{detect.PDF, ".pdf"}:     "F01_pdf",
		{detect.Zip, ".xlsx"}:    "S02_xlsx",
		{detect.CFB, ".xls"}:     "S01_xls",
		{detect.Unknown, ".txt"}: "T01_txt",
		{detect.Image, ".png"}:   "I01_png",
		{detect.Image, ".jpg"}:   "I02_jpg",
		{detect.Image, ".bin"}:   "I99_image", // 일치 확장자 없음 -> 이미지 fallback
		{detect.Zip, ".bin"}:     "A01_zip",   // 매핑 없음 -> fallback
		{detect.CFB, ".bin"}:     "A02_cfb",
	}
	for k, want := range checks {
		got := fr.Folder(k.t, k.ext)
		if got != want {
			t.Errorf("Folder(type=%v, ext=%q) = %q, want %q", k.t, k.ext, got, want)
		}
	}
}

// detectKey 는 Folder 입력 (마름).
type detectKey struct {
	t   detect.Type
	ext string
}

// TestLoadRules 는 외부 JSON 규칙 파일을 올바르게 로드하는지 검증한다.
func TestLoadRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.json")
	jsonBody := `{
		"format": {
			"unclassified": "09_inbox",
			"outputRoot": "_f",
			"drmFolders": { "drmone": "X09_drmone", "fasoo-drm": "X09_fasoo" },
			"folders": { ".xlsx": "S07_xlsx" },
			"fallbacks": { "other": "99_etc" }
		}
	}`
	if err := os.WriteFile(path, []byte(jsonBody), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRules(path)
	if err != nil {
		t.Fatalf("LoadRules 오류: %v", err)
	}
	if r.Format.Unclassified != "09_inbox" {
		t.Errorf("Unclassified = %q, want 09_inbox", r.Format.Unclassified)
	}
	if r.Format.OutputRoot != "_f" {
		t.Errorf("OutputRoot = %q, want _f", r.Format.OutputRoot)
	}
	if got := r.Format.Folder(detect.Zip, ".xlsx"); got != "S07_xlsx" {
		t.Errorf("Folder(xlsx) = %q, want S07_xlsx", got)
	}
	if got := r.Format.Folder(detect.DRMONE, ""); got != "X09_drmone" {
		t.Errorf("Folder(DRMONE) = %q, want X09_drmone", got)
	}
	// 매핑에 없고 fallback other 로.
	if got := r.Format.Folder(detect.Unknown, ".nope"); got != "99_etc" {
		t.Errorf("Folder(other) = %q, want 99_etc", got)
	}
}

// TestLoadRules_emptyFieldsFallback 은 JSON 에 일부 필드가 없으면 내장 기본값으로
// 채워지는지 검증한다.
func TestLoadRules_emptyFieldsFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(path, []byte(`{"format":{"folders":{".csv":"C99_csv"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRules(path)
	if err != nil {
		t.Fatalf("LoadRules 오류: %v", err)
	}
	if r.Format.OutputRoot != "_format" {
		t.Errorf("OutputRoot = %q, want 내장 기본 _format", r.Format.OutputRoot)
	}
	if r.Format.Unclassified != "00_unclassified" {
		t.Errorf("Unclassified = %q, want 내장 기본", r.Format.Unclassified)
	}
	// 파일에 준 csv 규칙은 유지.
	if got := r.Format.Folder(detect.Unknown, ".csv"); got != "C99_csv" {
		t.Errorf("Folder(csv) = %q, want C99_csv", got)
	}
}

// TestLoadRulesMissingFallback 은 규칙 파일이 없으면 DefaultRules 로 폴백한다.
func TestLoadRulesMissingFallback(t *testing.T) {
	if r := LoadRulesOrFallback(filepath.Join(t.TempDir(), "no.json")); r.Format.OutputRoot != "_format" {
		t.Errorf("폴백 실패: OutputRoot = %q", r.Format.OutputRoot)
	}
	if r := LoadRulesOrFallback(""); r.Format.Unclassified != "00_unclassified" {
		t.Errorf("빈 경로 폴백 실패: %q", r.Format.Unclassified)
	}
}

// TestFormatRules_FolderFromProbe 는 확장자가 어긋나도 내용 기반 감지 결과를
// 우선해 분류 폴더를 고르는지 검증한다.
func TestFormatRules_FolderFromProbe(t *testing.T) {
	fr := DefaultFormat()
	cases := []struct {
		name  string
		probe detect.Result
		ext   string
		want  string
	}{
		{
			name:  "hwp content saved as xls",
			probe: detect.Result{Container: detect.CFB, Format: detect.FormatHWP, ExtMismatch: true},
			ext:   ".xls",
			want:  fr.Folders[".hwp"],
		},
		{
			name:  "xlsx content saved as hwp",
			probe: detect.Result{Container: detect.Zip, Format: detect.FormatXLSX, ExtMismatch: true},
			ext:   ".hwp",
			want:  fr.Folders[".xlsx"],
		},
		{
			name:  "pdf content saved as txt",
			probe: detect.Result{Container: detect.PDF, Format: detect.FormatPDF, ExtMismatch: true},
			ext:   ".txt",
			want:  fr.Folders[".pdf"],
		},
		{
			name:  "drmone ignores extension",
			probe: detect.Result{Container: detect.DRMONE, Format: detect.FormatDRM},
			ext:   ".xlsx",
			want:  fr.DRMFolders["drmone"],
		},
		{
			name:  "text falls back to extension",
			probe: detect.Result{Container: detect.Unknown, Format: detect.FormatText},
			ext:   ".csv",
			want:  fr.Folders[".csv"],
		},
		{
			name:  "unknown falls back to extension",
			probe: detect.Result{Container: detect.Unknown, Format: detect.FormatUnknown},
			ext:   ".nope",
			want:  fr.fallbackOther(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fr.FolderFromProbe(tc.probe, tc.ext); got != tc.want {
				t.Errorf("FolderFromProbe(%+v, %q) = %q, want %q", tc.probe, tc.ext, got, tc.want)
			}
		})
	}
}

// TestLoadRulesBrokenFallback 은 깨진 JSON 을 만나면 DefaultRules 로 폴백한다.
func TestLoadRulesBrokenFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(path, []byte(`{"format": {broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := LoadRulesOrFallback(path); r.Format.OutputRoot != "_format" {
		t.Errorf("깨진 JSON 폴백 실패: %q", r.Format.OutputRoot)
	}
}
