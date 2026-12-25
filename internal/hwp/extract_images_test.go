package hwp

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"narak/internal/docir"
)

func TestDocumentExtractImages(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	ir := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "구성도"}},
					{Image: &docir.Image{Format: "png", Data: pngBuf.Bytes()}},
				},
			},
		},
	}
	encoded, err := Codec{}.Encode(ir)
	if err != nil {
		t.Fatalf("encode hwp: %v", err)
	}
	doc, err := Parse(encoded)
	if err != nil {
		t.Fatalf("parse hwp: %v", err)
	}
	imgs := doc.ExtractImages()
	if len(imgs) != 1 {
		t.Fatalf("ExtractImages len = %d, want 1", len(imgs))
	}
	if imgs[0].Ext != "png" {
		t.Fatalf("Ext = %q, want png", imgs[0].Ext)
	}
	if !bytes.Equal(imgs[0].Data, pngBuf.Bytes()) {
		t.Fatalf("extracted PNG bytes mismatch (got %d bytes, want %d)", len(imgs[0].Data), pngBuf.Len())
	}

	var nilDoc *Document
	if got := nilDoc.ExtractImages(); len(got) != 0 {
		t.Fatalf("nil doc ExtractImages = %d, want 0", len(got))
	}
}
