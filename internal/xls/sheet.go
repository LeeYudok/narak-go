package xls

import (
	"encoding/binary"
	"errors"
	"io"
	"iter"
)

// ReadRows streams the rows of the sheet named sheetName in order. Rows
// are produced synchronously as the returned sequence is iterated.
func (f *File) ReadRows(sheetName string) iter.Seq[Row] {
	return func(yield func(Row) bool) {
		sheet, ok := f.sheetByName(sheetName)
		if !ok {
			return
		}
		f.readSheetRows(sheet, yield, func(biffRecord) error { return nil }, nil)
	}
}

func (f *File) sheetByName(name string) (Sheet, bool) {
	for _, sheet := range f.sheets {
		if sheet.name == name {
			return sheet, true
		}
	}
	return Sheet{}, false
}

func (f *File) readSheetRows(sheet Sheet, yield func(Row) bool, merge func(biffRecord) error, extras *sheetExtras) {
	stream := f.stream
	if _, err := stream.Seek(int64(sheet.offset), io.SeekStart); err != nil {
		yield(Row{Error: err})
		return
	}

	rr := &recordReader{r: stream}

	cur := Row{Index: -1}

	// ROW records for a block of rows arrive together, ahead of the cell
	// records for that block, so a span may need to wait until its row
	// is actually started by a cell.
	pendingSpans := make(map[int][2]uint16)

	type pendingFormulaString struct {
		row int
		col int
	}
	var formulaString *pendingFormulaString

	rowWidth := 0
	stopped := false
	flush := func() {
		if cur.Index >= 0 {
			if len(cur.Cells) > rowWidth {
				rowWidth = len(cur.Cells)
			}
			if !stopped && !yield(cur) {
				stopped = true
			}
		}
		cur = Row{Index: -1}
	}

	fail := func(err error) {
		flush()
		if !stopped {
			yield(Row{Error: err})
		}
	}

	ensureRow := func(rw int) {
		if cur.Index != rw {
			flush()
			cur.Index = rw
			if rowWidth > 0 {
				cur.Cells = make([]Cell, 0, rowWidth)
			}

			if span, ok := pendingSpans[rw]; ok {
				cur.FirstCol, cur.LastCol = span[0], span[1]
				delete(pendingSpans, rw)
			}
		}
	}

	add := func(rw int, c Cell) {
		ensureRow(rw)
		cur.Cells = append(cur.Cells, c)
	}

	for {
		if stopped {
			return
		}

		rec, err := rr.next()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				fail(err)
			} else {
				flush()
			}
			return
		}

		rec = f.normalize(rec)
		if rec.recType != recSTRING {
			formulaString = nil
		}

		switch rec.recType {
		case recEOF:
			flush()
			return

		case recRK:
			rw, col, ixfe, value, err := rec.parseRK()
			if err != nil {
				fail(err)
				continue
			}

			if f.isDateXFE(ixfe) {
				add(rw, addCellDate(col, f.excelDateTime(value)))
			} else {
				add(rw, addCellNumeric(col, value))
			}
		case recBLANK:
			rw, col, err := rec.parseBLANK()
			if err != nil {
				fail(err)
				continue
			}

			add(rw, addCellBlank(col))
		case recMULBLANK:
			rw, cols, err := rec.parseMULBLANK()
			if err != nil {
				fail(err)
				continue
			}

			for _, col := range cols {
				add(rw, addCellBlank(col))
			}
		case recMULRK:
			rw, cols, ixfes, values, err := rec.parseMULRK()
			if err != nil {
				fail(err)
				continue
			}

			for i := range cols {
				if f.isDateXFE(ixfes[i]) {
					add(rw, addCellDate(cols[i], f.excelDateTime(values[i])))
				} else {
					add(rw, addCellNumeric(cols[i], values[i]))
				}
			}
		case recNUMBER:
			rw, col, ixfe, value, err := rec.parseNUMBER()
			if err != nil {
				fail(err)
				continue
			}

			if f.isDateXFE(ixfe) {
				add(rw, addCellDate(col, f.excelDateTime(value)))
			} else {
				add(rw, addCellNumeric(col, value))
			}
		case recLABELSST:
			rw, col, value, err := rec.parseLABELSST(f.sst)
			if err != nil {
				fail(err)
				continue
			}

			add(rw, addCellString(col, value))
		case recLABEL:
			rw, col, value, err := rec.parseLABEL()
			if err != nil {
				fail(err)
				continue
			}
			if (f.codepage == 949 || f.codepage == 51949) && len(rec.data) >= 9 && rec.data[8]&0x1 == 0 {
				cch := int(binary.LittleEndian.Uint16(rec.data[6:8]))
				raw := rec.data[9:]
				if cch < len(raw) {
					raw = raw[:cch]
				}
				value = decodeLegacyString(raw, f.codepage)
			}

			add(rw, addCellString(col, value))
		case recRSTRING:
			rw, col, value, err := rec.parseRSTRING()
			if err != nil {
				fail(err)
				continue
			}
			if (f.codepage == 949 || f.codepage == 51949) && len(rec.data) >= 9 && rec.data[8]&0x1 == 0 {
				cch := int(binary.LittleEndian.Uint16(rec.data[6:8]))
				raw := rec.data[9:]
				if cch < len(raw) {
					raw = raw[:cch]
				}
				value = decodeLegacyString(raw, f.codepage)
			}

			add(rw, addCellString(col, value))
		case recBOOLERR:
			rw, col, value, isBoolean, err := rec.parseBOOLERR()
			if err != nil {
				fail(err)
				continue
			}

			if isBoolean {
				add(rw, addCellBoolean(col, value.Boolean))
			} else {
				add(rw, addCellError(col, value.Text))
			}
		case recFORMULA:
			rw, col, ixfe, value, kind, err := rec.parseFORMULA()
			if err != nil {
				fail(err)
				continue
			}

			switch kind {
			case formulaStringPending:
				formulaString = &pendingFormulaString{row: rw, col: col}
				continue
			case formulaNumeric:
				if f.isDateXFE(ixfe) {
					add(rw, addCellDate(col, f.excelDateTime(value.Number)))
				} else {
					add(rw, addCellNumeric(col, value.Number))
				}
			case formulaBoolean:
				add(rw, addCellBoolean(col, value.Boolean))
			case formulaErrorValue:
				add(rw, addCellError(col, value.Text))
			case formulaBlank:
				add(rw, addCellBlank(col))
			}
		case recSTRING:
			if formulaString != nil {
				rw, col := formulaString.row, formulaString.col

				value, err := rec.parseSTRING(rr)
				if err != nil {
					fail(err)
					formulaString = nil
					continue
				}

				add(rw, addCellString(col, value))
				formulaString = nil
			}
		case recMERGEDCELLS:
			if err := merge(rec); err != nil {
				fail(err)
				return
			}
		case recROW:
			rw, firstCol, lastCol, err := rec.parseROW()
			if err != nil {
				fail(err)
				continue
			}

			if cur.Index == rw {
				cur.FirstCol, cur.LastCol = firstCol, lastCol
			} else {
				pendingSpans[rw] = [2]uint16{firstCol, lastCol}
			}
		case recOBJ:
			if extras != nil {
				if id, ok := parseOBJID(rec.data); ok {
					extras.lastObjID = id
					extras.hasObjID = true
				}
			}
		case recTXO:
			if extras != nil && extras.hasObjID {
				if txt, ok := parseTXOText(rec.data, rr, f.codepage); ok {
					extras.txoText[extras.lastObjID] = txt
				}
			}
		case recNOTE:
			if extras != nil {
				if note, ok := parseNOTE(rec.data, f.codepage); ok {
					extras.notes = append(extras.notes, note)
				}
			}
		case recHLINK:
			if extras != nil {
				if lk, ok := parseHLINK(rec.data); ok {
					extras.links = append(extras.links, lk)
				}
			}
		default:
			continue
		}

	}
}
