package hwp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"narak/internal/xls/cfb"
	"narak/internal/xlsx/model"
)

var (
	ErrNotHWP       = errors.New("hwp: not an HWP 5.0 document")
	ErrEncrypted    = errors.New("hwp: document is password-encrypted; not supported")
	ErrDistribution = errors.New("hwp: cannot decrypt 배포용 (distribution) document")
)

// FileHeader is the 256-byte FileHeader stream (spec 표 3).
type FileHeader struct {
	Version        uint32 // 0xMMnnPPrr, e.g. 0x05000500 = 5.0.5.0
	Flags          uint32 // 속성 bits: 0 compressed, 1 encrypted, 2 distribution, ...
	LicenseFlags   uint32 // CCL / 공공누리 flags
	EncryptVersion uint32
	KOGLCountry    byte
}

func (h FileHeader) VersionString() string {
	v := h.Version
	return fmt.Sprintf("%d.%d.%d.%d", v>>24, v>>16&0xFF, v>>8&0xFF, v&0xFF)
}
func (h FileHeader) Compressed() bool   { return h.Flags&1 != 0 }
func (h FileHeader) Encrypted() bool    { return h.Flags&2 != 0 }
func (h FileHeader) Distribution() bool { return h.Flags&4 != 0 }
func (h FileHeader) HasScript() bool    { return h.Flags&8 != 0 }
func (h FileHeader) DRM() bool          { return h.Flags&16 != 0 }
func (h FileHeader) HasHistory() bool   { return h.Flags&64 != 0 }
func (h FileHeader) KOGL() bool         { return h.Flags&(1<<15) != 0 }

// Document is a parsed HWP 5.0 file: its header, the DocInfo record tree,
// one record tree per BodyText section, and optional BinData streams.
type Document struct {
	Header   FileHeader
	DocInfo  []*Record
	Sections [][]*Record
	BinData  map[string][]byte
	// Warnings names every part Open skipped while still returning the
	// document: an unreadable or empty BinData stream (a missing picture) or
	// a section stream whose name has no number. One short English line each.
	Warnings []string
}

const signature = "HWP Document File"

// ParseFileHeader decodes the FileHeader stream.
func ParseFileHeader(b []byte) (FileHeader, error) {
	if len(b) < 49 || string(b[:len(signature)]) != signature {
		return FileHeader{}, ErrNotHWP
	}
	return FileHeader{
		Version:        binary.LittleEndian.Uint32(b[32:]),
		Flags:          binary.LittleEndian.Uint32(b[36:]),
		LicenseFlags:   binary.LittleEndian.Uint32(b[40:]),
		EncryptVersion: binary.LittleEndian.Uint32(b[44:]),
		KOGLCountry:    b[48],
	}, nil
}

// OpenFile opens and parses the .hwp at path.
func OpenFile(path string) (*Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Open(f)
}

// Parse parses an in-memory .hwp.
func Parse(b []byte) (*Document, error) { return Open(bytes.NewReader(b)) }

// Open parses an HWP 5.0 compound file using the narak CFB (OLE2) reader.
// It reads the FileHeader, DocInfo and every BodyText/SectionN stream; for a
// 배포용 (distribution) document it decrypts ViewText/SectionN instead. For
// password-encrypted documents, or distribution documents it cannot decrypt,
// it returns the header together with ErrEncrypted or ErrDistribution, so
// callers can still inspect the flags.
func Open(ra io.ReaderAt) (*Document, error) {
	size, err := readerSize(ra)
	if err != nil {
		return nil, err
	}
	r, err := cfb.Open(ra, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotHWP, err)
	}
	root := r.Root

	readBytes := func(e *cfb.Entry) ([]byte, error) {
		if e == nil {
			return nil, errors.New("hwp: nil CFB entry")
		}
		s, err := e.Open()
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, s); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var header, docInfo []byte
	if e := root.Find("FileHeader"); e != nil {
		if header, err = readBytes(e); err != nil {
			return nil, fmt.Errorf("hwp: reading FileHeader: %w", err)
		}
	}
	if e := root.Find("DocInfo"); e != nil {
		if docInfo, err = readBytes(e); err != nil {
			return nil, fmt.Errorf("hwp: reading DocInfo: %w", err)
		}
	}
	// A 배포용 document keeps its sections encrypted in ViewText; BodyText
	// then holds only a stub. Read both and pick once the header is known.
	sections, sectionWarn, err := readSections(root.Find("BodyText"), readBytes)
	if err != nil {
		return nil, err
	}
	viewText, viewWarn, err := readSections(root.Find("ViewText"), readBytes)
	if err != nil {
		return nil, err
	}

	binData := map[string][]byte{}
	var binWarn []string
	if bd := root.Find("BinData"); bd != nil {
		for _, ch := range bd.Children {
			b, rerr := readBytes(ch)
			switch {
			case rerr != nil:
				binWarn = append(binWarn, fmt.Sprintf("hwp: BinData/%s: read: %v", ch.Name, rerr))
			case len(b) == 0:
				binWarn = append(binWarn, fmt.Sprintf("hwp: BinData/%s: empty stream", ch.Name))
			default:
				binData[ch.Name] = b
			}
		}
	}

	if header == nil {
		return nil, ErrNotHWP
	}
	doc := &Document{BinData: binData}
	if doc.Header, err = ParseFileHeader(header); err != nil {
		return nil, err
	}
	if doc.Header.Encrypted() {
		return doc, ErrEncrypted
	}
	if doc.Header.Distribution() {
		if len(viewText) == 0 {
			return doc, fmt.Errorf("%w: no ViewText sections", ErrDistribution)
		}
		for n, b := range viewText {
			if viewText[n], err = decryptViewText(b); err != nil {
				return doc, fmt.Errorf("hwp: ViewText/Section%d: %w", n, err)
			}
		}
		sections, sectionWarn = viewText, viewWarn
	}
	doc.Warnings = append(sectionWarn, binWarn...)
	if docInfo != nil {
		if doc.DocInfo, err = doc.readStream("DocInfo", docInfo); err != nil {
			return nil, err
		}
	}
	idx := make([]int, 0, len(sections))
	for n := range sections {
		idx = append(idx, n)
	}
	sort.Ints(idx)
	for _, n := range idx {
		recs, err := doc.readStream("BodyText/Section"+strconv.Itoa(n), sections[n])
		if err != nil {
			return nil, err
		}
		doc.Sections = append(doc.Sections, recs)
	}
	return doc, nil
}

// ToSheets converts every table in the document's sections into Sheet values
// suitable for the markdown renderer. Each section#tableN becomes its own
// Sheet so merged cells and multiple tables per section stay separable.
func (d *Document) ToSheets() ([]model.Sheet, error) {
	var sheets []model.Sheet
	marks := paragraphMarks(d)
	for si, section := range d.Sections {
		paras, err := Paragraphs(section)
		if err != nil {
			return nil, fmt.Errorf("hwp: section %d paragraphs: %w", si, err)
		}
		tables := Tables(paras)
		for ti, t := range tables {
			name := fmt.Sprintf("section%d#table%d", si, ti+1)
			grid, merges := tableToGrid(t, marks)
			sheets = append(sheets, sheetFromGrid(name, grid, merges))
		}
	}
	if len(sheets) == 0 {
		return nil, errors.New("hwp: no table found")
	}
	return sheets, nil
}

// tableToGrid places a HWP table's cells into a dense grid. Merged cells keep
// their text only at the top-left origin; the spanning region stays empty.
// Cells whose rowSpan or colSpan is greater than one additionally produce a
// MergeRange so the shared renderer can span them instead of leaving pipes.
func tableToGrid(t *Table, marks paraMarks) ([][]string, []model.MergeRange) {
	rows, cols := int(t.Rows), int(t.Cols)
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	grid := make([][]string, rows)
	for r := 0; r < rows; r++ {
		grid[r] = make([]string, cols)
	}
	var merges []model.MergeRange
	for _, c := range t.Cells {
		r, col := int(c.Row), int(c.Col)
		if r >= 0 && r < rows && col >= 0 && col < cols && grid[r][col] == `` {
			grid[r][col] = marks.cellText(c)
		}
		if c.RowSpan > 1 || c.ColSpan > 1 {
			r1, c1 := r+int(c.RowSpan)-1, col+int(c.ColSpan)-1
			if r1 >= rows {
				r1 = rows - 1
			}
			if c1 >= cols {
				c1 = cols - 1
			}
			if r1 >= r && c1 >= col {
				merges = append(merges, model.MergeRange{R0: r, C0: col, R1: r1, C1: c1})
			}
		}
	}
	return grid, merges
}

// cellText concatenates the non-empty paragraph texts of a cell as they read
// on the page.
func (m paraMarks) cellText(c *Cell) string {
	var parts []string
	for _, p := range c.Paragraphs {
		mark := m[p.Record]
		for _, line := range strings.Split(inlineText(p), "\n") {
			if line = docText(line); line == "" {
				continue
			}
			if mark != "" {
				line, mark = mark+" "+line, ""
			}
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, "\n")
}

func sheetFromGrid(name string, grid [][]string, merges []model.MergeRange) model.Sheet {
	sh := model.Sheet{Name: name, Merges: merges}
	for _, gcol := range grid {
		row := make(model.Row, 0, len(gcol))
		for col, tv := range gcol {
			if tv == `` {
				continue
			}
			row = append(row, model.Cell{Col: col, Text: tv})
		}
		// 병합 범위는 원래 행 번호를 쓴다. 빈 행을 빼면 병합이 다른 행의 글을 덮는다.
		if len(row) > 0 || len(merges) > 0 {
			sh.Rows = append(sh.Rows, row)
		}
	}
	if len(sh.Rows) == 0 {
		sh.Rows = append(sh.Rows, model.Row{})
	}
	return sh
}

// readSections reads the SectionN streams of a BodyText or ViewText storage,
// keyed by N. A nil storage yields an empty map. A Section stream whose name
// carries no number cannot be placed in order; it is skipped and named in the
// returned warnings.
func readSections(storage *cfb.Entry, readBytes func(*cfb.Entry) ([]byte, error)) (map[int][]byte, []string, error) {
	sections := map[int][]byte{}
	var warnings []string
	if storage == nil {
		return sections, warnings, nil
	}
	for _, ch := range storage.Children {
		if !strings.HasPrefix(ch.Name, "Section") {
			continue
		}
		n, perr := strconv.Atoi(strings.TrimPrefix(ch.Name, "Section"))
		if perr != nil {
			warnings = append(warnings, fmt.Sprintf("hwp: %s/%s: section name has no number, skipped", storage.Name, ch.Name))
			continue
		}
		b, err := readBytes(ch)
		if err != nil {
			return nil, warnings, fmt.Errorf("hwp: reading %s/%s: %w", storage.Name, ch.Name, err)
		}
		if b != nil {
			sections[n] = b
		}
	}
	return sections, warnings, nil
}

func (d *Document) readStream(name string, b []byte) ([]*Record, error) {
	if d.Header.Compressed() {
		// Streams are raw DEFLATE (no zlib header), as every producer seen so far writes them.
		var err error
		if b, err = inflateLimited(b, name, MaxEntryDecompressedBytes); err != nil {
			return nil, fmt.Errorf("hwp: inflating %s: %w", name, err)
		}
	}
	recs, err := ReadRecords(b)
	if err != nil {
		return nil, fmt.Errorf("hwp: %s: %w", name, err)
	}
	return recs, nil
}

func readerSize(ra io.ReaderAt) (int64, error) {
	if s, ok := ra.(interface{ Size() int64 }); ok {
		return s.Size(), nil
	}
	seeker, ok := ra.(io.Seeker)
	if !ok {
		return 0, errors.New("hwp: reader must implement Size() int64 or io.Seeker")
	}
	size, err := seeker.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	return size, nil
}
