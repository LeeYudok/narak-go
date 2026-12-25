package pdf

import (
	"bytes"
	"compress/zlib"
	"image/png"

	"narak/internal/docir"
)

// maxImagePixels 는 다시 압축할 PNG 의 픽셀 수 상한이다(메모리 보호).
const maxImagePixels = 40_000_000

type pdfImage struct {
	w, h       int
	colorSpace string
	filter     string
	data       []byte
}

// decodeImage 는 IR 그림을 PDF 그림 객체로 바꾼다. JPEG(회색·RGB)는 그대로 싣고,
// PNG 는 흰 바탕에 합성한 RGB 로 다시 압축한다. 다른 형식은 ok=false.
func decodeImage(img *docir.Image) (pdfImage, bool) {
	switch img.Format {
	case "jpg", "jpeg":
		return jpegImage(img.Data)
	case "png":
		return pngImage(img.Data)
	}
	return pdfImage{}, false
}

func jpegImage(b []byte) (pdfImage, bool) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return pdfImage{}, false
	}
	for i := 2; i+9 < len(b); {
		if b[i] != 0xFF {
			i++
			continue
		}
		marker := b[i+1]
		if marker == 0xFF {
			i++
			continue
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		segLen := int(b[i+2])<<8 | int(b[i+3])
		isSOF := marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC
		if isSOF {
			h := int(b[i+5])<<8 | int(b[i+6])
			w := int(b[i+7])<<8 | int(b[i+8])
			comps := int(b[i+9])
			cs := ""
			switch comps {
			case 1:
				cs = "DeviceGray"
			case 3:
				cs = "DeviceRGB"
			}
			if cs == "" || w == 0 || h == 0 {
				return pdfImage{}, false
			}
			return pdfImage{w: w, h: h, colorSpace: cs, filter: "DCTDecode", data: b}, true
		}
		i += 2 + segLen
	}
	return pdfImage{}, false
}

func pngImage(b []byte) (pdfImage, bool) {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return pdfImage{}, false
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return pdfImage{}, false
	}
	bounds := m.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	raw := make([]byte, 0, w*h*3)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, bl, a := m.At(x, y).RGBA()
			// 미리 곱한 알파: 흰 바탕 합성은 c + (1 - a).
			raw = append(raw, byte((r+0xFFFF-a)>>8), byte((g+0xFFFF-a)>>8), byte((bl+0xFFFF-a)>>8))
		}
	}
	data, err := deflate(raw)
	if err != nil {
		return pdfImage{}, false
	}
	return pdfImage{w: w, h: h, colorSpace: "DeviceRGB", filter: "FlateDecode", data: data}, true
}

func deflate(b []byte) ([]byte, error) {
	var out bytes.Buffer
	zw := zlib.NewWriter(&out)
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
