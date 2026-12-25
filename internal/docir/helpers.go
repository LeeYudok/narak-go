package docir

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"narak/internal/xlsx/model"
)

// DeterministicModTime is the fixed UTC timestamp used for zip entries so
// repeated encodes produce byte-for-byte identical archives.
var DeterministicModTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// EscapeXML returns s escaped for XML character data.
func EscapeXML(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// AddZipEntry writes a deterministic zip entry with DeterministicModTime.
func AddZipEntry(zw *zip.Writer, name string, method uint16, data []byte) error {
	hdr := &zip.FileHeader{
		Name:     name,
		Method:   method,
		Modified: DeterministicModTime,
	}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return fmt.Errorf("create zip entry %s: %w", name, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write zip entry %s: %w", name, err)
	}
	return nil
}

// SheetToTable converts a model.Sheet (with MergeRanges) into a docir.Table.
func SheetToTable(sh *model.Sheet) *Table {
	type pos struct{ r, c int }
	type span struct{ rs, cs int }
	starts := make(map[pos]span, len(sh.Merges))
	covered := make(map[pos]bool)
	for _, m := range sh.Merges {
		starts[pos{m.R0, m.C0}] = span{m.R1 - m.R0 + 1, m.C1 - m.C0 + 1}
		for r := m.R0; r <= m.R1; r++ {
			for c := m.C0; c <= m.C1; c++ {
				if r != m.R0 || c != m.C0 {
					covered[pos{r, c}] = true
				}
			}
		}
	}

	cols := 0
	for _, row := range sh.Rows {
		for _, cell := range row {
			if cell.Col+1 > cols {
				cols = cell.Col + 1
			}
		}
	}
	t := &Table{
		Rows: len(sh.Rows),
		Cols: cols,
	}
	for r, row := range sh.Rows {
		byCol := make(map[int]string, len(row))
		for _, cell := range row {
			byCol[cell.Col] = cell.Text
		}
		for c := 0; c < cols; c++ {
			p := pos{r, c}
			if covered[p] {
				continue
			}
			rs, cs := 1, 1
			if sp, ok := starts[p]; ok {
				rs, cs = sp.rs, sp.cs
			}
			t.Cells = append(t.Cells, Cell{
				Row:     r,
				Col:     c,
				RowSpan: rs,
				ColSpan: cs,
				Text:    byCol[c],
			})
		}
	}
	return t
}

// MarkdownOutPath returns the destination .md path for path and outDir,
// preserving the original extension in lower case (e.g. foo.HWP -> foo.hwp.md).
func MarkdownOutPath(path, outDir string) string {
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	name := base + ext + ".md"
	if outDir == "" {
		return filepath.Join(filepath.Dir(path), name)
	}
	return filepath.Join(outDir, name)
}
