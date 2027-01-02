package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"narak"
)

type previewJSONOutput struct {
	Input        string               `json:"input"`
	Structure    validateJSONStruct   `json:"structure"`
	Layout       previewJSONLayout    `json:"layout"`
	PreviewFiles []string             `json:"preview_files"`
	PNGFiles     []string             `json:"png_files,omitempty"`
	PDF          string               `json:"pdf,omitempty"`
	PageReview   validateJSONPageView `json:"page_review"`
}

type previewJSONLayout struct {
	EstimatedPages    int                 `json:"estimated_pages"`
	PrintableWidthMM  float64             `json:"printable_width_mm"`
	PrintableHeightMM float64             `json:"printable_height_mm"`
	Issues            []narak.LayoutIssue `json:"issues,omitempty"`
}

func runPreview(args []string) error {
	flags := flag.NewFlagSet("preview", flag.ContinueOnError)
	outDir := flags.String("o", "", "output directory for SVG page previews and index.html")
	asPNG := flags.Bool("png", false, "also render pure-Go PNG page previews into -o directory")
	pdfPath := flags.String("pdf", "", "optional pure-Go PDF preview output path")
	asJSON := flags.Bool("json", false, "print preview and layout report as JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 || *outDir == "" {
		return fmt.Errorf("usage: nk preview -o <dir> [-png] [-pdf <out.pdf>] [-json] <file.hwp|file.hwpx>")
	}
	input := flags.Arg(0)
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	rep, err := narak.InspectHWP(data)
	if err != nil {
		return fmt.Errorf("preview %s: %w", input, err)
	}
	files, layout, err := narak.WritePreview(*outDir, input)
	if err != nil {
		return err
	}
	var pngFiles []string
	if *asPNG {
		pngFiles, _, err = narak.WritePreviewPNGs(*outDir, input)
		if err != nil {
			return fmt.Errorf("preview png %s: %w", input, err)
		}
	}
	if *pdfPath != "" {
		doc, err := narak.Read(input)
		if err != nil {
			return err
		}
		if err := narak.Write(*pdfPath, doc); err != nil {
			return fmt.Errorf("preview pdf %s: %w", *pdfPath, err)
		}
	}
	if *asJSON {
		out := previewJSONOutput{
			Input: input,
			Structure: validateJSONStruct{
				OK:         rep.StructureOK,
				Format:     rep.Format,
				Message:    rep.StructureMsg,
				Sections:   rep.Sections,
				Paragraphs: rep.Paragraphs,
				Tables:     rep.Tables,
			},
			Layout: previewJSONLayout{
				EstimatedPages:    layout.EstimatedPages,
				PrintableWidthMM:  layout.PrintableWidthMM,
				PrintableHeightMM: layout.PrintableHeightMM,
				Issues:            layout.Issues,
			},
			PreviewFiles: files,
			PNGFiles:     pngFiles,
			PDF:          *pdfPath,
			PageReview: validateJSONPageView{
				Status:       rep.PageReview,
				HancomCompat: rep.HancomCompat,
				Note:         "offline SVG/PDF estimate only; verify final layout in Hancom Office",
			},
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	fmt.Printf("preview %s -> %s (estimated_pages=%d issues=%d files=%d page_review=%s hancom_compat=%s)\n",
		input, *outDir, layout.EstimatedPages, len(layout.Issues), len(files), rep.PageReview, rep.HancomCompat)
	return nil
}
