package main

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/markdown"
)

func addAnchors(md string) string {
	blocks := strings.Split(strings.TrimSpace(md), "\n\n")
	var out []string
	idx := 0
	for _, b := range blocks {
		t := strings.TrimSpace(b)
		if t == "" {
			continue
		}
		idx++
		out = append(out, fmt.Sprintf("<!-- block: b-%d -->\n%s", idx, t))
	}
	return strings.Join(out, "\n\n") + "\n"
}

func mdToPlainText(md string) string {
	var out []string
	for _, raw := range strings.Split(md, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "|---") || strings.HasPrefix(line, "<!-- block:") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			line = strings.TrimSpace(strings.TrimLeft(line, "#"))
		} else if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") {
			line = strings.Trim(line, "|")
			parts := strings.Split(line, "|")
			for i := range parts {
				parts[i] = strings.TrimSpace(parts[i])
			}
			line = strings.Join(parts, "\t")
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func mdToHTML(title, md string) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"ko\">\n<head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</title><style>body{font-family:sans-serif;max-width:920px;margin:2rem auto;line-height:1.6}table{border-collapse:collapse;width:100%;margin:1rem 0}th,td{border:1px solid #ddd;padding:6px 8px;text-align:left}</style></head>\n<body>\n")
	lines := strings.Split(md, "\n")
	inTable := false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			if inTable {
				b.WriteString("</tbody></table>\n")
				inTable = false
			}
			continue
		}
		if strings.HasPrefix(line, "|---") {
			continue
		}
		if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") {
			cells := strings.Split(strings.Trim(line, "|"), "|")
			if !inTable {
				b.WriteString("<table><thead><tr>")
				for _, c := range cells {
					b.WriteString("<th>" + html.EscapeString(strings.TrimSpace(c)) + "</th>")
				}
				b.WriteString("</tr></thead><tbody>\n")
				inTable = true
			} else {
				b.WriteString("<tr>")
				for _, c := range cells {
					b.WriteString("<td>" + html.EscapeString(strings.TrimSpace(c)) + "</td>")
				}
				b.WriteString("</tr>\n")
			}
			continue
		}
		if inTable {
			b.WriteString("</tbody></table>\n")
			inTable = false
		}
		if strings.HasPrefix(line, "# ") {
			b.WriteString("<h1>" + html.EscapeString(strings.TrimSpace(line[2:])) + "</h1>\n")
		} else if strings.HasPrefix(line, "## ") {
			b.WriteString("<h2>" + html.EscapeString(strings.TrimSpace(line[3:])) + "</h2>\n")
		} else if strings.HasPrefix(line, "### ") {
			b.WriteString("<h3>" + html.EscapeString(strings.TrimSpace(line[4:])) + "</h3>\n")
		} else {
			b.WriteString("<p>" + html.EscapeString(line) + "</p>\n")
		}
	}
	if inTable {
		b.WriteString("</tbody></table>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

type ragChunk struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Heading string `json:"heading,omitempty"`
	Text    string `json:"text"`
}

func mdToChunksJSON(source, md string) ([]byte, error) {
	var chunks []ragChunk
	heading := ""
	idx := 0
	for _, block := range strings.Split(md, "\n\n") {
		t := strings.TrimSpace(block)
		if t == "" || strings.HasPrefix(t, "<!-- block:") {
			continue
		}
		if strings.HasPrefix(t, "#") {
			heading = strings.TrimSpace(strings.TrimLeft(t, "#"))
			continue
		}
		idx++
		chunks = append(chunks, ragChunk{
			ID:      fmt.Sprintf("c-%d", idx),
			Source:  source,
			Heading: heading,
			Text:    t,
		})
	}
	return json.MarshalIndent(chunks, "", "  ")
}

func runCheck(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: nk check <file...>")
	}
	tmpDir, err := os.MkdirTemp("", "nk-check-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	for _, p := range args {
		res, perr := detect.ProbeFile(p)
		if perr != nil {
			return perr
		}
		if cerr := markdown.ConvertFile(p, tmpDir); cerr != nil {
			fmt.Printf("FAIL\t%s\terr=%v\t%s\n", res.Format, cerr, p)
			continue
		}
		mdPath := docir.MarkdownOutPath(p, tmpDir)
		raw, rerr := os.ReadFile(mdPath)
		if rerr != nil {
			return rerr
		}
		txt := string(raw)
		chars := countContentChars(txt)
		tables := strings.Count(txt, "\n|---")
		status := "OK"
		if chars < 40 {
			status = "SCANNED_OR_EMPTY"
		}
		fmt.Printf("%s\t%s\tchars=%d\ttables=%d\t%s\n", status, res.Format, chars, tables, p)
	}
	return nil
}

// countContentChars counts non-whitespace runes of real document text in md,
// excluding HTML comments (e.g. <!-- Page 1 -->), Markdown image links
// (![alt](path)), and table divider rows so image-only scanned PDFs are
// accurately detected as SCANNED_OR_EMPTY.
func countContentChars(md string) int {
	// Remove HTML comments.
	s := md
	for {
		start := strings.Index(s, "<!--")
		if start < 0 {
			break
		}
		end := strings.Index(s[start+4:], "-->")
		if end < 0 {
			s = s[:start]
			break
		}
		s = s[:start] + s[start+4+end+3:]
	}
	var out strings.Builder
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "|---") {
			continue
		}
		// Strip inline Markdown image tags ![alt](target), handling balanced
		// parentheses inside filenames such as (sample)_document(copy)_img_1.jpg.
		for {
			idx := strings.Index(line, "![")
			if idx < 0 {
				break
			}
			mid := strings.Index(line[idx+2:], "](")
			if mid < 0 {
				break
			}
			urlStart := idx + 2 + mid + 2
			depth := 1
			closeIdx := -1
			for i := urlStart; i < len(line); i++ {
				if line[i] == '(' {
					depth++
				} else if line[i] == ')' {
					depth--
					if depth == 0 {
						closeIdx = i
						break
					}
				}
			}
			if closeIdx < 0 {
				break
			}
			line = line[:idx] + line[closeIdx+1:]
		}
		for _, field := range strings.Fields(line) {
			out.WriteString(field)
		}
	}
	return len([]rune(out.String()))
}

func writeFormattedOutput(mdPath, rel, format string, anchors bool) error {
	raw, err := os.ReadFile(mdPath)
	if err != nil {
		return err
	}
	md := string(raw)
	if anchors {
		md = addAnchors(md)
		if format == "md" || format == "" {
			return os.WriteFile(mdPath, []byte(md), 0o644)
		}
	}
	switch format {
	case "", "md":
		return nil
	case "text":
		outPath := formattedOutPath(mdPath, format)
		if err := os.WriteFile(outPath, []byte(mdToPlainText(md)), 0o644); err != nil {
			return err
		}
		return os.Remove(mdPath)
	case "html":
		outPath := formattedOutPath(mdPath, format)
		if err := os.WriteFile(outPath, []byte(mdToHTML(filepath.Base(rel), md)), 0o644); err != nil {
			return err
		}
		return os.Remove(mdPath)
	case "chunks":
		b, err := mdToChunksJSON(filepath.ToSlash(rel), md)
		if err != nil {
			return err
		}
		outPath := formattedOutPath(mdPath, format)
		if err := os.WriteFile(outPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
		return os.Remove(mdPath)
	case "json":
		b, err := mdToStructuredJSON(filepath.ToSlash(rel), md)
		if err != nil {
			return err
		}
		outPath := formattedOutPath(mdPath, format)
		if err := os.WriteFile(outPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
		return os.Remove(mdPath)
	default:
		return fmt.Errorf("unsupported format %q (use md|html|text|chunks|json)", format)
	}
}

type structuredDoc struct {
	Source   string              `json:"source"`
	Title    string              `json:"title"`
	Markdown string              `json:"markdown"`
	Sections []structuredSection `json:"sections"`
}

type structuredSection struct {
	ID      string            `json:"id"`
	Level   int               `json:"level"`
	Heading string            `json:"heading"`
	Content string            `json:"content"`
	Tables  []structuredTable `json:"tables"`
}

type structuredTable struct {
	Kind string `json:"kind"`
	Raw  string `json:"raw"`
}

// mdToStructuredJSON parses Markdown into a structured RAG-friendly JSON document
// containing source metadata, heading sections, and extracted tables (GFM and HTML).
func mdToStructuredJSON(source, md string) ([]byte, error) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	doc := structuredDoc{
		Source:   source,
		Title:    filepath.Base(source),
		Markdown: md,
		Sections: []structuredSection{},
	}
	cur := structuredSection{
		ID:      "sec-1",
		Level:   0,
		Heading: "",
		Tables:  []structuredTable{},
	}
	var body []string
	flushSection := func() {
		cur.Content = strings.TrimSpace(strings.Join(body, "\n"))
		body = nil
		if cur.Heading != "" || cur.Content != "" || len(cur.Tables) > 0 {
			doc.Sections = append(doc.Sections, cur)
		}
	}
	secNum := 1
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		// 코드블록 안의 '#' 과 '|' 는 제목이나 표가 아니므로 통째로 본문에 둔다.
		if end, ok := docir.CodeFenceEnd(lines, i); ok {
			body = append(body, lines[i:end]...)
			i = end - 1
			continue
		}
		trimmed := strings.TrimSpace(line)
		if lvl, h := parseMDHeading(trimmed); lvl > 0 {
			flushSection()
			if doc.Title == filepath.Base(source) && lvl == 1 {
				doc.Title = h
			}
			secNum++
			cur = structuredSection{
				ID:      fmt.Sprintf("sec-%d", secNum),
				Level:   lvl,
				Heading: h,
				Tables:  []structuredTable{},
			}
			continue
		}
		if strings.HasPrefix(trimmed, "<table>") {
			var tbl []string
			for ; i < len(lines); i++ {
				tbl = append(tbl, lines[i])
				if strings.Contains(lines[i], "</table>") {
					break
				}
			}
			raw := strings.Join(tbl, "\n")
			cur.Tables = append(cur.Tables, structuredTable{Kind: "html", Raw: raw})
			body = append(body, raw)
			continue
		}
		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") {
			var tbl []string
			for ; i < len(lines); i++ {
				lt := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(lt, "|") {
					i--
					break
				}
				tbl = append(tbl, lines[i])
			}
			raw := strings.Join(tbl, "\n")
			cur.Tables = append(cur.Tables, structuredTable{Kind: "gfm", Raw: raw})
			body = append(body, raw)
			continue
		}
		body = append(body, line)
	}
	flushSection()
	return json.MarshalIndent(doc, "", "  ")
}

func parseMDHeading(trimmed string) (int, string) {
	lvl := 0
	for lvl < len(trimmed) && lvl < 6 && trimmed[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl >= len(trimmed) || trimmed[lvl] != ' ' {
		return 0, ""
	}
	h := strings.TrimSpace(trimmed[lvl+1:])
	if h == "" {
		return 0, ""
	}
	return lvl, h
}

// formattedOutPath is the file writeFormattedOutput leaves behind for the
// Markdown at mdPath in the given output format.
func formattedOutPath(mdPath, format string) string {
	switch format {
	case "text":
		return strings.TrimSuffix(mdPath, ".md") + ".txt"
	case "html":
		return strings.TrimSuffix(mdPath, ".md") + ".html"
	case "chunks":
		return strings.TrimSuffix(mdPath, ".md") + ".chunks.json"
	case "json":
		return strings.TrimSuffix(mdPath, ".md") + ".json"
	default:
		return mdPath
	}
}
