// Command gitea 는 gitea API 를 호출하는 CLI 도구다.
// 주로 이슈 생성을 위해 사용하며, Go 소스(UTF-8)와 표준 라이브러리만 쓰므로
// 파워셸에서 겪던 한글 인코딩 깨짐 문제가 없다.
//
// 사용 예:
//
//	go run ./cmd/gitea -server https://gitea.example.com -repo narak -title "개발 이슈" -body "본문"
//	go run ./cmd/gitea -server https://gitea.example.com -repo narak -title "이슈" -body-file body.txt
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"narak/internal/gitea"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "오류:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gitea", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", "", "gitea 서버 base URL (필수, 예: https://gitea.example.com)")
	owner := fs.String("owner", "", "저장소 소유자 (비면 credential 사용자명)")
	repo := fs.String("repo", "", "저장소 이름 (필수)")
	title := fs.String("title", "", "이슈 제목 (필수)")
	body := fs.String("body", "", "이슈 본문")
	bodyFile := fs.String("body-file", "", "이슈 본문을 담은 파일 경로 (-body 대신)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *repo == "" {
		return fmt.Errorf("-repo 는 필수")
	}
	if *title == "" {
		return fmt.Errorf("-title 은 필수")
	}
	if *server == "" {
		return fmt.Errorf("-server 는 필수")
	}
	bodyText, err := resolveBody(*body, *bodyFile)
	if err != nil {
		return err
	}

	cred, err := credentialFromServer(*server, *owner)
	if err != nil {
		return fmt.Errorf("credential 조회 실패: %w", err)
	}
	ownerName := *owner
	if ownerName == "" {
		ownerName = cred.Username
	}

	c := &gitea.Client{Server: *server, User: ownerName, Password: cred.Password}
	iss, err := c.CreateIssue(ownerName, *repo, *title, bodyText)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "#%d  %s\nstate: %s\nurl  : %s\n", iss.Number, iss.Title, iss.State, iss.HTMLURL)
	return nil
}

// resolveBody 는 -body 또는 -body-file 들 중 하나로 이슈 본문을 확정한다.
func resolveBody(body, bodyFile string) (string, error) {
	if body != "" && bodyFile != "" {
		return "", fmt.Errorf("-body 와 -body-file 은 동시에 쓸 수 없음")
	}
	if bodyFile != "" {
		b, err := os.ReadFile(bodyFile)
		if err != nil {
			return "", fmt.Errorf("-body-file 읽기 실패: %w", err)
		}
		return strings.TrimRight(string(b), "\r\n"), nil
	}
	return body, nil
}

type credential struct {
	Username string
	Password string
}

// credentialFromServer 는 git credential fill 로 사용자명/비밀번호를 읽는다.
// 명시된 explicitUser 가 있으면 그 값을 사용자명으로 확정한다.
func credentialFromServer(server, explicitUser string) (credential, error) {
	u, err := url.Parse(server)
	if err != nil {
		return credential{}, err
	}

	input := "protocol=" + u.Scheme + "\n" + "host=" + u.Host + "\n\n"
	cmd := exec.Command("git", "credential", "fill")
	cmd.Stdin = strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return credential{}, err
	}

	cred := credential{Username: explicitUser}
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "username=") && cred.Username == "":
			cred.Username = strings.TrimPrefix(line, "username=")
		case strings.HasPrefix(line, "password="):
			cred.Password = strings.TrimPrefix(line, "password=")
		}
	}
	if err := sc.Err(); err != nil {
		return credential{}, err
	}
	if cred.Password == "" {
		return credential{}, fmt.Errorf("credential 에 password 가 없음")
	}
	return cred, nil
}
