package pdf

import (
	"fmt"
	"narak/internal/docir"
	"os"
	"path/filepath"
	"strings"
)

// ConvertFile 은 .pdf 파일을 읽어 마크다운을 outDir 에 쓴다.
// outDir 이 비면 원본 파일 옆에 `.pdf.md` 로 저장한다.
func ConvertFile(path, outDir string) error {
	_, err := ConvertFileReport(path, outDir)
	return err
}

// Report 는 변환은 끝났지만 일부를 건너뛴 사정을 담는다.
type Report struct {
	// Warnings 는 건너뛴 항목마다 한 줄(영문)이다. 예: "pdf: page 3 image /Im5: resolve ref: ...".
	Warnings []string
	// ImagesOmitted reports an image-only PDF converted without image output.
	ImagesOmitted bool
}

// ConvertFileReport 는 ConvertFile 과 같은 변환을 하고, 버린 이미지 같은
// 건너뛴 처리를 Report.Warnings 로 돌려준다. 오류가 나도 그때까지 모은
// 경고를 함께 돌려준다.
func ConvertFileReport(path, outDir string) (Report, error) {
	return ConvertFileWithImages(path, outDir, true)
}

// ConvertFileWithImages writes page images and links only when images is true.
func ConvertFileWithImages(path, outDir string, images bool) (Report, error) {
	var rep Report
	data, err := os.ReadFile(path)
	if err != nil {
		return rep, err
	}
	doc, err := Open(data)
	if err != nil {
		return rep, err
	}
	out := docir.MarkdownOutPath(path, outDir)
	f, err := os.Create(out)
	if err != nil {
		return rep, fmt.Errorf("create output %s: %w", out, err)
	}
	defer f.Close()
	err = writeMarkdown(f, doc, out, path, images, &rep)
	return rep, err
}

// warning 은 쪽의 글자를 스무 자에 하나 넘게 풀지 못했을 때 알릴 말이다.
func (t pageText) warning(page int) string {
	if t.unknown*20 <= t.glyphs {
		return ""
	}
	return fmt.Sprintf("pdf: page %d: %d of %d characters could not be decoded", page, t.unknown, t.glyphs)
}

func (d *Document) pageTexts(pages []Dict) []pageText {
	texts := make([]pageText, len(pages))
	for i, page := range pages {
		texts[i] = d.pageRuns(page)
	}
	d.addHints(texts)
	return texts
}

// writeMarkdown 은 doc 의 페이지를 순서대로 f 에 쓴다. 페이지 내 이미지는
// out 옆에 PNG/JPG 로 저장하고, 건너뛴 이미지는 rep 에 경고로 남긴다.
func writeMarkdown(f *os.File, doc *Document, out, path string, images bool, rep *Report) error {
	pages, err := doc.Pages()
	if err != nil {
		return fmt.Errorf("pdf: 페이지 파싱 실패: %w", err)
	}
	toc := formatOutlinesMarkdown(doc.Outlines())
	if toc != "" {
		if _, err := f.WriteString(toc); err != nil {
			return err
		}
	}
	dir := filepath.Dir(out)
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	imgCounter := 0
	pageMDs := make([]string, len(pages))
	texts := doc.pageTexts(pages)
	hasRuns := make([]bool, len(pages))
	style := documentStyle(texts)
	for i, text := range texts {
		pageMDs[i] = text.markdown(style)
		hasRuns[i] = len(text.runs) > 0
		texts[i] = pageText{} // 뒤쪽 쪽을 처리하는 동안 앞쪽의 글과 괘선을 놓는다.
		for _, why := range text.skipped {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("pdf: page %d: content stream skipped: %s", i+1, why))
		}
		if w := text.warning(i + 1); w != "" {
			rep.Warnings = append(rep.Warnings, w)
		}
	}
	pageMDs, removed := stripRunningHeadersFooters(pageMDs)
	rep.Warnings = append(rep.Warnings, removed...)

	// Page comments alone must not make a scan look like extracted text.
	if !images && toc == "" {
		hasText := false
		for _, md := range pageMDs {
			if strings.TrimSpace(md) != "" {
				hasText = true
				break
			}
		}
		if !hasText {
			for _, page := range pages {
				if doc.hasPageImage(page) {
					rep.ImagesOmitted = true
					break
				}
			}
			return nil
		}
	}
	for i, page := range pages {
		if i > 0 {
			if _, err := fmt.Fprintln(f, ""); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(f, "<!-- Page %d -->\n\n", i+1); err != nil {
			return err
		}
		var saved []savedImage
		if images {
			var warnings []string
			saved, warnings = writePageImages(doc, page, i+1, dir, stem, &imgCounter)
			rep.Warnings = append(rep.Warnings, warnings...)
		}
		if !hasRuns[i] {
			for _, img := range saved {
				if _, err := fmt.Fprintf(f, "![이미지 %d](%s)\n\n", img.N, docir.FileTarget(img.Name)); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintln(f, ""); err != nil {
				return err
			}
			continue
		}
		md := pageMDs[i]
		if md == "" {
			if _, err := fmt.Fprintln(f, ""); err != nil {
				return err
			}
		} else {
			if _, err := f.WriteString(md); err != nil {
				return err
			}
		}
		for _, img := range saved {
			if _, err := fmt.Fprintf(f, "\n![이미지 %d](%s)\n", img.N, docir.FileTarget(img.Name)); err != nil {
				return err
			}
		}
		if len(pages) > 1 && i < len(pages)-1 {
			if _, err := fmt.Fprintln(f); err != nil {
				return err
			}
		}
	}
	return nil
}

// ConvertToMarkdown 은 .pdf 파일을 읽어 마크다운 텍스트를 문자열로 돌려준다.
// 파일을 생성하지 않으므로 MCP 같은 메모리 변환에 사용한다. 만약 특정 페이지가
// 텍스트 없이 이미지만 가진다면 해당 페이지는 비어 있는 주석으로 표시한다.
func ConvertToMarkdown(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	doc, err := Open(data)
	if err != nil {
		return "", err
	}
	pages, err := doc.Pages()
	if err != nil {
		return "", fmt.Errorf("pdf: 페이지 파싱 실패: %w", err)
	}
	var sb strings.Builder
	if toc := formatOutlinesMarkdown(doc.Outlines()); toc != "" {
		sb.WriteString(toc)
	}
	texts := doc.pageTexts(pages)
	style := documentStyle(texts)
	for i, text := range texts {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "<!-- Page %d -->\n\n", i+1)
		if len(text.runs) == 0 {
			// 이미지만 가진 페이지: 텍스트 변환만으로는 이미지를 담을 수 없어 주석만 남긴다.
			sb.WriteString("\n")
			continue
		}
		md := text.markdown(style)
		if md == "" {
			sb.WriteString("\n")
		} else {
			sb.WriteString(md)
			if !strings.HasSuffix(md, "\n") {
				sb.WriteString("\n")
			}
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}
