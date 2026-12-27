package hwp

import (
	"encoding/binary"
	"fmt"
	"testing"
	"unicode/utf16"

	"narak/internal/docir"
)

func u16bytes(s string) []byte {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 0, 2+2*len(units))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(units)))
	for _, u := range units {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

func ctrlRecord(id string, data []byte, children ...*Record) *Record {
	head := []byte{id[3], id[2], id[1], id[0]}
	return &Record{Tag: TagCtrlHeader, Data: append(head, data...), Children: children}
}

func autoNumber(kind, format uint32, n, prefix, suffix uint16) *Record {
	b := binary.LittleEndian.AppendUint32(nil, kind|format<<4)
	for _, v := range []uint16{n, 0, prefix, suffix} {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	return ctrlRecord("atno", b)
}

func formObject(kind, props string) *Record {
	data := append([]byte(kind), make([]byte, 10)...)
	return ctrlRecord("form", nil, &Record{Tag: TagFormObject, Data: append(data, u16bytes(props)[2:]...)})
}

// 줄 안의 컨트롤은 화면에 보이는 자리에 글자로 나온다.
func TestPAE_HWP_InlineControls_Spec(t *testing.T) {
	caption := func(s string) string { return fmt.Sprintf("Caption:wstring:%d:%s ", len([]rune(s)), s) }
	cases := []struct {
		name string
		ctrl *Record
		want string
	}{
		{"그림 번호", autoNumber(3, 0, 7, '<', '>'), "앞<7>뒤"},
		{"로마자 표 번호", autoNumber(4, 2, 4, 0, 0), "앞IV뒤"},
		{"쪽 번호", autoNumber(0, 0, 7, 0, 0), "앞뒤"},
		{"잘린 번호", ctrlRecord("atno", []byte{3, 0}), "앞뒤"},
		{"글자 겹침", ctrlRecord("tcps", u16bytes("⑪")), "앞⑪뒤"},
		{"덧말", ctrlRecord("tdut", u16bytes("漢字")), "앞漢字뒤"},
		{"선택 상자", formObject("tbc+", caption("동의")+"Value:int:1 "), "앞☑ 동의뒤"},
		{"빈 선택 상자", formObject("tbr+", caption("거부")+"Value:int:0 "), "앞☐ 거부뒤"},
		{"단추", formObject("tbp+", caption("보내기")), "앞보내기뒤"},
		{"입력 상자", formObject("tde+", "Text:wstring:2:서울 "), "앞서울뒤"},
		{"깨진 길이", formObject("tde+", "Text:wstring:x:서울 "), "앞뒤"},
		{"각주", ctrlRecord("fn  ", []byte{3, 0}), "앞[^3]뒤"},
		{"미주", ctrlRecord("en  ", []byte{2, 0}), "앞[^endnote-2]뒤"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &Paragraph{
				Text: "앞뒤", Controls: []Control{{Code: CtrlObject, Pos: 1}},
				Record: &Record{Children: []*Record{tc.ctrl}},
			}
			if got := (paraMarks{}).text(p); got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

// 번호는 글이 있는 문단 앞에만 붙고, 칸에서는 첫 줄에만 붙는다.
func TestPAE_HWP_ParagraphMark_Spec(t *testing.T) {
	rec, blank := &Record{}, &Record{}
	marks := paraMarks{rec: "1.", blank: "2."}
	first := &Paragraph{Text: "첫 줄\n둘째 줄", Record: rec}
	if got := marks.text(first); got != "1. 첫 줄 둘째 줄" {
		t.Errorf("text = %q", got)
	}
	if got := marks.text(&Paragraph{Record: blank}); got != "" {
		t.Errorf("blank = %q", got)
	}
	cell := &Cell{Paragraphs: []*Paragraph{first, {Record: blank}, {Text: "\uf081 끝"}}}
	if got := marks.cellText(cell); got != "1. 첫 줄\n둘째 줄\n① 끝" {
		t.Errorf("cellText = %q", got)
	}
}

// 문단 번호는 문단 모양에서 나오고 머리말·꼬리말은 세지 않는다.
func TestPAE_HWP_ParagraphNumbers_Spec(t *testing.T) {
	para := func(shape uint16, children ...*Record) *Record {
		data := make([]byte, 22)
		binary.LittleEndian.PutUint16(data[8:], shape)
		return &Record{Tag: TagParaHeader, Data: data, Children: children}
	}
	styles := DocStyles{ParaShapes: []ParaShape{{}, {HeadType: 2, HeadID: 1}, {HeadType: 1}}}
	counter := docir.NewListCounter([]docir.NumberingDef{{Levels: []docir.NumberingLevel{{Start: 1, Format: "^1.", NumFormat: "digit"}}}}, nil)
	first, second, outline, plain := para(1), para(1), para(2), para(0)
	hidden := ctrlRecord("head", nil, para(1))
	marks := paraMarks{}
	marks.add([]*Record{plain, first, {Tag: TagParaHeader, Children: []*Record{hidden}}, second, outline}, styles, counter, 1)
	if len(marks) != 3 || marks[first] != "1." || marks[second] != "2." || marks[outline] != "3." {
		t.Errorf("marks = %q %q %q (%d)", marks[first], marks[second], marks[outline], len(marks))
	}
}
