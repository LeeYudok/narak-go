package pptx

import (
	"io"
	"strings"

	"narak/internal/docir"
)

// WriteMarkdown 는 파싱된 문서(슬라이드 목록)를 마크다운으로 렌더링해
// writer 에 쓴다. 슬라이드마다 제목/본문/표/그림 대체 텍스트와 노트를
// 기호(`<!-- Slide ... -->`)와 함께 나열한다.
func WriteMarkdown(w io.Writer, doc *Document) error {
	for i, slide := range doc.Slides {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "\n\n"); err != nil {
			return err
		}
		if _, err := io.WriteString(w, htmlComment("Slide "+itoa(slide.Number))+"\n"); err != nil {
			return err
		}
		for _, shape := range slide.Shapes {
			if err := writeShape(w, shape); err != nil {
				return err
			}
		}
		if notes := strings.TrimSpace(slide.Notes); notes != "" {
			if _, err := io.WriteString(w, "\n### Notes\n"+notes+"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeShape 는 한 슬라이드 요소를 마크다운으로 렌더링한다.
func writeShape(w io.Writer, s Shape) error {
	switch s.Kind {
	case ShapeTitle:
		text := strings.TrimSpace(s.Text)
		if text == "" {
			return nil
		}
		_, err := io.WriteString(w, "# "+text+"\n")
		return err
	case ShapeTable:
		if len(s.Rows) == 0 {
			return nil
		}
		_, err := io.WriteString(w, tableMarkdown(s.Rows)+"\n")
		return err
	case ShapePicture:
		alt := sanitizeAltText(s.AltText)
		if alt == "" {
			return nil
		}
		target := s.RelPath
		if target == "" {
			target = "image"
		}
		_, err := io.WriteString(w, "!["+alt+"]("+docir.FileTarget(target)+")\n")
		return err
	default: // ShapeText
		text := strings.TrimSpace(s.Text)
		if text == "" {
			return nil
		}
		_, err := io.WriteString(w, text+"\n")
		return err
	}
}

// tableMarkdown 은 2차원 표를 마크다운 표로 렌더링한다.
func tableMarkdown(rows [][]string) string {
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return ""
	}
	var b strings.Builder
	for i, r := range rows {
		cells := make([]string, cols)
		for j, c := range r {
			cells[j] = mdCell(c)
		}
		b.WriteString("|" + strings.Join(cells, "|") + "|\n")
		if i == 0 {
			sep := make([]string, cols)
			for j := range sep {
				sep[j] = "---"
			}
			b.WriteString("|" + strings.Join(sep, "|") + "|\n")
		}
	}
	return b.String()
}

// mdCell 은 표 셀의 파이프/개행을 이스케이프한다.
func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// sanitizeAltText 는 대체 텍스트를 마크다운 이미지 문법에 안전하게 만든다.
func sanitizeAltText(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "[", " ")
	s = strings.ReplaceAll(s, "]", " ")
	return strings.TrimSpace(s)
}

// htmlComment 는 `<!-- ... -->` 주석을 만든다.
func htmlComment(s string) string {
	return "<!-- " + s + " -->"
}

// itoa 는 int 를 10진 문자열로 변환한다 (표준 라이브러리만 사용).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
