package xls

import "testing"

func FuzzBIFFCells(f *testing.F) {
	// BOOLERR payload
	boolerr8 := []byte{0x02, 0x00, 0x00, 0x00, 0x01, 0x01, 0x00, 0x00}
	// FORMULA payload
	formula14 := []byte{0x00, 0x00, 0x0A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	// Truncated records
	truncated8 := []byte{0x02, 0x00, 0x00}
	truncated14 := []byte{0x00, 0x00, 0x0A}
	// Empty
	empty := []byte("")

	f.Add(boolerr8)
	f.Add(formula14)
	f.Add(truncated8)
	f.Add(truncated14)
	f.Add(empty)

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}
		rec := biffRecord{data: data}
		_, _, _, _, err := rec.parseBOOLERR()
		if len(data) < 8 && err == nil {
			t.Fatal("accepted truncated BOOLERR")
		}
		_, _, _, _, _, err = rec.parseFORMULA()
		if len(data) < 14 && err == nil {
			t.Fatal("accepted truncated FORMULA")
		}
	})
}
