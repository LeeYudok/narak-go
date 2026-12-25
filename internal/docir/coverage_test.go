package docir

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"narak/internal/xlsx/model"
)

type roundTripStep struct {
	data string
	err  error
}

type roundTripCodec struct {
	encodes []roundTripStep
	decoded *Document
	err     error
}

func (c *roundTripCodec) Format() string { return "test" }

func (c *roundTripCodec) Encode(*Document) ([]byte, error) {
	step := c.encodes[0]
	c.encodes = c.encodes[1:]
	return []byte(step.data), step.err
}

func (c *roundTripCodec) Decode([]byte) (*Document, error) { return c.decoded, c.err }

func TestVerifyRoundTrip(t *testing.T) {
	doc := FromMarkdown("# Title")
	problem := errors.New("codec failure")
	same := roundTripStep{data: "canonical"}
	other := roundTripStep{data: "different"}
	fail := roundTripStep{err: problem}

	for _, tc := range []struct {
		name    string
		steps   []roundTripStep
		decoded *Document
		decode  error
		want    string
		cause   error
	}{
		{"success", []roundTripStep{same, same, same}, doc, nil, "", nil},
		{"first encode", []roundTripStep{fail}, doc, nil, "encode #1", problem},
		{"second encode", []roundTripStep{same, fail}, doc, nil, "encode #2", problem},
		{"non-deterministic", []roundTripStep{same, other}, doc, nil, "non-deterministic encode", nil},
		{"decode", []roundTripStep{same, same}, nil, problem, "decode:", problem},
		{"content", []roundTripStep{same, same}, FromMarkdown("Other"), nil, "round-trip mismatch", nil},
		{"re-encode", []roundTripStep{same, same, fail}, doc, nil, "re-encode:", problem},
		{"fixed point", []roundTripStep{same, same, other}, doc, nil, "fixed-point mismatch", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			codec := &roundTripCodec{encodes: tc.steps, decoded: tc.decoded, err: tc.decode}
			err := VerifyRoundTrip(codec, doc)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Fatalf("error = %v, want wrapped %v", err, tc.cause)
			}
			if len(codec.encodes) != 0 {
				t.Fatalf("skipped %d encode steps", len(codec.encodes))
			}
		})
	}
}

func TestAddZipEntry(t *testing.T) {
	makeArchive := func() []byte {
		t.Helper()
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		if err := AddZipEntry(zw, "relative/data.txt", zip.Deflate, []byte("한글")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	data := makeArchive()
	if !bytes.Equal(data, makeArchive()) {
		t.Fatal("archive bytes changed between encodes")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("entries = %d", len(zr.File))
	}
	entry := zr.File[0]
	if entry.Name != "relative/data.txt" || !entry.Modified.Equal(DeterministicModTime) {
		t.Fatalf("unexpected ZIP metadata: %+v", entry.FileHeader)
	}
	r, err := entry.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	body, err := io.ReadAll(r)
	if err != nil || string(body) != "한글" {
		t.Fatalf("entry = %q, %v", body, err)
	}
	if err := AddZipEntry(zip.NewWriter(io.Discard), "entry", 999, nil); !errors.Is(err, zip.ErrAlgorithm) {
		t.Fatalf("unknown method error = %v", err)
	}
}

func TestSheetToTable(t *testing.T) {
	sheet := &model.Sheet{
		Rows: []model.Row{
			{{Col: 0, Text: "header"}, {Col: 2, Text: "unit"}},
			{{Col: 2, Text: "kg"}},
		},
		Merges: []model.MergeRange{{R0: 0, C0: 0, R1: 1, C1: 1}},
	}
	want := &Table{Rows: 2, Cols: 3, Cells: []Cell{
		{Row: 0, Col: 0, RowSpan: 2, ColSpan: 2, Text: "header"},
		{Row: 0, Col: 2, RowSpan: 1, ColSpan: 1, Text: "unit"},
		{Row: 1, Col: 2, RowSpan: 1, ColSpan: 1, Text: "kg"},
	}}
	if got := SheetToTable(sheet); !reflect.DeepEqual(got, want) {
		t.Fatalf("table = %+v, want %+v", got, want)
	}
}

func TestAutoColumnWidths(t *testing.T) {
	table := &Table{Cols: 2, Cells: []Cell{
		{Col: 0, Text: "1"},
		{Col: 0, ColSpan: 2, Text: "a merged header ignored when sizing"},
		{Col: 1, Paragraphs: []Paragraph{{Text: "한글"}, {Text: "日本語abc"}}},
	}}
	for _, tc := range []struct {
		total int
		want  []int
	}{
		{6000, []int{3000, 3000}},
		{10000, []int{3363, 6637}},
	} {
		if got := AutoColumnWidths(table, tc.total); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("widths for %d = %v, want %v", tc.total, got, tc.want)
		}
	}
	if got := AutoColumnWidths(&Table{}, 10000); len(got) != 0 {
		t.Errorf("empty table widths = %v", got)
	}
}

func TestSharedWriterHelpers(t *testing.T) {
	if got := EscapeXML("<한글 & \"'\" >"); got != "&lt;한글 &amp; &#34;&#39;&#34; &gt;" {
		t.Errorf("escaped XML = %q", got)
	}
	src := filepath.Join("in", "report.HWP")
	for _, tc := range []struct{ dir, want string }{
		{"", filepath.Join("in", "report.hwp.md")},
		{"out", filepath.Join("out", "report.hwp.md")},
	} {
		if got := MarkdownOutPath(src, tc.dir); got != tc.want {
			t.Errorf("output path = %q, want %q", got, tc.want)
		}
	}
}
