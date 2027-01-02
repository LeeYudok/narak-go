package markdown

import (
	"archive/zip"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"narak/internal/docir"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/detect"
	"narak/internal/doc"
	"narak/internal/docx"
	"narak/internal/eml"
	"narak/internal/hwp"
	"narak/internal/hwp3"
	"narak/internal/hwpml"
	"narak/internal/hwpx"
	"narak/internal/odf"
	"narak/internal/odp"
	"narak/internal/pdf"
	"narak/internal/ppt"
	"narak/internal/pptx"
	"narak/internal/rtf"
	"narak/internal/xlsx/model"
	"narak/internal/xlsx/parser"
)

// ConvertFile reads a supported document and writes Markdown to outDir.
// The parser is chosen by the file content (detect.ProbeFile), not by its
// name: an HWP document saved as .xls is converted as HWP. The extension only
// breaks ties the content cannot settle. A conversion whose Markdown is
// blank is reported as ErrEmptyOutput and leaves no output file.
// When outDir is empty, the output is stored next to the source file.
func ConvertFile(path, outDir string) error {
	_, err := ConvertFileReport(path, outDir)
	return err
}

// Report describes one ConvertFileReport run: the format the content was
// detected as, whether the file extension disagrees with it, and every part
// of the document the converter had to skip.
type Report struct {
	Format           detect.Format
	PDFImagesOmitted bool
	ExtMismatch      bool
	// Warnings holds one short English line per skipped item, prefixed by
	// the package that skipped it ("detect: ...", "pdf: ...", "hwp: ...").
	// A conversion with warnings still succeeded.
	Warnings []string
}

// ConvertFileReport converts like ConvertFile and also reports what it
// found along the way. The error is the one ConvertFile returns; on error the
// Report is still filled as far as the conversion got (the detected format,
// at least, once the file could be read).
func ConvertFileReport(path, outDir string) (Report, error) {
	return ConvertFileWithOutput(path, outDir, true, nil, func(mdPath string) (string, error) {
		return mdPath, nil
	})
}

// Probe identifies the format of path by content and fails with a
// *detect.Error when the document is protected or has no converter.
func Probe(path string) (detect.Result, error) {
	r, err := detect.ProbeFile(path)
	if err != nil {
		return r, err
	}
	if err := r.Convertible(filepath.Base(path)); err != nil {
		return r, err
	}
	return r, nil
}

// convertAs writes the Markdown for path, parsed as format f. Warnings from
// the format converters that report them are appended to rep.
func convertAs(path, outDir string, f detect.Format, pdfImages bool, rep *Report) error {
	switch f {
	case detect.FormatXLS, detect.FormatXLSX:
		return convertSheetFile(path, outDir, f, rep)
	case detect.FormatHWPX:
		return convertHWPX(path, outDir, rep)
	case detect.FormatHWPML:
		return convertHWPML(path, outDir, rep)
	case detect.FormatHWP:
		return convertHWP(path, outDir, rep)
	case detect.FormatHWP3:
		return convertHWP3(path, outDir, rep)
	case detect.FormatDOCX:
		return docx.ConvertFile(path, outDir)
	case detect.FormatDOC:
		return doc.ConvertFile(path, outDir)
	case detect.FormatPPTX:
		return pptx.ConvertFile(path, outDir)
	case detect.FormatPPT:
		return ppt.ConvertFile(path, outDir)
	case detect.FormatODP:
		return odp.ConvertFile(path, outDir)
	case detect.FormatODS:
		return odf.ConvertSpreadsheet(path, outDir)
	case detect.FormatODT:
		return odf.ConvertText(path, outDir)
	case detect.FormatPDF:
		pr, err := pdf.ConvertFileWithImages(path, outDir, pdfImages)
		rep.PDFImagesOmitted = pr.ImagesOmitted
		rep.Warnings = append(rep.Warnings, pr.Warnings...)
		return err
	case detect.FormatRTF:
		return rtf.ConvertFile(path, outDir)
	case detect.FormatEML:
		return convertEML(path, outDir, rep)
	case detect.FormatText, detect.FormatHTML, detect.FormatXML:
		return convertPlain(path, outDir, f)
	default:
		return &detect.Error{Kind: detect.KindUnsupported, Path: filepath.Base(path), Format: f}
	}
}

// ErrEmptyOutput reports a conversion that succeeded but produced no text,
// such as a scanned PDF or a document parsed with the wrong parser.
var ErrEmptyOutput = errors.New("markdown: 변환 결과가 비어 있습니다")

// checkOutput fails with ErrEmptyOutput and removes the file when the
// Markdown written to out is blank.
func checkOutput(out string) error {
	blank, err := blankFile(out)
	if err != nil {
		return fmt.Errorf("read output %s: %w", out, err)
	}
	if !blank {
		return nil
	}
	if err := os.Remove(out); err != nil {
		return fmt.Errorf("%w: %s (remove: %v)", ErrEmptyOutput, filepath.Base(out), err)
	}
	return fmt.Errorf("%w: %s", ErrEmptyOutput, filepath.Base(out))
}

// blankFile reports whether the file at path holds only white space. It reads
// in small chunks and stops at the first other byte, so a large output is
// never loaded whole.
func blankFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	buf := make([]byte, 32<<10)
	for {
		n, err := f.Read(buf)
		if len(bytes.TrimSpace(buf[:n])) > 0 {
			return false, nil
		}
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// Supported reports whether path carries one of the file extensions narak
// renders to Markdown. This is the single source of truth used by directory
// walkers (cmd/nk, cmd/convert-all) to pick convertible files.
func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case `.xlsx`, `.xlsm`, `.xls`, `.hwpx`, `.hwp`, `.hml`, `.docx`, `.docm`,
		`.pptx`, `.pptm`, `.ppt`, `.odp`, `.odt`, `.ods`, `.pdf`, `.txt`, `.html`, `.htm`, `.eml`, `.sh`, `.csv`, `.rtf`, `.doc`:
		return true
	default:
		return false
	}
}

func convertEML(path, outDir string, rep *Report) error {
	warnings, err := eml.ConvertFile(path, outDir)
	rep.Warnings = append(rep.Warnings, warnings...)
	if err != nil {
		return fmt.Errorf("parse eml %s: %w", path, err)
	}
	return nil
}

// convertHWPX renders an .hwpx document (paragraphs and tables) into Markdown,
// keeping the body text that lives outside tables. The original extension is
// kept in the output file name so the source format stays identifiable.
func convertHWPX(path, outDir string, rep *Report) error {
	md, err := renderHWPX(path, rep)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	if err := os.WriteFile(out, []byte(md), 0o644); err != nil {
		return fmt.Errorf(`create output: %w`, err)
	}
	return nil
}

// renderHWPX returns an .hwpx document's body as Markdown with paragraphs
// and tables in document order, so text outside (and between) tables is not
// lost. Sheet blocks use the same table renderer as the sheet formats, so a
// table-only .hwpx renders exactly as before.
func renderHWPX(path string, rep *Report) (string, error) {
	blocks, warnings, err := hwpx.ParseBlocksWarnings(path)
	if err != nil {
		return "", fmt.Errorf(`parse hwpx %s: %w`, path, err)
	}
	rep.Warnings = append(rep.Warnings, warnings...)
	var sb strings.Builder
	for _, b := range blocks {
		if b.Sheet != nil {
			if err := writeTableBlock(&sb, *b.Sheet); err != nil {
				return "", err
			}
			continue
		}
		if s := strings.TrimSpace(b.Paragraph); s != "" {
			fmt.Fprintf(&sb, "%s\n\n", s)
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// convertHWPML renders an .hml HWPML document (paragraphs and tables) into
// Markdown. The original extension is kept in the output file name so the
// source format stays identifiable.
func convertHWPML(path, outDir string, rep *Report) error {
	md, err := renderHWPML(path, rep)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	if err := os.WriteFile(out, []byte(md), 0o644); err != nil {
		return fmt.Errorf(`create output: %w`, err)
	}
	return nil
}

// renderHWPML returns an .hml HWPML document's body as Markdown with body
// paragraphs and tables in document order. Sheet blocks reuse the same table
// renderer as the sheet formats so output stays consistent.
func renderHWPML(path string, rep *Report) (string, error) {
	blocks, warnings, err := hwpml.ParseBlocksWarnings(path)
	if err != nil {
		return "", fmt.Errorf(`parse HWPML %s: %w`, path, err)
	}
	rep.Warnings = append(rep.Warnings, warnings...)
	var headers, footers []string
	var notes []hwpml.Block
	var sb strings.Builder
	for _, b := range blocks {
		switch b.Kind {
		case hwpml.BlockHeader:
			headers = append(headers, b.Paragraph)
		case hwpml.BlockFooter:
			footers = append(footers, b.Paragraph)
		case hwpml.BlockFootnote, hwpml.BlockEndnote:
			notes = append(notes, b)
		}
	}
	for _, h := range headers {
		fmt.Fprintf(&sb, "> %s\n\n", h)
	}
	for _, b := range blocks {
		switch b.Kind {
		case hwpml.BlockHeader, hwpml.BlockFooter, hwpml.BlockFootnote, hwpml.BlockEndnote:
			continue
		case hwpml.BlockImage:
			alt := strings.TrimSpace(b.ImageAlt)
			if alt == "" {
				alt = "image"
			}
			fmt.Fprintf(&sb, "![%s](image)\n\n", alt)
			continue
		}
		if b.Sheet != nil {
			if err := writeTableBlock(&sb, *b.Sheet); err != nil {
				return "", err
			}
			continue
		}
		if s := strings.TrimSpace(b.Paragraph); s != "" {
			fmt.Fprintf(&sb, "%s\n\n", s)
		}
	}
	if len(notes) > 0 {
		for _, n := range notes {
			fmt.Fprintf(&sb, "[^%s]: %s\n", n.NoteID, n.Paragraph)
		}
		sb.WriteByte('\n')
	}
	for _, ft := range footers {
		fmt.Fprintf(&sb, "> %s\n\n", ft)
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// renderHWP renders an HWP 5.0 document (paragraphs and tables) as a
// Markdown string.
func renderHWP(path string) (string, error) {
	doc, err := hwp.OpenFile(path)
	if err != nil {
		return "", fmt.Errorf(`parse hwp %s: %w`, path, err)
	}
	var sb strings.Builder
	if err := hwp.Render(&sb, doc); err != nil {
		return "", fmt.Errorf(`render hwp %s: %w`, path, err)
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// nonEmpty wraps a string result so that blank Markdown becomes
// ErrEmptyOutput for path.
func nonEmpty(path string) func(string, error) (string, error) {
	return func(md string, err error) (string, error) {
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(md) == "" {
			return "", fmt.Errorf("%w: %s", ErrEmptyOutput, filepath.Base(path))
		}
		return md, nil
	}
}

// convertHWP renders a legacy HWP 5.0 document (paragraphs and tables) into
// Markdown, keeping the body text that lives outside tables. Streams the
// parser skipped are appended to rep.
func convertHWP(path, outDir string, rep *Report) error {
	doc, err := hwp.OpenFile(path)
	if err != nil {
		return fmt.Errorf(`parse hwp %s: %w`, path, err)
	}
	rep.Warnings = append(rep.Warnings, doc.Warnings...)
	if w := docir.UnreadableWarning("hwp", hwp.UnreadableGlyphs(doc)); w != "" {
		rep.Warnings = append(rep.Warnings, w)
	}
	out := docir.MarkdownOutPath(path, outDir)
	f, err := os.Create(out)
	if err != nil {
		return fmt.Errorf(`create output: %w`, err)
	}
	defer f.Close()
	return hwp.Render(f, doc)
}

// renderHWP3 renders an HWP 3.0 document (paragraphs and tables) as a
// Markdown string, with tables drawn by the same merged-cell renderer as
// the HWP 5.0 path.
func renderHWP3(path string, rep *Report) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	file, err := hwp3.Parse(b)
	if err != nil {
		return "", fmt.Errorf(`parse hwp3 %s: %w`, path, err)
	}
	rep.Warnings = append(rep.Warnings, file.Warnings...)
	doc := file.Document()
	var sb strings.Builder
	for _, sec := range doc.Sections {
		if h := strings.TrimSpace(sec.Header); h != "" {
			fmt.Fprintf(&sb, "> %s\n\n", h)
		}
		for _, blk := range sec.Blocks {
			switch {
			case blk.Paragraph != nil:
				fmt.Fprintf(&sb, "%s\n\n", blk.Paragraph.Text)
			case blk.Table != nil:
				if err := writeSheet(&sb, irTableSheet(blk.Table), nil); err != nil {
					return "", err
				}
			}
		}
		if ft := strings.TrimSpace(sec.Footer); ft != "" {
			fmt.Fprintf(&sb, "> %s\n\n", ft)
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// irTableSheet lays an IR table out as an unnamed sheet: one row per grid row (empty
// rows kept so merge ranges stay aligned) and one merge range per spanning
// cell.
func irTableSheet(t *docir.Table) model.Sheet {
	sh := model.Sheet{Rows: make([]model.Row, max(t.Rows, 1))}
	for _, c := range t.Cells {
		if c.Row < 0 || c.Row >= len(sh.Rows) {
			continue
		}
		if c.Text != "" {
			sh.Rows[c.Row] = append(sh.Rows[c.Row], model.Cell{Col: c.Col, Text: c.Text})
		}
		if c.RowSpan > 1 || c.ColSpan > 1 {
			sh.Merges = append(sh.Merges, model.MergeRange{
				R0: c.Row, C0: c.Col,
				R1: c.Row + max(c.RowSpan, 1) - 1, C1: c.Col + max(c.ColSpan, 1) - 1,
			})
		}
	}
	return sh
}

// convertHWP3 writes the Markdown of an HWP 3.0 document to outDir.
func convertHWP3(path, outDir string, rep *Report) error {
	md, err := renderHWP3(path, rep)
	if err != nil {
		return err
	}
	if err := os.WriteFile(docir.MarkdownOutPath(path, outDir), []byte(md), 0o644); err != nil {
		return fmt.Errorf(`create output: %w`, err)
	}
	return nil
}

// convertSheetFile reads a workbook (xlsx or xls, per format) and writes
// Markdown tables.
func convertSheetFile(path, outDir string, format detect.Format, rep *Report) error {
	sheets, err := parseSheets(path, format)
	if err != nil {
		return err
	}
	imgRefs, err := writeImages(path, outDir, sheets)
	if err != nil {
		return err
	}
	out := docir.MarkdownOutPath(path, outDir)
	f, err := os.Create(out)
	if err != nil {
		return fmt.Errorf(`create output: %w`, err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	budget := newTextBudget()
	for i, s := range sheets {
		if err := writeSheetWithin(w, s, imgRefs[i], budget); err != nil {
			return err
		}
	}
	rep.Warnings = append(rep.Warnings, budget.warnings()...)
	if err := w.Flush(); err != nil {
		return fmt.Errorf(`write output: %w`, err)
	}
	return nil
}

// parseSheets returns the model.Sheet list for a source file, dispatching on
// the detected format.
func parseSheets(path string, f detect.Format) ([]model.Sheet, error) {
	switch f {
	case detect.FormatHWP:
		doc, err := hwp.OpenFile(path)
		if err != nil {
			return nil, fmt.Errorf(`parse hwp %s: %w`, path, err)
		}
		hs, err := doc.ToSheets()
		if err != nil {
			return nil, fmt.Errorf(`parse hwp tables %s: %w`, path, err)
		}
		return hs, nil
	default:
		wb, err := parser.Open(path)
		if err != nil {
			return nil, fmt.Errorf(`parse workbook %s: %w`, path, err)
		}
		return wb.Sheets, nil
	}
}

// ConvertToMarkdown reads a supported office document (sheet/table oriented)
// and returns the Markdown body as a string. It shares the same routing as
// ConvertFile. outDir, when non-empty, is used only to extract embedded
// images into an <base>_assets folder so the Markdown image references
// resolve; the .md text itself is returned rather than written.
func ConvertToMarkdown(path, outDir string) (string, error) {
	r, err := Probe(path)
	if err != nil {
		return "", err
	}
	return ConvertDetectedToMarkdown(path, outDir, r)
}

// ConvertDetectedToMarkdown renders a file already checked by Probe.
// The caller must pass the successful result for the same file.
func ConvertDetectedToMarkdown(path, outDir string, r detect.Result) (string, error) {
	switch r.Format {
	case detect.FormatHWPX:
		// .hwpx 는 표 뿐 아니라 문단 본문까지 문서 순서로 렌더링한다.
		return nonEmpty(path)(renderHWPX(path, &Report{}))
	case detect.FormatHWPML:
		// .hml(HWPML) 도 문단 본문과 표를 문서 순서로 렌더링한다.
		return nonEmpty(path)(renderHWPML(path, &Report{}))
	case detect.FormatHWP:
		// HWP 5.0 도 표 밖 본문까지 렌더링한다.
		return nonEmpty(path)(renderHWP(path))
	case detect.FormatHWP3:
		return nonEmpty(path)(renderHWP3(path, &Report{}))
	case detect.FormatXLS, detect.FormatXLSX:
	default:
		return "", &detect.Error{Kind: detect.KindUnsupported, Path: filepath.Base(path), Format: r.Format}
	}
	sheets, err := parseSheets(path, r.Format)
	if err != nil {
		return "", err
	}
	imgRefs, err := writeImages(path, outDir, sheets)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	budget := newTextBudget()
	for i, s := range sheets {
		if err := writeSheetWithin(&sb, s, imgRefs[i], budget); err != nil {
			return "", err
		}
	}
	return nonEmpty(path)(strings.TrimRight(sb.String(), "\n"), nil)
}

// writeTableBlock renders a table of a document body. Unlike a worksheet it is
// one table, so it keeps its shape however many cells are empty. A table
// without any text is left out. Its Sheet name is an internal label
// ("section0#table1"), not text of the document, so it is not written.
func writeTableBlock(w io.Writer, s model.Sheet) error {
	cols := 0
	for _, m := range s.Merges {
		cols = max(cols, m.C1+1)
	}
	empty := true
	for _, row := range s.Rows {
		for _, c := range row {
			cols = max(cols, c.Col+1)
			empty = empty && strings.TrimSpace(c.Text) == ""
		}
	}
	if empty {
		return nil
	}
	grid := make([][]string, len(s.Rows))
	for r, row := range s.Rows {
		grid[r] = make([]string, cols)
		for _, c := range row {
			grid[r][c.Col] = c.Text
		}
	}
	docir.WriteTable(w, grid, s.Merges)
	return nil
}

// writeSheet renders a sheet's merged-aware cell grid as Markdown tables,
// separated into one table per rectangular grid region so disconnected blocks
// (a title, a table, a legend) do not weld into a single misaligned table.
// Any anchored images (imgRefs) are appended below the tables so image-only
// sheets still produce output.
func writeSheet(w io.Writer, s model.Sheet, imgRefs []string) error {
	return writeSheetWithin(w, s, imgRefs, newTextBudget())
}

// writeSheetWithin is writeSheet with the cell text charged to budget, which
// the caller shares between the sheets of one workbook.
func writeSheetWithin(w io.Writer, s model.Sheet, imgRefs []string, budget *textBudget) error {
	grid := cellGrid(s, budget)
	regions := regions(grid)
	if len(regions) == 0 && len(imgRefs) == 0 && len(s.Charts) == 0 && len(s.Comments) == 0 {
		return nil
	}
	if s.Name != "" {
		fmt.Fprintln(w, `## `+s.Name)
	}
	for _, reg := range regions {
		if err := writeRegionTable(w, grid, reg, s.Merges); err != nil {
			return err
		}
	}
	for _, ref := range imgRefs {
		fmt.Fprintln(w, ref)
	}
	for _, ch := range s.Charts {
		if ch.Title != "" {
			fmt.Fprintln(w, "### "+ch.Title)
		}
		if len(ch.Rows) > 0 {
			cols := len(ch.Rows[0])
			for i, row := range ch.Rows {
				fmt.Fprintf(w, "|%s|\n", strings.Join(mdRow(row), "|"))
				if i == 0 {
					fmt.Fprintf(w, "|%s\n", strings.Repeat("---|", cols))
				}
			}
			fmt.Fprintln(w)
		}
	}
	if len(s.Comments) > 0 {
		fmt.Fprintln(w, "### 메모")
		for _, c := range s.Comments {
			if c.Author != "" {
				fmt.Fprintf(w, "- **%s** (%s): %s\n", c.Ref, c.Author, mdText(c.Text))
			} else {
				fmt.Fprintf(w, "- **%s**: %s\n", c.Ref, mdText(c.Text))
			}
		}
		fmt.Fprintln(w)
	}
	return nil
}

// writeImages extracts the drawing images of a sheet workbook next to the
// generated Markdown file, one folder per source file, and returns the
// per-sheet Markdown image references. Sheets without images contribute an
// empty slice and no folder is created. The source zip is reopened only when
// at least one image was parsed, so non-xlsx sheet formats are unaffected.
func writeImages(srcPath, outDir string, sheets []model.Sheet) ([][]string, error) {
	refs := make([][]string, len(sheets))
	have := false
	for _, s := range sheets {
		if len(s.Images) > 0 {
			have = true
			break
		}
	}
	if !have {
		return refs, nil
	}
	md := docir.MarkdownOutPath(srcPath, outDir)
	assetDir := strings.TrimSuffix(md, `.md`) + `_assets`
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		return nil, fmt.Errorf(`create asset dir: %w`, err)
	}
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return nil, fmt.Errorf(`open %s images: %w`, srcPath, err)
	}
	defer zr.Close()
	media := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		media[zf.Name] = zf
	}
	base := filepath.Base(assetDir)
	seq := 0
	for i, s := range sheets {
		for _, img := range s.Images {
			zf := media[img.Path]
			if zf == nil {
				continue
			}
			seq++
			name := fmt.Sprintf(`image%d%s`, seq, filepath.Ext(img.Path))
			if err := copyZipFile(zf, filepath.Join(assetDir, name)); err != nil {
				return nil, err
			}
			refs[i] = append(refs[i], fmt.Sprintf(`![이미지 %d](%s/%s)`, seq, docir.FileTarget(base), name))
		}
	}
	return refs, nil
}

// copyZipFile writes one zip entry's contents to dst.
func copyZipFile(zf *zip.File, dst string) error {
	rc, err := zf.Open()
	if err != nil {
		return fmt.Errorf(`open %s: %w`, zf.Name, err)
	}
	defer rc.Close()
	f, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf(`create %s: %w`, dst, err)
	}
	defer f.Close()
	if _, err := io.Copy(f, rc); err != nil {
		return fmt.Errorf(`copy %s: %w`, dst, err)
	}
	return nil
}

// grid is a rectangular, 0-indexed table of cell texts with a content bitmask.
// Every merged cell repeats its anchor's text across the span so the grid has
// no holes.
type grid struct {
	rows   [][]string
	cols   int
	merged [][]bool
	spans  map[[2]int][2]int // anchor {row, col} -> {rSpan, cSpan}
}

// cellGrid materialises a sheet into a dense grid, expanding merged ranges and
// trimming trailing fully-empty rows/columns.
func cellGrid(s model.Sheet, budget *textBudget) *grid {
	rows := len(s.Rows)
	cols := 0
	for _, r := range s.Rows {
		for _, c := range r {
			if c.Col+1 > cols {
				cols = c.Col + 1
			}
		}
	}
	if rows == 0 {
		rows = 1
	}
	if cols == 0 {
		cols = 1
	}
	g := &grid{
		rows:   make([][]string, rows),
		merged: make([][]bool, rows),
		spans:  map[[2]int][2]int{},
		cols:   cols,
	}
	for i := 0; i < rows; i++ {
		g.rows[i] = make([]string, cols)
		g.merged[i] = make([]bool, cols)
	}
	for ri, r := range s.Rows {
		for _, c := range r {
			if c.Col >= 0 && c.Col < cols && ri < rows {
				txt := c.Text
				if c.Type == model.TypeBool {
					if txt == `1` {
						txt = `TRUE`
					} else if txt == `0` {
						txt = `FALSE`
					}
				}
				g.rows[ri][c.Col] = budget.take(oneLine(txt))
			}
		}
	}
	// Apply merges after the raw text so their anchor text wins.
	for _, m := range s.Merges {
		if m.R0 < 0 || m.C0 < 0 || m.R0 >= rows || m.C0 >= cols {
			continue
		}
		r1, c1 := m.R1, m.C1
		if r1 >= rows {
			r1 = rows - 1
		}
		if c1 >= cols {
			c1 = cols - 1
		}
		text := g.rows[m.R0][m.C0]
		g.spans[[2]int{m.R0, m.C0}] = [2]int{r1 - m.R0 + 1, c1 - m.C0 + 1}
		for r := m.R0; r <= r1; r++ {
			for c := m.C0; c <= c1; c++ {
				g.merged[r][c] = true
				g.rows[r][c] = text
			}
		}
	}
	// Trim trailing empty rows.
	last := rows
	for last > 0 && emptyGridRow(g, last-1) {
		last--
	}
	g.rows = g.rows[:last]
	g.merged = g.merged[:last]
	return g
}

func emptyGridRow(g *grid, r int) bool {
	for _, v := range g.rows[r] {
		if strings.TrimSpace(v) != `` {
			return false
		}
	}
	return true
}

// region is a bounding box (inclusive) of a 4-connected block of non-empty
// cells, used to split one sheet into several tables.
type region struct{ r0, c0, r1, c1 int }

// content reports whether a cell takes part in a region: it has text, or it
// is part of a merged range.
func (g *grid) content(r, c int) bool {
	if r < 0 || c < 0 || r >= len(g.rows) || c >= g.cols {
		return false
	}
	return strings.TrimSpace(g.rows[r][c]) != `` || g.merged[r][c]
}

// regions returns the 4-connected regions of non-empty cells in reading order.
func regions(g *grid) []region {
	if len(g.rows) == 0 || g.cols == 0 {
		return nil
	}
	seen := make([][]bool, len(g.rows))
	for i := range seen {
		seen[i] = make([]bool, g.cols)
	}
	var out []region
	queue := make([][2]int, 0, 64)
	for r := 0; r < len(g.rows); r++ {
		for c := 0; c < g.cols; c++ {
			if seen[r][c] || !g.content(r, c) {
				continue
			}
			reg := region{r, c, r, c}
			seen[r][c] = true
			queue = append(queue[:0], [2]int{r, c})
			for len(queue) > 0 {
				cur := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				cr, cc := cur[0], cur[1]
				if cr < reg.r0 {
					reg.r0 = cr
				}
				if cr > reg.r1 {
					reg.r1 = cr
				}
				if cc < reg.c0 {
					reg.c0 = cc
				}
				if cc > reg.c1 {
					reg.c1 = cc
				}
				for _, d := range [4][2]int{{0, 1}, {0, -1}, {1, 0}, {-1, 0}} {
					nr, nc := cr+d[0], cc+d[1]
					if nr < 0 || nc < 0 || nr >= len(g.rows) || nc >= g.cols {
						continue
					}
					if seen[nr][nc] || !g.content(nr, nc) {
						continue
					}
					seen[nr][nc] = true
					queue = append(queue, [2]int{nr, nc})
				}
			}
			out = append(out, reg)
		}
	}
	return out
}

// writeRegionTable writes one region as a GFM table followed by a blank
// line. The region's first row is the header; the first grid row of a sheet
// is already the header row, so it is emitted with a separator line beneath
// it. Rows go to w one at a time, so a large sheet is never held as one
// string.
func writeRegionTable(w io.Writer, g *grid, reg region, merges []model.MergeRange) error {
	h := reg.r1 - reg.r0 + 1
	c := reg.c1 - reg.c0 + 1
	if h == 0 || c == 0 {
		return nil
	}
	// Pad every row to the region width.
	cells := make([][]string, 0, h)
	for r := reg.r0; r <= reg.r1; r++ {
		cells = append(cells, g.rows[r][reg.c0:reg.c1+1])
	}
	var localMerges []model.MergeRange
	for _, m := range merges {
		if m.R0 >= reg.r0 && m.R0 <= reg.r1 && m.C0 >= reg.c0 && m.C0 <= reg.c1 {
			// A merge may reach past the last column or row that has text.
			localMerges = append(localMerges, model.MergeRange{
				R0: m.R0 - reg.r0, C0: m.C0 - reg.c0,
				R1: min(m.R1, reg.r1) - reg.r0, C1: min(m.C1, reg.c1) - reg.c0,
			})
		}
	}
	bw := bufio.NewWriter(w)
	if docir.HasMergedCells(h, c, localMerges) {
		docir.WriteHTMLTable(bw, cells, localMerges)
		bw.WriteString("\n\n")
		return bw.Flush()
	}
	// Use the first row as header for the table.
	writeMDRow(bw, cells[0])
	bw.WriteString(`|` + strings.Repeat(`---|`, c) + "\n")
	for _, row := range cells[1:] {
		if emptyRow(row) {
			continue
		}
		writeMDRow(bw, row)
	}
	bw.WriteString("\n")
	return bw.Flush()
}

// writeMDRow writes one GFM table row, followed by a newline.
func writeMDRow(w *bufio.Writer, cells []string) {
	w.WriteByte('|')
	for _, c := range cells {
		w.WriteString(mdText(c))
		w.WriteByte('|')
	}
	w.WriteByte('\n')
}

func mdRow(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = mdText(c)
	}
	return out
}

func emptyRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != `` {
			return false
		}
	}
	return true
}

// mdText is oneLine with the pipes escaped for a Markdown table cell. The grid
// keeps raw text, so a cell is escaped once and never inside an HTML table.
func mdText(s string) string {
	return strings.ReplaceAll(oneLine(s), `|`, `\|`)
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, string(rune(10)), ` `)
	s = strings.ReplaceAll(s, string(rune(13)), ` `)
	return strings.TrimSpace(s)
}
