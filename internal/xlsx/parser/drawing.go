package parser

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"sort"
	"strings"

	"narak/internal/xlsx/model"
)

// sheetDrawing extracts the images anchored on a worksheet by following the
// worksheet -> drawing -> media relationship chain inside the OOXML zip.
// Images keep the drawing order; per-cell anchor placement is left to a later
// step, so Col/Row default to -1.
func sheetDrawing(zr *zip.ReadCloser, sheetEntry string) []model.Image {
	drawingPath := drawingForSheet(zr, sheetEntry)
	if drawingPath == "" {
		return nil
	}
	media := relTargets(zr, drawingRelsPath(drawingPath))
	if len(media) == 0 {
		return nil
	}
	base := path.Dir(drawingPath)
	for rid, target := range media {
		media[rid] = strings.TrimPrefix(path.Join(base, target), "./")[0:]
	}
	return drawingImages(zr, drawingPath, media)
}

// drawingForSheet returns the zip path of the drawing referenced by a
// worksheet, or "" when the sheet has no drawing. A sheet with comments or
// form controls also refers to a legacy VML drawing, which holds no DrawingML
// pictures or charts, so .vml targets are passed over. Relationships are
// visited in Id order: ranging over the map picked the VML part on some runs
// and dropped the sheet's images and charts.
func drawingForSheet(zr *zip.ReadCloser, sheetEntry string) string {
	rels := relTargets(zr, sheetRelsPath(sheetEntry))
	ids := make([]string, 0, len(rels))
	for id := range rels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		target := rels[id]
		if strings.Contains(target, "drawing") && !strings.EqualFold(path.Ext(target), ".vml") {
			return normalizeRelPath(sheetEntry, target)
		}
	}
	return ""
}

// sheetRelsPath returns the .rels file next to a worksheet entry.
func sheetRelsPath(sheetEntry string) string {
	return path.Join(path.Dir(sheetEntry), "_rels", path.Base(sheetEntry)+".rels")
}

// drawingRelsPath returns the .rels file next to a drawing entry.
func drawingRelsPath(drawingEntry string) string {
	return path.Join(path.Dir(drawingEntry), "_rels", path.Base(drawingEntry)+".rels")
}

// normalizeRelPath resolves a relationship Target relative to the source
// entry directory into a clean zip path.
func normalizeRelPath(src, target string) string {
	return path.Join(path.Dir(src), target)
}

// drawingImages walks the drawing XML and returns each picture as a model.Image
// resolved through the media relationship map.
func drawingImages(zr *zip.ReadCloser, drawingPath string, media map[string]string) []model.Image {
	zf, ok := findEntry(zr, drawingPath)
	if !ok {
		return nil
	}
	rc, err := zf.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	return parseDrawingImages(rc, media)
}

func parseDrawingImages(r io.Reader, media map[string]string) []model.Image {
	var out []model.Image
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "pic" {
			continue
		}
		if img, ok := parsePic(dec, media); ok {
			out = append(out, img)
		}
	}
	return out
}

// parsePic reads one <xdr:pic> subtree, keeping the embed relationship id and
// the resolved media path. It stops at the matching </xdr:pic>.
func parsePic(dec *xml.Decoder, media map[string]string) (model.Image, bool) {
	img := model.Image{Col: -1, Row: -1}
	for {
		tok, err := dec.Token()
		if err != nil {
			return img, false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "blip" {
				continue
			}
			for _, a := range t.Attr {
				if a.Name.Local == "embed" {
					img.RID = a.Value
				}
			}
		case xml.EndElement:
			if t.Name.Local != "pic" {
				continue
			}
			ip, ok := media[img.RID]
			if !ok {
				return img, false
			}
			img.Path = ip
			return img, true
		}
	}
}
