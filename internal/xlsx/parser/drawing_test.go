package parser

import (
	"strings"
	"testing"
)

func TestSheetRelsPath(t *testing.T) {
	cases := []struct{ src, want string }{
		{`xl/worksheets/sheet1.xml`, `xl/worksheets/_rels/sheet1.xml.rels`},
		{`xl/worksheets/sheet2.xml`, `xl/worksheets/_rels/sheet2.xml.rels`},
	}
	for _, c := range cases {
		if got := sheetRelsPath(c.src); got != c.want {
			t.Errorf(`sheetRelsPath(%q) = %q, want %q`, c.src, got, c.want)
		}
	}
}

func TestDrawingRelsPath(t *testing.T) {
	if got, want := drawingRelsPath(`xl/drawings/drawing1.xml`), `xl/drawings/_rels/drawing1.xml.rels`; got != want {
		t.Errorf(`drawingRelsPath = %q, want %q`, got, want)
	}
}

func TestNormalizeRelPath(t *testing.T) {
	if got, want := normalizeRelPath(`xl/worksheets/sheet1.xml`, `../drawings/drawing1.xml`), `xl/drawings/drawing1.xml`; got != want {
		t.Errorf(`normalizeRelPath = %q, want %q`, got, want)
	}
}

func TestParseDrawingImages(t *testing.T) {
	media := map[string]string{
		`rId1`: `xl/media/image1.png`,
		`rId2`: `xl/media/image2.jpeg`,
	}
	drawing := `<?xml version="1.0"?>
<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing">
  <xdr:twoCellAnchor>
    <xdr:pic>
      <xdr:blipFill>
        <a:blip r:embed="rId1" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"/>
      </xdr:blipFill>
    </xdr:pic>
  </xdr:twoCellAnchor>
  <xdr:oneCellAnchor>
    <xdr:pic>
      <xdr:blipFill>
        <a:blip r:embed="rId2" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"/>
      </xdr:blipFill>
    </xdr:pic>
  </xdr:oneCellAnchor>
</xdr:wsDr>`
	got := parseDrawingImages(strings.NewReader(drawing), media)
	if len(got) != 2 {
		t.Fatalf(`parseDrawingImages returned %d images, want 2`, len(got))
	}
	if got[0].RID != `rId1` || got[0].Path != `xl/media/image1.png` {
		t.Errorf(`img0 = %+v, want rId1/xl/media/image1.png`, got[0])
	}
	if got[1].RID != `rId2` || got[1].Path != `xl/media/image2.jpeg` {
		t.Errorf(`img1 = %+v, want rId2/xl/media/image2.jpeg`, got[1])
	}
	for _, img := range got {
		if img.Col != -1 || img.Row != -1 {
			t.Errorf(`anchor default = %+v, want Col=Row=-1`, img)
		}
	}
}

func TestParseDrawingImagesMissingBlip(t *testing.T) {
	// A <pic> with no blip embed must be skipped gracefully.
	drawing := `<xdr:wsDr><xdr:pic><xdr:spPr/></xdr:pic></xdr:wsDr>`
	if got := parseDrawingImages(strings.NewReader(drawing), map[string]string{}); len(got) != 0 {
		t.Errorf(`parseDrawingImages returned %d images, want 0`, len(got))
	}
}
