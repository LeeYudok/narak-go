package docir

import "testing"

func TestNormalizeAndEqual_WithStyles(t *testing.T) {
	a := &Document{
		Sections: []Section{
			{
				Blocks: []Block{
					{
						Paragraph: &Paragraph{
							Text: "  제목  ",
							CharStyle: &CharStyle{
								Font:   "맑은 고딕",
								SizePt: 16,
								Bold:   true,
								Color:  "#1f4e79",
							},
							ParaStyle: &ParaStyle{
								Align:       "CENTER",
								LineSpacing: 160,
								MarginLeft:  1000,
								MarginRight: 500,
								Indent:      -500,
								SpaceBefore: 400,
								SpaceAfter:  200,
							},
						},
					},
				},
			},
		},
	}
	b := &Document{
		Sections: []Section{
			{
				Name: "section0",
				Blocks: []Block{
					{
						Paragraph: &Paragraph{
							Text: "제목",
							CharStyle: &CharStyle{
								Font:   "맑은 고딕",
								SizePt: 16,
								Bold:   true,
								Color:  "#1F4E79",
							},
							ParaStyle: &ParaStyle{
								Align:       "center",
								LineSpacing: 160,
								MarginLeft:  1000,
								MarginRight: 500,
								Indent:      -500,
								SpaceBefore: 400,
								SpaceAfter:  200,
							},
						},
					},
				},
			},
		},
	}

	if ok, reason := Equal(a, b); !ok {
		t.Fatalf("expected equal, got: %s", reason)
	}

	b.Sections[0].Blocks[0].Paragraph.ParaStyle.SpaceAfter = 300
	if ok, _ := Equal(a, b); ok {
		t.Fatalf("expected mismatch when ParaStyle differs")
	}
	b.Sections[0].Blocks[0].Paragraph.ParaStyle.SpaceAfter = 200

	b.Sections[0].Blocks[0].Paragraph.CharStyle.Bold = false
	if ok, _ := Equal(a, b); ok {
		t.Fatalf("expected mismatch when Bold differs")
	}
}

func TestMarkdownRoundTrip(t *testing.T) {
	md := "# 제목\n\n본문 문단\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	d1 := FromMarkdown(md)
	out := ToMarkdown(d1)
	d2 := FromMarkdown(out)
	if ok, reason := Equal(d1, d2); !ok {
		t.Fatalf("markdown round-trip mismatch: %s", reason)
	}
}

func TestNormalizeCellStyle(t *testing.T) {
	d := &Document{
		Sections: []Section{{
			Blocks: []Block{{
				Table: &Table{
					Rows: 1, Cols: 2,
					OutMargin: &BoxMargin{Left: 0, Right: 0, Top: 100, Bottom: 100},
					InMargin:  &BoxMargin{Left: 141, Right: 141, Top: 141, Bottom: 141},
					Cells: []Cell{
						{Row: 0, Col: 0, Text: "헤더", Width: 15000, Height: 2500, BgColor: "#d9e2f3", Border: "NONE",
							Margin: &BoxMargin{Left: 141, Right: 141, Top: 141, Bottom: 141}},
						{Row: 0, Col: 1, Text: "테두리", BgColor: "none",
							Borders: &CellBorders{
								Left:   BorderSide{Style: "NONE", Width: "0.5 mm", Color: "#FF0000"},
								Right:  BorderSide{},
								Top:    BorderSide{Style: "SOLID", Width: "0.6 mm", Color: "#191919"},
								Bottom: BorderSide{Style: "solid"},
							}},
					},
				},
			}},
		}},
	}
	nd := d.Normalize()
	tbl := nd.Sections[0].Blocks[0].Table
	c := tbl.Cells[0]
	if c.BgColor != "#D9E2F3" || c.Border != "none" || c.Width != 15000 || c.Height != 2500 || c.Margin == nil || c.Margin.Left != 141 {
		t.Fatalf("unexpected normalized cell: %+v", c)
	}
	c1 := tbl.Cells[1]
	if c1.BgColor != "" || c1.Borders == nil ||
		c1.Borders.Left != (BorderSide{Style: "none"}) ||
		c1.Borders.Right != (BorderSide{Style: "none"}) ||
		c1.Borders.Top != (BorderSide{Style: "solid", Width: "0.6 mm", Color: "#191919"}) ||
		c1.Borders.Bottom != (BorderSide{Style: "solid", Width: "0.12 mm", Color: "#000000"}) {
		t.Fatalf("unexpected normalized borders: %+v", c1.Borders)
	}
	nd2 := nd.Normalize()
	if ok, reason := Equal(nd, nd2); !ok {
		t.Fatalf("equal failed: %s", reason)
	}
	nd2.Sections[0].Blocks[0].Table.OutMargin.Top = 200
	if ok, _ := Equal(nd, nd2); ok {
		t.Fatal("expected outMargin mismatch")
	}
	nd2.Sections[0].Blocks[0].Table.OutMargin.Top = 100
	nd2.Sections[0].Blocks[0].Table.InMargin.Left = 200
	if ok, _ := Equal(nd, nd2); ok {
		t.Fatal("expected inMargin mismatch")
	}
	nd2.Sections[0].Blocks[0].Table.InMargin.Left = 141
	nd2.Sections[0].Blocks[0].Table.Cells[1].Borders.Top.Width = "0.7 mm"
	if ok, _ := Equal(nd, nd2); ok {
		t.Fatal("expected borders mismatch")
	}
}

// TestNormalizeBlankAndBreaks keeps blank paragraphs and block breaks: an
// empty paragraph survives only when marked Blank, Blank follows the
// normalized text, and Equal tells blocks apart by their breaks.
func TestNormalizeBlankAndBreaks(t *testing.T) {
	doc := &Document{Sections: []Section{{Blocks: []Block{
		{Paragraph: &Paragraph{Text: "  "}},
		{Paragraph: &Paragraph{Text: " \t", Blank: true}, PageBreak: true},
		{Paragraph: &Paragraph{Text: "글", Blank: true}, ColumnBreak: true},
		{Table: &Table{Rows: 1, Cols: 1, Cells: []Cell{{Paragraphs: []Paragraph{{Text: "가"}, {Blank: true}, {}}}}}, PageBreak: true},
		{Image: &Image{Data: []byte{1}}, ColumnBreak: true},
	}}}}
	n := doc.Normalize()
	blocks := n.Sections[0].Blocks
	if len(blocks) != 4 {
		t.Fatalf("got %d blocks, want 4", len(blocks))
	}
	if p := blocks[0].Paragraph; p.Text != "" || !p.Blank || !blocks[0].PageBreak {
		t.Fatalf("blank block = %+v page=%v", p, blocks[0].PageBreak)
	}
	if p := blocks[1].Paragraph; p.Text != "글" || p.Blank || !blocks[1].ColumnBreak {
		t.Fatalf("text block = %+v column=%v", p, blocks[1].ColumnBreak)
	}
	if c := blocks[2].Table.Cells[0]; c.Text != "가" || len(c.Paragraphs) != 2 || !blocks[2].PageBreak {
		t.Fatalf("cell = %q with %d paragraphs", c.Text, len(c.Paragraphs))
	}
	if !blocks[3].ColumnBreak {
		t.Fatal("image lost its column break")
	}
	if ok, msg := Equal(doc, n); !ok {
		t.Fatalf("Equal(doc, normalized) = %s", msg)
	}
	moved := n.Normalize()
	moved.Sections[0].Blocks[0].PageBreak = false
	if ok, _ := Equal(n, moved); ok {
		t.Fatal("Equal ignored a page break")
	}
	blank := n.Normalize()
	blank.Sections[0].Blocks[2].Table.Cells[0].Paragraphs[1] = Paragraph{Text: "다"}
	if ok, _ := Equal(n, blank); ok {
		t.Fatal("Equal ignored a blank cell paragraph")
	}
}

// TestNormalizeCellOrder drops order entries of dropped items, appends items
// the order leaves out, and clears an order that is the default one.
func TestNormalizeCellOrder(t *testing.T) {
	img := &Image{Format: "png", Data: []byte{1}}
	cell := func(order []CellPart) Cell {
		return Cell{
			Paragraphs: []Paragraph{{Text: "가"}, {}, {Text: "나"}},
			Tables:     []*Table{nil, {Rows: 1, Cols: 1}},
			Images:     []*Image{img, {}},
			Order:      order,
		}
	}
	cases := []struct {
		order []CellPart
		want  []CellPart
	}{
		{nil, nil},
		{[]CellPart{CellImage, CellParagraph, CellParagraph, CellTable, CellTable, CellParagraph, CellImage}, []CellPart{CellImage, CellParagraph, CellTable, CellParagraph}},
		{[]CellPart{CellTable, CellTable}, []CellPart{CellTable, CellParagraph, CellParagraph, CellImage}},
		{[]CellPart{CellParagraph, CellParagraph, CellParagraph, CellTable, CellTable, CellImage, CellImage}, nil},
		{[]CellPart{CellPart(7), CellImage}, []CellPart{CellImage, CellParagraph, CellParagraph, CellTable}},
	}
	for i, tc := range cases {
		n := (&Document{Sections: []Section{{Blocks: []Block{{Table: &Table{Rows: 1, Cols: 1, Cells: []Cell{cell(tc.order)}}}}}}}).Normalize()
		c := n.Sections[0].Blocks[0].Table.Cells[0]
		if !equalCellOrder(c.Order, tc.want) || (c.Order == nil) != (tc.want == nil) {
			t.Errorf("case %d: order = %v, want %v", i, c.Order, tc.want)
		}
		if len(c.Paragraphs) != 2 || len(c.Tables) != 1 || len(c.Images) != 1 {
			t.Errorf("case %d: kept %d/%d/%d items", i, len(c.Paragraphs), len(c.Tables), len(c.Images))
		}
	}
	a := &Document{Sections: []Section{{Blocks: []Block{{Table: &Table{Rows: 1, Cols: 1, Cells: []Cell{cell([]CellPart{CellImage})}}}}}}}
	b := &Document{Sections: []Section{{Blocks: []Block{{Table: &Table{Rows: 1, Cols: 1, Cells: []Cell{cell(nil)}}}}}}}
	if ok, _ := Equal(a, b); ok {
		t.Fatal("Equal ignored the cell order")
	}
	c := (&Cell{Paragraphs: []Paragraph{{}}, Tables: []*Table{{}}, Images: []*Image{img}}).ContentOrder()
	if !equalCellOrder(c, []CellPart{CellParagraph, CellTable, CellImage}) {
		t.Fatalf("ContentOrder = %v", c)
	}
}

func TestNormalizeNumberingAndBullets(t *testing.T) {
	defHead := defaultBulletHead()
	doc := &Document{
		Numberings: []NumberingDef{
			{
				ID:    10,
				Start: 2,
				Levels: []NumberingLevel{
					{Level: 1, Start: 1, Align: " RIGHT ", AutoIndent: true, TextOffsetType: " HWPUNIT ", TextOffset: 100, NumFormat: " ROMAN_CAPITAL ", Format: "^1. ", CharStyle: &CharStyle{Font: " 맑은 고딕 ", Bold: true}},
					{Level: 2, Start: 1, Format: "^2)"},
				},
			},
		},
		Bullets: []BulletDef{
			{ID: 5, Char: "·", Head: &defHead},
			{ID: 8, Char: "☐", CheckedChar: "☑", UseImage: true, Head: &NumberingLevel{AutoIndent: false, TextOffset: 120, Checkable: true, CharStyle: &CharStyle{Color: "#ff0000"}}},
		},
		Sections: []Section{{
			OutlineID: 10,
			Blocks: []Block{
				{Paragraph: &Paragraph{Text: "개요", ParaStyle: &ParaStyle{HeadType: " OUTLINE ", HeadID: 10, HeadLevel: 2}}},
				{Paragraph: &Paragraph{Text: "글머리", ParaStyle: &ParaStyle{HeadType: "BULLET", HeadID: 8, HeadLevel: -1}}},
				{Paragraph: &Paragraph{Text: "없음", ParaStyle: &ParaStyle{HeadType: "NONE", HeadID: 5, HeadLevel: 3}}},
				{Table: &Table{Rows: 1, Cols: 1, Cells: []Cell{{
					Paragraphs: []Paragraph{{Text: "셀 번호", ParaStyle: &ParaStyle{HeadType: "number", HeadID: 10, HeadLevel: 1}}},
				}}}},
			},
		}},
	}
	nd := doc.Normalize()
	if len(nd.Numberings) != 1 || nd.Numberings[0].ID != 1 {
		t.Fatalf("normalized numberings = %+v", nd.Numberings)
	}
	lvl0 := nd.Numberings[0].Levels[0]
	if lvl0.Align != "right" || lvl0.TextOffsetType != "hwpunit" || lvl0.NumFormat != "roman_capital" || lvl0.Format != "^1. " || lvl0.CharStyle == nil || lvl0.CharStyle.Font != "맑은 고딕" {
		t.Fatalf("unexpected level0: %+v", lvl0)
	}
	lvl1 := nd.Numberings[0].Levels[1]
	if lvl1.Align != "left" || lvl1.TextOffsetType != "percent" || lvl1.NumFormat != "digit" {
		t.Fatalf("unexpected level1 defaults: %+v", lvl1)
	}
	if len(nd.Bullets) != 2 || nd.Bullets[0].ID != 1 || nd.Bullets[0].Head != nil {
		t.Fatalf("bullet[0] should collapse default head: %+v", nd.Bullets[0])
	}
	if nd.Bullets[1].ID != 2 || nd.Bullets[1].Head == nil || nd.Bullets[1].Head.CharStyle == nil || nd.Bullets[1].Head.CharStyle.Color != "#FF0000" {
		t.Fatalf("bullet[1] = %+v", nd.Bullets[1])
	}
	if nd.Sections[0].OutlineID != 1 {
		t.Fatalf("OutlineID = %d, want 1", nd.Sections[0].OutlineID)
	}
	if ps := nd.Sections[0].Blocks[0].Paragraph.ParaStyle; ps == nil || ps.HeadType != "outline" || ps.HeadID != 1 || ps.HeadLevel != 2 {
		t.Fatalf("block[0] ParaStyle = %+v", ps)
	}
	if ps := nd.Sections[0].Blocks[1].Paragraph.ParaStyle; ps == nil || ps.HeadType != "bullet" || ps.HeadID != 2 || ps.HeadLevel != 0 {
		t.Fatalf("block[1] ParaStyle = %+v", ps)
	}
	if ps := nd.Sections[0].Blocks[2].Paragraph.ParaStyle; ps != nil {
		t.Fatalf("block[2] NONE ParaStyle should be nil, got %+v", ps)
	}
	if ps := nd.Sections[0].Blocks[3].Table.Cells[0].Paragraphs[0].ParaStyle; ps == nil || ps.HeadID != 1 {
		t.Fatalf("cell ParaStyle = %+v", ps)
	}
	if ok, msg := Equal(doc, nd); !ok {
		t.Fatalf("Equal(doc, nd) failed: %s", msg)
	}

	diffNumCount := nd.Normalize()
	diffNumCount.Numberings = nil
	if ok, _ := Equal(nd, diffNumCount); ok {
		t.Fatal("expected numbering count mismatch")
	}
	diffNumStart := nd.Normalize()
	diffNumStart.Numberings[0].Start = 99
	if ok, _ := Equal(nd, diffNumStart); ok {
		t.Fatal("expected numbering start mismatch")
	}
	diffNumLevel := nd.Normalize()
	diffNumLevel.Numberings[0].Levels[0].Format = "^1)"
	if ok, _ := Equal(nd, diffNumLevel); ok {
		t.Fatal("expected numbering level mismatch")
	}
	diffBulCount := nd.Normalize()
	diffBulCount.Bullets = diffBulCount.Bullets[:1]
	if ok, _ := Equal(nd, diffBulCount); ok {
		t.Fatal("expected bullet count mismatch")
	}
	diffBulHead := nd.Normalize()
	diffBulHead.Bullets[1].Head = nil
	if ok, _ := Equal(nd, diffBulHead); ok {
		t.Fatal("expected bullet head mismatch")
	}
	diffOutline := nd.Normalize()
	diffOutline.Sections[0].OutlineID = 0
	if ok, _ := Equal(nd, diffOutline); ok {
		t.Fatal("expected section outlineID mismatch")
	}
}

func TestNormalizeLineSpacingRatioCondense(t *testing.T) {
	doc := &Document{Sections: []Section{{Blocks: []Block{
		{Paragraph: &Paragraph{
			Text:      "장평 기본",
			CharStyle: &CharStyle{Ratio: 100},
			ParaStyle: &ParaStyle{LineSpacingType: " PERCENT ", LineSpacing: -10, Condense: -5},
		}},
		{Paragraph: &Paragraph{
			Text:      "장평 축소",
			CharStyle: &CharStyle{Ratio: 95},
			ParaStyle: &ParaStyle{LineSpacingType: " BETWEEN_LINES ", LineSpacing: 600, Condense: 20},
		}},
	}}}}
	nd := doc.Normalize()
	p0 := nd.Sections[0].Blocks[0].Paragraph
	if p0.CharStyle != nil || p0.ParaStyle != nil {
		t.Fatalf("default styles should collapse to nil: char=%+v para=%+v", p0.CharStyle, p0.ParaStyle)
	}
	p1 := nd.Sections[0].Blocks[1].Paragraph
	if p1.CharStyle == nil || p1.CharStyle.Ratio != 95 {
		t.Fatalf("p1 CharStyle = %+v, want Ratio=95", p1.CharStyle)
	}
	if p1.ParaStyle == nil || p1.ParaStyle.LineSpacingType != "between" || p1.ParaStyle.LineSpacing != 600 || p1.ParaStyle.Condense != 20 {
		t.Fatalf("p1 ParaStyle = %+v", p1.ParaStyle)
	}
}

func TestNormalizePageControlsAndHeaderFooters(t *testing.T) {
	doc := &Document{Sections: []Section{
		{
			Headers:    []HeaderFooter{{ApplyPage: " BOTH ", Paragraphs: []Paragraph{{Text: "  단순 머리말  "}}}},
			Footers:    []HeaderFooter{{ApplyPage: "even", Paragraphs: []Paragraph{{Runs: []TextRun{{AutoNum: &AutoNum{Num: 1, NumType: " PAGE ", Format: " DIGIT "}}}}}}},
			PageNumDef: &PageNumDef{Pos: " BOTTOM_CENTER ", Format: " DIGIT ", SideChar: "-"},
			Blocks: []Block{
				{Paragraph: &Paragraph{Text: "표지"}, PageHiding: &PageHiding{HidePageNum: true}},
				{Paragraph: &Paragraph{Text: "기본"}, PageHiding: &PageHiding{}},
			},
		},
		{
			PageNumDef: &PageNumDef{Pos: "TOP_RIGHT", Format: "ROMAN_CAPITAL", SideChar: ""},
			Blocks:     []Block{{Paragraph: &Paragraph{Text: "둘째 구역"}}},
		},
	}}
	nd := doc.Normalize()
	s0 := nd.Sections[0]
	if s0.Header != "단순 머리말" || len(s0.Headers) != 0 {
		t.Fatalf("plain BOTH header should collapse: header=%q headers=%+v", s0.Header, s0.Headers)
	}
	if s0.Footer != "" || len(s0.Footers) != 1 || s0.Footers[0].ApplyPage != "even" || len(s0.Footers[0].Paragraphs) != 1 || s0.Footers[0].Paragraphs[0].Blank {
		t.Fatalf("even autoNum footer = %+v", s0.Footers)
	}
	if !s0.PageNum || s0.PageNumDef != nil {
		t.Fatalf("default PageNumDef should collapse: pageNum=%v def=%+v", s0.PageNum, s0.PageNumDef)
	}
	if s0.Blocks[0].PageHiding == nil || !s0.Blocks[0].PageHiding.HidePageNum || s0.Blocks[1].PageHiding != nil {
		t.Fatalf("PageHiding normalization unexpected: b0=%+v b1=%+v", s0.Blocks[0].PageHiding, s0.Blocks[1].PageHiding)
	}
	s1 := nd.Sections[1]
	if !s1.PageNum || s1.PageNumDef == nil || s1.PageNumDef.Pos != "top_right" || s1.PageNumDef.Format != "roman_capital" || s1.PageNumDef.SideChar != "" {
		t.Fatalf("custom PageNumDef = %+v", s1.PageNumDef)
	}
	if ok, msg := Equal(doc, nd); !ok {
		t.Fatalf("Equal(doc, nd) failed: %s", msg)
	}

	diffPH := nd.Normalize()
	diffPH.Sections[0].Blocks[0].PageHiding.HideHeader = true
	if ok, _ := Equal(nd, diffPH); ok {
		t.Fatal("expected pageHiding mismatch")
	}
	diffPN := nd.Normalize()
	diffPN.Sections[1].PageNumDef.Pos = "bottom_left"
	if ok, _ := Equal(nd, diffPN); ok {
		t.Fatal("expected pageNumDef mismatch")
	}
	diffHF := nd.Normalize()
	diffHF.Sections[0].Footers[0].ApplyPage = "odd"
	if ok, _ := Equal(nd, diffHF); ok {
		t.Fatal("expected footers applyPage mismatch")
	}
	diffAN := nd.Normalize()
	diffAN.Sections[0].Footers[0].Paragraphs[0].Runs[0].AutoNum.Format = "roman_small"
	if ok, _ := Equal(nd, diffAN); ok {
		t.Fatal("expected autoNum mismatch")
	}
}

func TestNormalizeVertAlignAndTabs(t *testing.T) {
	doc := &Document{
		Tabs: []TabDef{
			{ID: 5, AutoLeft: true},
			{ID: 9, AutoRight: true, Stops: []TabStop{{Pos: 12000, Type: " RIGHT ", Leader: " DOT "}, {Pos: -10}}},
		},
		Sections: []Section{{Blocks: []Block{
			{Paragraph: &Paragraph{Text: "탭 문단", ParaStyle: &ParaStyle{TabID: 9}}},
			{Table: &Table{Rows: 1, Cols: 3, Cells: []Cell{
				{Row: 0, Col: 0, Text: "위", VertAlign: " TOP "},
				{Row: 0, Col: 1, Text: "가운데", VertAlign: " CENTER "},
				{Row: 0, Col: 2, Text: "아래", VertAlign: "bottom"},
			}}},
		}}},
	}
	nd := doc.Normalize()
	if len(nd.Tabs) != 2 || nd.Tabs[0].ID != 1 || nd.Tabs[1].ID != 2 ||
		nd.Tabs[1].Stops[0] != (TabStop{Pos: 12000, Type: "right", Leader: "dot"}) ||
		nd.Tabs[1].Stops[1] != (TabStop{Pos: 0, Type: "left", Leader: "none"}) {
		t.Fatalf("normalized Tabs = %+v", nd.Tabs)
	}
	if ps := nd.Sections[0].Blocks[0].Paragraph.ParaStyle; ps == nil || ps.TabID != 2 {
		t.Fatalf("remapped TabID = %+v, want 2", ps)
	}
	cells := nd.Sections[0].Blocks[1].Table.Cells
	if cells[0].VertAlign != "top" || cells[1].VertAlign != "" || cells[2].VertAlign != "bottom" {
		t.Fatalf("cell VertAlign = %q/%q/%q", cells[0].VertAlign, cells[1].VertAlign, cells[2].VertAlign)
	}
	if ok, msg := Equal(doc, nd); !ok {
		t.Fatalf("Equal(doc, nd) failed: %s", msg)
	}
	diffTab := nd.Normalize()
	diffTab.Tabs[1].Stops[0].Leader = "solid"
	if ok, _ := Equal(nd, diffTab); ok {
		t.Fatal("expected tab stop mismatch")
	}
	diffVA := nd.Normalize()
	diffVA.Sections[0].Blocks[1].Table.Cells[0].VertAlign = "bottom"
	if ok, _ := Equal(nd, diffVA); ok {
		t.Fatal("expected vertAlign mismatch")
	}
}
