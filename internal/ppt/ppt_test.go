package ppt

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"narak/internal/xls/cfb"
)

func pptRecordBytes(verInst uint16, recType recordType, data []byte) []byte {
	var buf bytes.Buffer
	var hdr [headerSize]byte
	binary.LittleEndian.PutUint16(hdr[0:2], verInst)
	binary.LittleEndian.PutUint16(hdr[2:4], uint16(recType))
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(data)))
	buf.Write(hdr[:])
	buf.Write(data)
	return buf.Bytes()
}

func encodeUTF16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], v)
	}
	return out
}

func buildSyntheticPPTCFB(t *testing.T, currentUser, pptDoc []byte) []byte {
	t.Helper()
	w := cfb.NewWriter()
	if currentUser != nil {
		if err := w.AddStream("Current User", currentUser); err != nil {
			t.Fatal(err)
		}
	}
	if pptDoc != nil {
		if err := w.AddStream("PowerPoint Document", pptDoc); err != nil {
			t.Fatal(err)
		}
	}
	out, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIsValidPPT(t *testing.T) {
	makeCurr := func(token uint32) []byte {
		b := make([]byte, 28)
		binary.LittleEndian.PutUint32(b[12:16], token)
		return b
	}

	tests := []struct {
		name    string
		curr    []byte
		doc     []byte
		wantErr bool
	}{
		{"missing current user", nil, []byte{1}, true},
		{"missing ppt doc", makeCurr(0xE391C05F), nil, true},
		{"too short current user", make([]byte, 8), []byte{1}, true},
		{"encrypted token", makeCurr(0xF3D1C4DF), []byte{1}, false},
		{"unknown token", makeCurr(0x12345678), []byte{1}, true},
		{"valid plain token", makeCurr(0xE391C05F), []byte{1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := isValidPPT(tt.curr, tt.doc)
			if (err != nil) != tt.wantErr {
				t.Errorf("isValidPPT() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestExtractText_And_ConvertFile(t *testing.T) {
	// Build a minimal PowerPoint Document stream:
	// offset 0: Document container (0x03E8) holding TextCharsAtom (UTF-16LE) and TextBytesAtom (ASCII).
	textChars := pptRecordBytes(0x0000, recordTypeTextCharsAtom, encodeUTF16LE("안녕 PPT"))
	textBytes := pptRecordBytes(0x0000, recordTypeTextBytesAtom, []byte("Hello ASCII"))
	docContainer := pptRecordBytes(0x000F, recordTypeDocument, append(textChars, textBytes...))

	// PersistDirectoryAtom (0x1772): 1 entry mapping persistID=1 -> offset 0.
	var persistData [8]byte
	binary.LittleEndian.PutUint32(persistData[0:4], (1<<20)|1) // count=1, startID=1
	binary.LittleEndian.PutUint32(persistData[4:8], 0)         // offset=0
	persistAtomOffset := uint32(len(docContainer))
	persistAtom := pptRecordBytes(0x0000, recordTypePersistDirectoryAtom, persistData[:])

	// UserEditAtom (0x0FF5): offset 8=offsetLastEdit(0), 12=persistDirectoryOffset, 16=docPersistIDRef(1).
	var userEditData [28]byte
	binary.LittleEndian.PutUint32(userEditData[8:12], 0)
	binary.LittleEndian.PutUint32(userEditData[12:16], persistAtomOffset)
	binary.LittleEndian.PutUint32(userEditData[16:20], 1)
	userEditOffset := persistAtomOffset + uint32(len(persistAtom))
	userEditAtom := pptRecordBytes(0x0000, recordTypeUserEditAtom, userEditData[:])

	var pptDoc bytes.Buffer
	pptDoc.Write(docContainer)
	pptDoc.Write(persistAtom)
	pptDoc.Write(userEditAtom)

	// Current User stream: 28 bytes, token=0xE391C05F at [12:16], offsetToCurrentEdit at [16:20].
	currUserData := make([]byte, 20)
	binary.LittleEndian.PutUint32(currUserData[4:8], 0xE391C05F)
	binary.LittleEndian.PutUint32(currUserData[8:12], userEditOffset)
	currUser := pptRecordBytes(0x0000, 0x0FF6, currUserData)

	cfbBytes := buildSyntheticPPTCFB(t, currUser, pptDoc.Bytes())

	got, err := ExtractText(bytes.NewReader(cfbBytes), int64(len(cfbBytes)))
	if err != nil {
		t.Fatalf("ExtractText failed: %v", err)
	}
	for _, want := range []string{"안녕 PPT", "Hello ASCII"} {
		if !strings.Contains(got, want) {
			t.Errorf("ExtractText missing %q in %q", want, got)
		}
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "sample.ppt")
	if err := os.WriteFile(src, cfbBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ConvertFile(src, dir); err != nil {
		t.Fatalf("ConvertFile failed: %v", err)
	}
	mdBytes, err := os.ReadFile(filepath.Join(dir, "sample.ppt.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mdBytes), "안녕 PPT") {
		t.Errorf("ConvertFile output missing text: %s", mdBytes)
	}
}

func TestExtractText_InvalidCFB(t *testing.T) {
	bad := []byte("not a cfb")
	if _, err := ExtractText(bytes.NewReader(bad), int64(len(bad))); err == nil {
		t.Error("expected error for invalid CFB")
	}
}

func TestExtractMarkdown_StructuredSlidesAndNotes(t *testing.T) {
	// Helper for 4-byte uint32 record payload
	u32 := func(v uint32) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		return b[:]
	}

	// Slide 1 (persistID=2, slideID=256): Title + Body
	s1Title := append(
		pptRecordBytes(0x0000, recordTypeTextHeaderAtom, u32(0)),
		pptRecordBytes(0x0000, recordTypeTextCharsAtom, encodeUTF16LE("1장 개요"))...,
	)
	s1Body := append(
		pptRecordBytes(0x0000, recordTypeTextHeaderAtom, u32(1)),
		pptRecordBytes(0x0000, recordTypeTextCharsAtom, encodeUTF16LE("핵심 내용\r둘째 줄"))...,
	)
	slide1Atom := make([]byte, 24)
	binary.LittleEndian.PutUint32(slide1Atom[16:20], 257) // notesIDRef
	slide1Cont := pptRecordBytes(0x000F, recordTypeSlide, append(
		pptRecordBytes(0x0000, recordTypeSlideAtom, slide1Atom),
		append(s1Title, s1Body...)...,
	))

	// Slide 2 (persistID=3, slideID=258): Title only
	s2Title := append(
		pptRecordBytes(0x0000, recordTypeTextHeaderAtom, u32(6)),
		pptRecordBytes(0x0000, recordTypeTextBytesAtom, []byte("Summary"))...,
	)
	slide2Cont := pptRecordBytes(0x000F, recordTypeSlide, s2Title)

	// Notes for Slide 1 (persistID=4, slideIDRef=256)
	notesAtom := make([]byte, 8)
	binary.LittleEndian.PutUint32(notesAtom[0:4], 256)
	notesCont := pptRecordBytes(0x000F, recordTypeNotes, append(
		pptRecordBytes(0x0000, recordTypeNotesAtom, notesAtom),
		pptRecordBytes(0x0000, recordTypeTextCharsAtom, encodeUTF16LE("발표자 메모"))...,
	))

	// SlideListWithText (instance 0 -> verInst = (0<<4)|0xF = 0x000F)
	mkPersistAtom := func(pid, sid uint32) []byte {
		b := make([]byte, 20)
		binary.LittleEndian.PutUint32(b[0:4], pid)
		binary.LittleEndian.PutUint32(b[12:16], sid)
		return pptRecordBytes(0x0000, recordTypeSlidePersistAtom, b)
	}
	slwt := pptRecordBytes(0x000F, recordTypeSlideListWithText, append(mkPersistAtom(2, 256), mkPersistAtom(3, 258)...))
	docCont := pptRecordBytes(0x000F, recordTypeDocument, slwt)

	offDoc := uint32(0)
	offS1 := uint32(len(docCont))
	offS2 := offS1 + uint32(len(slide1Cont))
	offN1 := offS2 + uint32(len(slide2Cont))

	var persistData bytes.Buffer
	_ = binary.Write(&persistData, binary.LittleEndian, uint32((4<<20)|1)) // 4 entries starting at ID 1
	_ = binary.Write(&persistData, binary.LittleEndian, offDoc)
	_ = binary.Write(&persistData, binary.LittleEndian, offS1)
	_ = binary.Write(&persistData, binary.LittleEndian, offS2)
	_ = binary.Write(&persistData, binary.LittleEndian, offN1)
	persistAtom := pptRecordBytes(0x0000, recordTypePersistDirectoryAtom, persistData.Bytes())
	offPersist := offN1 + uint32(len(notesCont))

	var userEditData [28]byte
	binary.LittleEndian.PutUint32(userEditData[12:16], offPersist)
	binary.LittleEndian.PutUint32(userEditData[16:20], 1)
	userEditAtom := pptRecordBytes(0x0000, recordTypeUserEditAtom, userEditData[:])
	offUserEdit := offPersist + uint32(len(persistAtom))

	var pptDoc bytes.Buffer
	pptDoc.Write(docCont)
	pptDoc.Write(slide1Cont)
	pptDoc.Write(slide2Cont)
	pptDoc.Write(notesCont)
	pptDoc.Write(persistAtom)
	pptDoc.Write(userEditAtom)

	currUserData := make([]byte, 20)
	binary.LittleEndian.PutUint32(currUserData[4:8], 0xE391C05F)
	binary.LittleEndian.PutUint32(currUserData[8:12], offUserEdit)
	currUser := pptRecordBytes(0x0000, 0x0FF6, currUserData)

	cfbBytes := buildSyntheticPPTCFB(t, currUser, pptDoc.Bytes())
	got, err := ExtractMarkdown(bytes.NewReader(cfbBytes), int64(len(cfbBytes)))
	if err != nil {
		t.Fatalf("ExtractMarkdown: %v", err)
	}
	for _, want := range []string{
		"<!-- Slide 1 -->",
		"# 1장 개요",
		"핵심 내용",
		"둘째 줄",
		"### Notes\n발표자 메모",
		"<!-- Slide 2 -->",
		"# Summary",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
