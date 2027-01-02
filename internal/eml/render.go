package eml

import (
	"fmt"
	"path/filepath"
	"strings"

	"narak/internal/docir"
	narakhtml "narak/internal/html"
)

// useHTMLBody reports whether the HTML body should be preferred over plain text.
func useHTMLBody(plain, htmlBody string) bool {
	if strings.TrimSpace(htmlBody) == "" {
		return false
	}
	if strings.TrimSpace(plain) == "" {
		return true
	}
	lower := strings.ToLower(htmlBody)
	for _, tag := range []string{"<table", "<h1", "<h2", "<h3", "<h4", "<h5", "<h6", "<ul", "<ol", "<a "} {
		if strings.Contains(lower, tag) {
			return true
		}
	}
	return false
}

// Markdown renders m as structured Markdown.
func (m *Message) Markdown() string {
	var parts []string
	if strings.TrimSpace(m.Subject) != "" {
		parts = append(parts, "# "+strings.TrimSpace(m.Subject))
	}

	var meta []string
	if m.From != "" {
		meta = append(meta, "- **From**: "+m.From)
	}
	if m.To != "" {
		meta = append(meta, "- **To**: "+m.To)
	}
	if m.Cc != "" {
		meta = append(meta, "- **Cc**: "+m.Cc)
	}
	if m.Date != "" {
		meta = append(meta, "- **Date**: "+m.Date)
	}
	if len(meta) > 0 {
		parts = append(parts, strings.Join(meta, "\n"))
	}

	body := m.renderedBodyMarkdown()
	if len(meta) > 0 && body != "" {
		parts = append(parts, "---")
	}
	if body != "" {
		parts = append(parts, body)
	}

	if len(m.Attachments) > 0 {
		var lines []string
		lines = append(lines, "## Attachments")
		for _, a := range m.Attachments {
			name := a.Filename
			if name == "" {
				name = "(unnamed)"
			}
			ct := a.ContentType
			if ct == "" {
				ct = "application/octet-stream"
			}
			lines = append(lines, fmt.Sprintf("- %s (%s, %s)", name, ct, formatBytes(a.Size)))
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}

	for _, emb := range m.Embedded {
		parts = append(parts, "## Forwarded Message\n\n"+emb.Markdown())
	}

	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func (m *Message) renderedBodyMarkdown() string {
	if useHTMLBody(m.TextBody, m.HTMLBody) {
		return strings.TrimSpace(narakhtml.ToMarkdown([]byte(m.HTMLBody)))
	}
	return normalizeText(m.TextBody)
}

// ToDocument converts m into the shared docir.Document IR.
func (m *Message) ToDocument() (*docir.Document, error) {
	if m.isEmpty() {
		return &docir.Document{}, &Error{Kind: KindEmpty, Msg: "empty message"}
	}
	doc := &docir.Document{
		Title: strings.TrimSpace(m.Subject),
	}
	sec := docir.Section{}

	if strings.TrimSpace(m.Subject) != "" {
		sec.Blocks = append(sec.Blocks, docir.Block{
			Paragraph: &docir.Paragraph{Text: strings.TrimSpace(m.Subject), Heading: 1},
		})
	}
	appendMeta := func(label, val string) {
		if strings.TrimSpace(val) != "" {
			sec.Blocks = append(sec.Blocks, docir.Block{
				Paragraph: &docir.Paragraph{Text: label + ": " + strings.TrimSpace(val)},
			})
		}
	}
	appendMeta("From", m.From)
	appendMeta("To", m.To)
	appendMeta("Cc", m.Cc)
	appendMeta("Date", m.Date)

	if useHTMLBody(m.TextBody, m.HTMLBody) {
		hdoc, err := narakhtml.Decode([]byte(m.HTMLBody))
		if err == nil {
			for _, hs := range hdoc.Sections {
				sec.Blocks = append(sec.Blocks, hs.Blocks...)
			}
		}
	} else {
		body := normalizeText(m.TextBody)
		if body != "" {
			for _, para := range strings.Split(body, "\n\n") {
				para = strings.TrimSpace(para)
				if para != "" {
					sec.Blocks = append(sec.Blocks, docir.Block{
						Paragraph: &docir.Paragraph{Text: para},
					})
				}
			}
		}
	}

	if len(m.Attachments) > 0 {
		sec.Blocks = append(sec.Blocks, docir.Block{
			Paragraph: &docir.Paragraph{Text: "Attachments", Heading: 2},
		})
		for _, a := range m.Attachments {
			name := a.Filename
			if name == "" {
				name = "(unnamed)"
			}
			sec.Blocks = append(sec.Blocks, docir.Block{
				Paragraph: &docir.Paragraph{
					Text: fmt.Sprintf("- %s (%s, %s)", name, a.ContentType, formatBytes(a.Size)),
				},
			})
			if imgFmt, ok := imageFormat(a); ok && len(a.Data) > 0 && len(a.Data) <= maxInlineImageBytes {
				sec.Blocks = append(sec.Blocks, docir.Block{
					Image: &docir.Image{
						ID:     name,
						Format: imgFmt,
						Data:   a.Data,
					},
				})
			}
		}
	}

	for _, emb := range m.Embedded {
		edoc, err := emb.ToDocument()
		if err != nil {
			continue
		}
		sec.Blocks = append(sec.Blocks, docir.Block{
			Paragraph: &docir.Paragraph{Text: "Forwarded Message", Heading: 2},
		})
		for _, es := range edoc.Sections {
			sec.Blocks = append(sec.Blocks, es.Blocks...)
		}
	}

	doc.Sections = append(doc.Sections, sec)
	return doc, nil
}

func imageFormat(a Attachment) (string, bool) {
	switch strings.ToLower(a.ContentType) {
	case "image/png":
		return "png", true
	case "image/jpeg", "image/jpg":
		return "jpeg", true
	case "image/gif":
		return "gif", true
	case "image/bmp":
		return "bmp", true
	case "image/webp":
		return "webp", true
	}
	switch strings.ToLower(filepath.Ext(a.Filename)) {
	case ".png":
		return "png", true
	case ".jpg", ".jpeg":
		return "jpeg", true
	case ".gif":
		return "gif", true
	case ".bmp":
		return "bmp", true
	case ".webp":
		return "webp", true
	default:
		return "", false
	}
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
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

func formatBytes(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
