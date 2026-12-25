package docir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFromMarkdown_RolesGolden(t *testing.T) {
	in, err := os.ReadFile(filepath.Join("testdata", "roles.md"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "roles.want.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := FromMarkdown(string(in))
	if got := ToMarkdown(doc); got != string(want) {
		t.Fatalf("ToMarkdown(FromMarkdown(roles.md)) mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	// The rendered Markdown reads back to the same IR.
	if ok, msg := Equal(doc, FromMarkdown(ToMarkdown(doc))); !ok {
		t.Fatalf("markdown round trip: %s", msg)
	}
}

func TestFromMarkdown_Roles(t *testing.T) {
	tests := []struct {
		name string
		md   string
		want Paragraph
	}{
		{"heading", "## 제목", Paragraph{Text: "제목", Heading: 2}},
		{"hash without space is body", "#태그", Paragraph{Text: "#태그"}},
		{"dash bullet", "- 항목", Paragraph{Text: "- 항목", Kind: ParaList}},
		{"star bullet becomes dash", "* 항목", Paragraph{Text: "- 항목", Kind: ParaList}},
		{"plus bullet nested", "    + 항목", Paragraph{Text: "- 항목", Kind: ParaList, Level: 2}},
		{"tab indent", "\t- 항목", Paragraph{Text: "- 항목", Kind: ParaList, Level: 2}},
		{"deep indent clamps", "            - 항목", Paragraph{Text: "- 항목", Kind: ParaList, Level: MaxListLevel}},
		{"ordered dot", "10. 항목", Paragraph{Text: "10. 항목", Kind: ParaList}},
		{"ordered paren", "3) 항목", Paragraph{Text: "3) 항목", Kind: ParaList}},
		{"number without space is body", "2026.12.07 기준", Paragraph{Text: "2026.12.07 기준"}},
		{"bold is not a bullet", "**굵게** 시작", Paragraph{Text: "**굵게** 시작"}},
		{"quote", "> 인용", Paragraph{Text: "인용", Kind: ParaQuote}},
		{"quote without space is body", ">인용", Paragraph{Text: ">인용"}},
		{"code fence", "```sh\n  go test ./...\n```", Paragraph{Text: "  go test ./...", Kind: ParaCode, Lang: "sh"}},
		{"unclosed fence runs to end", "~~~\na\n\nb", Paragraph{Text: "a\n\nb", Kind: ParaCode}},
		{"inline triple backticks is body", "```a``` 본문", Paragraph{Text: "```a``` 본문"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := FromMarkdown(tt.md)
			if len(doc.Sections) != 1 || len(doc.Sections[0].Blocks) != 1 || doc.Sections[0].Blocks[0].Paragraph == nil {
				t.Fatalf("want one paragraph, got %+v", doc.Sections)
			}
			got := doc.Sections[0].Blocks[0].Paragraph
			if ok, msg := equalParagraph(&tt.want, got); !ok {
				t.Fatalf("%s", msg)
			}
			if got.Lang != tt.want.Lang {
				t.Fatalf("lang: got %q, want %q", got.Lang, tt.want.Lang)
			}
		})
	}
}

func TestFromMarkdown_SkipsFrontMatterAndBreaks(t *testing.T) {
	tests := []struct {
		name string
		md   string
		want []string // paragraph texts in order
	}{
		{"toml front matter", "+++\ntitle = \"x\"\n+++\n본문", []string{"본문"}},
		{"yaml front matter", "---\ntitle: x\ntags:\n  - a\n---\n본문", []string{"본문"}},
		{"leading break keeps text", "---\n첫 문단\n---\n둘째", []string{"첫 문단", "둘째"}},
		{"unclosed front matter keeps text", "+++\ntitle = \"x\"", []string{"+++", "title = \"x\""}},
		{"thematic breaks dropped", "a\n***\nb\n- - -\nc\n___", []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, b := range FromMarkdown(tt.md).Sections[0].Blocks {
				if b.Paragraph != nil {
					got = append(got, b.Paragraph.Text)
				}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %q, want %q", got, tt.want)
				}
			}
		})
	}
}

func TestNormalize_RoleFields(t *testing.T) {
	tests := []struct {
		name string
		in   Paragraph
		want Paragraph
	}{
		{"body drops level and lang", Paragraph{Text: "x", Level: 2, Lang: "go"}, Paragraph{Text: "x"}},
		{"code keeps lang", Paragraph{Text: "x", Kind: ParaCode, Lang: " go "}, Paragraph{Text: "x", Kind: ParaCode, Lang: "go"}},
		{"list drops heading", Paragraph{Text: "- x", Kind: ParaList, Heading: 1, Level: 9}, Paragraph{Text: "- x", Kind: ParaList, Level: MaxListLevel}},
		{"unknown kind is body", Paragraph{Text: "x", Kind: ParaKind(42)}, Paragraph{Text: "x"}},
		{"code keeps indent, expands tabs", Paragraph{Text: "\n\n\tif x {  \n\t\ty()\n\t}\n\n", Kind: ParaCode}, Paragraph{Text: "    if x {\n        y()\n    }", Kind: ParaCode}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := normalizeParagraph(&tt.in)
			if !ok {
				t.Fatal("paragraph dropped")
			}
			if ok, msg := equalParagraph(&tt.want, got); !ok {
				t.Fatalf("%s", msg)
			}
			if got.Lang != tt.want.Lang {
				t.Fatalf("lang: got %q, want %q", got.Lang, tt.want.Lang)
			}
		})
	}
}
