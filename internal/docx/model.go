package docx

// Paragraph is one block of text with optional heading level and list marker.
type Paragraph struct {
	// Text holds the rendered text of the run content.
	Text string
	// Heading is 0 for a body paragraph, 1..6 for a Word heading level.
	Heading int
	// List is true when the paragraph belongs to a numbered/bulleted list.
	List bool
	// Ordered is true when numbering.xml marks this list level as ordered.
	Ordered bool
	// Indent is the list nesting level (0 for top-level list items).
	Indent int
}

// Table is a rectangular grid of cell texts extracted from a Word table.
type Table struct {
	Rows [][]string
}

// ImageRef references an embedded image inside a Word drawing/picture.
type ImageRef struct {
	MediaPath string // e.g. "word/media/image1.png"
	Alt       string // docPr descr or name
	RelPath   string // populated by ConvertFile when extracted to _assets
}

// Note is a footnote or endnote entry.
type Note struct {
	ID   string
	Text string
}

// Comment is a review comment from word/comments.xml.
type Comment struct {
	Author string
	Text   string
}

// Block is one top-level document block: a paragraph, a table, or an image.
type Block struct {
	Para  *Paragraph
	Table *Table
	Image *ImageRef
}

// Document is a parsed docx file: its title, ordered blocks, and supporting parts.
type Document struct {
	// Title is the core.title value, empty if absent.
	Title     string
	Headers   []string
	Blocks    []Block
	Footnotes []Note
	Endnotes  []Note
	Comments  []Comment
	Footers   []string
}
