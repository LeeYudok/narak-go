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

// 손상되거나 암호화된 스트림의 레코드 길이 필드는 수 GB를 가리킬 수 있다.
// readRecord 는 그만큼 할당하지 않고, 남은 스트림보다 긴 레코드를 오류로 끝내야 한다.
func TestPAE_PPT_RecordLengthBeyondStream_Spec(t *testing.T) {
	var hdr [headerSize]byte
	binary.LittleEndian.PutUint16(hdr[2:4], uint16(recordTypeDocument))
	binary.LittleEndian.PutUint32(hdr[4:8], 0xAE0773D7) // 약 2.9 GB
	data := append(hdr[:], []byte("short body")...)
	allocs := testing.AllocsPerRun(1, func() {
		if _, err := readRecord(bytes.NewReader(data), 0, recordTypeUnspecified); err != errRecordTooLong {
			t.Fatalf("readRecord err = %v, want errRecordTooLong", err)
		}
	})
	if allocs > 4 {
		t.Fatalf("readRecord allocated %v times for a record past the stream", allocs)
	}
	ok := pptRecordBytes(0, recordTypeTextBytesAtom, []byte("Hello"))
	r, err := readRecord(bytes.NewReader(ok), 0, recordTypeTextBytesAtom)
	if err != nil || string(r.data) != "Hello" {
		t.Fatalf("readRecord(valid) = %q, %v", r.data, err)
	}
}
