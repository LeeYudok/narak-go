package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"narak"
	"narak/cmd/internal/imgocr"
	"narak/cmd/internal/rewrite"
	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/hwpx"
	"narak/internal/pdf"
)

// rewriteOpts holds the -rewrite flags of nk convert.
type rewriteOpts struct {
	profile      string // built-in instruction name
	promptFile   string // instruction file; wins over profile
	templatePath string // optional .hwpx template for cover/header
	templateFill bool   // fill {{slot}} placeholders in templatePath via LLM JSON
	keyEnv       string // env var holding the API key
	mdOut        string // where to save the Markdown the model returned
	cfg          rewrite.Config
	ocr          imgocr.OCRConfig
}

func (o rewriteOpts) enabled() bool { return o.profile != "" || o.promptFile != "" }

// maxMissingShown caps the facts listed in the warning line.
const maxMissingShown = 20

// convertWithRewrite reads one or more srcs into the IR, renders them as
// Markdown, has the model restructure that Markdown, then writes the answer to
// dst in dst's format. Facts of the source missing from the answer are reported
// on warn.
func convertWithRewrite(srcs []string, dst string, o rewriteOpts, warn io.Writer) error {
	instruction, err := rewrite.Instruction(o.profile, o.promptFile)
	if err != nil {
		return err
	}
	var parts []string
	for _, src := range srcs {
		doc, err := narak.Read(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", src, err)
		}
		md := docir.ToMarkdown(doc)
		if strings.TrimSpace(md) == "" && o.ocr.Model != "" {
			md, err = rewriteScanText(src, o.ocr, warn)
			if err != nil {
				return fmt.Errorf("rewrite %s: %w", src, err)
			}
		}
		if strings.TrimSpace(md) == "" {
			if len(srcs) == 1 {
				return fmt.Errorf("rewrite %s: document has no text", src)
			}
			fmt.Fprintf(warn, "nk: rewrite: skipping %s (no text extracted)\n", src)
			continue
		}
		if len(srcs) == 1 {
			parts = append(parts, md)
		} else {
			parts = append(parts, fmt.Sprintf("<!-- source: %s -->\n\n%s", filepath.Base(src), md))
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("rewrite: none of the %d input documents have text", len(srcs))
	}
	srcMD := strings.Join(parts, "\n\n---\n\n")
	var vars map[string]string
	if o.templateFill {
		vars, err = rewriteTemplateSlots(o, instruction, srcMD)
		if err != nil {
			return err
		}
	}
	outMD, err := rewrite.Rewrite(o.cfg, instruction, srcMD)
	if err != nil {
		return fmt.Errorf("rewrite %s: %w", strings.Join(srcs, ", "), err)
	}
	if o.mdOut != "" {
		if err := os.WriteFile(o.mdOut, []byte(outMD+"\n"), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", o.mdOut, err)
		}
	}
	if missing := rewrite.MissingFacts(srcMD, outMD); len(missing) > 0 {
		shown := missing
		if len(shown) > maxMissingShown {
			shown = shown[:maxMissingShown]
		}
		fmt.Fprintf(warn, "nk: rewrite: %d source facts not found in the result (check them): %s\n",
			len(missing), strings.Join(shown, ", "))
	}
	if o.templatePath != "" {
		return narak.WriteMarkdownWithTemplate(dst, o.templatePath, outMD, vars)
	}
	return narak.WriteMarkdown(dst, outMD)
}

func rewriteTemplateSlots(o rewriteOpts, instruction, srcMD string) (map[string]string, error) {
	if o.templatePath == "" {
		return nil, fmt.Errorf("nk convert: -template-fill requires -template")
	}
	template, err := os.ReadFile(o.templatePath)
	if err != nil {
		return nil, fmt.Errorf("read template %s: %w", o.templatePath, err)
	}
	slots, err := hwpx.TemplateSlots(template)
	if err != nil {
		return nil, err
	}
	vars := make(map[string]string)
	if len(slots) == 0 {
		return vars, nil
	}
	prompt := fmt.Sprintf("Use the following instructions as context for filling the cover fields. Today is %s.\n\n%s\n\nReturn only a JSON object mapping these fields to string values: %s",
		time.Now().Format("2006-01-02"), instruction, strings.Join(slots, ", "))
	raw, err := rewrite.Rewrite(o.cfg, prompt, srcMD)
	if err != nil {
		return nil, fmt.Errorf("rewrite -template-fill: %w", err)
	}
	if first, last := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}'); first >= 0 && last > first {
		raw = raw[first : last+1]
	}
	if err := json.Unmarshal([]byte(raw), &vars); err != nil {
		return nil, fmt.Errorf("rewrite -template-fill: parse JSON: %w", err)
	}
	for _, slot := range slots {
		if _, ok := vars[slot]; !ok {
			return nil, fmt.Errorf("rewrite -template-fill: missing field %q", slot)
		}
	}
	return vars, nil
}

// rewriteScanText transcribes the embedded images in a textless PDF.
func rewriteScanText(src string, cfg imgocr.OCRConfig, warn io.Writer) (string, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if detect.ProbeBytes(data).Format != detect.FormatPDF {
		return "", nil
	}
	doc, err := pdf.Open(data)
	if err != nil {
		return "", err
	}
	images, warnings, err := doc.TextlessPageImages()
	if err != nil {
		return "", err
	}
	for _, warning := range warnings {
		fmt.Fprintln(warn, warning)
	}
	inputs := make([]imgocr.PageInput, 0, len(images))
	for _, im := range images {
		inputs = append(inputs, imgocr.PageInput{
			Page:      im.Page,
			Extension: im.Extension,
			Data:      im.Data,
		})
	}
	bodies, err := imgocr.OCRPages(cfg, inputs)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, body := range bodies {
		if body != "" {
			parts = append(parts, body)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}
