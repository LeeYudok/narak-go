package imgocr

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractImagesEML(t *testing.T) {
	dir := t.TempDir()
	assets := filepath.Join(dir, "assets")
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	b64 := base64.StdEncoding.EncodeToString(png)

	raw := "From: sender@example.com\r\n" +
		"Subject: Inline PNG\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/related; boundary=\"rel\"\r\n" +
		"\r\n" +
		"--rel\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Body text.\r\n" +
		"--rel\r\n" +
		"Content-Type: image/png; name=\"diagram.png\"\r\n" +
		"Content-Disposition: inline; filename=\"diagram.png\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		b64 + "\r\n" +
		"--rel\r\n" +
		"Content-Type: image/png\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		b64 + "\r\n" +
		"--rel--\r\n"

	src := filepath.Join(dir, "img.eml")
	if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ExtractImages(src, assets)
	if err != nil {
		t.Fatalf("ExtractImages(.eml) failed: %v", err)
	}
	if len(got) != 2 || got[0] != "diagram.png" || got[1] != "image.png" {
		t.Fatalf("ExtractImages(.eml) = %v, want [diagram.png image.png]", got)
	}
}
