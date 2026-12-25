package pae

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"narak"
	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/markdown"
	"narak/internal/xls/cfb"
)

const hwpCorpus = "testdata/hwp-family"

func hwp3CorpusPath() string {
	return filepath.Join("..", "..", "..", "internal", "hwp3", "testdata", "hwp3-empty-cell.hwp")
}

const imageBMPHash = "dfc98c6df0f7cbbf7ae253a1e0a32fda732b3f2a0c0093fb4867bc52a779a9ea"

func TestPAE_HWPFamily_ReviewedCorpus_Spec(t *testing.T) {
	for _, tc := range []struct{ name, input string }{
		{"table-001.hwp", filepath.Join(hwpCorpus, "table-001.hwp")},
		{"test-image.hwpx", filepath.Join(hwpCorpus, "test-image.hwpx")},
		{"hwp3-empty-cell.hwp", hwp3CorpusPath()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join(hwpCorpus, tc.name+".want.md"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := narak.ToMarkdown(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			normalize := func(s string) string {
				return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
			}
			if normalize(got) != normalize(string(want)) {
				t.Fatalf("Markdown differs from reviewed fixture:\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

func TestPAE_HWPFamily_CorpusStructure_Spec(t *testing.T) {
	doc, err := narak.Read(filepath.Join(hwpCorpus, "table-001.hwp"))
	if err != nil {
		t.Fatal(err)
	}
	var headerMerges int
	for _, section := range doc.Sections {
		for _, block := range section.Blocks {
			if block.Table == nil {
				continue
			}
			for _, cell := range block.Table.Cells {
				if cell.Row == 0 && cell.Col == 1 && cell.ColSpan == 3 && cell.Text == "5월" {
					headerMerges++
				}
			}
		}
	}
	if headerMerges != 1 {
		t.Fatalf("5월 header spans = %d matching merges, want 1", headerMerges)
	}
	doc, err = narak.Read(filepath.Join(hwpCorpus, "test-image.hwpx"))
	if err != nil {
		t.Fatal(err)
	}
	images := 0
	for _, section := range doc.Sections {
		for _, block := range section.Blocks {
			if block.Image == nil {
				continue
			}
			images++
			got := fmt.Sprintf("%x", sha256.Sum256(block.Image.Data))
			if got != imageBMPHash {
				t.Fatalf("image %d bytes differ from the referenced BMP", images)
			}
		}
	}
	if images != 5 {
		t.Fatalf("image references = %d, want 5", images)
	}
}

func TestPAE_HWPToHWPX_CorpusStructure_Spec(t *testing.T) {
	t.Run("reviewed table", func(t *testing.T) {
		input := filepath.Join(hwpCorpus, "table-001.hwp")
		src, err := narak.Read(input)
		if err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "table.hwpx")
		if err := narak.Convert(input, out); err != nil {
			t.Fatal(err)
		}
		dst, err := narak.Read(out)
		if err != nil {
			t.Fatal(err)
		}
		want, got := corpusTable(t, src), corpusTable(t, dst)
		if got.Rows != want.Rows || got.Cols != want.Cols {
			t.Fatalf("table size = %dx%d, want %dx%d", got.Rows, got.Cols, want.Rows, want.Cols)
		}
		if len(got.Cells) != len(want.Cells) {
			t.Fatalf("table has %d cells, want %d", len(got.Cells), len(want.Cells))
		}
		for i, b := range want.Cells {
			a := got.Cells[i]
			if a.Row != b.Row || a.Col != b.Col || a.RowSpan != b.RowSpan || a.ColSpan != b.ColSpan || a.Text != b.Text {
				t.Fatalf("cell %d = (%d,%d) span %dx%d %q, want (%d,%d) span %dx%d %q",
					i, a.Row, a.Col, a.RowSpan, a.ColSpan, a.Text, b.Row, b.Col, b.RowSpan, b.ColSpan, b.Text)
			}
		}
	})

	t.Run("reviewed images through HWP", func(t *testing.T) {
		src, err := narak.Read(filepath.Join(hwpCorpus, "test-image.hwpx"))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		input, out := filepath.Join(dir, "images.hwp"), filepath.Join(dir, "images.hwpx")
		if err := narak.Write(input, src); err != nil {
			t.Fatal(err)
		}
		if err := narak.Convert(input, out); err != nil {
			t.Fatal(err)
		}
		dst, err := narak.Read(out)
		if err != nil {
			t.Fatal(err)
		}
		var images int
		for _, section := range dst.Sections {
			for _, block := range section.Blocks {
				if block.Image != nil {
					images++
					if got := fmt.Sprintf("%x", sha256.Sum256(block.Image.Data)); got != imageBMPHash {
						t.Errorf("image %d digest = %s, want %s", images, got, imageBMPHash)
					}
				}
			}
		}
		if images != 5 {
			t.Errorf("decoded image references = %d, want 5", images)
		}
		if got, want := corpusBodyText(dst), corpusBodyText(src); got != want {
			t.Errorf("body text = %q, want %q", got, want)
		}
	})
}

func corpusBodyText(doc *docir.Document) string {
	var text strings.Builder
	for _, section := range doc.Sections {
		for _, block := range section.Blocks {
			if block.Paragraph != nil {
				text.WriteString(block.Paragraph.Text)
				text.WriteByte('\n')
			}
		}
	}
	return text.String()
}

func corpusTable(t *testing.T, doc *docir.Document) *docir.Table {
	t.Helper()
	var table *docir.Table
	for _, section := range doc.Sections {
		for _, block := range section.Blocks {
			if block.Table != nil {
				if table != nil {
					t.Fatal("table corpus should contain a single top-level table")
				}
				table = block.Table
			}
		}
	}
	if table == nil {
		t.Fatal("table corpus contains no table")
	}
	return table
}

func TestPAE_HWPFamily_CorpusAttachment_Spec(t *testing.T) {
	input, err := filepath.Abs(filepath.Join(hwpCorpus, "test-image.hwpx"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	cmd := exec.Command("go", "run", "./cmd/nk", "-i", "-ocr-url", "", "-ocr-model", "", "-o", out, input)
	cmd.Dir = filepath.Join("..", "..", "..")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("nk attachment extraction: %v: %s", err, output)
	}
	const link = "assets/test-image/image1.bmp"
	md, err := os.ReadFile(filepath.Join(out, "test-image.hwpx.md"))
	if err != nil || !strings.Contains(string(md), "![image1.bmp]("+link+")") {
		t.Fatalf("Markdown link missing: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(link)))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != imageBMPHash {
		t.Fatalf("extracted image digest = %s, want %s", got, imageBMPHash)
	}
}

func TestPAE_HWPFamily_CorpusRoundTrip_Spec(t *testing.T) {
	for _, name := range []string{"table-001.hwp", "test-image.hwpx"} {
		t.Run(name, func(t *testing.T) {
			doc, err := narak.Read(filepath.Join(hwpCorpus, name))
			if err != nil {
				t.Fatal(err)
			}
			codec, err := narak.CodecFor(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := docir.VerifyRoundTrip(codec, doc); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPAE_HWPFamily_CorpusProtectedInputs_Spec(t *testing.T) {
	header := make([]byte, 256)
	copy(header, "HWP Document File")
	binary.LittleEndian.PutUint32(header[32:], 0x05000500)
	binary.LittleEndian.PutUint32(header[36:], 2)
	cfbWriter := cfb.NewWriter()
	if err := cfbWriter.AddStream("FileHeader", header); err != nil {
		t.Fatal(err)
	}
	encrypted, err := cfbWriter.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	oldProtected, err := os.ReadFile(hwp3CorpusPath())
	if err != nil {
		t.Fatal(err)
	}
	// The HWP 3.0 document information begins after its 30-byte signature.
	binary.LittleEndian.PutUint16(oldProtected[30+96:], 1)
	var buffer bytes.Buffer
	zipWriter := zip.NewWriter(&buffer)
	if err := docir.AddZipEntry(zipWriter, "mimetype", zip.Store, []byte("application/hwp+zip")); err != nil {
		t.Fatal(err)
	}
	entry, err := zipWriter.CreateHeader(&zip.FileHeader{Name: "Contents/section0.xml", Method: zip.Store, Flags: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("fixture payload")); err != nil {
		t.Fatal(err)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"password.hwp", encrypted},
		{"password-hwp3.hwp", oldProtected},
		{"password.hwpx", buffer.Bytes()},
		{"fasoo.hwp", []byte("<!-- FasooSecureContainer -->")},
		{"drmone.hwpx", []byte("DRMONE wrapper")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, out := t.TempDir(), t.TempDir()
			src := filepath.Join(input, tc.name)
			if err := os.WriteFile(src, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			want := &detect.Error{Kind: detect.KindProtected}
			if got, err := narak.ToMarkdown(src); got != "" || !errors.Is(err, want) {
				t.Fatalf("ToMarkdown = %q, %v; want protected error", got, err)
			}
			if err := markdown.ConvertFile(src, out); !errors.Is(err, want) {
				t.Fatalf("ConvertFile = %v, want protected error", err)
			}
			entries, err := os.ReadDir(out)
			if err != nil || len(entries) != 0 {
				t.Fatalf("protected input produced output: %v, %v", entries, err)
			}
		})
	}
}
