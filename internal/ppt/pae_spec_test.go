package ppt

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// 손상된 PPT 는 UserEditAtom 의 이전 편집 위치가 서로를 가리킬 수 있다.
// 끝나지 않는 반복이나 panic 없이 읽은 만큼 돌려주거나 오류로 끝나야 한다.
func TestPAE_PPT_CorruptedUserEdit_Spec(t *testing.T) {
	doc := pptRecordBytes(0x000F, recordTypeDocument, pptRecordBytes(0, recordTypeTextBytesAtom, []byte("Hello")))
	var persist [8]byte
	binary.LittleEndian.PutUint32(persist[0:4], 1<<20|1)
	persistOffset := uint32(len(doc))
	doc = append(doc, pptRecordBytes(0, recordTypePersistDirectoryAtom, persist[:])...)
	first := uint32(len(doc))
	const atomSize = headerSize + 28
	edit := func(last uint32) []byte {
		var data [28]byte
		binary.LittleEndian.PutUint32(data[8:12], last)
		binary.LittleEndian.PutUint32(data[12:16], persistOffset)
		binary.LittleEndian.PutUint32(data[16:20], 1)
		return pptRecordBytes(0, recordTypeUserEditAtom, data[:])
	}
	cases := []struct {
		name  string
		edits []byte
		want  string
	}{
		{"points to itself", edit(first), "Hello"},
		{"two edits point to each other", append(edit(first+atomSize), edit(first)...), "Hello"},
		{"short atom", pptRecordBytes(0, recordTypeUserEditAtom, []byte{1, 2, 3, 4}), ""},
		{"other record", pptRecordBytes(0, recordTypeSlide, make([]byte, 28)), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := make([]byte, 20)
			binary.LittleEndian.PutUint32(current[4:8], 0xE391C05F)
			binary.LittleEndian.PutUint32(current[8:12], first)
			file := buildSyntheticPPTCFB(t, pptRecordBytes(0, 0x0FF6, current), append(bytes.Clone(doc), tc.edits...))
			got, err := ExtractText(bytes.NewReader(file), int64(len(file)))
			if (err != nil) != (tc.want == "") || !strings.HasPrefix(got, tc.want) {
				t.Errorf("ExtractText = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}
