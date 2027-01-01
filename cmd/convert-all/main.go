package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"narak/cmd/internal/archive"
	"narak/cmd/internal/frontmatter"
	"narak/cmd/internal/imgocr"
	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/markdown"
)

type item struct {
	rel string
	msg string
	out string // output marker filename (.md 또는 .er)
}

func main() {
	root := flag.String("root", "samples-docs", "변환할 입력 디렉터리(재귀)")
	outDir := flag.String("out", "output-md", "마크다운 출력 디렉터리")
	report := flag.String("report", "", "리포트 파일 경로(기본: <out>/_convert-report.md)")
	frontmatter := flag.Bool("frontmatter", true, "변환된 마크다운 상단에 YAML 프론트매터 추가")
	extractImages := flag.Bool("extract-images", true, "문서 내 첨부 이미지를 추출해 마크다운에 링크")
	ocrURL := flag.String("ocr-url", "", "Vision OCR 엔드포인트 (예: http://localhost:11434/api/generate 또는 llmgw URL)")
	ocrModel := flag.String("ocr-model", "", "Vision OCR 모델명 (예: qwen3.6:35b-a3b 또는 dokrouter/qwen)")
	ocrKeyEnv := flag.String("ocr-key-env", "OPENCODE_LLMGW_KEY", "OCR API 키 환경변수명")
	flag.Parse()
	ocrCfg := imgocr.OCRConfig{
		URL:    *ocrURL,
		Model:  *ocrModel,
		APIKey: os.Getenv(*ocrKeyEnv),
	}
	if err := run(*root, *outDir, *report, *frontmatter, *extractImages, ocrCfg); err != nil {
		fmt.Fprintln(os.Stderr, "convert-all:", err)
		os.Exit(1)
	}
}

func run(root, outDir, report string, frontmatter, extractImages bool, ocrCfg imgocr.OCRConfig) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if report == "" {
		report = filepath.Join(outDir, "_convert-report.md")
	}
	var oks, fails, skips []item
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		full := filepath.Join(root, p)
		return processFile(full, p, outDir, 0, frontmatter, extractImages, ocrCfg, &oks, &fails, &skips)
	})
	if err != nil {
		return fmt.Errorf("walk %s: %w", root, err)
	}
	sortList := func(l []item) {
		sort.Slice(l, func(i, j int) bool { return l[i].rel < l[j].rel })
	}
	sortList(oks)
	sortList(fails)
	sortList(skips)

	if err := os.WriteFile(report, []byte(buildReport(root, oks, fails, skips, outDir)), 0o644); err != nil {
		return err
	}
	fmt.Printf("완료: %d 성공(.md), %d 실패, %d 건너뜀(비지원) | 변환 시도=%d | 리포트: %s\n",
		len(oks), len(fails), len(skips), len(oks)+len(fails), report)
	if len(fails) > 0 {
		fmt.Println("변환 실패 목록:")
		for _, f := range fails {
			fmt.Printf("  - %s (%s): %s\n", f.rel, f.out, f.msg)
		}
		return fmt.Errorf("%d files failed", len(fails))
	}
	return nil
}

// outName returns the output marker file name for a source path, e.g.
// "보고서.pdf.md" or "보고서.pdf.er".
func outName(full, suffix string) string {
	base := filepath.Base(full)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	return stem + ext + suffix
}

// isFasoo reports whether a file is wrapped by a DRM container (Fasoo or
// DRMONE), matching the marker used by the router's early detection.
func isFasoo(path string) bool {
	t, err := detect.FromFile(path)
	if err != nil {
		return false
	}
	return t == detect.FasooDRM || t == detect.DRMONE
}

func buildReport(root string, oks, fails, skips []item, outDir string) string {
	var b strings.Builder
	b.WriteString("# narak 변환 리포트\n\n")
	b.WriteString("- 입력: `" + root + "`\n")
	fmt.Fprintf(&b, "- 성공: **%d** `.md` / 실패: **%d** `.er` / 건너뜀(비지원 확장자): **%d**\n\n", len(oks), len(fails), len(skips))
	fmt.Fprintf(&b, "- 실패 마커: `%s` 아래에 `<파일>.<확장자>.er` 로 남기며, `.md`와 `.er` 수의 합이 지원 입력 수와 일치하면 누락이 없다.\n\n", outDir)

	b.WriteString("## 변환 실패(지원 확장자이나 변환 안 됨)\n\n")
	if len(fails) == 0 {
		b.WriteString("없음\n\n")
	} else {
		b.WriteString("| 파일 | 마커 | 원인 |\n|---|---|---|\n")
		for _, f := range fails {
			b.WriteString("| `" + f.rel + "` | `" + f.out + "` | " + esc(f.msg) + " |\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## 건너뜀(비지원 확장자)\n\n")
	if len(skips) == 0 {
		b.WriteString("없음\n\n")
	} else {
		for _, s := range skips {
			b.WriteString("- `" + s.rel + "`\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## 변환 성공\n\n")
	for _, o := range oks {
		b.WriteString("- `" + o.rel + "` (`" + o.out + "`)\n")
	}
	b.WriteString("\n")
	return b.String()
}

// esc makes a failure message safe for a markdown table cell.
func esc(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.ReplaceAll(s, "\n", " ")
}

const maxArchiveDepth = 5

func processFile(full, rel, outDir string, depth int, addFrontmatter, extractImages bool, ocrCfg imgocr.OCRConfig, oks, fails, skips *[]item) error {
	if archive.Detect(full) != archive.KindNone && depth < maxArchiveDepth {
		tmpDir, err := os.MkdirTemp("", "narak-arc-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmpDir)

		extracted, err := archive.Extract(full, tmpDir, archive.DefaultMaxBytes)
		if err != nil {
			*fails = append(*fails, failedOutput(full, rel, outDir, "아카이브 해제 실패 — "+err.Error()))
			return nil
		}
		for _, ef := range extracted {
			subRel, rerr := filepath.Rel(tmpDir, ef)
			if rerr != nil {
				subRel = filepath.Base(ef)
			}
			if perr := processFile(ef, rel+"::"+filepath.ToSlash(subRel), outDir, depth+1, addFrontmatter, extractImages, ocrCfg, oks, fails, skips); perr != nil {
				return perr
			}
		}
		return nil
	}

	if !markdown.Supported(full) {
		*skips = append(*skips, item{rel: rel})
		return nil
	}
	mdName := outName(full, ".md")
	errName := outName(full, ".er")
	if _, err := markdown.ConvertFileWithOutput(full, outDir, extractImages, func(mdPath string) error {
		if !extractImages {
			return nil
		}
		return appendImagesAndOCR(mdPath, full, filepath.Dir(mdPath), ocrCfg)
	}, func(mdPath string) (string, error) {
		if addFrontmatter {
			if err := prependFrontmatter(mdPath, full, rel); err != nil {
				return "", err
			}
		}
		return mdPath, nil
	}); err != nil {
		msg := err.Error()
		if isFasoo(full) {
			msg = "FasooSecure DRM 래퍼(본문 아님) — " + msg
		}
		*fails = append(*fails, failedOutput(full, rel, outDir, msg))
		return nil
	}
	_ = os.Remove(filepath.Join(outDir, errName))
	*oks = append(*oks, item{rel: rel, out: mdName})
	return nil
}

func failedOutput(full, rel, outDir, msg string) item {
	name := outName(full, ".er")
	if err := os.WriteFile(filepath.Join(outDir, name), []byte(msg+"\n"), 0o644); err != nil {
		return item{rel: rel, msg: msg + "; write failure marker: " + err.Error()}
	}
	return item{rel: rel, msg: msg, out: name}
}

func prependFrontmatter(mdPath, srcPath, rel string) error {
	body, err := os.ReadFile(mdPath)
	if err != nil {
		return err
	}
	probe, _ := detect.ProbeFile(srcPath)
	st, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	sum, err := fileSHA256(srcPath)
	if err != nil {
		return err
	}
	fm := frontmatter.FormatYAML(buildMeta(rel, probe, st.Size(), sum, string(body)))
	return os.WriteFile(mdPath, append([]byte(fm), body...), 0o644)
}

func buildMeta(rel string, probe detect.Result, size int64, sha, body string) frontmatter.Meta {
	title := frontmatter.ExtractTitle(rel, body)
	summary := frontmatter.ExtractSummary(body)
	kws := frontmatter.ExtractKeywords(rel, title, summary, body, 10)
	l1, l2, l3, docType, by, conf, sec := frontmatter.Classify3Depth(rel, summary, body, kws)
	return frontmatter.Meta{
		DocID:           sha,
		Title:           title,
		Source:          filepath.ToSlash(rel),
		Format:          probe.Format.String(),
		ExtMismatch:     probe.ExtMismatch,
		SizeBytes:       size,
		TaxonomyVersion: frontmatter.TaxonomyVersion,
		CategoryPath:    l1 + "/" + l2 + "/" + l3,
		CategoryL1:      l1,
		CategoryL2:      l2,
		CategoryL3:      l3,
		SecondaryPaths:  sec,
		DocType:         docType,
		DocTypeBy:       by,
		Confidence:      conf,
		Summary:         summary,
		Tags:            kws,
	}
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func appendImagesAndOCR(mdPath, srcPath, outDir string, ocrCfg imgocr.OCRConfig) error {
	stem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	assetsDir := filepath.Join(outDir, "assets", stem)
	imgs, err := imgocr.ExtractImages(srcPath, assetsDir)
	if err != nil || len(imgs) == 0 {
		return err
	}
	var b strings.Builder
	b.WriteString("\n\n## 첨부 이미지\n\n")
	for _, name := range imgs {
		relImg := filepath.ToSlash(filepath.Join("assets", stem, name))
		fmt.Fprintf(&b, "![%s](%s)\n\n", name, docir.FileTarget(relImg))
		if ocrCfg.URL != "" && ocrCfg.Model != "" {
			if txt, oerr := imgocr.OCRImage(ocrCfg, filepath.Join(assetsDir, name)); oerr == nil && txt != "" {
				for _, line := range strings.Split(txt, "\n") {
					fmt.Fprintf(&b, "> [OCR] %s\n", line)
				}
				b.WriteString("\n")
			}
		}
	}
	f, err := os.OpenFile(mdPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(b.String())
	return err
}
