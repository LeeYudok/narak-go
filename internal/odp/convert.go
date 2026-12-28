package odp

import (
	"archive/zip"
	"fmt"
	"io"
	"narak/internal/docir"
	"os"
	"path/filepath"
	"strings"
)

// ConvertFile 은 .odp 파일을 읽어 내장 이미지를 <base>_assets 에 추출하고
// 마크다운을 outDir 에 쓴다. outDir 이 비면 원본 파일 옆에 `.odp.md` 로 저장한다.
func ConvertFile(path, outDir string) error {
	doc, err := OpenFile(path)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	if err := extractMedia(path, out, doc); err != nil {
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
	var refs []*Item
	for si := range doc.Slides {
		for ii := range doc.Slides[si].Items {
			it := &doc.Slides[si].Items[ii]
			if it.Kind == ItemImage && it.MediaPath != "" {
				refs = append(refs, it)
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return fmt.Errorf("odp: open media %s: %w", srcPath, err)
	}
	defer zr.Close()
	byName := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		byName[zf.Name] = zf
	}
	assetDir := strings.TrimSuffix(mdOut, ".md") + "_assets"
	assetBase := filepath.Base(assetDir)
	created := false
	seq := 0
	for _, ref := range refs {
		zf := byName[ref.MediaPath]
		if zf == nil {
			continue
		}
		if !created {
			if err := os.MkdirAll(assetDir, 0o755); err != nil {
				return fmt.Errorf("create asset dir: %w", err)
			}
			created = true
		}
		seq++
		ext := filepath.Ext(ref.MediaPath)
		if ext == "" {
			ext = ".bin"
		}
		name := fmt.Sprintf("image%d%s", seq, ext)
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		dst, err := os.Create(filepath.Join(assetDir, name))
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(dst, rc)
		_ = rc.Close()
		_ = dst.Close()
		if copyErr != nil {
			return copyErr
		}
		ref.RelPath = assetBase + "/" + name
	}
	return nil
}

// OpenFile 은 .odp zip 을 열어 content.xml 을 파싱한다.
func OpenFile(path string) (*Document, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("odp: open zip %s: %w", path, err)
	}
	defer zr.Close()
	if err := docir.CheckZipLimits(&zr.Reader); err != nil {
		return nil, fmt.Errorf("odp: open zip %s: %w", path, err)
	}
	rc, err := openContentXML(zr)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	doc, err := Parse(rc)
	if err != nil {
		return nil, fmt.Errorf("odp: parse %s: %w", path, err)
	}
	return doc, nil
}

// openContentXML 은 zip 안의 content.xml 스트림을 찾아 연다.
func openContentXML(zr *zip.ReadCloser) (io.ReadCloser, error) {
	for _, f := range zr.File {
		if strings.EqualFold(filepath.Base(f.Name), "content.xml") {
			return f.Open()
		}
	}
	return nil, fmt.Errorf("odp: content.xml 를 찾을 수 없음")
}
