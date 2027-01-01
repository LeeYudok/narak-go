package docir

import "testing"

func TestPAE_LinkTarget_Spec(t *testing.T) {
	tests := []struct{ in, file, url string }{
		{"plain_img_1.jpg", "plain_img_1.jpg", "plain_img_1.jpg"},
		{"1. (첨부)_표 1.jpg", "1.%20(첨부)_표%201.jpg", "1.%20(첨부)_표%201.jpg"},
		{"a(1.png", "a%281.png", "a%281.png"},
		{"a)b(.png", "a%29b%28.png", "a%29b%28.png"},
		{"a%20b.png", "a%2520b.png", "a%20b.png"},
		{"100%.png", "100%.png", "100%.png"},
		{"<x>\\y", "%3Cx%3E%5Cy", "%3Cx%3E%5Cy"},
	}
	for _, tt := range tests {
		if got := FileTarget(tt.in); got != tt.file {
			t.Errorf("FileTarget(%q) = %q, want %q", tt.in, got, tt.file)
		}
		if got := URLTarget(tt.in); got != tt.url {
			t.Errorf("URLTarget(%q) = %q, want %q", tt.in, got, tt.url)
		}
	}
}
