package convertmcp

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"narak/internal/detect"
	"narak/internal/markdown"
	"narak/internal/pdf"
)

// toolSpec 은 도구 메타데이터와 실행 함수를 묶는다.
type toolSpec struct {
	name        string
	description string
	inputSchema map[string]any
	run         func(arguments map[string]any) (any, error)
}

// tools 는 허용 루트 root 를 기준으로 제공할 도구 목록을 만든다.
func tools(root string) []toolSpec {
	return []toolSpec{
		{
			name:        "convert_pdf",
			description: ".pdf 파일을 마크다운 텍스트로 변환한다. out_dir 을 주면 원본명.pdf.md 로 파일을 생성하고, 없으면 MD 문자열만 반환한다.",
			inputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "변환할 .pdf 파일 경로. 허용 루트 내에 있어야 한다.",
					},
					"out_dir": map[string]any{
						"type":        "string",
						"description": "MD 파일을 저장할 출력 디렉토리(선택). 주면 원본명.pdf.md 로 생성한다.",
					},
				},
				"required": []string{"path"},
			},
			run: func(a map[string]any) (any, error) {
				raw, _ := a["path"].(string)
				outDir, _ := a["out_dir"].(string)
				return convertPDFToMarkdown(root, raw, outDir)
			},
		},
		{
			name:        "convert_office",
			description: ".xlsx/.xlsm/.xls(스프레드시트) 문서를 마크다운 텍스트로 변환한다. out_dir 을 주면 원본명.확장자.md 로 파일을 생성한다. DRM 보호 파일이면 unlock_tool 로 해제를 시도한다.",
			inputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "변환할 오피스(.xlsx/.xlsm/.xls) 파일 경로. 허용 루트 내에 있어야 한다.",
					},
					"out_dir": map[string]any{
						"type":        "string",
						"description": "MD 파일을 저장할 출력 디렉토리(선택). 주면 원본명.확장자.md 로 생성한다.",
					},
					"unlock_tool": map[string]any{
						"type":        "string",
						"description": "DRM(패수/Fasoo) 해제 실행 파일 경로(선택). 기본 D:\\225090\\toolbox\\JBUnFasoo\\JBUnFasoo.exe",
					},
				},
				"required": []string{"path"},
			},
			run: func(a map[string]any) (any, error) {
				raw, _ := a["path"].(string)
				outDir, _ := a["out_dir"].(string)
				unlockTool, _ := a["unlock_tool"].(string)
				return convertOfficeToMarkdown(root, raw, outDir, unlockTool)
			},
		},
	}
}

// unlockDRM 은 DRM 보호 파일을 unlockTool 로 해제한 결과 경로를 돌려준다.
// 실행 파일은 파일을 그 자리에 해제본을 만들거나 덮어쓴다.
func unlockDRM(unlockTool, abs string) (string, error) {
	if unlockTool == "" {
		unlockTool = `D:\225090\toolbox\JBUnFasoo\JBUnFasoo.exe`
	}
	if _, err := os.Stat(unlockTool); err != nil {
		return "", fmt.Errorf("DRM 해제 도구를 찾을 수 없습니다: %s", unlockTool)
	}
	cmd := exec.Command(unlockTool, abs)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("DRM 해제 실패(%s): %w: %s", unlockTool, err, strings.TrimSpace(string(out)))
	}
	return abs, nil
}

// checkPath 는 raw 경로를 허용 루트 내 절대경로로 정규화하고 검증한다.
// 허용 루트 밖으로 벗어나는 경로는 오류로 거부한다.
func checkPath(root, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("path 는 비어 있을 수 없습니다")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("루트 해석 실패 %q: %w", root, err)
	}
	// 상대 경로는 허용 루트 기준으로 해석하고, 절대 경로는 그대로 사용한다.
	var abs string
	if filepath.IsAbs(raw) {
		abs = filepath.Clean(raw)
	} else {
		abs = filepath.Join(rootAbs, raw)
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil {
		return "", fmt.Errorf("경로 검증 실패 %q: %w", raw, err)
	}
	// 상위로 벗어난 경우(..) 또는 절대 경로가 그대로 남은 경우 루트 밖이다.
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("허용 루트 밖 경로입니다: %s", raw)
	}
	return abs, nil
}

// convertOfficeToMarkdown 은 허용 루트 내 오피스(.xlsx/.xlsm/.xls) 파일을
// 검증하고 MD 로 변환한다. DRM 보호면 unlockTool 로 해제를 시도하고,
// outDir 이 비어 있지 않으면 원본명.확장자.md 파일을 생성한다.
func convertOfficeToMarkdown(root, raw, outDir, unlockTool string) (any, error) {
	abs, err := checkPath(root, raw)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(abs))
	switch ext {
	case ".xlsx", ".xlsm", ".xls":
		// 지원 확장자.
	default:
		return nil, fmt.Errorf("지원하지 않는 확장자입니다: %s (예상: .xlsx/.xlsm/.xls)", ext)
	}
	// DRM(예: 패수/Fasoo) 보호 확인.
	if t, derr := detect.FromFile(abs); derr == nil && (t == detect.FasooDRM || t == detect.DRMONE) {
		unlocked, uerr := unlockDRM(unlockTool, abs)
		if uerr != nil {
			return nil, fmt.Errorf("DRM 보호 문서(%s) 해제 불가: %w", t, uerr)
		}
		abs = unlocked
	}
	md, err := markdown.ConvertToMarkdown(abs, outDir)
	if err != nil {
		return nil, fmt.Errorf("오피스 변환 실패 %s: %w", abs, err)
	}
	res := map[string]any{
		"source":   abs,
		"format":   "markdown",
		"markdown": md,
	}
	if strings.TrimSpace(outDir) != "" {
		outPath, werr := writeMarkdownFile(outDir, abs, md)
		if werr != nil {
			return nil, fmt.Errorf("MD 저장 실패: %w", werr)
		}
		res["output"] = outPath
	}
	return res, nil
}

// convertPDFToMarkdown 은 허용 루트 내 .pdf 파일을 검증하고 MD 로 변환한다.
// outDir 이 비어 있지 않으면 원본명.pdf.md 파일을 outDir 에 생성하고, 그렇지 않으면
// MD 문자열만 결과로 돌려준다.
func convertPDFToMarkdown(root, raw, outDir string) (any, error) {
	abs, err := checkPath(root, raw)
	if err != nil {
		return nil, err
	}
	// .pdf 확장자 확인.
	if !strings.EqualFold(filepath.Ext(abs), ".pdf") {
		return nil, fmt.Errorf("지원하지 않는 확장자입니다: %s (예상: .pdf)", abs)
	}
	md, err := pdf.ConvertToMarkdown(abs)
	if err != nil {
		return nil, fmt.Errorf("PDF 변환 실패 %s: %w", abs, err)
	}
	if strings.TrimSpace(outDir) != "" {
		outPath, err := writeMarkdownFile(outDir, abs, md)
		if err != nil {
			return nil, fmt.Errorf("MD 저장 실패: %w", err)
		}
		return map[string]any{
			"source":   abs,
			"format":   "markdown",
			"output":   outPath,
			"markdown": md,
		}, nil
	}
	return map[string]any{
		"source":   abs,
		"format":   "markdown",
		"markdown": md,
	}, nil
}

// writeMarkdownFile 은 outDir 에 원본확장자를 유지한 .pdf.md 파일로 md 를 쓴다.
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
