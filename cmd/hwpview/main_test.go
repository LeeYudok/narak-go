package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRun struct {
	calls    []string
	buildErr error
	convErr  error
	output   []byte
}

func (f *fakeRun) run(dir string, env []string, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if name == "go" {
		return []byte("build log"), f.buildErr
	}
	if f.convErr != nil {
		return []byte("convert log"), f.convErr
	}
	target := args[len(args)-2]
	return []byte("converted"), os.WriteFile(target, f.output, 0o644)
}

func setup(t *testing.T) (config, string) {
	t.Helper()
	root := t.TempDir()
	cfg := config{
		dir:  filepath.Join(root, "samples"),
		rhwp: filepath.Join(root, "pkg"),
		repo: filepath.Join(root, "repo"),
		work: filepath.Join(root, "work"),
	}
	for _, d := range []string{cfg.dir, cfg.rhwp, filepath.Join(cfg.repo, "cmd", "nk"), filepath.Join(cfg.repo, "testdata"), filepath.Join(cfg.work, "out")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, filepath.Join(cfg.rhwp, "rhwp_bg.wasm"), "wasm")
	mustWrite(t, filepath.Join(cfg.rhwp, "rhwp.js"), "export default 1")
	mustWrite(t, filepath.Join(cfg.repo, "cmd", "nk", "main.go"), "package main")
	mustWrite(t, filepath.Join(cfg.dir, "a.hwp"), "HWP")
	mustWrite(t, filepath.Join(cfg.dir, ".hidden"), "x")
	return cfg, root
}

func mustWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func do(t *testing.T, h http.Handler, method, url string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, url, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeConvert(t *testing.T, rec *httptest.ResponseRecorder) convertResult {
	t.Helper()
	var res convertResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return res
}

func TestParseFlags(t *testing.T) {
	cfg, _ := setup(t)
	env := func(k string) string {
		if k == "RHWP_PKG" {
			return cfg.rhwp
		}
		return ""
	}
	var stderr bytes.Buffer
	got, err := parseFlags([]string{"-dir", cfg.dir, "-repo", cfg.repo, "-work", cfg.work}, &stderr, env)
	if err != nil {
		t.Fatal(err)
	}
	if got.rhwp != cfg.rhwp || got.addr != "127.0.0.1:8790" {
		t.Fatalf("config = %+v", got)
	}
	// -dir 없이도 업로드만으로 쓸 수 있다.
	noDir, err := parseFlags([]string{"-repo", cfg.repo, "-work", cfg.work}, &stderr, env)
	if err != nil || noDir.dir != "" {
		t.Fatalf("without -dir: %+v %v", noDir, err)
	}
	if _, err := os.Stat(filepath.Join(cfg.work, "uploads")); err != nil {
		t.Fatalf("uploads dir: %v", err)
	}

	tests := []struct {
		name string
		args []string
		env  func(string) string
		want string
	}{
		{"no rhwp", []string{"-dir", cfg.dir}, func(string) string { return "" }, "RHWP_PKG"},
		{"bad rhwp", []string{"-dir", cfg.dir, "-rhwp", cfg.dir}, env, "rhwp pkg not found"},
		{"bad repo", []string{"-dir", cfg.dir, "-repo", cfg.dir, "-work", cfg.work}, env, "not a narak-go checkout"},
		{"bad flag", []string{"-nope"}, env, "not defined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseFlags(tt.args, &stderr, tt.env)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestParseFlagsDefaultWork(t *testing.T) {
	cfg, root := setup(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("HOME", filepath.Join(root, "home"))
	got, err := parseFlags([]string{"-dir", cfg.dir, "-rhwp", cfg.rhwp, "-repo", cfg.repo}, &bytes.Buffer{}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got.work) != "narak-hwpview" {
		t.Fatalf("work = %s", got.work)
	}
}

func TestRunCLI(t *testing.T) {
	var stderr bytes.Buffer
	if code := runCLI([]string{"-h"}, &stderr); code != 0 {
		t.Fatalf("help code = %d", code)
	}
	if code := runCLI([]string{}, &stderr); code != 2 {
		t.Fatalf("missing dir code = %d", code)
	}
	cfg, _ := setup(t)
	if code := runCLI([]string{"-dir", cfg.dir, "-rhwp", cfg.rhwp, "-repo", cfg.repo, "-work", cfg.work, "-addr", "256.0.0.1:0"}, &stderr); code != 1 {
		t.Fatalf("bad addr code = %d", code)
	}
}

func TestCleanName(t *testing.T) {
	tests := []struct {
		in string
		ok bool
	}{
		{"a.hwp", true},
		{"표준 양식.hwpx", true},
		{"", false},
		{".env", false},
		{"..", false},
		{"a/b.hwp", false},
		{`a\b.hwp`, false},
	}
	for _, tt := range tests {
		if _, ok := cleanName(tt.in); ok != tt.ok {
			t.Errorf("cleanName(%q) ok = %v, want %v", tt.in, ok, tt.ok)
		}
	}
}

func TestSourceStamp(t *testing.T) {
	cfg, _ := setup(t)
	first, err := sourceStamp(cfg.repo, cfg.work)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(cfg.repo, "x_test.go"), "package main")
	mustWrite(t, filepath.Join(cfg.repo, "testdata", "f.hwp"), "x")
	if same, _ := sourceStamp(cfg.repo, cfg.work); same != first {
		t.Fatal("tests and testdata must not change the stamp")
	}
	mustWrite(t, filepath.Join(cfg.repo, "tmpl.xml"), "<x/>")
	changed, _ := sourceStamp(cfg.repo, cfg.work)
	if changed == first {
		t.Fatal("embedded asset change must change the stamp")
	}
	if err := os.Remove(filepath.Join(cfg.repo, "tmpl.xml")); err != nil {
		t.Fatal(err)
	}
	if back, _ := sourceStamp(cfg.repo, cfg.work); back != first {
		t.Fatal("removing the file must restore the stamp")
	}
	if _, err := sourceStamp(filepath.Join(cfg.repo, "missing"), cfg.work); err == nil {
		t.Fatal("missing repo must fail")
	}
}

func TestRoutes(t *testing.T) {
	cfg, _ := setup(t)
	fake := &fakeRun{output: []byte("HWPX")}
	h := newServer(cfg, fake.run).routes()

	if rec := do(t, h, "GET", "/", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "/rhwp/rhwp.js") {
		t.Fatalf("index = %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/rhwp/rhwp_bg.wasm", nil); rec.Code != 200 || rec.Body.String() != "wasm" {
		t.Fatalf("rhwp = %d %q", rec.Code, rec.Body.String())
	}

	rec := do(t, h, "GET", "/api/files", nil)
	var files []fileEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &files); err != nil || len(files) != 1 || files[0].Name != "a.hwp" {
		t.Fatalf("files = %s", rec.Body.String())
	}

	if rec := do(t, h, "GET", "/api/src/a.hwp", nil); rec.Body.String() != "HWP" {
		t.Fatalf("src = %q", rec.Body.String())
	}
	if rec := do(t, h, "GET", "/api/src/.hidden", nil); rec.Code != 400 {
		t.Fatalf("hidden src = %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/src/none.hwp", nil); rec.Code != 404 {
		t.Fatalf("missing src = %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/out/.x", nil); rec.Code != 400 {
		t.Fatalf("bad out = %d", rec.Code)
	}

	res := decodeConvert(t, do(t, h, "POST", "/api/convert/a.hwp", nil))
	if !res.OK || !res.Rebuilt || res.SHA256 == "" || res.Output != "/api/out/a.hwp" {
		t.Fatalf("first convert = %+v", res)
	}
	res = decodeConvert(t, do(t, h, "POST", "/api/convert/a.hwp", nil))
	if !res.OK || res.Rebuilt {
		t.Fatalf("second convert must reuse the build: %+v", res)
	}
	if rec := do(t, h, "GET", "/api/out/a.hwp", nil); rec.Body.String() != "HWPX" {
		t.Fatalf("out = %q", rec.Body.String())
	}

	// 소스가 바뀌면 다시 빌드한다.
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(cfg.repo, "cmd", "nk", "main.go"), later, later); err != nil {
		t.Fatal(err)
	}
	if res := decodeConvert(t, do(t, h, "POST", "/api/convert/a.hwp", nil)); !res.Rebuilt {
		t.Fatalf("changed source must rebuild: %+v", res)
	}

	if rec := do(t, h, "POST", "/api/convert/none.hwp", nil); rec.Code != 404 {
		t.Fatalf("missing convert = %d", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/convert/.x", nil); rec.Code != 400 {
		t.Fatalf("bad convert = %d", rec.Code)
	}

	var stamp stampResult
	if err := json.Unmarshal(do(t, h, "GET", "/api/stamp", nil).Body.Bytes(), &stamp); err != nil || stamp.Code == "" || stamp.Files == "" {
		t.Fatalf("stamp = %+v %v", stamp, err)
	}

	if rec := do(t, h, "POST", "/api/upload/b.hwpx", []byte("NEW")); rec.Code != 200 {
		t.Fatalf("upload = %d", rec.Code)
	}
	if data, err := os.ReadFile(filepath.Join(cfg.work, "uploads", "b.hwpx")); err != nil || string(data) != "NEW" {
		t.Fatalf("uploaded = %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(cfg.dir, "b.hwpx")); err == nil {
		t.Fatal("upload must not write into -dir")
	}
	if rec := do(t, h, "POST", "/api/upload/.env", []byte("x")); rec.Code != 400 {
		t.Fatalf("bad upload = %d", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/upload/big.hwp", make([]byte, maxUpload+1)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("big upload = %d", rec.Code)
	}
}

func TestUploadsListDeleteClear(t *testing.T) {
	cfg, _ := setup(t)
	fake := &fakeRun{output: []byte("HWPX")}
	h := newServer(cfg, fake.run).routes()
	for _, name := range []string{"a.hwp", "u.hwp", "v.hwpx"} {
		if rec := do(t, h, "POST", "/api/upload/"+name, []byte("UP-"+name)); rec.Code != 200 {
			t.Fatalf("upload %s = %d", name, rec.Code)
		}
	}

	var files []fileEntry
	if err := json.Unmarshal(do(t, h, "GET", "/api/files", nil).Body.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
		if !f.Uploaded {
			t.Errorf("%s: an upload must hide the -dir sample of the same name", f.Name)
		}
	}
	if strings.Join(names, ",") != "a.hwp,u.hwp,v.hwpx" {
		t.Fatalf("files = %v", names)
	}
	if rec := do(t, h, "GET", "/api/src/a.hwp", nil); rec.Body.String() != "UP-a.hwp" {
		t.Fatalf("upload must win over -dir: %q", rec.Body.String())
	}
	if res := decodeConvert(t, do(t, h, "POST", "/api/convert/u.hwp", nil)); !res.OK {
		t.Fatalf("convert upload = %+v", res)
	}

	if rec := do(t, h, "DELETE", "/api/files/u.hwp", nil); rec.Code != 200 {
		t.Fatalf("delete = %d", rec.Code)
	}
	for _, p := range []string{filepath.Join(cfg.work, "uploads", "u.hwp"), filepath.Join(cfg.work, "out", "u.hwp.hwpx")} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s left after delete", p)
		}
	}
	if rec := do(t, h, "DELETE", "/api/files/u.hwp", nil); rec.Code != 404 {
		t.Fatalf("delete again = %d", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/files/.x", nil); rec.Code != 400 {
		t.Fatalf("bad delete = %d", rec.Code)
	}

	rec := do(t, h, "DELETE", "/api/files", nil)
	var cleared clearResult
	if err := json.Unmarshal(rec.Body.Bytes(), &cleared); err != nil || cleared.Removed != 2 {
		t.Fatalf("clear = %s %v", rec.Body.String(), err)
	}
	// -dir 원본은 비우기 뒤에도 남고, 개별 삭제도 거부한다.
	if _, err := os.Stat(filepath.Join(cfg.dir, "a.hwp")); err != nil {
		t.Fatalf("-dir sample removed: %v", err)
	}
	if rec := do(t, h, "DELETE", "/api/files/a.hwp", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("delete -dir sample = %d", rec.Code)
	}
	if entries, _ := os.ReadDir(filepath.Join(cfg.work, "out")); len(entries) != 0 {
		t.Fatalf("outputs left after clear: %d", len(entries))
	}
}

func TestRemoveFiles(t *testing.T) {
	if n, err := removeFiles(filepath.Join(t.TempDir(), "missing")); n != 0 || err != nil {
		t.Fatalf("missing dir = %d %v", n, err)
	}
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "f"), "x")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if n, err := removeFiles(dir); n != 1 || err != nil {
		t.Fatalf("removeFiles = %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); err != nil {
		t.Fatal("directories must stay")
	}
}

func TestConvertFailures(t *testing.T) {
	cfg, _ := setup(t)
	fake := &fakeRun{buildErr: errors.New("exit 1")}
	srv := newServer(cfg, fake.run)
	res := srv.convert("a.hwp", filepath.Join(cfg.dir, "a.hwp"))
	if res.OK || !strings.HasPrefix(res.Error, "build:") || res.Log != "build log" {
		t.Fatalf("build failure = %+v", res)
	}
	if srv.state.built {
		t.Fatal("failed build must not be cached")
	}

	fake.buildErr = nil
	fake.convErr = errors.New("exit 1")
	res = srv.convert("a.hwp", filepath.Join(cfg.dir, "a.hwp"))
	if res.OK || !strings.HasPrefix(res.Error, "convert:") || res.Log != "convert log" {
		t.Fatalf("convert failure = %+v", res)
	}

	// 변환기가 성공했다고 했지만 출력이 없으면 실패로 본다.
	srv.run = func(string, []string, string, ...string) ([]byte, error) { return nil, nil }
	if res := srv.convert("a.hwp", filepath.Join(cfg.dir, "a.hwp")); res.OK || !strings.HasPrefix(res.Error, "read output:") {
		t.Fatalf("missing output = %+v", res)
	}

	srv.cfg.repo = filepath.Join(cfg.repo, "missing")
	if res := srv.convert("a.hwp", filepath.Join(cfg.dir, "a.hwp")); !strings.HasPrefix(res.Error, "stamp:") {
		t.Fatalf("stamp failure = %+v", res)
	}
}

func TestListErrors(t *testing.T) {
	cfg, _ := setup(t)
	cfg.dir = filepath.Join(cfg.dir, "missing")
	h := newServer(cfg, (&fakeRun{}).run).routes()
	if rec := do(t, h, "GET", "/api/files", nil); rec.Code != 500 {
		t.Fatalf("files = %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/stamp", nil); rec.Code != 500 {
		t.Fatalf("stamp = %d", rec.Code)
	}
	cfg.repo = cfg.dir
	h = newServer(cfg, (&fakeRun{}).run).routes()
	if rec := do(t, h, "GET", "/api/stamp", nil); rec.Code != 500 {
		t.Fatalf("stamp repo = %d", rec.Code)
	}
}

func TestExecRunner(t *testing.T) {
	out, err := execRunner(t.TempDir(), []string{"HWPVIEW_TEST=1"}, "go", "env", "GOPROXY")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
