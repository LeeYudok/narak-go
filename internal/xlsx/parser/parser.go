package parser

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/xls"
	"narak/internal/xlsx/model"
	"sort"
	"strings"
)

// ErrMissingWorksheet reports an XLSX archive without a worksheet part.
var ErrMissingWorksheet = errors.New("xlsx: no worksheet part")

func Open(path string) (model.Workbook, error) {
	if isXLS(path) {
		return xls.Open(path)
	}
	var wb model.Workbook
	zr, err := zip.OpenReader(path)
	if err != nil {
		return wb, fmt.Errorf(`open zip %s: %w`, path, err)
	}
	defer zr.Close()
	if err := docir.CheckZipLimits(&zr.Reader); err != nil {
		return wb, fmt.Errorf(`open zip %s: %w`, path, err)
	}
	ss := parseStyles(zr)
	sst := sharedStrings(zr)
	ordered := workbookSheets(zr)
	seen := make(map[string]bool, len(ordered))
	byPath := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		byPath[zf.Name] = zf
	}
	appendSheet := func(entryPath, name string) error {
		zf := byPath[entryPath]
		if zf == nil {
			return nil
		}
		sh, err := parseSheet(zf, sst, name, &ss)
		if err != nil {
			return fmt.Errorf(`sheet %s: %w`, zf.Name, err)
		}
		rels := parseRelsFull(zr, sheetRelsPath(zf.Name))
		applySheetHyperlinks(zf, &sh, rels)
		sh.Images = sheetDrawing(zr, zf.Name)
		sh.Charts = parseSheetCharts(zr, zf.Name)
		sh.Comments = parseSheetComments(zr, zf.Name, rels)
		wb.Sheets = append(wb.Sheets, sh)
		return nil
	}
	for _, item := range ordered {
		seen[item.path] = true
		if err := appendSheet(item.path, item.name); err != nil {
			return wb, err
		}
	}
	var extraPaths []string
	for _, zf := range zr.File {
		if isSheetEntry(zf.Name) && !seen[zf.Name] {
			extraPaths = append(extraPaths, zf.Name)
		}
	}
	sort.Strings(extraPaths)
	for _, ep := range extraPaths {
		if err := appendSheet(ep, ""); err != nil {
			return wb, err
		}
	}
	if len(wb.Sheets) == 0 {
		return wb, ErrMissingWorksheet
	}
	return wb, nil
}

type sheetDecl struct {
	path string
	name string
}

// workbookSheets returns worksheet entries in the exact order declared in
// xl/workbook.xml.
func workbookSheets(zr *zip.ReadCloser) []sheetDecl {
	var out []sheetDecl
	rels := relTargets(zr, `xl/_rels/workbook.xml.rels`)

	wb, ok := findEntry(zr, `xl/workbook.xml`)
	if !ok {
		return out
	}
	rc, err := wb.Open()
	if err != nil {
		return out
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != `sheet` {
			continue
		}
		var name, rid string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case `name`:
				name = a.Value
			case `id`:
				rid = a.Value
			}
		}
		if name == `` || rid == `` {
			continue
		}
		target := strings.TrimPrefix(rels[rid], `/`)
		if target != `` {
			if !strings.HasPrefix(target, `xl/`) {
				target = `xl/` + strings.TrimPrefix(target, `xl/`)
			}
			out = append(out, sheetDecl{path: target, name: name})
		}
	}
	return out
}

// relTargets reads an OPC relationships file and returns Id -> Target.
func relTargets(zr *zip.ReadCloser, path string) map[string]string {
	out := map[string]string{}
	zf, ok := findEntry(zr, path)
	if !ok {
		return out
	}
	rc, err := zf.Open()
	if err != nil {
		return out
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != `Relationship` {
			continue
		}
		var id, target string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case `Id`:
				id = a.Value
			case `Target`:
				target = a.Value
			}
		}
		if id != `` {
			out[id] = target
		}
	}
	return out
}

func isSheetEntry(name string) bool {
	return strings.HasPrefix(name, `xl/worksheets/`) &&
		strings.HasSuffix(name, `.xml`) &&
		!strings.HasSuffix(name, `.rels`)
}

func sharedStrings(zr *zip.ReadCloser) []string {
	var sst []string
	zf, ok := findEntry(zr, `xl/sharedStrings.xml`)
	if !ok {
		return sst
	}
	rc, err := zf.Open()
	if err != nil {
		return sst
	}
	defer rc.Close()
	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if t, ok := tok.(xml.StartElement); ok {
			if t.Name.Local == `si` {
				sst = append(sst, siText(dec))
			}
		}
	}
	return sst
}

func findEntry(zr *zip.ReadCloser, name string) (*zip.File, bool) {
	for _, zf := range zr.File {
		if zf.Name == name {
			return zf, true
		}
	}
	return nil, false
}

func siText(dec *xml.Decoder) string {
	var b strings.Builder
	inT := false
	inRPh := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return b.String()
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case `rPh`:
				inRPh++
			case `t`:
				if inRPh == 0 {
					inT = true
				}
			}
		case xml.CharData:
			if inT && inRPh == 0 {
				b.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case `rPh`:
				if inRPh > 0 {
					inRPh--
				}
			case `t`:
				inT = false
			case `si`:
				return b.String()
			}
		}
	}
}

// parseSheet reads one worksheet part, merging the shared-string table, the
// style sheet and the sheet's cell data into a model.Sheet.
func parseSheet(zf *zip.File, sst []string, name string, ss *styleSheet) (model.Sheet, error) {
	var sh model.Sheet
	sh.Name = name
	if sh.Name == `` {
		sh.Name = sheetName(zf.Name)
	}
	rc, err := zf.Open()
	if err != nil {
		return sh, fmt.Errorf(`open %s: %w`, zf.Name, err)
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	var cur model.Row
	var rowNumbers []int
	rowIndex, nextCol := -1, 0
	var curStyle int
	var curType model.CellType
	var sharedString bool
	cellCol := -1
	inV := false
	inF := false
	inlineStr := false
	var val strings.Builder
	var formula strings.Builder

	flushCell := func() {
		if cellCol < 0 {
			return
		}
		text := val.String()
		if sharedString {
			// shared-string index
			idx := atoi(text)
			if idx >= 0 && idx < len(sst) {
				text = sst[idx]
			}
		} else if curType == model.TypeNumber {
			text = ss.formatNumber(text, curStyle)
		}
		if text == `` && formula.Len() > 0 {
			text = `=` + strings.TrimSpace(formula.String())
		}
		cur = append(cur, model.Cell{Col: cellCol, Text: text, Type: curType, Style: curStyle})
		cellCol = -1
		curStyle = 0
		curType = model.TypeString
		val.Reset()
		formula.Reset()
	}
	flushRow := func() {
		if len(cur) > 0 {
			sh.Rows = append(sh.Rows, cur)
			rowNumbers = append(rowNumbers, max(rowIndex, 0))
			cur = nil
		}
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return sh, err
		}
		switch tc := tok.(type) {
		case xml.StartElement:
			switch tc.Name.Local {
			case `row`:
				// r 은 선택 속성이다. 없으면 앞 행의 다음 행이다.
				rowIndex++
				if n := atoi(getRef(tc)); n > 0 {
					rowIndex = n - 1
				}
				nextCol = 0
			case `c`:
				flushCell()
				cellCol = nextCol
				if col := cellToCol(getRef(tc)); col > 0 {
					cellCol = col - 1
				}
				nextCol = cellCol + 1
				curStyle = getStyleIndex(tc)
				curType = cellTypeOf(tc)
				cellType := getType(tc)
				sharedString = cellType == `s`
				if cellType == `inlineStr` {
					inlineStr = true
					val.Reset()
				}
			case `f`:
				inF = true
				formula.Reset()
			case `v`:
				inV = true
				val.Reset()
			case `t`:
				if inlineStr {
					inV = true // inlineStr <is><t>...
				}
			}
		case xml.CharData:
			if inV {
				val.Write(tc)
			} else if inF {
				formula.Write(tc)
			}
		case xml.EndElement:
			switch tc.Name.Local {
			case `f`:
				inF = false
			case `v`:
				inV = false
			case `t`:
				if inlineStr {
					inV = false
				}
			case `c`:
				flushCell()
				inlineStr = false
			case `row`:
				flushRow()
			}
		}
	}
	flushRow()

	// Merge ranges live in <mergeCells><mergeCell ref="A1:B2"/></mergeCells>,
	// which may appear before or after the rows.
	rc2, err2 := zf.Open()
	if err2 == nil {
		defer rc2.Close()
		dec2 := xml.NewDecoder(rc2)
		for {
			tok, err := dec2.Token()
			if err != nil {
				break
			}
			se, ok := tok.(xml.StartElement)
			if !ok || se.Name.Local != `mergeCell` {
				continue
			}
			for _, a := range se.Attr {
				if a.Name.Local != `ref` {
					continue
				}
				if r0, c0, r1, c1, ok := parseRefRange(a.Value); ok {
					sh.Merges = append(sh.Merges, model.MergeRange{R0: r0, C0: c0, R1: r1, C1: c1})
				}
			}
		}
	}
	placeRows(&sh, rowNumbers)
	return sh, nil
}

// maxPlacedCells 는 빈 행을 채운 시트가 가질 수 있는 칸 수의 상한이다(메모리 보호).
const maxPlacedCells = 1 << 22

// placeRows 는 생략된 빈 행을 채워 행 번호와 sh.Rows 의 순서를 맞춘다. 병합과
// 링크는 원래 행 번호를 쓴다. 채운 시트가 너무 크면 행을 붙여 두고, 자리가 맞지
// 않는 병합을 버린다.
func placeRows(sh *model.Sheet, rowNumbers []int) {
	last, cols := -1, 0
	for i, n := range rowNumbers {
		last = max(last, n)
		for _, c := range sh.Rows[i] {
			cols = max(cols, c.Col+1)
		}
	}
	if last+1 == len(sh.Rows) || cols == 0 {
		return
	}
	if last >= maxPlacedCells/cols {
		sh.Merges = nil
		return
	}
	rows := make([]model.Row, last+1)
	for i, n := range rowNumbers {
		rows[n] = append(rows[n], sh.Rows[i]...)
	}
	sh.Rows = rows
}

// cellTypeOf maps a cell's t= attribute to a model.CellType. Cells without a
// t attribute are numbers or dates (decided by style) and default to TypeNumber.
func cellTypeOf(tc xml.StartElement) model.CellType {
	switch getType(tc) {
	case `s`, `inlineStr`, `str`:
		return model.TypeString
	case `b`:
		return model.TypeBool
	case `e`:
		return model.TypeError
	case `n`, ``:
		return model.TypeNumber
	default:
		return model.TypeString
	}
}

// getStyleIndex returns the cell's s= style index, or 0.
func getStyleIndex(tc xml.StartElement) int {
	for _, a := range tc.Attr {
		if a.Name.Local == `s` {
			if n := atoi(a.Value); n >= 0 {
				return n
			}
			return 0
		}
	}
	return 0
}

func getRef(tc xml.StartElement) string {
	for _, a := range tc.Attr {
		if a.Name.Local == `r` {
			return a.Value
		}
	}
	return ``
}

func getType(tc xml.StartElement) string {
	for _, a := range tc.Attr {
		if a.Name.Local == `t` {
			return a.Value
		}
	}
	return ``
}

// parseRefRange parses an A1-style range like "B2:D4" into 0-based,
// inclusive coordinates.
func parseRefRange(ref string) (r0, c0, r1, c1 int, ok bool) {
	parts := strings.Split(ref, `:`)
	if len(parts) != 2 {
		return 0, 0, 0, 0, false
	}
	var a, b [2]int
	if !cellToRC(parts[0], &a) || !cellToRC(parts[1], &b) {
		return 0, 0, 0, 0, false
	}
	r0, c0 = a[0], a[1]
	r1, c1 = b[0], b[1]
	if r1 < r0 {
		r0, r1 = r1, r0
	}
	if c1 < c0 {
		c0, c1 = c1, c0
	}
	return r0, c0, r1, c1, true
}

// cellToRC parses an A1-style reference into 0-based row/col.
func cellToRC(ref string, out *[2]int) bool {
	col := 0
	i := 0
	for ; i < len(ref); i++ {
		if ref[i] >= 'A' && ref[i] <= 'Z' {
			col = col*26 + int(ref[i]-'A'+1)
		} else {
			break
		}
	}
	if i == 0 || i >= len(ref) {
		return false
	}
	row := 0
	for ; i < len(ref); i++ {
		if ref[i] < '0' || ref[i] > '9' {
			return false
		}
		row = row*10 + int(ref[i]-'0')
	}
	if row < 1 {
		return false
	}
	*out = [2]int{row - 1, col - 1}
	return true
}

func sheetName(name string) string {
	i := strings.LastIndexByte(name, '/')
	rest := name
	if i >= 0 {
		rest = name[i+1:]
	}
	return strings.TrimSuffix(rest, `.xml`)
}

// cellToCol returns the 1-based column of an A1-style reference, or 0 when ref
// has no column letters.
func cellToCol(ref string) int {
	col := 0
	for _, r := range ref {
		if r >= 'A' && r <= 'Z' {
			col = col*26 + int(r-'A'+1)
		} else {
			break
		}
	}
	return col
}

func atoi(s string) int {
	if s == `` {
		return -1
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// isXLS reports whether path holds a legacy BIFF workbook. It reads the
// signature rather than the extension: a BIFF workbook is a CFB file and an
// OOXML workbook is a ZIP file, whatever the name says.
func isXLS(path string) bool {
	r, err := detect.ProbeFile(path)
	return err == nil && (r.Container == detect.CFB || r.Format == detect.FormatXLS && r.Container != detect.Zip)
}
