package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// editdoc는 마크다운 문서의 앵커 줄 앞에 별도 조각 파일 내용을 삽입한다.
// 사용법: editdoc <대상파일> <조각파일> <앵커문자열>
//
// 표준 라이브러리만 사용하며, 쓰기는 임시 파일 후 교체로 부분 실패를 막는다.
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		msg := fmt.Sprintf("editdoc: %v", err)
		msg = strings.TrimSuffix(msg, "\n")
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	target, fragment, anchor, err := parseArgs(args)
	if err != nil {
		return err
	}

	doc, err := os.ReadFile(target)
	if err != nil {
		return fmt.Errorf("대상 읽기: %w", err)
	}
	block, err := os.ReadFile(fragment)
	if err != nil {
		return fmt.Errorf("조각 읽기: %w", err)
	}

	out, ok := insertBefore(doc, block, anchor)
	if !ok {
		return fmt.Errorf("앵커 %q 를 대상에서 찾지 못했습니다", anchor)
	}
	if err := atomicWrite(target, out); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "editdoc: %s (%d bytes)\n", target, len(out))
	return nil
}

func parseArgs(args []string) (target, fragment, anchor string, err error) {
	if len(args) < 3 {
		return "", "", "", errors.New("target, fragment, anchor 인자 3개 필요")
	}
	return args[0], args[1], args[2], nil
}

// insertBefore는 anchor를 포함하는 첫 줄 앞에 block을 끼워 넣는다.
// anchor가 없으면 ok=false를 돌려준다.
func insertBefore(doc, block []byte, anchor string) ([]byte, bool) {
	lines := strings.Split(string(doc), "\n")
	idx := -1
	for i, ln := range lines {
		if strings.Contains(ln, anchor) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, false
	}
	var b strings.Builder
	b.WriteString(strings.Join(lines[:idx], "\n"))
	if len(lines[:idx]) > 0 {
		b.WriteByte('\n')
	}
	b.Write(block)
	if len(block) > 0 && block[len(block)-1] != '\n' {
		b.WriteByte('\n')
	}
	b.WriteString(strings.Join(lines[idx:], "\n"))
	return []byte(b.String()), true
}

// atomicWrite는 임시 파일에 쓰고 같은 디렉터리로 rename해 교체한다.
func atomicWrite(path string, data []byte) error {
	dir := path[:strings.LastIndexByte(path, os.PathSeparator)+1]
	tmp, err := os.CreateTemp(dir, ".editdoc-*.tmp")
	if err != nil {
		return fmt.Errorf("임시 파일 생성: %w", err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("쓰기: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("닫기: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("교체: %w", err)
	}
	return nil
}
