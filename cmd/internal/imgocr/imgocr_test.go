package imgocr

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"narak/cmd/internal/testhttp"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"narak/internal/docir"
	"narak/internal/hwp"
)

func TestExtractImages(t *testing.T) {
	dir := t.TempDir()
	hp := filepath.Join(dir, "doc.hwpx")
	f, err := os.Create(hp)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("BinData/image1.png")
	_, _ = w.Write([]byte("\x89PNG\r\n\x1a\n"))
	zw.Close()
	f.Close()

	assetsDir := filepath.Join(dir, "assets", "doc")
	got, err := ExtractImages(hp, assetsDir)
	if err != nil {
		t.Fatalf("ExtractImages failed: %v", err)
	}
	if len(got) != 1 || got[0] != "image1.png" {
		t.Fatalf("ExtractImages = %v, want [image1.png]", got)
	}
	if _, err := os.Stat(filepath.Join(assetsDir, "image1.png")); err != nil {
		t.Fatalf("extracted image missing: %v", err)
	}
}

func TestOCRImage_OpenAIAndOllama(t *testing.T) {
	img := filepath.Join(t.TempDir(), "test.png")
	if err := os.WriteFile(img, []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	oaSrv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "전사된 텍스트"}},
			},
		})
	}))
	defer oaSrv.Close()

	got, err := OCRImage(OCRConfig{URL: oaSrv.URL, Model: "qwen", APIKey: "secret"}, img)
	if err != nil || got != "전사된 텍스트" {
		t.Fatalf("OpenAI OCR = (%q, %v)", got, err)
	}

	olSrv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"response": "올라마 텍스트"})
	}))
	defer olSrv.Close()

	got2, err := OCRImage(OCRConfig{URL: olSrv.URL + "/api/generate", Model: "qwen3.6:35b-a3b"}, img)
	if err != nil || got2 != "올라마 텍스트" {
		t.Fatalf("Ollama OCR = (%q, %v)", got2, err)
	}
}

func TestOCRImage_DiskCache(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "img.png")
	if err := os.WriteFile(img, []byte("\x89PNG\r\n\x1a\ncached"), 0o644); err != nil {
		t.Fatal(err)
	}
	hits := 0
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_ = json.NewEncoder(w).Encode(map[string]string{"response": "캐시된 텍스트"})
	}))
	defer srv.Close()

	cfg := OCRConfig{
		URL:      srv.URL + "/api/generate",
		Model:    "qwen",
		CacheDir: filepath.Join(dir, "ocr-cache"),
	}
	for i := 0; i < 2; i++ {
		got, err := OCRImage(cfg, img)
		if err != nil || got != "캐시된 텍스트" {
			t.Fatalf("call %d = (%q, %v)", i, got, err)
		}
	}
	if hits != 1 {
		t.Fatalf("expected 1 HTTP call with cache, got %d", hits)
	}
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractImages_HWP(t *testing.T) {
	dir := t.TempDir()
	pngBytes := makeTestPNG(t, 4, 4)
	ir := &docir.Document{
		Sections: []docir.Section{
			{
				Name: "section0",
				Blocks: []docir.Block{
					{Paragraph: &docir.Paragraph{Text: "본문"}},
					{Image: &docir.Image{Format: "png", Data: pngBytes}},
				},
			},
		},
	}
	b, err := hwp.Codec{}.Encode(ir)
	if err != nil {
		t.Fatalf("encode hwp: %v", err)
	}
	hp := filepath.Join(dir, "sample.hwp")
	if err := os.WriteFile(hp, b, 0o644); err != nil {
		t.Fatal(err)
	}
	assetsDir := filepath.Join(dir, "assets", "sample")
	got, err := ExtractImages(hp, assetsDir)
	if err != nil {
		t.Fatalf("ExtractImages(hwp) failed: %v", err)
	}
	if len(got) != 1 || !strings.HasSuffix(strings.ToLower(got[0]), ".png") {
		t.Fatalf("ExtractImages(hwp) = %v, want 1 png", got)
	}
	extracted, err := os.ReadFile(filepath.Join(assetsDir, got[0]))
	if err != nil {
		t.Fatalf("read extracted hwp image: %v", err)
	}
	if !bytes.Equal(extracted, pngBytes) {
		t.Fatalf("extracted hwp image bytes mismatch")
	}
}

func TestOCRImage_ResizeMaxDim(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "big.png")
	if err := os.WriteFile(imgPath, makeTestPNG(t, 300, 150), 0o644); err != nil {
		t.Fatal(err)
	}

	var gotW, gotH int
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content []struct {
					Type     string `json:"type"`
					ImageURL struct {
						URL string `json:"url"`
					} `json:"image_url"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		url := req.Messages[0].Content[1].ImageURL.URL
		_, b64, ok := strings.Cut(url, ",")
		if !ok {
			t.Errorf("missing data URL comma in %q", url)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			t.Errorf("decode base64: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Errorf("decode resized image: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotW, gotH = cfg.Width, cfg.Height
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "축소 전사"}},
			},
		})
	}))
	defer srv.Close()

	got, err := OCRImage(OCRConfig{URL: srv.URL, Model: "vlm", MaxDim: 100}, imgPath)
	if err != nil || got != "축소 전사" {
		t.Fatalf("OCRImage resized = (%q, %v)", got, err)
	}
	if gotW != 100 || gotH != 50 {
		t.Fatalf("resized dimensions = %dx%d, want 100x50", gotW, gotH)
	}
}

func TestOCRPages_OrderAndConcurrency(t *testing.T) {
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "페이지 내용"}},
			},
		})
	}))
	defer srv.Close()

	pages := []PageInput{
		{Page: 1, Extension: "png", Data: makeTestPNG(t, 20, 40)},
		{Page: 2, Extension: "png", Data: makeTestPNG(t, 20, 40)},
		{Page: 3, Extension: "png", Data: makeTestPNG(t, 20, 40)},
	}
	got, err := OCRPages(OCRConfig{URL: srv.URL, Model: "vlm", Workers: 2, MaxDim: 30}, pages)
	if err != nil {
		t.Fatalf("OCRPages failed: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("OCRPages len = %d, want 3", len(got))
	}
	for i, txt := range got {
		if txt != "페이지 내용" {
			t.Fatalf("page %d = %q, want 페이지 내용", i+1, txt)
		}
	}
}

func TestPAE_OCRPageKeepsDiagramText_Spec(t *testing.T) {
	var prompt string
	srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Prompt string `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		prompt = req.Prompt
		_ = json.NewEncoder(w).Encode(map[string]string{"response": "전사"})
	}))
	defer srv.Close()

	got, err := OCRPage(OCRConfig{URL: srv.URL + "/api/generate", Model: "vlm"}, makeTestPNG(t, 20, 40), "png")
	if err != nil || got != "전사" {
		t.Fatalf("OCRPage = (%q, %v)", got, err)
	}
	for _, want := range []string{"그림 안의 글자도", "인쇄된 그대로", "워터마크는 제외"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("page prompt lacks %q: %s", want, prompt)
		}
	}
	if strings.Contains(prompt, "한 줄로 설명") {
		t.Errorf("page prompt asks for a summary of pictures: %s", prompt)
	}
}

func TestPAE_OCRRetriesRunawayOutputOnce_Spec(t *testing.T) {
	tests := []struct {
		name    string
		reasons []string
		want    string
		wantErr bool
		calls   int
	}{
		{"normal", []string{"stop"}, "1", false, 1},
		{"second try ends", []string{"length", "stop"}, "2", false, 2},
		{"never ends", []string{"length", "length"}, "", true, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			srv := testhttp.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Options struct {
						NumPredict int `json:"num_predict"`
					} `json:"options"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Options.NumPredict <= 0 {
					t.Errorf("request has no output limit (err %v)", err)
				}
				reason := tt.reasons[min(calls, len(tt.reasons)-1)]
				calls++
				_ = json.NewEncoder(w).Encode(map[string]string{"response": strconv.Itoa(calls), "done_reason": reason})
			}))
			defer srv.Close()
			cache := t.TempDir()
			got, err := OCRPage(OCRConfig{URL: srv.URL + "/api/generate", Model: "vlm", CacheDir: cache}, makeTestPNG(t, 20, 40), "png")
			if got != tt.want || (err != nil) != tt.wantErr || calls != tt.calls {
				t.Fatalf("OCRPage = (%q, %v) after %d calls, want %q after %d", got, err, calls, tt.want, tt.calls)
			}
			if files, _ := os.ReadDir(cache); tt.wantErr && len(files) != 0 {
				t.Errorf("a cut answer was cached")
			}
		})
	}
}
