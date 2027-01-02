package hwpx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"narak/internal/docir"
)

// ApplyFormEdits applies structured form edits (checkboxes, label cells,
// table row append/delete, inline image insertion, and literal replacements)
// to an HWPX package while keeping untouched ZIP entries byte-identical and
// dropping stale Preview/ entries.
func ApplyFormEdits(input []byte, plan docir.FormEditPlan) ([]byte, docir.FormEditSummary, error) {
	var summary docir.FormEditSummary
	if err := docir.ValidateFormEditPlan(plan); err != nil {
		return nil, summary, err
	}
	zr, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		return nil, summary, err
	}
	if err := checkZipEntryCount(zr, MaxZipEntries); err != nil {
		return nil, summary, err
	}

	names := make(map[string]bool, len(zr.File))
	var sectionNames []string
	var contentHPFData []byte
	remaining := MaxDocDecompressedBytes
	sectionData := make(map[string][]byte)
	for _, file := range zr.File {
		if names[file.Name] {
			return nil, summary, fmt.Errorf("hwpx: duplicate package entry %q", file.Name)
		}
		names[file.Name] = true
		if file.Name == "Contents/content.hpf" {
			data, err := readZipEntryLimited(file, min(remaining, MaxEntryDecompressedBytes))
			if err != nil {
				return nil, summary, err
			}
			remaining -= int64(len(data))
			contentHPFData = data
			continue
		}
		if strings.HasPrefix(file.Name, "Contents/") && isSectionEntry(file.Name) {
			data, err := readZipEntryLimited(file, min(remaining, MaxEntryDecompressedBytes))
			if err != nil {
				return nil, summary, err
			}
			remaining -= int64(len(data))
			sectionNames = append(sectionNames, file.Name)
			sectionData[file.Name] = data
		}
	}
	sort.Strings(sectionNames)

	edited := make(map[string][]byte)
	addedEntries := make(map[string][]byte)

	// 1. Checkboxes
	for i, cb := range plan.Checkboxes {
		matched := false
		for _, name := range sectionNames {
			out, changed, err := toggleCheckboxInSection(sectionData[name], cb.Label, cb.Checked)
			if err != nil {
				return nil, summary, fmt.Errorf("hwpx: %s: %w", name, err)
			}
			if changed {
				sectionData[name] = out
				edited[name] = out
				matched = true
				break
			}
		}
		if !matched {
			return nil, summary, &docir.FormEditError{Kind: docir.FormEditErrNotFound, Field: fmt.Sprintf("checkboxes[%d]", i), Msg: fmt.Sprintf("checkbox %q not found", cb.Label)}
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
		for _, name := range sectionNames {
			out, changed, err := fillLabelCellInSection(sectionData[name], lc.Label, lc.Value, dir, wantOcc, &seen)
			if err != nil {
				return nil, summary, fmt.Errorf("hwpx: %s: %w", name, err)
			}
			if changed {
				sectionData[name] = out
				edited[name] = out
				matched = true
				break
			}
		}
		if !matched {
			return nil, summary, &docir.FormEditError{Kind: docir.FormEditErrNotFound, Field: fmt.Sprintf("label_cells[%d]", i), Msg: fmt.Sprintf("target cell %s of label %q not found", dir, lc.Label)}
		}
		summary.LabelCells++
	}

	// 3. Table rows
	for i, tr := range plan.TableRows {
		field := fmt.Sprintf("table_rows[%d]", i)
		matched := false
		tableOffset := 0
		for _, name := range sectionNames {
			out, changed, appended, deleted, seenTables, err := editTableRowsInSection(sectionData[name], tr, tableOffset, field)
			if err != nil {
				return nil, summary, err
			}
			tableOffset += seenTables
			if changed {
				sectionData[name] = out
				edited[name] = out
				summary.RowsAppended += appended
				summary.RowsDeleted += deleted
				matched = true
				break
			}
		}
		if !matched {
			return nil, summary, &docir.FormEditError{Kind: docir.FormEditErrNotFound, Field: field, Msg: "target table not found"}
		}
	}

	// 4. Images
	if len(plan.Images) > 0 {
		if len(contentHPFData) == 0 {
			return nil, summary, fmt.Errorf("hwpx: missing Contents/content.hpf for image insertion")
		}
		nextImgNum := nextUnusedImageNumber(names)
		hpfStr := string(contentHPFData)
		for i, im := range plan.Images {
			ext := strings.ToLower(strings.TrimSpace(im.Format))
			if ext == "jpeg" {
				ext = "jpg"
			}
			binID := fmt.Sprintf("image%d", nextImgNum)
			nextImgNum++
			href := fmt.Sprintf("BinData/%s.%s", binID, ext)
			wMM, hMM := im.WidthMM, im.HeightMM
			if wMM <= 0 {
				wMM = 20
			}
			if hMM <= 0 {
				hMM = 20
			}
			w := uint32(math.Round(wMM * 7200.0 / 25.4))
			h := uint32(math.Round(hMM * 7200.0 / 25.4))

			matched := false
			for _, name := range sectionNames {
				out, changed, err := insertImageInSection(sectionData[name], im.Marker, binID, 5000+nextImgNum, w, h)
				if err != nil {
					return nil, summary, fmt.Errorf("hwpx: %s: %w", name, err)
				}
				if changed {
					sectionData[name] = out
					edited[name] = out
					matched = true
					break
				}
			}
			if !matched {
				return nil, summary, &docir.FormEditError{Kind: docir.FormEditErrNotFound, Field: fmt.Sprintf("images[%d]", i), Msg: fmt.Sprintf("image marker %q not found", im.Marker)}
			}
			addedEntries[href] = im.Data
			names[href] = true
			manifestItem := fmt.Sprintf(`    <opf:item id="%s" href="%s" media-type="%s" isEmbeded="1"/>`+"\n", binID, href, imageMediaType(ext))
			hpfStr = insertManifestItem(hpfStr, manifestItem)
			summary.ImagesInserted++
		}
		edited["Contents/content.hpf"] = []byte(hpfStr)
	}

	// 5. Literal text replacements
	if len(plan.Replacements) > 0 {
		editor, err := docir.NewTextEditor(plan.Replacements)
		if err != nil {
			return nil, summary, err
		}
		for _, name := range sectionNames {
			out, changed, err := replaceSection(sectionData[name], editor)
			if err != nil {
				return nil, summary, fmt.Errorf("hwpx: %s: %w", name, err)
			}
			if changed {
				sectionData[name] = out
				edited[name] = out
			}
		}
		counts, err := editor.Result()
		if err != nil {
			return nil, summary, err
		}
		for _, c := range counts {
			summary.Replacements += c
		}
	}

	out, err := copyFormEditedPackage(zr, edited, addedEntries)
	if err != nil {
		return nil, summary, err
	}
	if err := ValidateStructure(out); err != nil {
		return nil, summary, err
	}
	return out, summary, nil
}

func copyFormEditedPackage(zr *zip.Reader, edited, added map[string][]byte) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, file := range zr.File {
		if data, ok := edited[file.Name]; ok {
			if err := docir.AddZipEntry(zw, file.Name, file.Method, data); err != nil {
				return nil, err
			}
			continue
		}
		if strings.HasPrefix(file.Name, "Preview/") {
			continue
		}
		if err := zw.Copy(file); err != nil {
			return nil, err
		}
	}
	addNames := make([]string, 0, len(added))
	for name := range added {
		addNames = append(addNames, name)
	}
	sort.Strings(addNames)
	for _, name := range addNames {
		if err := docir.AddZipEntry(zw, name, zip.Deflate, added[name]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func nextUnusedImageNumber(names map[string]bool) int {
	best := 0
	for name := range names {
		if !strings.HasPrefix(name, "BinData/image") {
			continue
		}
		rest := strings.TrimPrefix(name, "BinData/image")
		if dot := strings.IndexByte(rest, '.'); dot >= 0 {
			rest = rest[:dot]
		}
		if n, err := strconv.Atoi(rest); err == nil && n > best {
			best = n
		}
	}
	return best + 1
}

func insertManifestItem(hpfXML, item string) string {
	for _, closeTag := range []string{"</opf:manifest>", "</manifest>"} {
		if idx := strings.LastIndex(hpfXML, closeTag); idx >= 0 {
			return hpfXML[:idx] + item + hpfXML[idx:]
		}
	}
	return hpfXML
}

func applyPatches(data []byte, patches []xmlPatch) ([]byte, error) {
	if len(patches) == 0 {
		return data, nil
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].start < patches[j].start })
	var out bytes.Buffer
	last := 0
	for _, p := range patches {
		if p.start < last {
			return nil, fmt.Errorf("hwpx: overlapping XML edits")
		}
		out.Write(data[last:p.start])
		out.WriteString(p.text)
		last = p.end
	}
	out.Write(data[last:])
	return out.Bytes(), nil
}

func toggleCheckboxInSection(data []byte, label string, checked bool) ([]byte, bool, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var patches []xmlPatch
	var stack []editParagraph
	depth := 0
	matched := false

	for {
		start := int(dec.InputOffset())
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		end := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "p" {
				stack = append(stack, editParagraph{depth: depth})
			} else if len(stack) > 0 {
				p := &stack[len(stack)-1]
				if depth == p.depth+1 && isLayoutCache(t.Name) {
					p.cacheStart = start
				} else if t.Name.Local == "t" {
					p.textDepth = depth
				}
			}
		case xml.EndElement:
			if len(stack) > 0 {
				p := &stack[len(stack)-1]
				if depth == p.textDepth {
					p.textDepth = 0
				}
				if depth == p.depth+1 && isLayoutCache(t.Name) {
					p.caches = append(p.caches, xmlPatch{start: p.cacheStart, end: end})
				}
				if p.depth == depth {
					if !matched && len(p.spans) > 0 {
						for _, sp := range p.spans {
							if updated, ok := docir.ToggleCheckboxInText(sp.text, label, checked); ok {
								patches = append(patches, xmlPatch{sp.start, sp.end, docir.EscapeXML(updated)})
								p.changed = true
								matched = true
								break
							}
						}
					}
					if p.changed {
						patches = append(patches, p.caches...)
					}
					stack = stack[:len(stack)-1]
				}
			}
			depth--
		case xml.CharData:
			if len(stack) > 0 {
				p := &stack[len(stack)-1]
				if p.textDepth == depth && end > start {
					p.spans = append(p.spans, textSpan{start, end, string(t)})
				}
			}
		}
	}
	if !matched {
		return data, false, nil
	}
	out, err := applyPatches(data, patches)
	return out, true, err
}

type editCellSpan struct {
	start, end   int
	row, col     int
	rowSpan      int
	colSpan      int
	text         string
	firstTStart  int
	firstTEnd    int
	firstTTag    string
	hasFirstT    bool
	cachePatches []xmlPatch
	extraTSpans  []xmlPatch
}

type editRowSpan struct {
	start, end int
	cells      []editCellSpan
}

type editTableSpan struct {
	start, end     int
	openTagEnd     int
	rowCnt         int
	szStart, szEnd int
	height         int
	rows           []editRowSpan
}

func parseTablesFromSection(data []byte) ([]editTableSpan, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var tables []editTableSpan
	var tblStack []editTableSpan
	var activeRow *editRowSpan
	var activeCell *editCellSpan
	depth := 0
	tblDepth := 0
	rowDepth := 0
	cellDepth := 0
	inTextDepth := 0
	cacheStart := 0
	cacheDepth := 0
	var cellText strings.Builder
	curTStart, curTTag := 0, ""
	curFirstT := false

	for {
		start := int(dec.InputOffset())
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		end := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tbl":
				rowCnt, _ := strconv.Atoi(xmlAttr(t, "rowCnt"))
				tblStack = append(tblStack, editTableSpan{start: start, openTagEnd: end, rowCnt: rowCnt})
				if len(tblStack) == 1 {
					tblDepth = depth
				}
			case "sz":
				if len(tblStack) == 1 && depth == tblDepth+1 {
					h, _ := strconv.Atoi(xmlAttr(t, "height"))
					tblStack[0].szStart = start
					tblStack[0].szEnd = end
					tblStack[0].height = h
				}
			case "tr":
				if len(tblStack) == 1 && depth == tblDepth+1 {
					activeRow = &editRowSpan{start: start}
					rowDepth = depth
				}
			case "tc":
				if len(tblStack) == 1 && activeRow != nil && depth == rowDepth+1 {
					activeCell = &editCellSpan{start: start, rowSpan: 1, colSpan: 1}
					cellDepth = depth
					cellText.Reset()
				}
			case "cellAddr":
				if activeCell != nil && depth == cellDepth+1 {
					activeCell.col, _ = strconv.Atoi(xmlAttr(t, "colAddr"))
					activeCell.row, _ = strconv.Atoi(xmlAttr(t, "rowAddr"))
				}
			case "cellSpan":
				if activeCell != nil && depth == cellDepth+1 {
					if cs, err := strconv.Atoi(xmlAttr(t, "colSpan")); err == nil && cs >= 1 {
						activeCell.colSpan = cs
					}
					if rs, err := strconv.Atoi(xmlAttr(t, "rowSpan")); err == nil && rs >= 1 {
						activeCell.rowSpan = rs
					}
				}
			case "linesegarray", "lineSegArray":
				if activeCell != nil && cacheDepth == 0 {
					cacheStart = start
					cacheDepth = depth
				}
			case "t":
				if activeCell != nil && inTextDepth == 0 {
					inTextDepth = depth
					curTStart = start
					curTTag = rawElementTag(data[start:end], t.Name.Local)
					curFirstT = !activeCell.hasFirstT
				}
			}
		case xml.EndElement:
			if activeCell != nil {
				if inTextDepth == depth && t.Name.Local == "t" {
					if curFirstT {
						activeCell.firstTStart = curTStart
						activeCell.firstTEnd = end
						activeCell.firstTTag = curTTag
						activeCell.hasFirstT = true
					} else {
						activeCell.extraTSpans = append(activeCell.extraTSpans, xmlPatch{
							start: curTStart,
							end:   end,
							text:  "<" + curTTag + "/>",
						})
					}
					inTextDepth = 0
				}
				if cacheDepth == depth && (t.Name.Local == "linesegarray" || t.Name.Local == "lineSegArray") {
					activeCell.cachePatches = append(activeCell.cachePatches, xmlPatch{start: cacheStart, end: end})
					cacheDepth = 0
				}
				if cellDepth == depth && t.Name.Local == "tc" {
					activeCell.end = end
					activeCell.text = cellText.String()
					activeRow.cells = append(activeRow.cells, *activeCell)
					activeCell = nil
					cellDepth = 0
				}
			}
			if activeRow != nil && rowDepth == depth && t.Name.Local == "tr" {
				activeRow.end = end
				tblStack[0].rows = append(tblStack[0].rows, *activeRow)
				activeRow = nil
				rowDepth = 0
			}
			if len(tblStack) > 0 && t.Name.Local == "tbl" {
				if len(tblStack) == 1 {
					tblStack[0].end = end
					tables = append(tables, tblStack[0])
					tblDepth = 0
				}
				tblStack = tblStack[:len(tblStack)-1]
			}
			depth--
		case xml.CharData:
			if activeCell != nil && inTextDepth == depth {
				cellText.Write(t)
			}
		}
	}
	return tables, nil
}

func rawElementTag(openBytes []byte, fallback string) string {
	s := string(openBytes)
	i := strings.IndexByte(s, '<')
	if i < 0 {
		return fallback
	}
	s = s[i+1:]
	for j := 0; j < len(s); j++ {
		c := s[j]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' || c == '>' {
			if j > 0 {
				return s[:j]
			}
			break
		}
	}
	return fallback
}

func fillLabelCellInSection(data []byte, label, value, dir string, wantOcc int, seen *int) ([]byte, bool, error) {
	tables, err := parseTablesFromSection(data)
	if err != nil {
		return nil, false, err
	}
	wantLabel := strings.TrimSpace(label)
	for _, tbl := range tables {
		var all []editCellSpan
		for _, r := range tbl.rows {
			all = append(all, r.cells...)
		}
		for _, c := range all {
			if strings.TrimSpace(c.text) != wantLabel {
				continue
			}
			*seen++
			if *seen != wantOcc {
				continue
			}
			targetRow, targetCol := c.row, c.col+c.colSpan
			if dir == "below" {
				targetRow, targetCol = c.row+c.rowSpan, c.col
			}
			for _, tc := range all {
				if tc.row == targetRow && tc.col == targetCol {
					if !tc.hasFirstT {
						return data, false, fmt.Errorf("hwpx: target cell at (%d,%d) has no text element", targetRow, targetCol)
					}
					var patches []xmlPatch
					tElem := fmt.Sprintf("<%s>%s</%s>", tc.firstTTag, docir.EscapeXML(value), tc.firstTTag)
					patches = append(patches, xmlPatch{start: tc.firstTStart, end: tc.firstTEnd, text: tElem})
					patches = append(patches, tc.extraTSpans...)
					patches = append(patches, tc.cachePatches...)
					out, err := applyPatches(data, patches)
					return out, true, err
				}
			}
			return data, false, nil
		}
	}
	return data, false, nil
}

func editTableRowsInSection(data []byte, tr docir.TableRowEdit, tableOffset int, field string) ([]byte, bool, int, int, int, error) {
	tables, err := parseTablesFromSection(data)
	if err != nil {
		return nil, false, 0, 0, 0, err
	}
	targetIdx := -1
	if needle := strings.TrimSpace(tr.MatchHeader); needle != "" {
		for ti, tbl := range tables {
			if len(tbl.rows) == 0 {
				continue
			}
			for _, c := range tbl.rows[0].cells {
				if strings.Contains(c.text, needle) {
					targetIdx = ti
					break
				}
			}
			if targetIdx >= 0 {
				break
			}
		}
	} else {
		rel := tr.TableIndex - tableOffset
		if rel >= 0 && rel < len(tables) {
			targetIdx = rel
		}
	}
	if targetIdx < 0 {
		return data, false, 0, 0, len(tables), nil
	}
	tbl := tables[targetIdx]

	// Delete rows first with vertical-span safety check.
	delSet := make(map[int]bool, len(tr.DeleteRows))
	for _, r := range tr.DeleteRows {
		if r >= len(tbl.rows) {
			return nil, false, 0, 0, len(tables), &docir.FormEditError{Kind: docir.FormEditErrNotFound, Field: field + ".delete_rows", Msg: fmt.Sprintf("row %d out of range (table has %d rows)", r, len(tbl.rows))}
		}
		delSet[r] = true
	}
	if len(delSet) > 0 {
		if len(delSet) >= len(tbl.rows) {
			return nil, false, 0, 0, len(tables), &docir.FormEditError{Kind: docir.FormEditErrUnsafeRowDelete, Field: field + ".delete_rows", Msg: "cannot delete all rows from table"}
		}
		for _, r := range tbl.rows {
			for _, c := range r.cells {
				if c.rowSpan > 1 {
					for rr := c.row; rr < c.row+c.rowSpan; rr++ {
						if delSet[rr] {
							return nil, false, 0, 0, len(tables), &docir.FormEditError{Kind: docir.FormEditErrUnsafeRowDelete, Field: field + ".delete_rows", Msg: fmt.Sprintf("row %d participates in a vertical merge (rowSpan=%d)", rr, c.rowSpan)}
						}
					}
				}
			}
		}
	}

	var patches []xmlPatch
	deletedRows := make([]int, 0, len(delSet))
	for r := range delSet {
		deletedRows = append(deletedRows, r)
	}
	sort.Ints(deletedRows)

	for ri, r := range tbl.rows {
		if delSet[ri] {
			patches = append(patches, xmlPatch{start: r.start, end: r.end, text: ""})
			continue
		}
		shift := 0
		for _, dr := range deletedRows {
			if dr < ri {
				shift++
			}
		}
		if shift > 0 {
			updatedRow := replaceRowAddr(string(data[r.start:r.end]), ri-shift)
			patches = append(patches, xmlPatch{start: r.start, end: r.end, text: updatedRow})
		}
	}

	newRowCount := len(tbl.rows) - len(deletedRows)
	appended := 0
	if len(tr.AppendRows) > 0 && len(tbl.rows) > 0 {
		lastRow := tbl.rows[len(tbl.rows)-1]
		lastRowXML := string(data[lastRow.start:lastRow.end])
		var appendedXML strings.Builder
		for _, vals := range tr.AppendRows {
			rowXML := cloneRowWithValues(lastRowXML, newRowCount, vals)
			appendedXML.WriteString(rowXML)
			newRowCount++
			appended++
		}
		patches = append(patches, xmlPatch{start: lastRow.end, end: lastRow.end, text: appendedXML.String()})
	}

	openTag := string(data[tbl.start:tbl.openTagEnd])
	updatedOpen := setXMLAttrValue(openTag, "rowCnt", strconv.Itoa(newRowCount))
	if updatedOpen != openTag {
		patches = append(patches, xmlPatch{start: tbl.start, end: tbl.openTagEnd, text: updatedOpen})
	}
	if tbl.szEnd > tbl.szStart && len(tbl.rows) > 0 {
		avgH := tbl.height / len(tbl.rows)
		if avgH <= 0 {
			avgH = defaultRowHeight
		}
		newH := tbl.height + (newRowCount-len(tbl.rows))*avgH
		if newH < avgH {
			newH = avgH
		}
		szTag := string(data[tbl.szStart:tbl.szEnd])
		updatedSz := setXMLAttrValue(szTag, "height", strconv.Itoa(newH))
		if updatedSz != szTag {
			patches = append(patches, xmlPatch{start: tbl.szStart, end: tbl.szEnd, text: updatedSz})
		}
	}

	out, err := applyPatches(data, patches)
	return out, true, appended, len(deletedRows), len(tables), err
}

func setXMLAttrValue(tag, attr, value string) string {
	key := ` ` + attr + `="`
	i := strings.Index(tag, key)
	if i < 0 {
		return tag
	}
	v := i + len(key)
	j := strings.IndexByte(tag[v:], '"')
	if j < 0 {
		return tag
	}
	return tag[:v] + value + tag[v+j:]
}

func replaceRowAddr(rowXML string, newRow int) string {
	var out strings.Builder
	s := rowXML
	target := strconv.Itoa(newRow)
	for {
		i := strings.Index(s, ` rowAddr="`)
		if i < 0 {
			out.WriteString(s)
			return out.String()
		}
		v := i + len(` rowAddr="`)
		j := strings.IndexByte(s[v:], '"')
		if j < 0 {
			out.WriteString(s)
			return out.String()
		}
		out.WriteString(s[:v])
		out.WriteString(target)
		s = s[v+j:]
	}
}

func cloneRowWithValues(rowXML string, newRow int, vals []string) string {
	rowBytes := []byte(rowXML)
	dec := xml.NewDecoder(bytes.NewReader(rowBytes))
	var patches []xmlPatch
	cellIdx := -1
	inCell := false
	cellDepth := 0
	inTextDepth := 0
	cacheDepth := 0
	cacheStart := 0
	firstT := false
	curTStart := 0
	curTTag := ""
	depth := 0
	for {
		start := int(dec.InputOffset())
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		end := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tc":
				inCell = true
				cellDepth = depth
				cellIdx++
				firstT = true
			case "linesegarray", "lineSegArray":
				if inCell && cacheDepth == 0 {
					cacheDepth = depth
					cacheStart = start
				}
			case "t":
				if inCell && inTextDepth == 0 {
					inTextDepth = depth
					curTStart = start
					curTTag = rawElementTag(rowBytes[start:end], t.Name.Local)
				}
			}
		case xml.EndElement:
			if inCell {
				if inTextDepth == depth && t.Name.Local == "t" {
					if firstT {
						val := ""
						if cellIdx < len(vals) {
							val = vals[cellIdx]
						}
						patches = append(patches, xmlPatch{
							start: curTStart,
							end:   end,
							text:  fmt.Sprintf("<%s>%s</%s>", curTTag, docir.EscapeXML(val), curTTag),
						})
						firstT = false
					} else {
						patches = append(patches, xmlPatch{start: curTStart, end: end, text: "<" + curTTag + "/>"})
					}
					inTextDepth = 0
				}
				if cacheDepth == depth && (t.Name.Local == "linesegarray" || t.Name.Local == "lineSegArray") {
					patches = append(patches, xmlPatch{start: cacheStart, end: end, text: ""})
					cacheDepth = 0
				}
				if cellDepth == depth && t.Name.Local == "tc" {
					inCell = false
					cellDepth = 0
				}
			}
			depth--
		}
	}
	patched, err := applyPatches(rowBytes, patches)
	if err != nil {
		return replaceRowAddr(rowXML, newRow)
	}
	return replaceRowAddr(string(patched), newRow)
}

func insertImageInSection(data []byte, marker, binID string, picID int, w, h uint32) ([]byte, bool, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []editParagraph
	depth := 0
	runStart, runEnd := 0, 0
	runCharPr := "0"
	inRun := false
	inTextDepth := 0
	var runText strings.Builder
	var curSpans []textSpan
	matched := false
	var patches []xmlPatch

	for {
		start := int(dec.InputOffset())
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		end := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "p" {
				stack = append(stack, editParagraph{depth: depth})
			} else if len(stack) > 0 {
				p := &stack[len(stack)-1]
				if depth == p.depth+1 && isLayoutCache(t.Name) {
					p.cacheStart = start
				} else if depth == p.depth+1 && t.Name.Local == "run" {
					inRun = true
					runStart = start
					runCharPr = xmlAttr(t, "charPrIDRef")
					if runCharPr == "" {
						runCharPr = "0"
					}
					runText.Reset()
					curSpans = nil
				} else if inRun && t.Name.Local == "t" {
					inTextDepth = depth
				}
			}
		case xml.EndElement:
			if len(stack) > 0 {
				p := &stack[len(stack)-1]
				if inTextDepth == depth && t.Name.Local == "t" {
					inTextDepth = 0
				}
				if inRun && depth == p.depth+1 && t.Name.Local == "run" {
					runEnd = end
					if !matched && strings.Contains(runText.String(), marker) && len(curSpans) > 0 {
						before, after, _ := strings.Cut(runText.String(), marker)
						var picBuf strings.Builder
						if before != "" {
							fmt.Fprintf(&picBuf, `<hp:run charPrIDRef="%s"><hp:t>%s</hp:t></hp:run>`, docir.EscapeXML(runCharPr), docir.EscapeXML(before))
						}
						fmt.Fprintf(&picBuf, `<hp:run charPrIDRef="%s">`, docir.EscapeXML(runCharPr))
						writePicXML(&picBuf, binID, picID, w, h)
						picBuf.WriteString(`<hp:t/></hp:run>`)
						if after != "" {
							fmt.Fprintf(&picBuf, `<hp:run charPrIDRef="%s"><hp:t>%s</hp:t></hp:run>`, docir.EscapeXML(runCharPr), docir.EscapeXML(after))
						}
						patches = append(patches, xmlPatch{start: runStart, end: runEnd, text: picBuf.String()})
						p.changed = true
						matched = true
					}
					inRun = false
				}
				if depth == p.depth+1 && isLayoutCache(t.Name) {
					p.caches = append(p.caches, xmlPatch{start: p.cacheStart, end: end})
				}
				if p.depth == depth {
					if p.changed {
						patches = append(patches, p.caches...)
					}
					stack = stack[:len(stack)-1]
				}
			}
			depth--
		case xml.CharData:
			if inRun && inTextDepth == depth && end > start {
				runText.Write(t)
				curSpans = append(curSpans, textSpan{start, end, string(t)})
			}
		}
	}
	if !matched {
		return data, false, nil
	}
	out, err := applyPatches(data, patches)
	return out, true, err
}
