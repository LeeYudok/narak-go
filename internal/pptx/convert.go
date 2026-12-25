package pptx

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/docir"
)

// ConvertFile 은 .pptx 파일을 읽어 내장 이미지를 <base>_assets 에 추출하고
// 그 마크다운 렌더링을 outDir 에 쓴다.
// outDir 이 비어 있으면 원본 파일 옆에 `.pptx.md` 로 저장한다.
func ConvertFile(srcPath, outDir string) error {
	doc, err := OpenFile(srcPath)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(srcPath, outDir)
	if err := extractMedia(srcPath, out, doc); err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return fmt.Errorf("create output %s: %w", out, err)
	}
	defer f.Close()
	if err := WriteMarkdown(f, doc); err != nil {
		return fmt.Errorf("write markdown %s: %w", out, err)
	}
	return nil
}

func extractMedia(srcPath, mdOut string, doc *Document) error {
	var refs []*Shape
	for si := range doc.Slides {
		for shi := range doc.Slides[si].Shapes {
			sh := &doc.Slides[si].Shapes[shi]
			if sh.Kind == ShapePicture && sh.MediaPath != "" {
				refs = append(refs, sh)
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return fmt.Errorf("open %s media: %w", srcPath, err)
	}
	defer zr.Close()

	byName := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		byName[zf.Name] = zf
	}

	assetDir := strings.TrimSuffix(mdOut, ".md") + "_assets"
	assetBase := filepath.Base(assetDir)
	createdDir := false
	seq := 0
	for _, ref := range refs {
		zf := byName[ref.MediaPath]
		if zf == nil {
			continue
		}
		if !createdDir {
			if err := os.MkdirAll(assetDir, 0o755); err != nil {
				return fmt.Errorf("create asset dir: %w", err)
			}
			createdDir = true
		}
		seq++
		ext := filepath.Ext(ref.MediaPath)
		if ext == "" {
			ext = ".bin"
		}
		name := fmt.Sprintf("image%d%s", seq, ext)
		if err := copyZipEntry(zf, filepath.Join(assetDir, name)); err != nil {
			return err
		}
		ref.RelPath = assetBase + "/" + name
	}
	return nil
}

func copyZipEntry(zf *zip.File, dst string) error {
	rc, err := zf.Open()
	if err != nil {
		return fmt.Errorf("open %s: %w", zf.Name, err)
	}
	defer rc.Close()
	f, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer f.Close()
	if _, err := io.Copy(f, rc); err != nil {
		return fmt.Errorf("copy %s: %w", zf.Name, err)
	}
	return nil
}
