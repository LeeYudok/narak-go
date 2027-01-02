// Package narakconvert converts office documents (.pptx/.pdf/.xlsx/.xlsm/.xls
// 및 narak이 지원하는 기타 포맷)을 마크다운 문자열로 변환하는 narak 공개
// 진입점이다. narak 모듈 밖의 코드(예: mcp-servers)에서도 내부 패키지들을
// 직접 import 하지 않고 이 공개 API 를 통해 변환할 수 있다.
package narakconvert

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"narak/internal/detect"
	"narak/internal/doc"
	"narak/internal/docx"
	"narak/internal/eml"
	"narak/internal/markdown"
	"narak/internal/odf"
	"narak/internal/odp"
	"narak/internal/pdf"
	"narak/internal/ppt"
	"narak/internal/pptx"
	"narak/internal/rtf"
)

// Result 는 변환 결과를 담는다.
type Result struct {
	Source   string `json:"source"`
	Format   string `json:"format"`
	Markdown string `json:"markdown"`
	Output   string `json:"output,omitempty"`
}

// ConvertToMarkdown 은 path 파일을 읽어 마크다운 문자열로 변환한다.
// outDir 이 비어 있지 않으면 원본명.확장자.md 파일을 outDir 에 생성하고
// Result.Output 에 그 경로를 채운다. DRM(Fasoo/DRMONE) 보호 파일은
// 변환하지 않고 오류를 돌려준다.
func ConvertToMarkdown(path, outDir string) (*Result, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("경로 해석 실패 %q: %w", path, err)
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("파일을 찾을 수 없습니다: %s", abs)
	}
	md, err := render(abs)
	if err != nil {
		return nil, err
	}
	res := &Result{
		Source:   abs,
		Format:   "markdown",
		Markdown: md,
	}
	if strings.TrimSpace(outDir) != "" {
		outPath, werr := writeMarkdownFile(outDir, abs, md)
		if werr != nil {
			return nil, fmt.Errorf("MD 저장 실패: %w", werr)
		}
		res.Output = outPath
	}
	return res, nil
}

// render 은 내용으로 판정한 형식에 맞는 변환기로 문서를 마크다운 문자열로 만든다.
// 확장자는 내용으로 가를 수 없을 때만 쓴다(detect.ProbeFile). 보호 문서·미지원
// 형식은 *detect.Error, 공백뿐인 결과는 markdown.ErrEmptyOutput 으로 끝난다.
func render(abs string) (string, error) {
	r, err := markdown.Probe(abs)
	if err != nil {
		return "", err
	}
	md, err := renderAs(abs, r)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(md) == "" {
		return "", fmt.Errorf("%w: %s", markdown.ErrEmptyOutput, filepath.Base(abs))
	}
	return md, nil
}

// renderAs 는 감지한 형식에 따라 abs 를 읽어 마크다운 문자열을 만든다.
func renderAs(abs string, r detect.Result) (string, error) {
	f := r.Format
	switch f {
	case detect.FormatPPTX:
		return renderPPTX(abs)
	case detect.FormatPPT:
		return renderToFile(abs, ppt.ConvertFile)
	case detect.FormatPDF:
		s, err := pdf.ConvertToMarkdown(abs)
		if err != nil {
			return "", fmt.Errorf("PDF 변환 실패 %s: %w", abs, err)
		}
		return s, nil
	case detect.FormatXLS, detect.FormatXLSX, detect.FormatHWPX, detect.FormatHWP, detect.FormatHWP3, detect.FormatHWPML:
		s, err := markdown.ConvertDetectedToMarkdown(abs, "", r)
		if err != nil {
			return "", fmt.Errorf("오피스 변환 실패 %s: %w", abs, err)
		}
		return s, nil
	case detect.FormatDOCX:
		return renderToFile(abs, docx.ConvertFile)
	case detect.FormatDOC:
		return renderToFile(abs, doc.ConvertFile)
	case detect.FormatODT:
		return renderToFile(abs, odf.ConvertText)
	case detect.FormatODS:
		return renderToFile(abs, odf.ConvertSpreadsheet)
	case detect.FormatODP:
		return renderToFile(abs, odp.ConvertFile)
	case detect.FormatRTF:
		return renderToFile(abs, rtf.ConvertFile)
	case detect.FormatEML:
		b, err := os.ReadFile(abs)
		if err != nil {
			return "", fmt.Errorf("EML 읽기 실패 %s: %w", abs, err)
		}
		s, _, err := eml.ToMarkdown(b)
		if err != nil {
			return "", fmt.Errorf("EML 변환 실패 %s: %w", abs, err)
		}
		return strings.TrimRight(s, "\n"), nil
	case detect.FormatText, detect.FormatHTML, detect.FormatXML:
		s, err := markdown.ConvertPlainToMarkdown(abs)
		if err != nil {
			return "", fmt.Errorf("플레인 변환 실패 %s: %w", abs, err)
		}
		return s, nil
	default:
		return "", &detect.Error{Kind: detect.KindUnsupported, Path: filepath.Base(abs), Format: f}
	}
}

// renderToFile 은 파일기반 변환기 conv 를 임시 폴더에서 실행한 뒤 생성된
// .md 파일 내용을 문자열로 돌려준다. narak 이 파일로만 렌더링하는 형식
// (.docx/.doc/.odt/.ods/.odp/.rtf/.ppt 등) 을 MCP 문자열 응답으로 변환하는
// 데 사용한다.
func renderToFile(abs string, conv func(string, string) error) (string, error) {
	dir, err := os.MkdirTemp("", "narakconv-*")
	if err != nil {
		return "", fmt.Errorf("임시 폴더 생성 실패 %s: %w", abs, err)
	}
	defer os.RemoveAll(dir)
	if err := conv(abs, dir); err != nil {
		return "", fmt.Errorf("변환 실패 %s: %w", abs, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("출력 읽기 실패 %s: %w", abs, err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(b), "\n"), nil
		}
	}
	return "", fmt.Errorf("변환 출력이 없습니다: %s", abs)
}

// renderPPTX 는 .pptx 문서를 슬라이드 마크다운 문자열로 만든다.
func renderPPTX(abs string) (string, error) {
	doc, err := pptx.OpenFile(abs)
	if err != nil {
		return "", fmt.Errorf("PPTX 열기 실패 %s: %w", abs, err)
	}
	var buf bytes.Buffer
	if err := pptx.WriteMarkdown(&buf, doc); err != nil {
		return "", fmt.Errorf("PPTX 렌더링 실패 %s: %w", abs, err)
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// writeMarkdownFile 은 outDir 에 원본확장자를 유지한 이름의 .md 파일로 md 를 쓴다.
func writeMarkdownFile(outDir, srcPath, md string) (string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	ext := filepath.Ext(srcPath)
	base := filepath.Base(srcPath)
	name := base[:len(base)-len(ext)] + ext + ".md"
	outPath := filepath.Join(outDir, name)
	if err := os.WriteFile(outPath, []byte(md), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

// maxZipDocBytes 는 ConvertZip 이 꺼내는 문서 하나의 상한이다.
const maxZipDocBytes int64 = 1 << 30

// ConvertZip 은 zip 아카이브 안의 각 지원 문서(hwp/pdf/pptx 등)를 임시 폴더에
// 추출해 각각 마크다운으로 변환하고 그 결과 목록을 돌려준다. outDir 이 비어
// 있지 않으면 원본명.확장자.md 파일을 outDir 에 생성한다. 다른 폴더에 같은
// 이름의 문서가 있으면 뒤의 것은 "이름_2.확장자.md" 로 쓴다. 지원하지 않는
// 엔트리(하위 중첩 zip, 이미지, 미지원 확장자)는 건너뛴다. 문서 하나의 오류는
// Format 이 "error" 인 결과로 남기고 나머지를 계속 변환한다.
func ConvertZip(zipPath, outDir string) ([]*Result, error) {
	abs, err := filepath.Abs(zipPath)
	if err != nil {
		return nil, fmt.Errorf("경로 해석 실패 %q: %w", zipPath, err)
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return nil, fmt.Errorf("ZIP 열기 실패 %s: %w", abs, err)
	}
	defer zr.Close()

	tmp, err := os.MkdirTemp("", "narakzip-*")
	if err != nil {
		return nil, fmt.Errorf("임시 폴더 생성 실패: %w", err)
	}
	defer os.RemoveAll(tmp)

	var results []*Result
	used := make(map[string]bool)
	for _, zf := range zr.File {
		name := filepath.Base(zf.Name) // 경로 트래버설 방지
		if name == "" || zf.FileInfo().IsDir() || !markdown.Supported(name) {
			continue
		}
		res, err := convertZipEntry(zf, filepath.Join(tmp, uniqueName(used, name)), outDir)
		if err != nil {
			// 개별 문서 오류는 건너뛰고, 오류 내용을 결과로 기록해 보고한다.
			results = append(results, &Result{Source: zf.Name, Format: "error", Markdown: err.Error()})
			continue
		}
		res.Source = zf.Name
		results = append(results, res)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("ZIP 안에 변환 가능한 문서가 없습니다: %s", abs)
	}
	return results, nil
}

// uniqueName 은 used 에 없는 파일명을 골라 등록한다. 대소문자를 가리지 않는
// 파일 시스템에서도 겹치지 않게 소문자로 비교한다.
func uniqueName(used map[string]bool, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	out := name
	for n := 2; used[strings.ToLower(out)]; n++ {
		out = fmt.Sprintf("%s_%d%s", stem, n, ext)
	}
	used[strings.ToLower(out)] = true
	return out
}

// convertZipEntry 는 엔트리를 dst 로 꺼내 변환하고 꺼낸 파일을 지운다.
func convertZipEntry(zf *zip.File, dst, outDir string) (*Result, error) {
	defer os.Remove(dst)
	if err := extractZipEntry(zf, dst, maxZipDocBytes); err != nil {
		return nil, err
	}
	return ConvertToMarkdown(dst, outDir)
}

// extractZipEntry 는 zip 엔트리 하나의 내용을 dst 파일로 추출한다. 푼 크기가
// limit 를 넘으면 실패한다.
func extractZipEntry(zf *zip.File, dst string, limit int64) error {
	rc, err := zf.Open()
	if err != nil {
		return fmt.Errorf("ZIP 엔트리 열기 실패 %s: %w", zf.Name, err)
	}
	defer rc.Close()
	f, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("추출 파일 생성 실패 %s: %w", dst, err)
	}
	n, err := io.Copy(f, io.LimitReader(rc, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("추출 실패 %s: %w", zf.Name, err)
	}
	if n > limit {
		return fmt.Errorf("추출 실패 %s: 푼 크기가 상한 %d 바이트를 넘습니다", zf.Name, limit)
	}
	return nil
}
