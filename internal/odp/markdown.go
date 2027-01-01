package odp

import (
	"io"
	"strings"

	"narak/internal/docir"
)

// WriteMarkdown 은 Document 를 마크다운으로 writer 에 쓴다.
// pptx 변환과 같은 스타일로 슬라이드마다 `<!-- Slide N -->` 주석과
// 문단·표를 출력한다.
func WriteMarkdown(w io.Writer, doc *Document) error {
	for i, slide := range doc.Slides {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "\n\n<!-- Slide "+itoa(slide.Number)+" -->\n"); err != nil {
			return err
		}
		if name := strings.TrimSpace(slide.Name); name != "" {
			if _, err := io.WriteString(w, "# "+name+"\n"); err != nil {
				return err
			}
		}
		for _, item := range slide.Items {
			switch item.Kind {
			case ItemParagraph:
				if _, err := io.WriteString(w, item.Text+"\n"); err != nil {
					return err
				}
			case ItemTable:
				if md := tableMarkdown(item.Rows); md != "" {
					if _, err := io.WriteString(w, md+"\n"); err != nil {
						return err
					}
				}
			case ItemImage:
				alt := strings.ReplaceAll(strings.TrimSpace(item.Alt), "[", " ")
				alt = strings.ReplaceAll(alt, "]", " ")
				if alt == "" {
					alt = "image"
				}
				target := item.RelPath
				if target == "" {
					target = "image"
				}
				if _, err := io.WriteString(w, "!["+alt+"]("+docir.FileTarget(target)+")\n"); err != nil {
					return err
				}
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

// tableMarkdown 은 2차원 셀 배열을 마크다운 표 문자열로 바꾼다.
func tableMarkdown(rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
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

// mdCell 은 셀 텍스트를 마크다운 표 셀로 안전하게 만든다.
func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// itoa 는 int 를 10진 문자열로 바꾼다 (표준 라이브러리 strconv 미사용 목적).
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
