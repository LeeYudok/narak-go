package main

// hwpview는 HWP·HWPX 변환 기능을 고치면서 결과를 바로 보는 로컬 개발용 웹 뷰어다.
// 샘플 디렉터리와 브라우저에서 올린 파일을 `nk convert -t <out>.hwpx`로 변환하고, 원본과 변환본을
// rhwp wasm(renderPageSvg)으로 좌우에 렌더한다. 변환 전에 저장소의 소스가 바뀌었으면
// nk를 다시 빌드하므로, 코드를 고친 뒤 브라우저에서 바로 결과를 확인할 수 있다.

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html
var webFS embed.FS

const maxUpload = 64 << 20

type config struct {
	addr string
	dir  string
	rhwp string
	repo string
	work string
}

// runner는 외부 명령을 실행하고 합친 출력을 돌려준다. 테스트에서 바꿔 끼운다.
type runner func(dir string, env []string, name string, args ...string) ([]byte, error)

// buildState는 마지막으로 성공한 nk 빌드의 소스 지문이다. server.mu가 보호한다.
type buildState struct {
	stamp string
	built bool
}

type server struct {
	cfg config
	run runner

	mu    sync.Mutex
	state buildState
}

type fileEntry struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	ModUnix  int64  `json:"mod"`
	Uploaded bool   `json:"uploaded"`
}

type clearResult struct {
	Removed int `json:"removed"`
}

type convertResult struct {
	OK        bool   `json:"ok"`
	Rebuilt   bool   `json:"rebuilt"`
	BuildMS   int64  `json:"buildMs"`
	ConvertMS int64  `json:"convertMs"`
	Output    string `json:"output"`
	SHA256    string `json:"sha256,omitempty"`
	Log       string `json:"log,omitempty"`
	Error     string `json:"error,omitempty"`
}

type stampResult struct {
	Code  string `json:"code"`
	Files string `json:"files"`
}

func main() {
	if code := runCLI(os.Args[1:], os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func runCLI(args []string, stderr io.Writer) int {
	cfg, err := parseFlags(args, stderr, os.Getenv)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(stderr, "hwpview:", err)
		return 2
	}
	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		fmt.Fprintln(stderr, "hwpview:", err)
		return 1
	}
	srv := newServer(cfg, execRunner)
	fmt.Fprintf(stderr, "hwpview: http://%s (dir=%s, rhwp=%s)\n", ln.Addr(), cfg.dir, cfg.rhwp)
	if err := http.Serve(ln, srv.routes()); err != nil {
		fmt.Fprintln(stderr, "hwpview:", err)
		return 1
	}
	return 0
}

func parseFlags(args []string, stderr io.Writer, getenv func(string) string) (config, error) {
	fset := flag.NewFlagSet("hwpview", flag.ContinueOnError)
	fset.SetOutput(stderr)
	var cfg config
	fset.StringVar(&cfg.addr, "addr", "127.0.0.1:8790", "listen address (loopback recommended)")
	fset.StringVar(&cfg.dir, "dir", "", "read-only directory of input samples (optional; uploads go to <work>/uploads)")
	fset.StringVar(&cfg.rhwp, "rhwp", getenv("RHWP_PKG"), "rhwp wasm-pack pkg directory (rhwp.js, rhwp_bg.wasm); env RHWP_PKG")
	fset.StringVar(&cfg.repo, "repo", ".", "narak-go repository root used to build nk")
	fset.StringVar(&cfg.work, "work", "", "work directory for the nk binary and outputs (default: user cache dir)")
	if err := fset.Parse(args); err != nil {
		return config{}, err
	}
	if cfg.rhwp == "" {
		return config{}, errors.New("-rhwp or RHWP_PKG is required (rhwp pkg/ built by wasm-pack)")
	}
	if cfg.work == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return config{}, fmt.Errorf("resolve cache dir: %w", err)
		}
		cfg.work = filepath.Join(cache, "narak-hwpview")
	}
	for _, p := range []*string{&cfg.dir, &cfg.rhwp, &cfg.repo, &cfg.work} {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return config{}, err
		}
		*p = abs
	}
	if _, err := os.Stat(filepath.Join(cfg.rhwp, "rhwp_bg.wasm")); err != nil {
		return config{}, fmt.Errorf("rhwp pkg not found: %w", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.repo, "cmd", "nk")); err != nil {
		return config{}, fmt.Errorf("-repo is not a narak-go checkout: %w", err)
	}
	for _, sub := range []string{"out", "uploads"} {
		if err := os.MkdirAll(filepath.Join(cfg.work, sub), 0o755); err != nil {
			return config{}, err
		}
	}
	return cfg, nil
}

func execRunner(dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	return cmd.CombinedOutput()
}

func newServer(cfg config, run runner) *server {
	return &server{cfg: cfg, run: run}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.Handle("GET /rhwp/", http.StripPrefix("/rhwp/", http.FileServer(http.Dir(s.cfg.rhwp))))
	mux.HandleFunc("GET /api/files", s.handleFiles)
	mux.HandleFunc("GET /api/stamp", s.handleStamp)
	mux.HandleFunc("GET /api/src/{name}", s.handleSource)
	mux.HandleFunc("GET /api/out/{name}", s.handleOutput)
	mux.HandleFunc("POST /api/convert/{name}", s.handleConvert)
	mux.HandleFunc("POST /api/upload/{name}", s.handleUpload)
	mux.HandleFunc("DELETE /api/files/{name}", s.handleDelete)
	mux.HandleFunc("DELETE /api/files", s.handleClear)
	return mux
}

func (s *server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

func (s *server) handleFiles(w http.ResponseWriter, _ *http.Request) {
	files, err := s.listInputs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, files)
}

func (s *server) handleStamp(w http.ResponseWriter, _ *http.Request) {
	code, err := sourceStamp(s.cfg.repo, s.cfg.work)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	files, err := s.listInputs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, stampResult{Code: code, Files: filesStamp(files)})
}

func (s *server) handleSource(w http.ResponseWriter, r *http.Request) {
	name, ok := cleanName(r.PathValue("name"))
	if !ok {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	path, ok := s.inputPath(name)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	serveFile(w, r, path)
}

func (s *server) handleOutput(w http.ResponseWriter, r *http.Request) {
	name, ok := cleanName(r.PathValue("name"))
	if !ok {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	serveFile(w, r, s.outputPath(name))
}

func (s *server) handleConvert(w http.ResponseWriter, r *http.Request) {
	name, ok := cleanName(r.PathValue("name"))
	if !ok {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	path, ok := s.inputPath(name)
	if !ok {
		http.Error(w, "input not found", http.StatusNotFound)
		return
	}
	writeJSON(w, s.convert(name, path))
}

func (s *server) handleUpload(w http.ResponseWriter, r *http.Request) {
	name, ok := cleanName(r.PathValue("name"))
	if !ok {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxUpload+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(data) > maxUpload {
		http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err := os.MkdirAll(s.uploadsDir(), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.WriteFile(filepath.Join(s.uploadsDir(), name), data, 0o644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, fileEntry{Name: name, Size: int64(len(data)), Uploaded: true})
}

// handleDelete removes one uploaded file and its output. Files under -dir
// are never deleted.
func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	name, ok := cleanName(r.PathValue("name"))
	if !ok {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	upload := filepath.Join(s.uploadsDir(), name)
	if _, err := os.Stat(upload); err != nil {
		if _, inDir := s.inputPath(name); inDir {
			http.Error(w, "files in -dir are read-only", http.StatusForbidden)
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := os.Remove(upload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	os.Remove(s.outputPath(name))
	writeJSON(w, clearResult{Removed: 1})
}

// handleClear removes every uploaded file and every converted output.
func (s *server) handleClear(w http.ResponseWriter, _ *http.Request) {
	removed, err := removeFiles(s.uploadsDir())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := removeFiles(filepath.Join(s.cfg.work, "out")); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, clearResult{Removed: removed})
}

// removeFiles deletes the regular files directly in dir and counts them.
func removeFiles(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (s *server) uploadsDir() string {
	return filepath.Join(s.cfg.work, "uploads")
}

// inputPath finds name among the uploads first, then in -dir.
func (s *server) inputPath(name string) (string, bool) {
	dirs := []string{s.uploadsDir()}
	if s.cfg.dir != "" {
		dirs = append(dirs, s.cfg.dir)
	}
	for _, d := range dirs {
		path := filepath.Join(d, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, true
		}
	}
	return "", false
}

// listInputs lists the uploads and the -dir samples; an upload hides a
// sample of the same name.
func (s *server) listInputs() ([]fileEntry, error) {
	if err := os.MkdirAll(s.uploadsDir(), 0o755); err != nil {
		return nil, err
	}
	files, err := readInputs(s.uploadsDir(), true)
	if err != nil {
		return nil, err
	}
	if s.cfg.dir == "" {
		return files, nil
	}
	samples, err := readInputs(s.cfg.dir, false)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[f.Name] = true
	}
	for _, f := range samples {
		if !seen[f.Name] {
			files = append(files, f)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func (s *server) outputPath(name string) string {
	return filepath.Join(s.cfg.work, "out", name+".hwpx")
}

func (s *server) nkPath() string {
	return filepath.Join(s.cfg.work, "nk")
}

// convert는 필요하면 nk를 다시 빌드한 뒤 입력 하나를 HWPX로 변환한다.
// 빌드와 변환이 같은 산출물을 쓰므로 요청을 직렬화한다.
func (s *server) convert(name, input string) convertResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	res := convertResult{Output: "/api/out/" + name}
	stamp, err := sourceStamp(s.cfg.repo, s.cfg.work)
	if err != nil {
		res.Error = "stamp: " + err.Error()
		return res
	}
	if !s.state.built || s.state.stamp != stamp {
		start := time.Now()
		out, err := s.run(s.cfg.repo, goEnv(), "go", "build", "-o", s.nkPath(), "./cmd/nk")
		res.BuildMS = time.Since(start).Milliseconds()
		res.Rebuilt = true
		if err != nil {
			s.state = buildState{}
			res.Error = "build: " + err.Error()
			res.Log = string(out)
			return res
		}
		s.state = buildState{stamp: stamp, built: true}
	}

	target := s.outputPath(name)
	os.Remove(target)
	start := time.Now()
	out, err := s.run(filepath.Dir(input), nil, s.nkPath(), "convert", "-t", target, input)
	res.ConvertMS = time.Since(start).Milliseconds()
	res.Log = string(out)
	if err != nil {
		res.Error = "convert: " + err.Error()
		return res
	}
	data, err := os.ReadFile(target)
	if err != nil {
		res.Error = "read output: " + err.Error()
		return res
	}
	sum := sha256.Sum256(data)
	res.SHA256 = hex.EncodeToString(sum[:])
	res.OK = true
	return res
}

func goEnv() []string {
	return []string{"CGO_ENABLED=0", "GOPROXY=off", "GOSUMDB=off"}
}

// cleanName은 샘플 디렉터리 바로 아래의 파일 이름만 받는다.
func cleanName(name string) (string, bool) {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) {
		return "", false
	}
	return name, true
}

func readInputs(dir string, uploaded bool) ([]fileEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := make([]fileEntry, 0, len(entries))
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		files = append(files, fileEntry{Name: e.Name(), Size: info.Size(), ModUnix: info.ModTime().UnixNano(), Uploaded: uploaded})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func filesStamp(files []fileEntry) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\x00%d\x00%d\x00%t\n", f.Name, f.Size, f.ModUnix, f.Uploaded)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// sourceStamp는 nk 바이너리에 영향을 주는 저장소 파일(테스트·testdata 제외, go:embed 자료 포함)의
// 경로·크기·수정 시각으로 지문을 만든다. 파일이 지워져도 지문이 바뀐다.
func sourceStamp(repo, work string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != repo && (strings.HasPrefix(name, ".") || name == "testdata" || name == "node_modules" || path == work) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repo, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00%d\n", filepath.ToSlash(rel), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

func serveFile(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
