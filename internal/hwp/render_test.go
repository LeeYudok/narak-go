package hwp

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestIsHWPFormat(t *testing.T) {
	format := []rune{0xE000, 0xF8FF, 0xF0832, 0xF0000, 0x10FFFD}
	for _, r := range format {
		if !isHWPFormat(r) {
			t.Errorf("isHWPFormat(%U) = false, want true", r)
		}
	}
	keep := []rune{'A', '가', '①', '-', 0x00B7}
	for _, r := range keep {
		if isHWPFormat(r) {
			t.Errorf("isHWPFormat(%U) = true, want false", r)
		}
	}
}

func TestDocText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"fill only paragraph", "\U000f0832\U000f0832\U000f0832 ", ""},
		{"normal", "제 1 조 (목적) 안녕하세요.\n", "제 1 조 (목적) 안녕하세요."},
		{"tab and nbsp", "a\tb\u00A0c", "a b c"},
		{"surrounding fill", "\U000f0832AI 윤리위원회 규정\U000f0832", "AI 윤리위원회 규정"},
	}
	for _, tc := range cases {
		if got := docText(tc.in); got != tc.want {
			t.Errorf("%s: docText(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestPAE_HWP_Render_TextBoxAndNotes_Spec(t *testing.T) {
	// Table inside a rectangular text box.
	innerTbl := captionedTable(CaptionTop, "박스 표 캡션", "박스 셀")
	boxPara := testParagraph("글상자 본문")
	boxPara.Children = append(boxPara.Children, innerTbl)
	rectBox := &Record{
		Tag:  TagCtrlHeader,
		Data: append([]byte(" osg"), make([]byte, 32)...),
		Children: []*Record{{
			Tag: TagShapeComponent,
			Children: []*Record{
				{Tag: TagListHeader, Data: make([]byte, 16)},
				boxPara,
				{Tag: TagShapeRectangle},
			},
		}},
	}

	// Grouped shape container holding a text box.
	groupBox := &Record{
		Tag:  TagCtrlHeader,
		Data: append([]byte(" osg"), make([]byte, 32)...),
		Children: []*Record{{
			Tag: TagShapeComponent,
			Children: []*Record{
				{Tag: TagShapeContainer},
				{
					Tag: TagShapeComponent,
					Children: []*Record{
						{Tag: TagListHeader, Data: make([]byte, 16)},
						testParagraph("묶음 글상자 내용"),
						{Tag: TagShapeRectangle},
					},
				},
			},
		}},
	}

	// Footnote and endnote.
	fnData := make([]byte, 12)
	copy(fnData[0:4], "  nf")
	binary.LittleEndian.PutUint16(fnData[4:6], 1)
	fn := &Record{Tag: TagCtrlHeader, Data: fnData, Children: []*Record{testParagraph("첫째 각주 설명")}}

	enData := make([]byte, 12)
	copy(enData[0:4], "  ne")
	binary.LittleEndian.PutUint16(enData[4:6], 1)
	en := &Record{Tag: TagCtrlHeader, Data: enData, Children: []*Record{testParagraph("문서 끝 미주 설명")}}

	// Header, footer, and hidden comment must not leak into body Markdown.
	hdr := &Record{Tag: TagCtrlHeader, Data: []byte("daeh\x00\x00\x00\x00"), Children: []*Record{testParagraph("머리말 텍스트")}}
	ftr := &Record{Tag: TagCtrlHeader, Data: []byte("toof\x00\x00\x00\x00"), Children: []*Record{testParagraph("꼬리말 텍스트")}}
	cmt := &Record{Tag: TagCtrlHeader, Data: []byte("tmct\x00\x00\x00\x00"), Children: []*Record{testParagraph("숨은 설명 텍스트")}}

	sec0Para := testParagraph("1구역 본문")
	sec0Para.Children = append(sec0Para.Children, hdr, ftr, cmt, rectBox, groupBox, fn, en)
	sec1Para := testParagraph("2구역 본문")

	var md bytes.Buffer
	err := Render(&md, &Document{Sections: [][]*Record{{sec0Para}, {sec1Para}}})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := md.String()

	// Verify reading order: sec0 body -> rect box -> box table -> group box -> sec0 footnote -> sec1 body -> endnote.
	order := []string{
		"1구역 본문",
		"글상자 본문",
		"박스 표 캡션",
		"|박스 셀|",
		"묶음 글상자 내용",
		"[^1]: 첫째 각주 설명",
		"2구역 본문",
		"[^endnote-1]: 문서 끝 미주 설명",
	}
	pos := 0
	for _, want := range order {
		i := strings.Index(out[pos:], want)
		if i < 0 {
			t.Fatalf("%q missing or out of order in:\n%s", want, out)
		}
		pos += i + len(want)
	}
	if strings.Count(out, "|박스 셀|") != 1 {
		t.Fatalf("nested table inside text box rendered %d times, want 1:\n%s", strings.Count(out, "|박스 셀|"), out)
	}
	for _, forbidden := range []string{"머리말 텍스트", "꼬리말 텍스트", "숨은 설명 텍스트"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("non-body control %q leaked into Markdown:\n%s", forbidden, out)
		}
	}

	// RenderWithOptions(IncludeHeaders: true) includes headers/footers while keeping comments hidden.
	var mdWithHdr bytes.Buffer
	if err := RenderWithOptions(&mdWithHdr, &Document{Sections: [][]*Record{{sec0Para}, {sec1Para}}}, RenderOptions{IncludeHeaders: true}); err != nil {
		t.Fatalf("RenderWithOptions: %v", err)
	}
	hdrOut := mdWithHdr.String()
	for _, want := range []string{"> [머리말] 머리말 텍스트", "> [꼬리말] 꼬리말 텍스트"} {
		if !strings.Contains(hdrOut, want) {
			t.Errorf("IncludeHeaders output missing %q:\n%s", want, hdrOut)
		}
	}
	if strings.Contains(hdrOut, "숨은 설명 텍스트") {
		t.Errorf("hidden comment leaked into IncludeHeaders output:\n%s", hdrOut)
	}
}
