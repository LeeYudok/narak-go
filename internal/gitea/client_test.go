package gitea

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCreateIssue_AuthAndBody(t *testing.T) {
	u := "225090"
	p := "s3cret"
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 경로 검증
		if r.URL.Path != "/api/v1/repos/narak/testrepo/issues" {
			t.Errorf("경로 = %q, want /api/v1/repos/narak/testrepo/issues", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("메서드 = %s, want POST", r.Method)
		}
		// Content-Type 검증
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want urlencoded", ct)
		}
		// Basic 인증 헤더 검증
		got, ok := r.Header["Authorization"]
		if !ok || len(got) == 0 {
			t.Fatalf("Authorization 헤더 없음")
		}
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte(u+":"+p))
		if got[0] != want {
			t.Errorf("Authorization = %q, want %q", got[0], want)
		}
		// 폼 본문 검증 (title/body)
		body, _ := io.ReadAll(r.Body)
		vals, err := url.ParseQuery(string(body))
		if err != nil {
			t.Fatalf("폼 파싱 실패: %v", err)
		}
		if vals.Get("title") != "개발 이슈 제목" {
			t.Errorf("title = %q, want 한글 제목 유지", vals.Get("title"))
		}
		if vals.Get("body") != "본문입니다.\n둘째 줄." {
			t.Errorf("body = %q, want 한글 본문(멀티라인)", vals.Get("body"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"number":42,"html_url":"http://x/issues/42","state":"open"}`)
	}))
	defer srv.Close()

	c := &Client{Server: "http://example.com", User: u, Password: p, HTTP: srv.Client()}
	iss, err := c.CreateIssue("narak", "testrepo", "개발 이슈 제목", "본문입니다.\n둘째 줄.")
	if err != nil {
		t.Fatalf("CreateIssue 오류: %v", err)
	}
	if iss.Number != 42 {
		t.Errorf("Number = %d, want 42", iss.Number)
	}
	if iss.State != "open" {
		t.Errorf("State = %q, want open", iss.State)
	}
	if iss.HTMLURL == "" {
		t.Errorf("HTMLURL 비어 있음")
	}
}

func TestCreateIssue_ServerPrefixStripped(t *testing.T) {
	var gotPath string
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"number":1,"state":"open","html_url":"http://x/i/1"}`)
	}))
	defer srv.Close()

	c := &Client{Server: "http://example.com" + "/", User: "u", Password: "p", HTTP: srv.Client()}
	if _, err := c.CreateIssue("o", "r", "t", "b"); err != nil {
		t.Fatalf("CreateIssue 오류: %v", err)
	}
	if gotPath != "/api/v1/repos/o/r/issues" {
		t.Errorf("경로 = %q, want /api/v1/repos/o/r/issues (서버 슬래시 중복 방지)", gotPath)
	}
}

func TestCreateIssue_Non2xxReturnsError(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"message":"invalid credentials"}`)
	}))
	defer srv.Close()

	c := &Client{Server: "http://example.com", User: "u", Password: "p", HTTP: srv.Client()}
	if _, err := c.CreateIssue("o", "r", "t", "b"); err == nil {
		t.Fatal("401 응답에서 오류가 없어야 함")
	} else if !strings.Contains(err.Error(), "401") {
		t.Errorf("오류에 상태코드 없음: %v", err)
	}
}
