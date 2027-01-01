package xls

import (
	"fmt"
	"strings"

	"narak/internal/docir"
	"narak/internal/xlsx/model"
)

// Open converts a legacy .xls workbook at path into the project's shared
// workbook model so callers can reuse the existing markdown rendering.
func Open(path string) (model.Workbook, error) {
	var wb model.Workbook
	f, err := OpenFile(path)
	if err != nil {
		return wb, fmt.Errorf(`open xls %s: %w`, path, err)
	}

	for _, sheet := range f.sheets {
		sh := model.Sheet{Name: sheet.name}
		var rowNumbers []int
		var readErr error
		extras := &sheetExtras{txoText: make(map[uint16]string)}
		f.readSheetRows(sheet, func(row Row) bool {
			if row.Error != nil {
				readErr = row.Error
				return false
			}
			rowNumbers = append(rowNumbers, row.Index)
			sh.Rows = append(sh.Rows, rowCells(row.Cells))
			return true
		}, func(rec biffRecord) error {
			ranges, err := rec.parseMergedCells(sh.Merges)
			sh.Merges = ranges
			return err
		}, extras)
		if readErr != nil {
			return wb, fmt.Errorf("read sheet %s: %w", sheet.name, readErr)
		}
		if len(extras.links) > 0 {
			for i, rIdx := range rowNumbers {
				for ci := range sh.Rows[i] {
					col := sh.Rows[i][ci].Col
					for _, lk := range extras.links {
						if rIdx >= lk.r0 && rIdx <= lk.r1 && col >= lk.c0 && col <= lk.c1 {
							txt := strings.TrimSpace(sh.Rows[i][ci].Text)
							if txt == "" {
								sh.Rows[i][ci].Text = "[" + lk.url + "](" + docir.URLTarget(lk.url) + ")"
							} else if !strings.Contains(txt, "]("+docir.URLTarget(lk.url)+")") {
								sh.Rows[i][ci].Text = "[" + txt + "](" + docir.URLTarget(lk.url) + ")"
							}
							break
						}
					}
				}
			}
		}
		for _, n := range extras.notes {
			if txt := extras.txoText[n.objID]; txt != "" {
				sh.Comments = append(sh.Comments, model.Comment{
					Ref:    colRowRef(n.col, n.row),
					Author: n.author,
					Text:   txt,
				})
			}
		}
		if len(sh.Merges) > 0 {
			// Merged ranges use absolute row coordinates. Keep omitted rows
			// addressable when the sheet contains any merged cells.
			var last int
			for _, index := range rowNumbers {
				last = max(last, index)
			}
			for _, r := range sh.Merges {
				last = max(last, r.R1)
			}
			rows := make([]model.Row, last+1)
			for i, index := range rowNumbers {
				rows[index] = append(rows[index], sh.Rows[i]...)
			}
			sh.Rows = rows
		}
		wb.Sheets = append(wb.Sheets, sh)
	}

	return wb, nil
}

func rowCells(cells []Cell) model.Row {
	row := make(model.Row, 0, len(cells))
	for _, c := range cells {
		row = append(row, model.Cell{Col: c.Index, Text: cellText(c)})
	}
	return row
}

func cellText(c Cell) string {
	switch c.Type {
	case TypeError, TypeString:
		return c.Value.Text
	case TypeDate:
		return c.Value.Date.Format("2006-01-02")
	case TypeNumeric:
		return trimFloat(c.Value.Number)
	case TypeBoolean:
		if c.Value.Boolean {
			return "TRUE"
		}
		return "FALSE"
	case TypeBlank:
		return ""
	default:
		return ""
	}
}

// trimFloat renders an Excel number without unnecessary trailing zeroes.
func trimFloat(v float64) string {
	s := fmt.Sprintf(`%f`, v)
	s = strings.TrimRight(s, `0`)
	s = strings.TrimRight(s, `.`)
	if s == `-0` {
		return `0`
	}
	return s
}
