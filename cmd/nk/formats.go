package main

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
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

// splitTableRow returns the cells of a GFM table row. Only the outer pipes are
// dropped, so empty cells keep their column, and an escaped pipe stays text.
func splitTableRow(line string) []string {
	line = strings.TrimPrefix(line, "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = strings.TrimSuffix(line, "|")
	}
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cur.WriteByte('|')
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

// tableCell is one <th> or <td> line written by docir.WriteHTMLTable.
type tableCell struct {
	tag   string
	attrs string // checked rowspan and colspan only
	inner string // escaped text; <br> is the only tag
}

// readHTMLTable reads the merged-cell table that starts at lines[start] and
// returns its rows and the index after it. It accepts nothing but the shape
// docir.WriteHTMLTable writes: document text that merely looks like a table may
// carry markup and has to be escaped like any other text.
func readHTMLTable(lines []string, start int) ([][]tableCell, int, bool) {
	if strings.TrimSpace(lines[start]) != "<table>" {
		return nil, start, false
	}
	var rows [][]tableCell
	inRow := false
	for i := start + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		switch {
		case line == "</table>" && !inRow:
			return rows, i + 1, true
		case line == "<tr>" && !inRow:
			rows = append(rows, nil)
			inRow = true
		case line == "</tr>" && inRow:
			inRow = false
		default:
			cell, ok := readHTMLCell(line)
			if !ok || !inRow {
				return nil, start, false
			}
			rows[len(rows)-1] = append(rows[len(rows)-1], cell)
		}
	}
	return nil, start, false
}

func readHTMLCell(line string) (tableCell, bool) {
	var c tableCell
	for _, tag := range []string{"td", "th"} {
		if strings.HasPrefix(line, "<"+tag) && strings.HasSuffix(line, "</"+tag+">") {
			c.tag = tag
		}
	}
	if c.tag == "" {
		return c, false
	}
	attrs, inner, ok := strings.Cut(line[len(c.tag)+1:len(line)-len(c.tag)-3], ">")
	if !ok || strings.ContainsAny(strings.ReplaceAll(inner, "<br>", ""), "<>") {
		return c, false
	}
	for _, attr := range strings.Fields(attrs) {
		name, val, _ := strings.Cut(attr, "=")
		n, err := strconv.Atoi(strings.Trim(val, `"`))
		if err != nil || n < 1 || (name != "rowspan" && name != "colspan") {
			return c, false
		}
		c.attrs += fmt.Sprintf(` %s="%d"`, name, n)
	}
	c.inner = inner
	return c, true
}

func mdToPlainText(md string) string {
	var out []string
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines); i++ {
		if end, ok := docir.CodeFenceEnd(lines, i); ok {
			for _, code := range lines[i:end] {
				out = append(out, strings.TrimRight(code, " \t\r"))
			}
			i = end - 1
			continue
		}
		if rows, end, ok := readHTMLTable(lines, i); ok {
			for _, row := range rows {
				texts := make([]string, len(row))
				for k, c := range row {
					texts[k] = html.UnescapeString(strings.ReplaceAll(c.inner, "<br>", " "))
				}
				out = append(out, strings.Join(texts, "\t"))
			}
			i = end - 1
			continue
		}
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "|---") || strings.HasPrefix(line, "<!-- block:") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			line = strings.TrimSpace(strings.TrimLeft(line, "#"))
		} else if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") {
			line = strings.Join(splitTableRow(line), "\t")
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
	closeTable := func() {
		if inTable {
			b.WriteString("</tbody></table>\n")
			inTable = false
		}
	}
	for i := 0; i < len(lines); i++ {
		if end, ok := docir.CodeFenceEnd(lines, i); ok {
			closeTable()
			writeCodeBlock(&b, lines[i+1:end], strings.TrimSpace(lines[i]))
			i = end - 1
			continue
		}
		if rows, end, ok := readHTMLTable(lines, i); ok {
			closeTable()
			b.WriteString("<table>\n")
			for _, row := range rows {
				b.WriteString("<tr>")
				for _, c := range row {
					b.WriteString("<" + c.tag + c.attrs + ">" + c.inner + "</" + c.tag + ">")
				}
				b.WriteString("</tr>\n")
			}
			b.WriteString("</table>\n")
			i = end - 1
			continue
		}
		line := strings.TrimSpace(lines[i])
		if line == "" {
			closeTable()
			continue
		}
		if strings.HasPrefix(line, "|---") {
			continue
		}
		if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") {
			open, cell, end := "<tr>", "td", "</tr>\n"
			if !inTable {
				open, cell, end = "<table><thead><tr>", "th", "</tr></thead><tbody>\n"
				inTable = true
			}
			b.WriteString(open)
			for _, c := range splitTableRow(line) {
				b.WriteString("<" + cell + ">" + html.EscapeString(c) + "</" + cell + ">")
			}
			b.WriteString(end)
			continue
		}
		closeTable()
		if lvl, h := parseMDHeading(line); lvl > 0 {
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", lvl, html.EscapeString(h), lvl)
		} else {
			b.WriteString("<p>" + html.EscapeString(line) + "</p>\n")
		}
	}
	closeTable()
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// writeCodeBlock writes the lines after an opening fence as <pre><code>,
// without the closing fence when there is one.
func writeCodeBlock(b *strings.Builder, code []string, fence string) {
	if n := len(code); n > 0 {
		last := strings.TrimSpace(code[n-1])
		if len(last) >= 3 && strings.Trim(last, fence[:1]) == "" {
			code = code[:n-1]
		}
	}
	b.WriteString("<pre><code>" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>\n")
}

type ragChunk struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Heading string `json:"heading,omitempty"`
	Text    string `json:"text"`
}

// mdToChunksJSON cuts Markdown into one chunk per block. A heading line labels
// the chunks after it; text on the line right below it starts a new block. A
// fenced code block stays in one piece.
func mdToChunksJSON(source, md string) ([]byte, error) {
	var chunks []ragChunk
	heading := ""
	var block []string
	flush := func() {
		t := strings.TrimSpace(strings.Join(block, "\n"))
		block = nil
		if t == "" {
			return
		}
		chunks = append(chunks, ragChunk{
			ID:      fmt.Sprintf("c-%d", len(chunks)+1),
			Source:  source,
			Heading: heading,
			Text:    t,
		})
	}
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines); i++ {
		if end, ok := docir.CodeFenceEnd(lines, i); ok {
			block = append(block, lines[i:end]...)
			i = end - 1
			continue
		}
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "<!-- block:") {
			flush()
			continue
		}
		if lvl, h := parseMDHeading(line); lvl > 0 {
			flush()
			heading = h
			continue
		}
		block = append(block, lines[i])
	}
	flush()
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
	if !anchors && (format == "" || format == "md") {
		// The staged Markdown is already the output: no need to load it.
		return nil
	}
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
