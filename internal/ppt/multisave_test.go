package ppt

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// A file saved several times lists its objects in several runs. Reading one
// offset too many in a run took the header of the next one.
func TestPAE_PPT_PersistRuns_Spec(t *testing.T) {
	var data []byte
	for _, v := range []uint32{1<<20 | 7, 100, 2<<20 | 1, 200, 300} {
		data = binary.LittleEndian.AppendUint32(data, v)
	}
	atom := pptRecordBytes(0, recordTypePersistDirectoryAtom, data)
	got, err := getPersistDirectoryEntries(bytes.NewReader(atom), []int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[7] != 100 || got[1] != 200 || got[2] != 300 {
		t.Errorf("entries = %v", got)
	}
}

// Equal lines on one slide are text, not duplicates. Only the copy of the
// outline that some writers put in the shapes is dropped.
func TestPAE_PPT_RepeatedLines_Spec(t *testing.T) {
	m := &slideMeta{outline: map[string]int{}}
	m.addOutline(0, "Title")
	m.addOutline(1, "yes\ryes")
	m.addShape(0, "Title")
	m.addShape(1, "yes\ryes")
	m.addShape(4, "yes\rno\rno")
	if got := m.title + "|" + strings.Join(m.blocks, "|"); got != "Title|yes|yes|yes|no|no" {
		t.Errorf("got %q", got)
	}
}
