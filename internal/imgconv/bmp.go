// Package imgconv provides pure-Go raster image format conversions.
package imgconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// BMPToPNG decodes an uncompressed 24-bit or 32-bit BMP and encodes it as PNG.
func BMPToPNG(raw []byte) ([]byte, error) {
	if len(raw) < 54 || raw[0] != 'B' || raw[1] != 'M' {
		return nil, fmt.Errorf("not a valid BMP")
	}
	pixelOffset := int(binary.LittleEndian.Uint32(raw[10:14]))
	width := int(int32(binary.LittleEndian.Uint32(raw[18:22])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(raw[22:26])))
	bpp := int(binary.LittleEndian.Uint16(raw[28:30]))
	compression := binary.LittleEndian.Uint32(raw[30:34])
	if compression != 0 && compression != 3 {
		return nil, fmt.Errorf("unsupported BMP compression: %d", compression)
	}
	if bpp != 24 && bpp != 32 {
		return nil, fmt.Errorf("unsupported BMP bpp: %d", bpp)
	}
	if width <= 0 || rawHeight == 0 {
		return nil, fmt.Errorf("invalid BMP dimensions: %dx%d", width, rawHeight)
	}
	topDown := rawHeight < 0
	height := rawHeight
	if height < 0 {
		height = -height
	}
	bytesPerPixel := bpp / 8
	rowStride := ((width*bpp + 31) / 32) * 4
	if pixelOffset+rowStride*height > len(raw) {
		return nil, fmt.Errorf("truncated BMP pixel data")
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		srcY := height - 1 - y
		if topDown {
			srcY = y
		}
		rowStart := pixelOffset + srcY*rowStride
		for x := 0; x < width; x++ {
			off := rowStart + x*bytesPerPixel
			b, g, r := raw[off], raw[off+1], raw[off+2]
			a := uint8(255)
			if bytesPerPixel == 4 && raw[off+3] != 0 {
				a = raw[off+3]
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: a})
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
