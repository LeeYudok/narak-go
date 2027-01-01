package pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
)

type PageImage struct {
	Page      int
	Extension string
	Data      []byte
}

type pageImage struct {
	pixels image.Image
	jpeg   []byte
}

// TextlessPageImages extracts images on pages without readable text in page order.
func (d *Document) TextlessPageImages() ([]PageImage, []string, error) {
	pages, err := d.Pages()
	if err != nil {
		return nil, nil, err
	}
	var out []PageImage
	var warnings []string
	for i, page := range pages {
		if len(d.pageRuns(page).runs) != 0 {
			continue
		}
		images, skipped := d.pageImages(page, i+1)
		warnings = append(warnings, skipped...)
		for _, im := range images {
			data, ext, err := im.encoded()
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("pdf: page %d: encode image: %v", i+1, err))
				continue
			}
			out = append(out, PageImage{Page: i + 1, Extension: ext, Data: data})
		}
	}
	return out, warnings, nil
}

func (im pageImage) encoded() ([]byte, string, error) {
	if im.jpeg != nil {
		return im.jpeg, "jpg", nil
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, im.pixels); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "png", nil
}

// hasPageImage checks resource metadata without decoding the image pixels.
func (d *Document) hasPageImage(page Dict) bool {
	res, ok := pageResourceRef(d, page, "XObject")
	if !ok {
		return false
	}
	xobj, err := resolveDict(d, res)
	if err != nil {
		return false
	}
	for _, ref := range xobj {
		o, err := d.resolveRef(ref)
		if err != nil {
			continue
		}
		if s, ok := o.asStream(); ok {
			if sub, _ := resolveName(d, s.Dict["Subtype"]); sub == "Image" {
				return true
			}
		}
	}
	return false
}

func (d *Document) pageImages(page Dict, pageNo int) ([]pageImage, []string) {
	res, ok := pageResourceRef(d, page, "XObject")
	if !ok {
		return nil, nil
	}
	xobj, err := resolveDict(d, res)
	if err != nil {
		return nil, nil
	}
	// Visit XObjects in resource-name order: Dict is a map, and ranging over it
	// directly would number the extracted images differently on every run.
	names := make([]string, 0, len(xobj))
	for name := range xobj {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []pageImage
	var warnings []string
	for _, name := range names {
		o, err := d.resolveRef(xobj[name])
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("pdf: page %d image /%s: resolve ref: %v", pageNo, name, err))
			continue
		}
		s, ok := o.asStream()
		if !ok {
			continue
		}
		sub, _ := resolveName(d, s.Dict["Subtype"])
		if sub != "Image" {
			continue
		}
		if s.Codec == "jpg" {
			out = append(out, pageImage{jpeg: bytes.Clone(s.Data)})
			continue
		}
		img, err := decodePDFImage(d, s)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("pdf: page %d image /%s: decode: %v", pageNo, name, err))
			continue
		}
		out = append(out, pageImage{pixels: img})
	}
	return out, warnings
}

// decodePDFImage turns a PDF image stream into a Go image.Image.
func decodePDFImage(d *Document, s *Stream) (image.Image, error) {
	w := intOf(s.Dict["Width"])
	h := intOf(s.Dict["Height"])
	bpc := intOf(s.Dict["BitsPerComponent"])
	data := s.Data
	if w <= 0 || h <= 0 || (bpc != 8 && bpc != 1) {
		return nil, fmt.Errorf("pdf: unsupported image geometry %dx%d bpc=%d", w, h, bpc)
	}
	cs, _ := resolveName(d, s.Dict["ColorSpace"])
	if bpc == 1 {
		if cs == "" || cs == "DeviceGray" || cs == "G" || cs == "CalGray" {
			return monoImage(w, h, data)
		}
		return nil, fmt.Errorf("pdf: unsupported image geometry %dx%d bpc=%d cs=%q", w, h, bpc, cs)
	}
	switch cs {
	case "DeviceRGB", "RGB", "CalRGB":
		return opaqueRGB(3, w, h, data)
	case "DeviceGray", "G", "CalGray":
		return grayImage(1, w, h, data)
	case "DeviceCMYK", "CMYK":
		return cmykImage(w, h, data)
	default:
		return nil, fmt.Errorf("pdf: unsupported image color space %q", cs)
	}
}

func monoImage(w, h int, data []byte) (image.Image, error) {
	stride := (w + 7) / 8
	need := stride * h
	if len(data) < need {
		return nil, fmt.Errorf("pdf: image data too short (%d<%d)", len(data), need)
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := data[y*stride : (y+1)*stride]
		for x := 0; x < w; x++ {
			bit := (row[x/8] >> uint(7-(x%8))) & 1
			v := uint8(0)
			if bit != 0 {
				v = 255
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
	return img, nil
}

func grayImage(comps, w, h int, data []byte) (image.Image, error) {
	need := w * h * comps
	if len(data) < need {
		return nil, fmt.Errorf("pdf: image data too short (%d<%d)", len(data), need)
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	k := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{Y: data[k]})
			k += comps
		}
	}
	return img, nil
}

func opaqueRGB(comps, w, h int, data []byte) (image.Image, error) {
	need := w * h * comps
	if len(data) < need {
		return nil, fmt.Errorf("pdf: image data too short (%d<%d)", len(data), need)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	k := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: data[k], G: data[k+1], B: data[k+2], A: 255})
			k += comps
		}
	}
	return img, nil
}

// cmykImage converts a DeviceCMYK image to RGB (naive inversion, adequate for
// a readable extraction).
func cmykImage(w, h int, data []byte) (image.Image, error) {
	need := w * h * 4
	if len(data) < need {
		return nil, fmt.Errorf("pdf: CMYK image data too short")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	k := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := float64(data[k]) / 255
			m := float64(data[k+1]) / 255
			ye := float64(data[k+2]) / 255
			kk := float64(data[k+3]) / 255
			k += 4
			r := uint8((1 - c) * (1 - kk) * 255)
			g := uint8((1 - m) * (1 - kk) * 255)
			bl := uint8((1 - ye) * (1 - kk) * 255)
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: bl, A: 255})
		}
	}
	return img, nil
}

// savedImage is one page image written to disk: its file name (relative) and
// the document-wide number used in that name.
type savedImage struct {
	Name string
	N    int
}

// writePageImages saves page images as PNG or JPEG files into dir and returns
// the images it wrote, in order, with a warning for every image it had to
// skip. pageNo is the 1-based page number used in the warnings.
func writePageImages(d *Document, page Dict, pageNo int, dir, stem string, counter *int) ([]savedImage, []string) {
	var saved []savedImage
	imgs, warnings := d.pageImages(page, pageNo)
	for _, im := range imgs {
		*counter++
		data, ext, err := im.encoded()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("pdf: page %d: encode image: %v", pageNo, err))
			continue
		}
		name := fmt.Sprintf("%s_img_%d.%s", stem, *counter, ext)
		full := filepath.Join(dir, name)
		if err := os.WriteFile(full, data, 0o666); err != nil {
			warnings = append(warnings, fmt.Sprintf("pdf: page %d image %s: write %s: %v", pageNo, name, ext, err))
			continue
		}
		saved = append(saved, savedImage{Name: name, N: *counter})
	}
	return saved, warnings
}
