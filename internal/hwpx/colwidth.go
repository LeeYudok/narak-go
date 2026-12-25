package hwpx

import "narak/internal/docir"

const minColWidth = 3000

func displayWidth(s string) int {
	return docir.DisplayWidth(s)
}

func autoColumnWidths(t *docir.Table, total int) []int {
	return docir.AutoColumnWidths(t, total)
}
