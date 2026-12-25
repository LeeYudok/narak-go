// Package imgocr extracts embedded images from ZIP-based and HWP 5.0 office
// documents and optionally runs Vision OCR via OpenAI-compatible (llmgw) or Ollama APIs.
package imgocr

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"narak/internal/detect"
	"narak/internal/hwp"
)

var mediaPrefixes = []string{
	"BinData/",
	"word/media/",
	"xl/media/",
	"ppt/media/",
	"Pictures/",
}

var imageExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".bmp":  true,
	".webp": true,
}

// ExtractImages extracts embedded raster images from srcPath (ZIP-based office
// containers or HWP 5.0 files) into assetsDir and returns the sorted list of
// extracted filenames.
func ExtractImages(srcPath, assetsDir string) ([]string, error) {
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return extractHWPImages(srcPath, assetsDir)
	}
	defer zr.Close()

	var extracted []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !isMediaEntry(f.Name) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if !imageExts[ext] {
			continue
		}
		base := filepath.Base(f.Name)
		if base == "." || base == ".." || base == "" {
			continue
		}
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(assetsDir, base)
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return nil, err
		}
		_, cerr := io.Copy(out, io.LimitReader(rc, 32<<20))
		out.Close()
		rc.Close()
		if cerr != nil {
			return nil, cerr
		}
		extracted = append(extracted, base)
	}
	sort.Strings(extracted)
	return extracted, nil
}

func isMediaEntry(name string) bool {
	for _, p := range mediaPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func extractHWPImages(srcPath, assetsDir string) ([]string, error) {
	res, err := detect.ProbeFile(srcPath)
	if err != nil || res.Format != detect.FormatHWP {
		return nil, nil
	}
	doc, err := hwp.OpenFile(srcPath)
	if err != nil {
		return nil, nil
	}
	imgs := doc.ExtractImages()
	if len(imgs) == 0 {
		return nil, nil
	}
	var extracted []string
	for _, im := range imgs {
		base := filepath.Base(im.Name)
		if base == "." || base == ".." || base == "" {
			continue
		}
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			return nil, err
		}
		dst := filepath.Join(assetsDir, base)
		if err := os.WriteFile(dst, im.Data, 0o644); err != nil {
			return nil, err
		}
		extracted = append(extracted, base)
	}
	sort.Strings(extracted)
	return extracted, nil
}
