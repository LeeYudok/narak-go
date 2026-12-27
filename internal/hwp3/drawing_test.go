package hwp3

import (
	"encoding/binary"
	"strings"
	"testing"

	"narak/internal/docir"
)

func u16s(vals ...uint16) []byte {
	var b []byte
	for _, v := range vals {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	return b
}

func u32s(vals ...uint32) []byte {
	var b []byte
	for _, v := range vals {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}

func join(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// rawParagraph is a paragraph of units hchar units whose text data is data.
func rawParagraph(units int, data []byte) []byte {
	return join([]byte{1}, u16s(uint16(units)), make([]byte, paraHeaderSize-3), data)
}

func paragraphOf(text string) []byte {
	var data []byte
	for _, r := range text {
		data = append(data, u16s(uint16(r))...)
	}
	return rawParagraph(len(text), data)
}

// listOf ends the paragraphs with the empty paragraph of a list.
func listOf(paras ...[]byte) []byte {
	return append(join(paras...), make([]byte, 3+endOfListTail)...)
}

// shapeOf is a shape: its common header, whose length covers extra, and its
// detail block.
func shapeOf(kind, links uint16, options uint32, extra, detail []byte) []byte {
	head := make([]byte, shapeHeaderSize)
	copy(head, u32s(uint32(shapeHeaderSize-4+len(extra))))
	copy(head[4:], u16s(kind, links))
	copy(head[shapeOptionsOffset:], u32s(options))
	return join(head, extra, detail)
}

func textBlock(first int, list []byte) []byte {
	return join(u32s(uint32(first), uint32(len(list))), make([]byte, first), list)
}

func drawingOf(shapes ...[]byte) []byte {
	return join(u32s(drawingFrameSize), make([]byte, drawingFrameSize), join(shapes...))
}

// pictureParagraph anchors a picture of the given kind in a paragraph.
func pictureParagraph(kind byte, data []byte) []byte {
	info := make([]byte, pictureInfoSize)
	copy(info, u32s(uint32(len(data))))
	info[74] = kind
	return rawParagraph(4, join(u16s(chPicture), u32s(0), u16s(chPicture), info, data, listOf()))
}

func bodyLines(t *testing.T, paras ...[]byte) ([]string, []string) {
	t.Helper()
	body := join(make([]byte, 2*langCount+2), listOf(paras...))
	got, warnings, err := parseBody(body)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, b := range (File{Paragraphs: got}).Document().Sections[0].Blocks {
		lines = append(lines, b.Paragraph.Text)
	}
	return lines, warnings
}

// 그리기 개체 안의 글은 도형이 놓인 차례대로 나온다.
func TestPAE_HWP3_DrawingText_Spec(t *testing.T) {
	empty := u32s(0, 0)
	box := func(links uint16, text string) []byte {
		return shapeOf(shapeTextBox, links, 0, nil, textBlock(0, listOf(paragraphOf(text))))
	}
	points := func(n, size int) []byte { return join(u32s(4, uint32(n), 0), make([]byte, n*size)) }
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"text box", drawingOf(box(0, "one")), "one"},
		{"rectangle made into a text box", drawingOf(shapeOf(2, 0, 0, textBlock(5, listOf(paragraphOf("in a box"))), empty)), "in a box"},
		{"group with children and a sibling", drawingOf(
			shapeOf(0, hasChild|hasSibling, 0, nil, empty), box(hasSibling, "a"), box(0, "b"), box(0, "c")), "a|b|c"},
		{"shapes with details of their own", drawingOf(
			shapeOf(shapeLine, hasSibling, 0, nil, make([]byte, 12)),
			shapeOf(shapeArc, hasSibling, 0, nil, make([]byte, 12)),
			shapeOf(shapePolygon, hasSibling, 0, nil, points(3, 8)),
			shapeOf(shapeCurve, hasSibling, 0, nil, points(4, 8)),
			shapeOf(shapeRotatedEllipse, hasSibling, 0, nil, make([]byte, 24)),
			shapeOf(shapeRotatedArc, hasSibling, 0, nil, nil),
			shapeOf(shapeOpenCurve, hasSibling, 0, nil, points(3, 9)),
			shapeOf(shapeClosedCurve, hasSibling, 0, nil, points(2, 9)),
			box(0, "last")), "last"},
		{"rotation, gradient and pattern", drawingOf(
			shapeOf(2, hasSibling, optRotation|optGradient|optPattern,
				make([]byte, shapeRotationSize+shapeGradientSize+shapePatternSize), empty),
			box(0, "after")), "after"},
		{"unknown header extension", drawingOf(shapeOf(2, hasSibling, 0, make([]byte, 20), empty), box(0, "after")), "after"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines, warnings := bodyLines(t, paragraphOf("before"), pictureParagraph(pictureDrawing, tc.data), paragraphOf("behind"))
			if got, want := strings.Join(lines, "|"), "before|"+tc.want+"|behind"; got != want {
				t.Errorf("text = %q, want %q", got, want)
			}
			if len(warnings) != 0 {
				t.Errorf("warnings = %q", warnings)
			}
		})
	}
	t.Run("a broken drawing keeps the rest and warns", func(t *testing.T) {
		data := drawingOf(box(hasSibling, "one"), make([]byte, 10))
		lines, warnings := bodyLines(t, pictureParagraph(pictureDrawing, data), paragraphOf("behind"))
		if got := strings.Join(lines, "|"); got != "one|behind" {
			t.Errorf("text = %q", got)
		}
		if len(warnings) != 1 || !strings.Contains(warnings[0], "1 drawings") {
			t.Errorf("warnings = %q", warnings)
		}
	})
	t.Run("other picture data is not read as shapes", func(t *testing.T) {
		if lines, warnings := bodyLines(t, pictureParagraph(1, make([]byte, 40)), paragraphOf("behind")); len(lines) != 1 || len(warnings) != 0 {
			t.Errorf("text = %q, warnings = %q", lines, warnings)
		}
	})
}

// 수식 상자는 글 사이에 LaTeX 로 놓인다.
func TestPAE_HWP3_Equation_Spec(t *testing.T) {
	info := make([]byte, tableInfoSize)
	copy(info[78:], u16s(boxEquation, 1))
	object := join(u16s(chBox), u32s(0), u16s(chBox), info, make([]byte, cellInfoSize), listOf(paragraphOf("a over b")), listOf())
	para := rawParagraph(6, join(u16s('x'), object, u16s('y')))
	lines, _ := bodyLines(t, para)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], `x $\frac{a}{b}$`) {
		t.Errorf("text = %q", lines)
	}
}

// 바꾸지 못한 글자는 빼고 그 수를 알린다.
func TestPAE_HWP3_UnreadableGlyphs_Spec(t *testing.T) {
	para := rawParagraph(4, u16s('a', 0x0085, 0x3014+4, 'b')) // unmapped code, line character
	lines, warnings := bodyLines(t, para)
	if len(lines) != 1 || lines[0] != "ab" {
		t.Errorf("text = %q", lines)
	}
	if want := docir.UnreadableWarning("hwp3", 2); len(warnings) != 1 || warnings[0] != want {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
}
