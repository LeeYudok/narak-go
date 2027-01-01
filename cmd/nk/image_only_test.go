package main

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/hwp"
	"narak/internal/hwpx"
	"narak/internal/markdown"
	"narak/internal/pdf"
)

// 1x1 PNG
var imageOnlyPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89" +
	"\x00\x00\x00\rIDATx\x9cc\xf8\xcf\xc0\xf0\x1f\x00\x05\x00\x01\xff\x89\x99=\x1d\x00\x00\x00\x00IEND\xaeB`\x82")

// writeImageDocx writes a DOCX with one empty paragraph and the images of doc.
// docx.WriteFile does not store images, so the parts are written by hand.
func writeImageDocx(path string, doc *docir.Document) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`},
		{"word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p/></w:body></w:document>`},
	}
	for _, b := range doc.Sections[0].Blocks {
		if b.Image != nil {
			parts = append(parts, struct{ name, body string }{"word/media/image1." + b.Image.Format, string(b.Image.Data)})
		}
	}
	for _, p := range parts {
		w, err := zw.Create(p.name)
		if err == nil {
			_, err = w.Write([]byte(p.body))
		}
		if err != nil {
			return errors.Join(err, f.Close())
		}
	}
	return errors.Join(zw.Close(), f.Close())
}

// 글 없이 그림만 있는 문서는 -i 로 변환되고, -i 가 없으면 -i 를 알려 주며 실패한다.
func TestPAE_NK_ImageOnlyDocument_Spec(t *testing.T) {
	pic := &docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Image: &docir.Image{Format: "png", Data: imageOnlyPNG, Width: 7200, Height: 7200}},
	}}}}
	blank := &docir.Document{Sections: []docir.Section{{Name: "section0", Blocks: []docir.Block{
		{Paragraph: &docir.Paragraph{}},
	}}}}
	formats := []struct {
		ext   string
		write func(string, *docir.Document) error
	}{
		{".hwp", hwp.WriteFile},
		{".hwpx", hwpx.WriteFile},
		{".docx", writeImageDocx},
	}
	for _, f := range formats {
		t.Run(f.ext, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "pic"+f.ext)
			empty := filepath.Join(dir, "blank"+f.ext)
			if err := errors.Join(f.write(src, pic), f.write(empty, blank)); err != nil {
				t.Fatal(err)
			}

			out := filepath.Join(dir, "out")
			if err := runConvert([]string{"-i", "-m", "-o", out, src}); err != nil {
				t.Fatalf("nk -i -m: %v", err)
			}
			md, err := os.ReadFile(filepath.Join(out, "pic"+f.ext+".md"))
			if err != nil {
				t.Fatal(err)
			}
			_, link, ok := strings.Cut(string(md), "](")
			link, _, _ = strings.Cut(link, ")")
			if !ok || !strings.HasPrefix(string(md), "---\n") {
				t.Fatalf("Markdown has no front matter or image link:\n%s", md)
			}
			if img, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(link))); err != nil || string(img) != string(imageOnlyPNG) {
				t.Errorf("linked image %q: %d bytes, err %v, want the source picture", link, len(img), err)
			}

			noImages := filepath.Join(dir, "no-images")
			err = runConvert([]string{"-o", noImages, src})
			if !errors.Is(err, markdown.ErrEmptyOutput) || !strings.Contains(err.Error(), "-i") {
				t.Errorf("nk without -i = %v, want ErrEmptyOutput that suggests -i", err)
			}

			blankOut := filepath.Join(dir, "blank-out")
			err = runConvert([]string{"-i", "-m", "-o", blankOut, empty})
			if !errors.Is(err, markdown.ErrEmptyOutput) || strings.Contains(err.Error(), "-i") {
				t.Errorf("nk -i -m on a blank document = %v, want plain ErrEmptyOutput", err)
			}
			for _, d := range []string{noImages, blankOut} {
				if left, _ := os.ReadDir(d); len(left) != 0 {
					t.Errorf("%s keeps %d entries after a failed conversion", filepath.Base(d), len(left))
				}
			}
		})
	}
}

func TestPAE_NK_PDFImageFlag_Spec(t *testing.T) {
	for _, text := range []string{"", "Section text"} {
		dir := t.TempDir()
		src := filepath.Join(dir, "page.pdf")
		doc := &docir.Document{Sections: []docir.Section{{Blocks: []docir.Block{
			{Paragraph: &docir.Paragraph{Text: text}},
			{Image: &docir.Image{Format: "png", Data: imageOnlyPNG, Width: 7200, Height: 7200}},
		}}}}
		if err := pdf.WriteFile(src, doc); err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{"", "-i", "-images"} {
			out := t.TempDir()
			args := []string{"-o", out}
			if flag != "" {
				args = append(args, flag)
			}
			err := runConvert(append(args, src))
			files, readErr := os.ReadDir(out)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if text == "" && flag == "" {
				if !errors.Is(err, markdown.ErrEmptyOutput) || !strings.Contains(err.Error(), "-i") || len(files) != 0 {
					t.Fatalf("scan without -i: %v, %v", err, files)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			md, err := os.ReadFile(filepath.Join(out, "page.pdf.md"))
			if err != nil || !strings.Contains(string(md), text) {
				t.Fatalf("text: %s, %v", md, err)
			}
			if flag == "" {
				if len(files) != 1 || strings.Contains(string(md), "![") {
					t.Fatalf("unexpected images: %v %s", files, md)
				}
			} else if _, err := os.Stat(filepath.Join(out, "page_img_1.png")); err != nil || len(files) != 2 || strings.Count(string(md), "](page_img_1.png)") != 1 {
				t.Fatalf("%s: %v %s %v", flag, files, md, err)
			}
		}
	}
}
