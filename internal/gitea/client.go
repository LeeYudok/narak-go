package gitea

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Issue 는 gitea 이슈 생성 응답의 최소 필드다.
type Issue struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
	State   string `json:"state"`
	Title   string `json:"title"`
}

// Client 는 gitea API 호출 클라이언트다. 표준 라이브러리만 사용한다.
type Client struct {
	Server   string // 예: https://gitea.example.com (base URL, 끝 슬래시 허용)
	User     string // gitea 사용자명
	Password string // gitea 비밀번호(토큰)
	HTTP     *http.Client
}

// CreateIssue 는 owner/repo 에 제목과 본문으로 이슈를 생성한다.
// urlencoded 폼 + Basic 인증을 사용한다. Go 의 url.Values.Encode() 는 UTF-8 을
// 올바르게 퍼센트 인코딩하므로 한글 제목/본문이 깨지지 않는다.
func (c *Client) CreateIssue(owner, repo, title, body string) (*Issue, error) {
	endpoint := strings.TrimRight(c.Server, "/") +
		"/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/issues"

	form := url.Values{}
	form.Set("title", title)
	form.Set("body", body)

	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("CreateIssue 요청 구성 실패: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(c.User, c.Password)

	hc := c.httpClient()
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CreateIssue 전송 실패: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("gitea CreateIssue: HTTP %d: %s",
			resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}

	var iss Issue
	if err := json.Unmarshal(bodyBytes, &iss); err != nil {
		return nil, fmt.Errorf("CreateIssue 응답 파싱 실패: %w", err)
	}
	return &iss, nil
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}
