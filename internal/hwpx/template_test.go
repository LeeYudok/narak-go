package hwpx

import (
	"strings"
	"testing"

	"narak/internal/docir"
)

func TestMergeTemplate(t *testing.T) {
	tplDoc := &docir.Document{
		Sections: []docir.Section{{
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "사업명: {{project}}"}},
			},
		}},
	}
	tplBytes, err := (Codec{}).Encode(tplDoc)
	if err != nil {
		t.Fatalf("encode template: %v", err)
	}

	bodyDoc := &docir.Document{
		Sections: []docir.Section{{
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "Ⅰ. 자료 목록", Heading: 1}},
				{Table: tableOf([]string{"구분", "내용"}, []string{"보관", "문서자료"})},
			},
		}},
	}

	merged, err := MergeTemplate(tplBytes, bodyDoc, map[string]string{"project": "자료실 정비"})
	if err != nil {
		t.Fatalf("MergeTemplate: %v", err)
	}

	got, err := (Codec{}).Decode(merged)
	if err != nil {
		t.Fatalf("decode merged: %v", err)
	}
	md := docir.ToMarkdown(got)
	if !strings.Contains(md, "사업명: 자료실 정비") {
		t.Fatalf("template var not replaced:\n%s", md)
	}
	if !strings.Contains(md, "Ⅰ. 자료 목록") || !strings.Contains(md, "문서자료") {
		t.Fatalf("body content missing:\n%s", md)
	}
}

func TestTemplateSlotsAndFill(t *testing.T) {
	tplDoc := &docir.Document{
		Sections: []docir.Section{{
			Blocks: []docir.Block{
				{Paragraph: &docir.Paragraph{Text: "사업명: {{project}}, 일자: {{date}}, 반복: {{project}}"}},
			},
		}},
	}
	tplBytes, err := (Codec{}).Encode(tplDoc)
	if err != nil {
		t.Fatalf("encode template: %v", err)
	}
	slots, err := TemplateSlots(tplBytes)
	if err != nil {
		t.Fatalf("TemplateSlots: %v", err)
	}
	if len(slots) != 2 || slots[0] != "project" || slots[1] != "date" {
		t.Fatalf("slots = %v, want [project date]", slots)
	}
	filled, err := MergeTemplate(tplBytes, nil, map[string]string{"project": "자료실", "date": "2025.03.01"})
	if err != nil {
		t.Fatalf("MergeTemplate(nil): %v", err)
	}
	got, err := (Codec{}).Decode(filled)
	if err != nil {
		t.Fatalf("decode filled: %v", err)
	}
	md := docir.ToMarkdown(got)
	if !strings.Contains(md, "사업명: 자료실, 일자: 2025.03.01, 반복: 자료실") {
		t.Fatalf("filled content mismatch:\n%s", md)
	}
}
