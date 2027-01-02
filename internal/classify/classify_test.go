package classify

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/detect"
)

// TestFolder 는 detect.Type 과 확장자 조합이 올바른 분류 폴더명으로
// 이어지는지 검증한다. DRM 계열은 별도 폴더(DRMONE/FasooSecure)로 분리한다.
func TestFolder(t *testing.T) {
	cases := []struct {
		name string
		typ  detect.Type
		ext  string
		want string
	}{
		{"drmone", detect.DRMONE, ".xlsx", "X01_drmone"},
		{"drmone_noext", detect.DRMONE, "", "X01_drmone"},
		{"fasoo", detect.FasooDRM, ".pdf", "X02_fasoo"},
		{"cfb_xls", detect.CFB, ".xls", "S01_xls"},
		{"cfb_hwp", detect.CFB, ".hwp", "D04_hwp"},
		{"cfb_doc", detect.CFB, ".doc", "D01_doc"},
		{"cfb_ppt", detect.CFB, ".ppt", "P01_ppt"},
		{"cfb_other", detect.CFB, ".bin", "A02_cfb"},
		{"zip_xlsx", detect.Zip, ".xlsx", "S02_xlsx"},
		{"zip_xlsm", detect.Zip, ".xlsm", "S03_xlsm"},
		{"zip_docx", detect.Zip, ".docx", "D02_docx"},
		{"zip_hwpx", detect.Zip, ".hwpx", "D05_hwpx"},
		{"zip_pptx", detect.Zip, ".pptx", "P02_pptx"},
		{"zip_odt", detect.Zip, ".odt", "D07_odt"},
		{"zip_other", detect.Zip, ".bin", "A01_zip"},
		{"pdf", detect.PDF, ".pdf", "F01_pdf"},
		{"rtf", detect.RTF, ".rtf", "D06_rtf"},
		{"html", detect.HTML, ".html", "T04_html"},
		{"xml_hml", detect.XML, ".hml", "D08_hwpml"},
		{"xml_other", detect.XML, ".xml", "T06_xml"},
		{"unknown_txt", detect.Unknown, ".txt", "T01_txt"},
		{"unknown_csv", detect.Unknown, ".csv", "S04_csv"},
		{"unknown_md", detect.Unknown, ".md", "T02_md"},
		{"unknown_mht", detect.Unknown, ".mht", "T03_mht"},
		{"unknown_eml", detect.Unknown, ".eml", "T07_eml"},
		{"unknown_other", detect.Unknown, ".zmal", "90_other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Folder(c.typ, c.ext); got != c.want {
				t.Errorf("Folder(%v, %q) = %q, want %q", c.typ, c.ext, got, c.want)
			}
		})
	}
}

// TestMove 는 소스 파일을 출력 루트의 분류 폴더로 이동하고, 성공 시 원본이
// 제거되는지 확인한다. 이동 경로는 목적 폴더 + 원본 파일명이다.
func TestMove(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.pdf")
	body := []byte("%PDF-1.4 test")
	if err := os.WriteFile(src, body, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Move(src, dir)
	if err != nil {
		t.Fatalf("Move 오류: %v", err)
	}
	// 원본이 사라졌는지(이동 완료) 확인.
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("이동 후 원본이 남아있음: %s", src)
	}
	// 대상 폴더에 파일이 있고 내용이 보존됐는지 확인.
	gotPath := filepath.Join(out, "sample.pdf")
	b, err := os.ReadFile(gotPath)
	if err != nil {
		t.Fatalf("이동된 파일 읽기 실패: %v", err)
	}
	if string(b) != string(body) {
		t.Errorf("이동된 내용 불일치: got %q, want %q", b, body)
	}
	_ = dir
}

// TestMove_missingFile 는 없는 파일을 이동하려 하면 오류를 돌려주고
// 원본을 남기지 않는지 확인한다.
func TestMove_missingFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "nope.pdf")
	if _, err := Move(src, dir); err == nil {
		t.Fatal("없는 파일 이동에 오류 없음")
	}
}

// TestMove_RenamedFile 는 확장자가 다른 파일도 실제 내용에 맞는 폴더로
// 이동하는지 확인한다.
func TestMove_RenamedFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "misnamed.txt")
	if err := os.WriteFile(src, []byte("%PDF-1.4\n%%EOF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Move(src, dir)
	if err != nil {
		t.Fatalf("Move 오류: %v", err)
	}
	wantDir := filepath.Join(dir, DefaultFormat().OutputRoot, DefaultFormat().Folders[".pdf"])
	if out != wantDir {
		t.Errorf("Move() = %q, want %q", out, wantDir)
	}
}

// TestClassifyDir 는 미분류 폴더의 파일을 탐지해 출력 루트의 분류 폴더로
// 옮기고, DRM 파일이 DRM/계열 폴더로 분리되는지 확인한다.
func TestClassifyDir(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "unclassified")
	os.MkdirAll(in, 0o755)

	// 일반 pdf, drmone 래퍼, 진짜 xls(CFB 헤더) 를 준비한다.
	writeFile(t, filepath.Join(in, "a.pdf"), []byte("%PDF-1.4 a"))
	writeFile(t, filepath.Join(in, "b.bin"), []byte(strings.ReplaceAll(drmoneHead, "\n", "")+"rest"))
	writeFile(t, filepath.Join(in, "c.zzz"), []byte(cfbHead))

	out := filepath.Join(dir, "out")
	os.MkdirAll(out, 0o755)

	report, err := ClassifyDir(in, out)
	if err != nil {
		t.Fatalf("ClassifyDir 오류: %v", err)
	}
	if len(report) != 3 {
		t.Fatalf("분류 대상 수 = %d, want 3: %v", len(report), report)
	}
	// a.pdf -> out/_format/F01_pdf/a.pdf
	if _, err := os.Stat(filepath.Join(out, "_format", "F01_pdf", "a.pdf")); err != nil {
		t.Errorf("pdf 분류 실패: %v", err)
	}
	// b.bin -> out/_format/X01_drmone/b.bin
	if _, err := os.Stat(filepath.Join(out, "_format", "X01_drmone", "b.bin")); err != nil {
		t.Errorf("DRMONE 분류 실패: %v", err)
	}
	// c.zzz -> out/_format/A02_cfb/c.zzz (CFB, 확장자 미식별)
	if _, err := os.Stat(filepath.Join(out, "_format", "A02_cfb", "c.zzz")); err != nil {
		t.Errorf("CFB 분류 실패: %v", err)
	}
	// 원본 폴더는 비어 있어야 한다.
	left, _ := os.ReadDir(in)
	if len(left) != 0 {
		t.Errorf("미분류 폴더에 남은 파일: %d", len(left))
	}
}

func writeFile(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestClassifyDirR_SequentialMatchesParallel 는 동일 입력을 순차(workers=1)와
// 병렬(workers>1)로 분류했을 때 이동 결과(파일→폴더 매핑)가 동일한지 검증한다.
// 병렬 처리도 안전 규칙(복사-검증-이동)을 유지한 채 순차와 같은 결과를 내야 한다.
func TestClassifyDirR_SequentialMatchesParallel(t *testing.T) {
	// 서로 다른 포맷으로 분류될 여러 파일을 입력 세트로 준비한다.
	mkInput := func(name string) string {
		base := t.TempDir()
		in := filepath.Join(base, name)
		if err := os.MkdirAll(in, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(in, "a.pdf"), []byte("%PDF-1.4 a"))
		writeFile(t, filepath.Join(in, "b.bin"), []byte(strings.ReplaceAll(drmoneHead, "\n", "")+"rest"))
		writeFile(t, filepath.Join(in, "c.zzz"), []byte(cfbHead))
		writeFile(t, filepath.Join(in, "d.xlsx"), []byte("PK\x03\x04 fake xlsx"))
		return base
	}

	// 순차(workers=1)
	baseSeq := mkInput("in_seq")
	outSeq := filepath.Join(baseSeq, "out_seq")
	if err := os.MkdirAll(outSeq, 0o755); err != nil {
		t.Fatal(err)
	}
	reportSeq, err := ClassifyDirR(filepath.Join(baseSeq, "in_seq"), outSeq, DefaultRules(), 1)
	if err != nil {
		t.Fatalf("순차 분류 오류: %v", err)
	}

	// 병렬(workers=4, 파일 수 4개와 같아 최소/최대 클램프 경계도 함께 검증)
	basePar := mkInput("in_par")
	outPar := filepath.Join(basePar, "out_par")
	if err := os.MkdirAll(outPar, 0o755); err != nil {
		t.Fatal(err)
	}
	reportPar, err := ClassifyDirR(filepath.Join(basePar, "in_par"), outPar, DefaultRules(), 4)
	if err != nil {
		t.Fatalf("병렬 분류 오류: %v", err)
	}

	// 이동된 파일 이름 집합이 순차/병렬 동일해야 한다.
	if len(reportSeq) != len(reportPar) {
		t.Fatalf("이동 수 불일치: 순차=%d 병렬=%d", len(reportSeq), len(reportPar))
	}
	seqSet := map[string]bool{}
	for _, n := range reportSeq {
		seqSet[n] = true
	}
	for _, n := range reportPar {
		if !seqSet[n] {
			t.Errorf("병렬이 순차에 없는 파일 이동: %s", n)
		}
	}

	// 실제 배치된 폴더 상대 경로가 순차/병렬 동일하고, 내용까지 보존됐는지 비교한다.
	placement := func(root string) map[string]string {
		m := map[string]string{}
		base := filepath.Join(root, DefaultRules().Format.OutputRoot)
		_ = filepath.Walk(base, func(pth string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			m[filepath.Base(pth)] = filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(pth)), filepath.Base(pth)))
			return nil
		})
		return m
	}
	mapSeq := placement(outSeq)
	mapPar := placement(outPar)
	if len(mapSeq) != len(mapPar) {
		t.Fatalf("배치 수 불일치: 순차=%d 병렬=%d", len(mapSeq), len(mapPar))
	}
	for name, rel := range mapSeq {
		if mapPar[name] != rel {
			t.Errorf("배치 위치 불일치: %s → 순차[%s] 병렬[%s]", name, rel, mapPar[name])
		}
		sb, _ := os.ReadFile(filepath.Join(outSeq, filepath.FromSlash(rel)))
		pb, _ := os.ReadFile(filepath.Join(outPar, filepath.FromSlash(rel)))
		if string(sb) != string(pb) {
			t.Errorf("배치 내용 불일치: %s", name)
		}
	}

	// 입력 폴더는 모두 이동되어 비어 있어야 한다.
	for _, in := range []string{filepath.Join(baseSeq, "in_seq"), filepath.Join(basePar, "in_par")} {
		left, _ := os.ReadDir(in)
		if len(left) != 0 {
			t.Errorf("입력 폴더에 남은 파일: %d (%s)", len(left), in)
		}
	}
}

// TestClassifyDirR_WorkerClamp 는 workers 가 0(순차 폴백)이거나 파일 수를 초과해도
// 정상 동작하고 같은 수의 파일을 이동하는지 검증한다.
func TestClassifyDirR_WorkerClamp(t *testing.T) {
	for _, workers := range []int{0, 1, 2, 99} {
		base := t.TempDir()
		in := filepath.Join(base, "in")
		if err := os.MkdirAll(in, 0o755); err != nil {
			t.Fatal(err)
		}
		const n = 5
		for i := 0; i < n; i++ {
			writeFile(t, filepath.Join(in, fmt.Sprintf("f%d.pdf", i)), []byte("%PDF-1.4 "+string(rune('a'+i))))
		}
		out := filepath.Join(base, "out")
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		report, err := ClassifyDirR(in, out, DefaultRules(), workers)
		if err != nil {
			t.Fatalf("workers=%d 오류: %v", workers, err)
		}
		if len(report) != n {
			t.Errorf("workers=%d 이동 수 = %d, want %d", workers, len(report), n)
		}
		left, _ := os.ReadDir(in)
		if len(left) != 0 {
			t.Errorf("workers=%d 입력 폴더에 남은 파일: %d", workers, len(left))
		}
	}
}

// DRM/CFB 검사용 바이트 헤더 상수.
const (
	drmoneHead = "\x9B DRMONE  This Document"
	cfbHead    = "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"
)

// TestClassifyDirR_Recursive 는 미분류 폴더 하위에 또 폴더(예: 확장자별로 미리
// 정리된 하위 폴더)가 있어도 모든 일반 파일을 재귀적으로 찾아 분류하는지
// 검증한다. 이동된 파일은 포맷 폴더로 평평하게 들어가고, 분류 후 빈 하위
// 폴더는 정리된다.
func TestClassifyDirR_Recursive(t *testing.T) {
	for _, workers := range []int{1, 4} {
		base := t.TempDir()
		in := filepath.Join(base, "00_unclassified")
		if err := os.MkdirAll(filepath.Join(in, "sub1", "sub2"), 0o755); err != nil {
			t.Fatal(err)
		}
		// 루트 파일 + 하위 폴더 파일 2개 = 총 3개. 포맷마다 다른 폴더로 분류된다.
		writeFile(t, filepath.Join(in, "root.xlsx"), []byte("PK\x03\x04 fake xlsx"))   // S02_xlsx
		writeFile(t, filepath.Join(in, "sub1", "c.bin"), []byte(cfbHead))              // A02_cfb
		writeFile(t, filepath.Join(in, "sub1", "sub2", "a.pdf"), []byte("%PDF-1.4 a")) // F01_pdf

		out := filepath.Join(base, "out")
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		report, err := ClassifyDirR(in, out, DefaultRules(), workers)
		if err != nil {
			t.Fatalf("workers=%d 오류: %v", workers, err)
		}
		if len(report) != 3 {
			t.Fatalf("workers=%d 이동 수=%d, want 3 (재귀 포함): %v", workers, len(report), report)
		}
		// 하위 폴더 파일은 상대 경로로 보고돼야 하고, 실제 포맷 폴더로 배치되야 한다.
		place := func(folder, name string) bool {
			_, err := os.Stat(filepath.Join(out, "_format", folder, name))
			return err == nil
		}
		if !place("S02_xlsx", "root.xlsx") || !place("A02_cfb", "c.bin") || !place("F01_pdf", "a.pdf") {
			t.Errorf("workers=%d 배치 불일치: report=%v", workers, report)
		}
		// 분류 후 루트 드롭 폴더는 유지되고 하위 폴더는 정리(빈 폴더 제거)되어
		// 남은 일반 파일이 없어야 한다. 루트 폴더 자체는 유지된다.
		if fi, err := os.Stat(in); err != nil || !fi.IsDir() {
			t.Errorf("workers=%d 루트 드롭 폴더 소실: %v", workers, err)
		}
		if exists(filepath.Join(in, "sub1")) || exists(filepath.Join(in, "sub1", "sub2")) {
			t.Errorf("workers=%d 빈 하위 폴더가 정리되지 않음", workers)
		}
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
