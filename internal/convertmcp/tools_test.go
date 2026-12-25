package convertmcp

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCheckPath 는 허용 루트 내 경로 정규화와 루트 밖 탈출 거부를 검증한다.
// raw 경로를 루트 내 절대경로로 해석하고, ".." 를 통한 상위 탈출 및 루트 밖
// 절대경로를 차단해야 한다.
func TestCheckPath(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("테스트 디렉토리 생성 실패: %v", err)
	}

	// 루트 내 절대경로 → 허용.
	if _, err := checkPath(root, filepath.Join(sub, "a.pdf")); err != nil {
		t.Errorf("루트 내 절대경로가 거부됨: %v", err)
	}
	// 루트 기준 상대경로 → 허용, 루트 내 절대경로로 해석됨.
	abs, err := checkPath(root, "sub/a.pdf")
	if err != nil {
		t.Errorf("상대경로가 거부됨: %v", err)
	}
	if filepath.Base(abs) != "a.pdf" {
		t.Errorf("상대경로 해석 결과 = %s, want .../a.pdf", abs)
	}
	// 빈 경로 → 거부.
	if _, err := checkPath(root, ""); err == nil {
		t.Error("빈 path가 오류 없이 통과됨")
	}
	// 상위 탈출(../) → 거부.
	if _, err := checkPath(root, "../outside.pdf"); err == nil {
		t.Error("루트 밖 ../ 탈출이 허용됨")
	}
	// 루트 밖 절대경로 → 거부.
	outside := filepath.Join(filepath.Dir(root), "x.pdf")
	if _, err := checkPath(root, outside); err == nil {
		t.Error("루트 밖 절대경로가 허용됨")
	}
}

// TestWriteMarkdownFile 는 outDir 에 원본 확장자를 유지한 "<원본>.확장자.md" 파일을
// 생성하는지 검증한다.
func TestWriteMarkdownFile(t *testing.T) {
	outDir := t.TempDir()
	md := "# 변환\n\n본문"
	src := filepath.Join(outDir, "샘플.pdf")

	p, err := writeMarkdownFile(outDir, src, md)
	if err != nil {
		t.Fatalf("writeMarkdownFile 오류: %v", err)
	}
	if want := filepath.Join(outDir, "샘플.pdf.md"); p != want {
		t.Errorf("출력 경로 = %s, want %s", p, want)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("생성 파일 읽기 실패: %v", err)
	}
	if string(b) != md {
		t.Errorf("파일 내용 불일치: %s", string(b))
	}

	// 확장자를 유지하는지(.xlsx -> .xlsx.md).
	src2 := filepath.Join(outDir, "표.xlsx")
	p2, err := writeMarkdownFile(outDir, src2, "표")
	if err != nil {
		t.Fatalf("writeMarkdownFile(.xlsx) 오류: %v", err)
	}
	if filepath.Base(p2) != "표.xlsx.md" {
		t.Errorf("xlsx 출력명 = %s, want 표.xlsx.md", filepath.Base(p2))
	}
}
