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

// tools 는 허용 루트 root 를 기준으로 제공할 도구 목록을 만든다. unlockTool 은
// 서버를 띄운 사람이 정한 DRM 해제 실행 파일이다. 호출자가 정하게 두면 아무
// 프로그램이나 실행할 수 있으므로 도구 인자로 받지 않는다.
func tools(root, unlockTool string) []toolSpec {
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
						"description": "MD 파일을 저장할 출력 디렉토리(선택). 허용 루트 내에 있어야 하며 상대 경로는 루트 기준이다. 주면 원본명.pdf.md 로 생성한다.",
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
			description: ".xlsx/.xlsm/.xls(스프레드시트) 문서를 마크다운 텍스트로 변환한다. out_dir 을 주면 원본명.확장자.md 로 파일을 생성한다. DRM 보호 파일은 서버에 해제 도구가 설정된 경우에만 해제를 시도한다.",
			inputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "변환할 오피스(.xlsx/.xlsm/.xls) 파일 경로. 허용 루트 내에 있어야 한다.",
					},
					"out_dir": map[string]any{
						"type":        "string",
						"description": "MD 파일을 저장할 출력 디렉토리(선택). 허용 루트 내에 있어야 하며 상대 경로는 루트 기준이다. 주면 원본명.확장자.md 로 생성한다.",
					},
				},
				"required": []string{"path"},
			},
			run: func(a map[string]any) (any, error) {
				raw, _ := a["path"].(string)
				outDir, _ := a["out_dir"].(string)
				if _, given := a["unlock_tool"]; given {
					return nil, errors.New("unlock_tool 인자는 받지 않습니다. 서버를 -unlock-tool 플래그로 실행하세요")
				}
				return convertOfficeToMarkdown(root, raw, outDir, unlockTool)
			},
		},
	}
}

// unlockDRM 은 DRM 보호 파일을 unlockTool 로 해제한 결과 경로를 돌려준다.
// 실행 파일은 파일을 그 자리에 해제본을 만들거나 덮어쓴다.
func unlockDRM(unlockTool, abs string) (string, error) {
	if unlockTool == "" {
		return "", errors.New("DRM 해제 도구가 설정되지 않았습니다(-unlock-tool)")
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
	// 루트 안의 심볼릭 링크가 밖을 가리킬 수 있어 실제 위치로 한 번 더 본다.
	realRoot, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", fmt.Errorf("루트 해석 실패 %q: %w", root, err)
	}
	realPath, err := resolveExisting(abs)
	if err != nil {
		return "", fmt.Errorf("경로 검증 실패 %q: %w", raw, err)
	}
	if !within(realRoot, realPath) {
		return "", fmt.Errorf("허용 루트 밖 경로입니다: %s", raw)
	}
	return abs, nil
}

// within 은 path 가 root 이거나 그 아래인지 본다.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

// resolveExisting 은 심볼릭 링크를 푼 경로를 돌려준다. 아직 없는 뒷부분은
// 있는 상위 폴더의 실제 위치에 붙인다. 대상이 없는 링크는 거부한다.
func resolveExisting(abs string) (string, error) {
	rest := ""
	for cur := abs; ; {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return filepath.Join(real, rest), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if _, lerr := os.Lstat(cur); lerr == nil {
			return "", fmt.Errorf("대상이 없는 링크입니다: %s", cur)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// checkOutDir 은 출력 디렉토리를 checkPath 와 같은 규칙으로 검증한다. 비어
// 있으면 파일을 쓰지 않는다는 뜻이라 그대로 둔다.
func checkOutDir(root, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	abs, err := checkPath(root, raw)
	if err != nil {
		return "", fmt.Errorf("out_dir: %w", err)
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
	outDir, err = checkOutDir(root, outDir)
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
	outDir, err = checkOutDir(root, outDir)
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
