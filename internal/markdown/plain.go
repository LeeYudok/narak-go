package markdown

import (
	"fmt"
	"narak/internal/docir"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/detect"
	narakhtml "narak/internal/html"
	"narak/internal/textenc"
)

// convertPlain reads a plain-text document (CSV, HTML, shell script, or raw
// text) and writes it as Markdown. CSV becomes a Markdown table, HTML is
// rendered via internal/html, a shell script keeps its structure as a fenced
// code block, and raw text is written as-is.
func convertPlain(path, outDir string, f detect.Format) error {
	content, err := plainContent(path, f)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	return os.WriteFile(out, []byte(content), 0o644)
}

// ConvertPlainToMarkdown 은 일반 텍스트 문서(CSV/HTML/셸 스크립트/원문 텍스트)
// 를 마크다운 문자열로 변환해 돌려준다. narakconvert(MCP) 에서 문자열 응답으로
// 사용한다.
func ConvertPlainToMarkdown(path string) (string, error) {
	r, err := Probe(path)
	if err != nil {
		return "", err
	}
	content, err := plainContent(path, r.Format)
	if err != nil {
		return "", err
	}
	return nonEmpty(path)(strings.TrimRight(content, "\n"), nil)
}

// plainContent 는 텍스트 문서를 마크다운 문자열로 만든다. 내용이 HTML 이면
// 확장자와 관계없이 순수 Go HTML 파서로 변환하고, 그 밖에는 확장자로 CSV·셸·원문을 가른다.
func plainContent(path string, f detect.Format) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if f == detect.FormatHTML {
		ext = ".html"
	}
	switch ext {
	case ".csv":
		records, err := readCSV(path)
		if err != nil {
			return "", fmt.Errorf("parse csv %s: %w", path, err)
		}
		return markdownFromCSV(records), nil
	case ".html", ".htm":
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read html %s: %w", path, err)
		}
		return htmlToMarkdown(string(textenc.MarkupToUTF8(b))), nil
	case ".sh":
		b, err := readText(path)
		if err != nil {
			return "", err
		}
		return "```bash\n" + strings.TrimSpace(string(b)) + "\n```\n", nil
	default: // .txt
		b, err := readText(path)
		if err != nil {
			return "", err
		}
		return collapseBlankLines(strings.TrimSpace(string(b))) + "\n", nil
	}
}

// readCSV reads a comma-separated file into records. CSV may be Windows CRLF
// encoded, so the reader already normalises them.
func readCSV(path string) ([][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseCSV(strings.ReplaceAll(strings.TrimSuffix(string(data), "\r"), "\r\n", "\n")), nil
}

// parseCSV accepts ragged rows and lazy quotes, including quoted line breaks.
func parseCSV(s string) [][]string {
	var rows [][]string
	var row []string
	for len(s) > 0 {
		if len(row) == 0 && s[0] == '\n' {
			s = s[1:]
			continue
		}
		var field strings.Builder
		if s[0] == '"' {
			s = s[1:]
			for len(s) > 0 {
				i := strings.IndexByte(s, '"')
				if i < 0 {
					field.WriteString(s)
					s = ""
					break
				}
				field.WriteString(s[:i])
				s = s[i+1:]
				if s == "" || s[0] == ',' || s[0] == '\n' {
					break
				}
				field.WriteByte('"')
				if s[0] == '"' {
					s = s[1:]
				}
			}
		} else {
			i := strings.IndexAny(s, ",\n")
			if i < 0 {
				i = len(s)
			}
			field.WriteString(s[:i])
			s = s[i:]
		}
		row = append(row, field.String())
		if s == "" || s[0] == '\n' {
			rows = append(rows, row)
			row = nil
		}
		if s != "" {
			s = s[1:]
		}
	}
	if len(row) > 0 {
		rows = append(rows, append(row, ""))
	}
	return rows
}

// markdownFromCSV renders CSV rows as a Markdown table, using the first row
// as the header.
func markdownFromCSV(records [][]string) string {
	if len(records) == 0 {
		return ""
	}
	cols := 0
	for _, rec := range records {
		if len(rec) > cols {
			cols = len(rec)
		}
	}
	var b strings.Builder
	for i, rec := range records {
		cells := make([]string, cols)
		for j := 0; j < cols && j < len(rec); j++ {
			cells[j] = mdText(rec[j])
		}
		fmt.Fprintf(&b, "|%s|\n", strings.Join(cells, "|"))
		if i == 0 {
			fmt.Fprintf(&b, "|%s\n", strings.Repeat("---|", cols))
		}
	}
	return b.String()
}

// htmlToMarkdown renders HTML into structured Markdown via internal/html.
func htmlToMarkdown(s string) string {
	return narakhtml.ToMarkdown([]byte(s))
}

// collapseBlankLines reduces runs of 3 or more consecutive newlines to "\n\n".
func collapseBlankLines(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	nl := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			nl++
			if nl <= 2 {
				b.WriteByte('\n')
			}
			continue
		}
		nl = 0
		b.WriteByte(s[i])
	}
	return b.String()
}

// readText reads a plain-text file and decodes it to UTF-8 from its legacy
// character encoding (UTF-8/UTF-16/EUC-KR), sniffed from the bytes.
func readText(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return textenc.ToUTF8(b), nil
}
