package filedel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
			name:        "file_delete",
			description: "허용 루트 내의 파일이나 디렉토리를 삭제한다. 디렉토리는 recursive=true 로만 삭제할 수 있다. 허용 루트 자체는 삭제할 수 없다.",
			inputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "삭제할 파일 또는 디렉토리 경로. 허용 루트 내에 있어야 한다.",
					},
					"recursive": map[string]any{
						"type":        "boolean",
						"description": "디렉토리를 재귀 삭제할 때 true. false(기본)면 파일만 삭제한다.",
					},
				},
				"required": []string{"path"},
			},
			run: func(a map[string]any) (any, error) {
				raw, _ := a["path"].(string)
				recursive, _ := a["recursive"].(bool)
				return deletePath(root, raw, recursive)
			},
		},
		{
			name:        "file_exists",
			description: "허용 루트 내의 경로에 파일이나 디렉토리가 존재하는지 확인한다.",
			inputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "확인할 경로. 허용 루트 내에 있어야 한다.",
					},
				},
				"required": []string{"path"},
			},
			run: func(a map[string]any) (any, error) {
				raw, _ := a["path"].(string)
				return existsPath(root, raw)
			},
		},
	}
}

// openInRoot 는 raw 를 허용 루트 기준 상대 경로로 바꾸고, 루트에 묶인 핸들을
// 함께 돌려준다. 파일 작업은 모두 이 핸들로 한다. os.Root 는 심볼릭 링크를
// 따라 루트 밖으로 나가는 접근을 작업하는 순간에 막으므로, 검사한 뒤 링크가
// 바뀌어도 밖의 파일에 닿지 않는다. 호출자가 핸들을 닫는다.
func openInRoot(root, raw string) (*os.Root, string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, "", fmt.Errorf("루트 해석 실패 %q: %w", root, err)
	}
	rel, err := relPath(rootAbs, raw)
	if err != nil {
		return nil, "", err
	}
	r, err := os.OpenRoot(rootAbs)
	if err != nil {
		return nil, "", fmt.Errorf("루트 열기 실패 %q: %w", root, err)
	}
	return r, rel, nil
}

// relPath 는 raw 를 허용 루트 기준 상대 경로로 정규화한다. 루트 밖으로
// 벗어나는 경로는 오류로 거부한다.
func relPath(rootAbs, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("path 는 비어 있을 수 없습니다")
	}
	// 상대 경로는 허용 루트 기준으로 해석하고, 절대 경로는 그대로 사용한다.
	abs := raw
	if !filepath.IsAbs(raw) {
		abs = filepath.Join(rootAbs, raw)
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil {
		return "", fmt.Errorf("경로 검증 실패 %q: %w", raw, err)
	}
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("허용 루트 밖 경로입니다: %s", raw)
	}
	return rel, nil
}

// deletePath 는 파일(또는 recursive 일 때 디렉토리)을 삭제하고 결과를 돌려준다.
// 허용 루트 자체는 지우지 않는다. 심볼릭 링크는 링크만 지운다.
func deletePath(root, raw string, recursive bool) (any, error) {
	r, rel, err := openInRoot(root, raw)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if rel == "." {
		return nil, errors.New("허용 루트 자체는 삭제할 수 없습니다")
	}
	abs := filepath.Join(r.Name(), rel)
	info, err := r.Lstat(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("대상이 없습니다: %s", abs)
		}
		return nil, fmt.Errorf("대상 조회 실패 %s: %w", abs, err)
	}
	if info.IsDir() {
		if !recursive {
			return nil, fmt.Errorf("디렉토리 %s 는 recursive=true 로만 삭제할 수 있습니다", abs)
		}
		if err := r.RemoveAll(rel); err != nil {
			return nil, fmt.Errorf("디렉토리 삭제 실패 %s: %w", abs, err)
		}
		return map[string]any{"deleted": abs, "directory": true}, nil
	}
	if err := r.Remove(rel); err != nil {
		return nil, fmt.Errorf("파일 삭제 실패 %s: %w", abs, err)
	}
	return map[string]any{"deleted": abs, "directory": false}, nil
}

// existsPath 는 경로 존재 여부를 확인한다.
func existsPath(root, raw string) (any, error) {
	r, rel, err := openInRoot(root, raw)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	abs := filepath.Join(r.Name(), rel)
	if _, err := r.Lstat(rel); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{"path": abs, "exists": false}, nil
		}
		return nil, fmt.Errorf("존재 확인 실패 %s: %w", abs, err)
	}
	return map[string]any{"path": abs, "exists": true}, nil
}
