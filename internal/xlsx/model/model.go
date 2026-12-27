package model

// CellType classifies a cell's stored value so the parser can format it.
type CellType int

const (
	TypeString CellType = iota // shared string, inline string, or formula result string
	TypeNumber                 // numeric cell being formatted by its style
	TypeBool                   // boolean
	TypeError                  // formula error (e.g. #DIV/0!)
	TypeBlank                  // empty cell that still carries a value element
)

// Cell is one sheet cell value, plus the raw piece that lets the renderer
// decide how to display it (date vs. number vs. string).
type Cell struct {
	Col   int    // 0-based column
	Text  string // display text (already formatted)
	Type  CellType
	Style int // index into the workbook's cellXfs once styles are parsed
}

// Row is an ordered list of cells.
type Row []Cell

// MergeRange is a rectangular merged region (0-based, inclusive endpoints).
type MergeRange struct {
	R0, C0, R1, C1 int
}

// Image is a drawing/picture anchored on a sheet.
type Image struct {
	RID  string // relationship id inside the drawing (e.g. rId1)
	Path string // media file path inside the zip (e.g. xl/media/image1.png)
	Col  int    // anchor column (0-based, -1 when the anchor is absent)
	Row  int    // anchor row (0-based, -1 when the anchor is absent)
}

// Comment is a cell note/comment attached to a worksheet cell.
type Comment struct {
	Ref    string // e.g. "B2"
	Author string
	Text   string
}

// Chart is a chart's tabular data extracted from a worksheet drawing.
type Chart struct {
	Title string
	Rows  [][]string
}

// Sheet holds a name, its rows, merged ranges, anchored images, charts, and comments.
type Sheet struct {
	Name     string
	Rows     []Row
	Merges   []MergeRange
	Images   []Image
	Charts   []Chart
	Comments []Comment
}

// Workbook is a parsed xlsx document.
type Workbook struct {
	Sheets []Sheet
}
