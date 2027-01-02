package narak

import (
	"fmt"
	"os"
	"path/filepath"

	"narak/internal/docir"
)

// Layout analysis and preview types re-exported from docir.
type (
	LayoutIssue  = docir.LayoutIssue
	PageEstimate = docir.PageEstimate
	LayoutReport = docir.LayoutReport
)

// AnalyzeLayout estimates page counts and reports offline layout lint issues.
func AnalyzeLayout(doc *Document) LayoutReport {
	return docir.AnalyzeLayout(doc)
}

// RenderPreview renders doc into one offline SVG string per estimated page.
func RenderPreview(doc *Document) ([]string, LayoutReport) {
	return docir.RenderPreviewSVGs(doc)
}

// RenderPreviewPNGs renders doc into one offline PNG image per estimated page.
func RenderPreviewPNGs(doc *Document) ([][]byte, LayoutReport) {
	return docir.RenderPreviewPNGs(doc)
}

// WritePreviewPNGs reads srcPath and writes pure-Go PNG page previews into outDir.
func WritePreviewPNGs(outDir, srcPath string) ([]string, LayoutReport, error) {
	doc, err := Read(srcPath)
	if err != nil {
		return nil, LayoutReport{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, LayoutReport{}, fmt.Errorf("narak preview: create %s: %w", outDir, err)
	}
	pngs, report := docir.RenderPreviewPNGs(doc)
	files := make([]string, 0, len(pngs))
	for i, data := range pngs {
		p := filepath.Join(outDir, fmt.Sprintf("page-%02d.png", i+1))
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return nil, report, err
		}
		files = append(files, p)
	}
	return files, report, nil
}

// WritePreview reads srcPath, renders offline SVG page previews and an HTML
// gallery into outDir, and returns the generated page file paths and report.
func WritePreview(outDir, srcPath string) ([]string, LayoutReport, error) {
	doc, err := Read(srcPath)
	if err != nil {
		return nil, LayoutReport{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, LayoutReport{}, fmt.Errorf("narak preview: create %s: %w", outDir, err)
	}
	svgs, report := docir.RenderPreviewSVGs(doc)
	files := make([]string, 0, len(svgs)+1)
	for i, svg := range svgs {
		p := filepath.Join(outDir, fmt.Sprintf("page-%02d.svg", i+1))
		if err := os.WriteFile(p, []byte(svg), 0o644); err != nil {
			return nil, report, err
		}
		files = append(files, p)
	}
	htmlPath := filepath.Join(outDir, "index.html")
	html := docir.RenderPreviewHTML(filepath.Base(srcPath), svgs, report)
	if err := os.WriteFile(htmlPath, []byte(html), 0o644); err != nil {
		return nil, report, err
	}
	files = append(files, htmlPath)
	return files, report, nil
}
