package imgconv

import "testing"

func TestBMPToPNG(t *testing.T) {
	bmp := make([]byte, 54+16)
	bmp[0], bmp[1] = 'B', 'M'
	bmp[10] = 54
	bmp[14] = 40
	bmp[18] = 2
	bmp[22] = 2
	bmp[26] = 1
	bmp[28] = 24
	bmp[54], bmp[55], bmp[56] = 255, 0, 0
	bmp[57], bmp[58], bmp[59] = 0, 255, 0
	bmp[62], bmp[63], bmp[64] = 0, 0, 255
	bmp[65], bmp[66], bmp[67] = 255, 255, 255

	pngBytes, err := BMPToPNG(bmp)
	if err != nil {
		t.Fatalf("BMPToPNG failed: %v", err)
	}
	if len(pngBytes) < 8 || string(pngBytes[:4]) != "\x89PNG" {
		t.Fatalf("output is not PNG")
	}
}
