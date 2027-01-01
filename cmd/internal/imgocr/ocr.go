package imgocr

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"narak/internal/imgconv"
)

// OCRConfig configures a Vision OCR endpoint (OpenAI-compatible or Ollama).
type OCRConfig struct {
	URL      string
	Model    string
	APIKey   string
	CacheDir string
	MaxDim   int // longest-edge pixel cap before OCR (0 = original)
	Workers  int // max concurrent workers for OCRPages (<=0 defaults to 2, capped at 4)
}

// PageInput represents one encoded page image to transcribe via OCRPages.
type PageInput struct {
	Page      int
	Extension string
	Data      []byte
}

const ocrPrompt = "이미지에 포함된 모든 텍스트, 표, 수치를 빠짐없이 한국어 마크다운으로 정확히 전사하세요. 설명 없이 전사 결과만 출력하세요."

// pagePrompt asks for the text inside diagrams too: told to describe a picture
// in one line, models drop its labels.
const pagePrompt = ocrPrompt + " 맞춤법이 틀렸거나 어색한 글자도 고치지 말고 인쇄된 그대로 옮기세요." +
	" 구성도·흐름도·화면 그림 안의 글자도 위에서 아래로 한 줄에 하나씩 목록으로 모두 옮기고, 그림에 대한 설명은 쓰지 마세요." +
	" 서명과 워터마크는 제외하세요."

// DefaultMaxDim keeps the small labels of an A4 scan legible while a local
// model still answers in time; full 300 dpi pages (3508 px) often did not.
const DefaultMaxDim = 2800

// requestTimeout covers a dense page on a local model.
const requestTimeout = 300 * time.Second

// maxOutputTokens stops a local model that keeps generating without end. A
// diagram page took 850 to 1,800 tokens.
const maxOutputTokens = 8192

// errTruncated reports an answer cut at maxOutputTokens.
var errTruncated = errors.New("OCR output exceeded the token limit")

// OCRImage sends the image at imgPath to cfg.URL and returns the transcribed text.
func OCRImage(cfg OCRConfig, imgPath string) (string, error) {
	raw, err := os.ReadFile(imgPath)
	if err != nil {
		return "", err
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(imgPath)), ".")
	return ocrBytes(cfg, raw, ext, ocrPrompt)
}

// OCRPage transcribes an encoded page image.
func OCRPage(cfg OCRConfig, raw []byte, ext string) (string, error) {
	return ocrBytes(cfg, raw, ext, pagePrompt)
}

// OCRPages transcribes multiple page images concurrently using a bounded worker
// pool while preserving the input page order.
func OCRPages(cfg OCRConfig, pages []PageInput) ([]string, error) {
	if len(pages) == 0 {
		return nil, nil
	}
	workers := cfg.Workers
	if workers <= 0 {
		workers = 2
	}
	if workers > 4 {
		workers = 4
	}
	if workers > len(pages) {
		workers = len(pages)
	}
	results := make([]string, len(pages))
	errs := make([]error, len(pages))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, p := range pages {
		sem <- struct{}{}
		wg.Add(1)
		go func(idx int, page PageInput) {
			defer wg.Done()
			defer func() { <-sem }()
			txt, err := OCRPage(cfg, page.Data, page.Extension)
			if err != nil {
				errs[idx] = fmt.Errorf("OCR page %d: %w", page.Page, err)
				return
			}
			results[idx] = txt
		}(i, p)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

func ocrBytes(cfg OCRConfig, raw []byte, ext, prompt string) (string, error) {
	var err error
	var cachePath string
	if cfg.CacheDir != "" {
		h := sha256.New()
		h.Write(raw)
		h.Write([]byte("|" + cfg.Model))
		if prompt != ocrPrompt {
			h.Write([]byte("|" + prompt))
		}
		if cfg.MaxDim > 0 {
			h.Write([]byte("|maxdim=" + strconv.Itoa(cfg.MaxDim)))
		}
		cachePath = filepath.Join(cfg.CacheDir, hex.EncodeToString(h.Sum(nil))+".txt")
		if cached, cerr := os.ReadFile(cachePath); cerr == nil {
			return strings.TrimSpace(string(cached)), nil
		}
	}

	if ext == "bmp" || bytes.HasPrefix(raw, []byte("BM")) {
		converted, cerr := imgconv.BMPToPNG(raw)
		if cerr != nil {
			return "", cerr
		}
		raw = converted
		ext = "png"
	}
	if cfg.MaxDim > 0 {
		raw, ext = resizeForOCR(raw, ext, cfg.MaxDim)
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	if ext == "jpg" {
		ext = "jpeg"
	}
	if ext == "" {
		ext = "png"
	}

	client := &http.Client{Timeout: requestTimeout}
	call := func() (string, error) {
		if strings.Contains(cfg.URL, "/api/generate") {
			return callOllama(client, cfg, b64, prompt)
		}
		return callOpenAI(client, cfg, ext, b64, prompt)
	}
	out, err := call()
	if runaway(err) {
		// Sampling differs per request, so a second try usually ends normally.
		out, err = call()
	}
	if err == nil && cachePath != "" && out != "" {
		if mkErr := os.MkdirAll(cfg.CacheDir, 0o755); mkErr == nil {
			_ = os.WriteFile(cachePath, []byte(out+"\n"), 0o644)
		}
	}
	return out, err
}

// runaway reports whether err means the model did not finish its answer.
func runaway(err error) bool {
	var ne net.Error
	return errors.Is(err, errTruncated) || (errors.As(err, &ne) && ne.Timeout())
}

func callOllama(client *http.Client, cfg OCRConfig, b64, prompt string) (string, error) {
	payload := map[string]any{
		"model":   cfg.Model,
		"prompt":  prompt,
		"images":  []string{b64},
		"stream":  false,
		"options": map[string]int{"num_predict": maxOutputTokens},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("ollama status %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var out struct {
		Response   string `json:"response"`
		DoneReason string `json:"done_reason"`
	}
	if err := json.Unmarshal(rb, &out); err != nil {
		return "", err
	}
	if out.DoneReason == "length" {
		return "", errTruncated
	}
	return strings.TrimSpace(out.Response), nil
}

func callOpenAI(client *http.Client, cfg OCRConfig, ext, b64, prompt string) (string, error) {
	endpoint := strings.TrimRight(cfg.URL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	payload := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{"type": "text", "text": prompt},
					{"type": "image_url", "image_url": map[string]string{
						"url": fmt.Sprintf("data:image/%s;base64,%s", ext, b64),
					}},
				},
			},
		},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("openai status %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rb, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("empty choices")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// resizeForOCR downscales an encoded image so its longest side does not exceed
// maxDim pixels, encoding the result as JPEG (quality 85). Images already within
// maxDim or not decodable as standard raster images are returned unchanged.
func resizeForOCR(raw []byte, ext string, maxDim int) ([]byte, string) {
	if maxDim <= 0 {
		return raw, ext
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw, ext
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 || (srcW <= maxDim && srcH <= maxDim) {
		return raw, ext
	}
	var dstW, dstH int
	if srcW >= srcH {
		dstW = maxDim
		dstH = max(1, (srcH*maxDim+srcW/2)/srcW)
	} else {
		dstH = maxDim
		dstW = max(1, (srcW*maxDim+srcH/2)/srcH)
	}
	dst := downscaleBilinear(src, dstW, dstH)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
		return raw, ext
	}
	return buf.Bytes(), "jpeg"
}

func downscaleBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xScale := float64(srcW) / float64(dstW)
	yScale := float64(srcH) / float64(dstH)
	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*yScale - 0.5
		y0 := int(sy)
		if sy < 0 {
			y0 = 0
			sy = 0
		}
		y1 := y0 + 1
		if y1 >= srcH {
			y1 = srcH - 1
		}
		fy := sy - float64(y0)
		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*xScale - 0.5
			x0 := int(sx)
			if sx < 0 {
				x0 = 0
				sx = 0
			}
			x1 := x0 + 1
			if x1 >= srcW {
				x1 = srcW - 1
			}
			fx := sx - float64(x0)

			r00, g00, b00, _ := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, _ := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, _ := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, _ := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()

			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy

			r := uint8((float64(r00)*w00 + float64(r10)*w10 + float64(r01)*w01 + float64(r11)*w11) / 257.0)
			g := uint8((float64(g00)*w00 + float64(g10)*w10 + float64(g01)*w01 + float64(g11)*w11) / 257.0)
			bl := uint8((float64(b00)*w00 + float64(b10)*w10 + float64(b01)*w01 + float64(b11)*w11) / 257.0)
			dst.SetRGBA(x, y, color.RGBA{R: r, G: g, B: bl, A: 255})
		}
	}
	return dst
}
