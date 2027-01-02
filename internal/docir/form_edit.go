package docir

import (
	"fmt"
	"sort"
	"strings"
)

// FormEditErrKind classifies validation and matching errors for FormEditPlan.
type FormEditErrKind int

const (
	FormEditErrInvalid FormEditErrKind = iota + 1
	FormEditErrNotFound
	FormEditErrUnsafeRowDelete
)

// FormEditError describes a failed advanced form edit request.
type FormEditError struct {
	Kind  FormEditErrKind
	Field string
	Msg   string
}

func (e *FormEditError) Error() string {
	if e.Field == "" {
		return "docir form edit: " + e.Msg
	}
	return fmt.Sprintf("docir form edit: %s: %s", e.Field, e.Msg)
}

// FormEditPlan bundles text replacement and structured form editing operations.
type FormEditPlan struct {
	Replacements []TextReplacement
	LabelCells   []LabelCellEdit
	Checkboxes   []CheckboxEdit
	TableRows    []TableRowEdit
	Images       []ImageInsertEdit
	PageControls *PageControlEdit
}

// PageControlEdit adds, updates, or removes running header, footer, and page
// numbering on section 0. Nil pointer fields leave the existing setting alone.
type PageControlEdit struct {
	Header          *string
	Footer          *string
	PageNum         *bool
	PageNumPos      string
	PageNumFormat   string
	PageNumSideChar *string
}

// LabelCellEdit fills a table cell adjacent to a matching label cell.
// Direction is "right" (default) or "below". Occurrence is 1-based (0 = first).
type LabelCellEdit struct {
	Label      string
	Value      string
	Direction  string
	Occurrence int
}

// CheckboxEdit toggles a checkbox marker immediately preceding Label.
type CheckboxEdit struct {
	Label   string
	Checked bool
}

// TableRowEdit appends rows to and/or deletes rows from a table.
// MatchHeader selects the first table whose header row contains the substring;
// otherwise TableIndex (0-based) selects the table.
type TableRowEdit struct {
	TableIndex  int
	MatchHeader string
	AppendRows  [][]string
	DeleteRows  []int
}

// ImageInsertEdit replaces Marker in a paragraph or cell with an inline image.
type ImageInsertEdit struct {
	Marker   string
	Format   string
	Data     []byte
	WidthMM  float64
	HeightMM float64
}

// FormEditSummary reports counts of applied form edit operations.
type FormEditSummary struct {
	Replacements        int
	LabelCells          int
	Checkboxes          int
	RowsAppended        int
	RowsDeleted         int
	ImagesInserted      int
	PageControlsUpdated int
}

// IsEmpty reports whether plan requests no operations.
func (p FormEditPlan) IsEmpty() bool {
	return len(p.Replacements) == 0 &&
		len(p.LabelCells) == 0 &&
		len(p.Checkboxes) == 0 &&
		len(p.TableRows) == 0 &&
		len(p.Images) == 0 &&
		(p.PageControls == nil || (p.PageControls.Header == nil && p.PageControls.Footer == nil && p.PageControls.PageNum == nil))
}

// ValidateFormEditPlan verifies that all operations in plan are well-formed.
func ValidateFormEditPlan(plan FormEditPlan) error {
	if plan.IsEmpty() {
		return &FormEditError{Kind: FormEditErrInvalid, Msg: "no edit operations requested"}
	}
	if len(plan.Replacements) > 0 {
		if _, err := NewTextEditor(plan.Replacements); err != nil {
			return err
		}
	}
	for i, lc := range plan.LabelCells {
		field := fmt.Sprintf("label_cells[%d]", i)
		if strings.TrimSpace(lc.Label) == "" {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".label", Msg: "label is required"}
		}
		dir := strings.ToLower(strings.TrimSpace(lc.Direction))
		if dir != "" && dir != "right" && dir != "below" {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".direction", Msg: fmt.Sprintf("unsupported direction %q (want right or below)", lc.Direction)}
		}
		if lc.Occurrence < 0 {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".occurrence", Msg: "occurrence must be non-negative"}
		}
	}
	for i, cb := range plan.Checkboxes {
		field := fmt.Sprintf("checkboxes[%d]", i)
		if strings.TrimSpace(cb.Label) == "" {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".label", Msg: "label is required"}
		}
	}
	for i, tr := range plan.TableRows {
		field := fmt.Sprintf("table_rows[%d]", i)
		if tr.TableIndex < 0 {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".table_index", Msg: "table index must be non-negative"}
		}
		if len(tr.AppendRows) == 0 && len(tr.DeleteRows) == 0 {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field, Msg: "append_rows or delete_rows is required"}
		}
		for j, r := range tr.DeleteRows {
			if r < 0 {
				return &FormEditError{Kind: FormEditErrInvalid, Field: fmt.Sprintf("%s.delete_rows[%d]", field, j), Msg: "row index must be non-negative"}
			}
		}
	}
	for i, im := range plan.Images {
		field := fmt.Sprintf("images[%d]", i)
		if strings.TrimSpace(im.Marker) == "" {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".marker", Msg: "marker is required"}
		}
		if len(im.Data) == 0 {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".data", Msg: "image data is required"}
		}
		if !isSupportedImageFormat(im.Format) {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field + ".format", Msg: fmt.Sprintf("unsupported image format %q", im.Format)}
		}
		if im.WidthMM < 0 || im.HeightMM < 0 {
			return &FormEditError{Kind: FormEditErrInvalid, Field: field, Msg: "image dimensions must not be negative"}
		}
	}
	return nil
}

func isSupportedImageFormat(format string) bool {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "png", "jpg", "jpeg", "bmp", "gif":
		return true
	default:
		return false
	}
}

type checkboxPair struct {
	unchecked string
	checked   string
}

var checkboxPairs = []checkboxPair{
	{"□", "■"},
	{"☐", "☑"},
	{"○", "●"},
	{"◯", "●"},
	{"[ ]", "[x]"},
	{"[ ]", "[X]"},
	{"( )", "(O)"},
}

// ToggleCheckboxInText toggles the checkbox glyph immediately preceding label
// in text. It returns the updated text and true if a matching checkbox was found.
func ToggleCheckboxInText(text, label string, checked bool) (string, bool) {
	label = strings.TrimSpace(label)
	if label == "" {
		return text, false
	}
	searchFrom := 0
	for searchFrom < len(text) {
		idx := strings.Index(text[searchFrom:], label)
		if idx < 0 {
			return text, false
		}
		pos := searchFrom + idx
		before := text[:pos]
		trimmed := strings.TrimRight(before, " \t")
		ws := before[len(trimmed):]
		for _, pair := range checkboxPairs {
			for _, candidate := range []string{pair.unchecked, pair.checked} {
				if strings.HasSuffix(trimmed, candidate) {
					replacement := pair.unchecked
					if checked {
						replacement = pair.checked
					}
					return trimmed[:len(trimmed)-len(candidate)] + replacement + ws + text[pos:], true
				}
			}
		}
		searchFrom = pos + len(label)
	}
	return text, false
}

// ApplyFormEditsToDocument applies all operations in plan to doc in place.
// Every requested edit must match at least once; unsafe row deletions return
// FormEditErrUnsafeRowDelete.
func ApplyFormEditsToDocument(doc *Document, plan FormEditPlan) (FormEditSummary, error) {
	var summary FormEditSummary
	if err := ValidateFormEditPlan(plan); err != nil {
		return summary, err
	}

	// 1. Checkboxes
	for i, cb := range plan.Checkboxes {
		matched := false
		for si := range doc.Sections {
			for bi := range doc.Sections[si].Blocks {
				blk := &doc.Sections[si].Blocks[bi]
				if blk.Paragraph != nil && toggleCheckboxInParagraph(blk.Paragraph, cb.Label, cb.Checked) {
					matched = true
				}
				if blk.Table != nil && toggleCheckboxInTable(blk.Table, cb.Label, cb.Checked) {
					matched = true
				}
			}
		}
		if !matched {
			return summary, &FormEditError{Kind: FormEditErrNotFound, Field: fmt.Sprintf("checkboxes[%d]", i), Msg: fmt.Sprintf("checkbox %q not found", cb.Label)}
		}
		summary.Checkboxes++
	}

	// 2. Label cells
	for i, lc := range plan.LabelCells {
		dir := strings.ToLower(strings.TrimSpace(lc.Direction))
		if dir == "" {
			dir = "right"
		}
		wantOcc := lc.Occurrence
		if wantOcc == 0 {
			wantOcc = 1
		}
		seen := 0
		matched := false
		for si := range doc.Sections {
			for bi := range doc.Sections[si].Blocks {
				if doc.Sections[si].Blocks[bi].Table == nil {
					continue
				}
				if ok := applyLabelCellInTable(doc.Sections[si].Blocks[bi].Table, lc.Label, lc.Value, dir, wantOcc, &seen); ok {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return summary, &FormEditError{Kind: FormEditErrNotFound, Field: fmt.Sprintf("label_cells[%d]", i), Msg: fmt.Sprintf("target cell %s of label %q not found", dir, lc.Label)}
		}
		summary.LabelCells++
	}

	// 3. Table rows
	tables := collectDocTables(doc)
	for i, tr := range plan.TableRows {
		target := selectTable(tables, tr.TableIndex, tr.MatchHeader)
		if target == nil {
			return summary, &FormEditError{Kind: FormEditErrNotFound, Field: fmt.Sprintf("table_rows[%d]", i), Msg: "target table not found"}
		}
		deleted, err := deleteTableRows(target, tr.DeleteRows, fmt.Sprintf("table_rows[%d]", i))
		if err != nil {
			return summary, err
		}
		summary.RowsDeleted += deleted
		summary.RowsAppended += appendTableRows(target, tr.AppendRows)
	}

	// 4. Inline image insertions
	for i, im := range plan.Images {
		fmtName := strings.ToLower(strings.TrimSpace(im.Format))
		if fmtName == "jpeg" {
			fmtName = "jpg"
		}
		wMM, hMM := im.WidthMM, im.HeightMM
		if wMM <= 0 {
			wMM = 20
		}
		if hMM <= 0 {
			hMM = 20
		}
		img := &Image{
			Format: fmtName,
			Data:   append([]byte(nil), im.Data...),
			Width:  mmToHWPUnit(wMM),
			Height: mmToHWPUnit(hMM),
		}
		if !insertImageByMarker(doc, im.Marker, img) {
			return summary, &FormEditError{Kind: FormEditErrNotFound, Field: fmt.Sprintf("images[%d]", i), Msg: fmt.Sprintf("image marker %q not found", im.Marker)}
		}
		summary.ImagesInserted++
	}

	// 5. Page controls (header / footer / page number)
	if plan.PageControls != nil {
		summary.PageControlsUpdated += applyPageControlsToDocument(doc, plan.PageControls)
	}

	// 6. Literal text replacements
	if len(plan.Replacements) > 0 {
		editor, err := NewTextEditor(plan.Replacements)
		if err != nil {
			return summary, err
		}
		editor.ReplaceDocument(doc)
		counts, err := editor.Result()
		if err != nil {
			return summary, err
		}
		for _, c := range counts {
			summary.Replacements += c
		}
	}

	return summary, nil
}

func toggleCheckboxInParagraph(p *Paragraph, label string, checked bool) bool {
	if len(p.Runs) > 0 {
		full := make([]string, len(p.Runs))
		for i, r := range p.Runs {
			full[i] = r.Text
		}
		joined := strings.Join(full, "")
		updated, ok := ToggleCheckboxInText(joined, label, checked)
		if !ok {
			return false
		}
		// Keep styling on simple replacement by rewriting the single changed run when possible.
		for i := range p.Runs {
			if rUp, rok := ToggleCheckboxInText(p.Runs[i].Text, label, checked); rok {
				p.Runs[i].Text = rUp
				p.Text = updated
				return true
			}
		}
		p.Text = updated
		p.Runs = []TextRun{{Text: updated, CharStyle: p.Runs[0].CharStyle}}
		return true
	}
	updated, ok := ToggleCheckboxInText(p.Text, label, checked)
	if !ok {
		return false
	}
	p.Text = updated
	return true
}

func toggleCheckboxInTable(t *Table, label string, checked bool) bool {
	matched := false
	for i := range t.Cells {
		c := &t.Cells[i]
		if len(c.Paragraphs) > 0 {
			cellChanged := false
			parts := make([]string, len(c.Paragraphs))
			for pi := range c.Paragraphs {
				if toggleCheckboxInParagraph(&c.Paragraphs[pi], label, checked) {
					cellChanged = true
				}
				parts[pi] = c.Paragraphs[pi].Text
			}
			if cellChanged {
				c.Text = strings.Join(parts, "\n")
				matched = true
			}
		} else if updated, ok := ToggleCheckboxInText(c.Text, label, checked); ok {
			c.Text = updated
			matched = true
		}
		for _, nested := range c.Tables {
			if toggleCheckboxInTable(nested, label, checked) {
				matched = true
			}
		}
	}
	return matched
}

func setCellPlainText(c *Cell, value string) {
	c.Text = value
	if len(c.Paragraphs) > 0 {
		first := c.Paragraphs[0]
		first.Text = value
		first.Runs = nil
		first.Blank = value == ""
		c.Paragraphs = []Paragraph{first}
	}
}

func applyLabelCellInTable(t *Table, label, value, dir string, wantOcc int, seen *int) bool {
	wantLabel := strings.TrimSpace(label)
	for i := range t.Cells {
		c := &t.Cells[i]
		if strings.TrimSpace(c.Text) == wantLabel {
			*seen++
			if *seen == wantOcc {
				rs, cs := c.RowSpan, c.ColSpan
				if rs < 1 {
					rs = 1
				}
				if cs < 1 {
					cs = 1
				}
				targetRow, targetCol := c.Row, c.Col+cs
				if dir == "below" {
					targetRow, targetCol = c.Row+rs, c.Col
				}
				for j := range t.Cells {
					tc := &t.Cells[j]
					if tc.Row == targetRow && tc.Col == targetCol {
						setCellPlainText(tc, value)
						return true
					}
				}
				return false
			}
		}
		for _, nested := range c.Tables {
			if applyLabelCellInTable(nested, label, value, dir, wantOcc, seen) {
				return true
			}
		}
	}
	return false
}

func collectDocTables(doc *Document) []*Table {
	var out []*Table
	var walk func(t *Table)
	walk = func(t *Table) {
		if t == nil {
			return
		}
		out = append(out, t)
		for i := range t.Cells {
			for _, sub := range t.Cells[i].Tables {
				walk(sub)
			}
		}
	}
	for si := range doc.Sections {
		for bi := range doc.Sections[si].Blocks {
			walk(doc.Sections[si].Blocks[bi].Table)
		}
	}
	return out
}

func selectTable(tables []*Table, index int, matchHeader string) *Table {
	if needle := strings.TrimSpace(matchHeader); needle != "" {
		for _, t := range tables {
			for _, c := range t.Cells {
				if c.Row == 0 && strings.Contains(c.Text, needle) {
					return t
				}
			}
		}
		return nil
	}
	if index < 0 || index >= len(tables) {
		return nil
	}
	return tables[index]
}

func deleteTableRows(t *Table, rowsToDelete []int, field string) (int, error) {
	if len(rowsToDelete) == 0 {
		return 0, nil
	}
	delSet := make(map[int]bool, len(rowsToDelete))
	for _, r := range rowsToDelete {
		if r >= t.Rows {
			return 0, &FormEditError{Kind: FormEditErrNotFound, Field: field + ".delete_rows", Msg: fmt.Sprintf("row %d out of range (table has %d rows)", r, t.Rows)}
		}
		delSet[r] = true
	}
	if len(delSet) >= t.Rows {
		return 0, &FormEditError{Kind: FormEditErrUnsafeRowDelete, Field: field + ".delete_rows", Msg: "cannot delete all rows from table"}
	}
	for _, c := range t.Cells {
		rs := c.RowSpan
		if rs < 1 {
			rs = 1
		}
		if rs > 1 {
			for rr := c.Row; rr < c.Row+rs; rr++ {
				if delSet[rr] {
					return 0, &FormEditError{Kind: FormEditErrUnsafeRowDelete, Field: field + ".delete_rows", Msg: fmt.Sprintf("row %d participates in a vertical merge (rowSpan=%d)", rr, rs)}
				}
			}
		}
	}
	sorted := make([]int, 0, len(delSet))
	for r := range delSet {
		sorted = append(sorted, r)
	}
	sort.Ints(sorted)

	kept := make([]Cell, 0, len(t.Cells))
	for _, c := range t.Cells {
		if delSet[c.Row] {
			continue
		}
		shift := 0
		for _, dr := range sorted {
			if dr < c.Row {
				shift++
			}
		}
		c.Row -= shift
		kept = append(kept, c)
	}
	t.Cells = kept
	t.Rows -= len(sorted)
	return len(sorted), nil
}

func appendTableRows(t *Table, rows [][]string) int {
	if len(rows) == 0 {
		return 0
	}
	lastRow := t.Rows - 1
	var template []Cell
	for _, c := range t.Cells {
		if c.Row == lastRow {
			template = append(template, c)
		}
	}
	sort.Slice(template, func(i, j int) bool { return template[i].Col < template[j].Col })
	for _, vals := range rows {
		newRowIdx := t.Rows
		if len(template) == t.Cols && t.Cols > 0 {
			for col := 0; col < t.Cols; col++ {
				tpl := template[col]
				text := ""
				if col < len(vals) {
					text = vals[col]
				}
				c := Cell{
					Row:       newRowIdx,
					Col:       col,
					RowSpan:   1,
					ColSpan:   1,
					Width:     tpl.Width,
					BgColor:   tpl.BgColor,
					Border:    tpl.Border,
					Borders:   cloneCellBorders(tpl.Borders),
					Margin:    cloneBoxMargin(tpl.Margin),
					VertAlign: tpl.VertAlign,
					Text:      text,
				}
				t.Cells = append(t.Cells, c)
			}
		} else {
			for col := 0; col < t.Cols; col++ {
				text := ""
				if col < len(vals) {
					text = vals[col]
				}
				t.Cells = append(t.Cells, Cell{
					Row:     newRowIdx,
					Col:     col,
					RowSpan: 1,
					ColSpan: 1,
					Text:    text,
				})
			}
		}
		t.Rows++
	}
	return len(rows)
}

func insertImageByMarker(doc *Document, marker string, img *Image) bool {
	for si := range doc.Sections {
		sec := &doc.Sections[si]
		for bi := range sec.Blocks {
			blk := &sec.Blocks[bi]
			if blk.Paragraph != nil && strings.Contains(blk.Paragraph.Text, marker) {
				before, after, _ := strings.Cut(blk.Paragraph.Text, marker)
				var replacement []Block
				if strings.TrimSpace(before) != "" {
					replacement = append(replacement, Block{Paragraph: &Paragraph{Text: strings.TrimSpace(before)}})
				}
				replacement = append(replacement, Block{Image: img})
				if strings.TrimSpace(after) != "" {
					replacement = append(replacement, Block{Paragraph: &Paragraph{Text: strings.TrimSpace(after)}})
				}
				newBlocks := make([]Block, 0, len(sec.Blocks)-1+len(replacement))
				newBlocks = append(newBlocks, sec.Blocks[:bi]...)
				newBlocks = append(newBlocks, replacement...)
				newBlocks = append(newBlocks, sec.Blocks[bi+1:]...)
				sec.Blocks = newBlocks
				return true
			}
			if blk.Table != nil && insertImageInTable(blk.Table, marker, img) {
				return true
			}
		}
	}
	return false
}

func applyPageControlsToDocument(doc *Document, pc *PageControlEdit) int {
	if doc == nil || len(doc.Sections) == 0 || pc == nil {
		return 0
	}
	sec := &doc.Sections[0]
	updated := 0
	if pc.Header != nil {
		sec.Headers = nil
		sec.Header = *pc.Header
		updated++
	}
	if pc.Footer != nil {
		sec.Footers = nil
		sec.Footer = *pc.Footer
		updated++
	}
	if pc.PageNum != nil {
		sec.PageNum = *pc.PageNum
		if !*pc.PageNum {
			sec.PageNumDef = nil
		} else if pc.PageNumPos != "" || pc.PageNumFormat != "" || pc.PageNumSideChar != nil {
			side := "-"
			if pc.PageNumSideChar != nil {
				side = *pc.PageNumSideChar
			}
			sec.PageNumDef = &PageNumDef{
				Pos:      strings.ToLower(strings.TrimSpace(pc.PageNumPos)),
				Format:   strings.ToLower(strings.TrimSpace(pc.PageNumFormat)),
				SideChar: side,
			}
		}
		updated++
	}
	return updated
}

func insertImageInTable(t *Table, marker string, img *Image) bool {
	for i := range t.Cells {
		c := &t.Cells[i]
		if strings.Contains(c.Text, marker) {
			c.Text = strings.TrimSpace(strings.Replace(c.Text, marker, "", 1))
			if len(c.Paragraphs) > 0 {
				var kept []Paragraph
				for _, p := range c.Paragraphs {
					p.Text = strings.TrimSpace(strings.Replace(p.Text, marker, "", 1))
					if p.Text != "" || p.Blank {
						kept = append(kept, p)
					}
				}
				c.Paragraphs = kept
			}
			c.Images = append(c.Images, img)
			return true
		}
		for _, sub := range c.Tables {
			if insertImageInTable(sub, marker, img) {
				return true
			}
		}
	}
	return false
}
