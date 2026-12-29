package markdown

import "fmt"

// MaxWorkbookTextBytes caps the cell text one workbook renders to Markdown.
// Every cell that refers to the same shared string repeats its text, so a
// file of a few hundred kilobytes could otherwise expand to gigabytes. Cells
// past the budget are left out and reported as a warning.
const MaxWorkbookTextBytes = 64 << 20

// textBudget charges the cell text of one workbook against
// MaxWorkbookTextBytes. It is shared by the sheets of the workbook.
type textBudget struct {
	left    int
	dropped int // cells left out once the budget ran out
}

func newTextBudget() *textBudget {
	return &textBudget{left: MaxWorkbookTextBytes}
}

// take returns the text to render for one cell: s itself, or "" once the
// budget is spent.
func (b *textBudget) take(s string) string {
	if len(s) > b.left {
		b.left = 0
		b.dropped++
		return ``
	}
	b.left -= len(s)
	return s
}

// warnings describes the cells take left out.
func (b *textBudget) warnings() []string {
	if b.dropped == 0 {
		return nil
	}
	return []string{fmt.Sprintf("sheet: %d cells left out past the %d MiB text limit", b.dropped, MaxWorkbookTextBytes>>20)}
}
