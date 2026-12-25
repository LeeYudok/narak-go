package ppt

import (
	"fmt"
	"narak/internal/docir"
	"os"
)

// ConvertFile 은 .ppt 파일을 읽어 추출한 텍스트를 .ppt.md 로 저장한다.
// outDir 이 비어 있으면 원본 파일 옆에 저장한다.
func ConvertFile(path, outDir string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("ppt: stat %s: %w", path, err)
	}
	text, err := ExtractMarkdown(f, st.Size())
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
		return fmt.Errorf("ppt: write output %s: %w", out, err)
	}
	return nil
}
