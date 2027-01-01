package pdf

import (
	"image/color"
	"testing"
)

func TestDecodePDFImageRGB(t *testing.T) {
	s := &Stream{Dict: Dict{
		"Width":            numberObject(float64(2)),
		"Height":           numberObject(float64(2)),
		"BitsPerComponent": numberObject(float64(8)),
		"ColorSpace":       nameObject("DeviceRGB"),
	}, Data: []byte{
		255, 0, 0,
		0, 255, 0,
		0, 0, 255,
		255, 255, 255,
	}}
	img, err := decodePDFImage(&Document{}, s)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Dx(); got != 2 {
		t.Fatalf("width=%d want 2", got)
	}
	if got := img.Bounds().Dy(); got != 2 {
		t.Fatalf("height=%d want 2", got)
	}
	r, g, b, a := color.RGBAModel.Convert(img.At(0, 0)).(color.RGBA).RGBA()
	if r != 0xFFFF || g != 0 || b != 0 || a != 0xFFFF {
		t.Fatalf("pixel(0,0)=%d,%d,%d,%d want 65535,0,0,65535", r, g, b, a)
	}
}

func TestDecodePDFImageGray(t *testing.T) {
	s := &Stream{Dict: Dict{
		"Width":            numberObject(float64(2)),
		"Height":           numberObject(float64(1)),
		"BitsPerComponent": numberObject(float64(8)),
		"ColorSpace":       nameObject("DeviceGray"),
	}, Data: []byte{0, 255}}
	img, err := decodePDFImage(&Document{}, s)
	if err != nil {
		t.Fatal(err)
	}
	g := color.GrayModel.Convert(img.At(0, 0)).(color.Gray)
	if g.Y != 0 {
		t.Fatalf("gray pixel(0,0)=%d want 0", g.Y)
	}
	g = color.GrayModel.Convert(img.At(1, 0)).(color.Gray)
	if g.Y != 255 {
		t.Fatalf("gray pixel(1,0)=%d want 255", g.Y)
	}
}

func TestDecodePDFImageShortData(t *testing.T) {
	s := &Stream{Dict: Dict{
		"Width":            numberObject(float64(2)),
		"Height":           numberObject(float64(2)),
		"BitsPerComponent": numberObject(float64(8)),
		"ColorSpace":       nameObject("DeviceRGB"),
	}, Data: []byte{1, 2, 3}}
	if _, err := decodePDFImage(&Document{}, s); err == nil {
		t.Fatal("expected error for short image data")
	}
}

func TestDecodePDFImageUnsupportedCS(t *testing.T) {
	s := &Stream{Dict: Dict{
		"Width":            numberObject(float64(1)),
		"Height":           numberObject(float64(1)),
		"BitsPerComponent": numberObject(float64(8)),
		"ColorSpace":       nameObject("Indexed"),
	}, Data: []byte{1, 2, 3}}
	if _, err := decodePDFImage(&Document{}, s); err == nil {
		t.Fatal("expected error for unsupported color space")
	}
}

func TestDecodePDFImageCMYK(t *testing.T) {
	s := &Stream{Dict: Dict{
		"Width": numberObject(float64(2)), "Height": numberObject(float64(1)), "BitsPerComponent": numberObject(float64(8)),
		"ColorSpace": nameObject("DeviceCMYK"),
	}, Data: []byte{255, 0, 0, 0, 0, 0, 0, 255}}
	im, err := decodePDFImage(&Document{}, s)
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.RGBA{{G: 255, B: 255, A: 255}, {A: 255}} {
		if got := color.RGBAModel.Convert(im.At(x, 0)); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
	s.Data = s.Data[:4]
	if _, err := decodePDFImage(&Document{}, s); err == nil {
		t.Error("short CMYK stream accepted")
	}
}

func TestPAE_PDF_Decode1BitMonoImage_Spec(t *testing.T) {
	// 4x2 monochrome bitmap: row0 = 1010_0000 (0xA0), row1 = 0101_0000 (0x50)
	s := &Stream{Dict: Dict{
		"Width":            numberObject(float64(4)),
		"Height":           numberObject(float64(2)),
		"BitsPerComponent": numberObject(float64(1)),
		"ColorSpace":       nameObject("DeviceGray"),
	}, Data: []byte{0xA0, 0x50}}
	img, err := decodePDFImage(&Document{}, s)
	if err != nil {
		t.Fatalf("decodePDFImage(bpc=1): %v", err)
	}
	wantRow0 := []uint8{255, 0, 255, 0}
	for x, want := range wantRow0 {
		if got := color.GrayModel.Convert(img.At(x, 0)).(color.Gray).Y; got != want {
			t.Errorf("pixel(%d,0) = %d, want %d", x, got, want)
		}
	}
}
