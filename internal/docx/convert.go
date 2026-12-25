package docx

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/docir"
)

// ConvertFile reads a .docx file, extracts any referenced media images into
// <base>_assets, and writes its markdown rendering to outDir.
// When outDir is empty the output .md is stored next to the source file.
func ConvertFile(path, outDir string) error {
	doc, err := ParseFile(path)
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
	var refs []*ImageRef
	for i := range doc.Blocks {
		if doc.Blocks[i].Image != nil && doc.Blocks[i].Image.MediaPath != "" {
			refs = append(refs, doc.Blocks[i].Image)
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
