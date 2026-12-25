// Command rewritebench compares `nk convert -rewrite` instructions and models
// on one source document.
//
//	rewritebench run   -src SRC -out DIR -url URL -prompt TAG=FILE|PROFILE... -models M1,M2
//	rewritebench score -src SRC [-checker PATH] [-json FILE] OUT.md...
//
// run writes DIR/TAG-MODEL.md and .hwpx for every prompt and model and
// DIR/runs.json with the time and missing-fact count of each. score rates the
// Markdown files on layout, quality and readability and prints a ranking.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"narak"
	"narak/cmd/internal/rewrite"
	"narak/internal/docir"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "rewritebench:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: rewritebench run|score ...")
	}
	switch args[0] {
	case "run":
		return runBench(args[1:], stderr)
	case "score":
		return runScore(args[1:], stdout)
	}
	return fmt.Errorf("unknown command %q (want run or score)", args[0])
}

// listFlag collects a repeated flag.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// readSource returns the source as the Markdown the model is given.
func readSource(path string) (string, error) {
	doc, err := narak.Read(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return docir.ToMarkdown(doc), nil
}

// Run is one prompt × model result in runs.json.
type Run struct {
	Prompt  string  `json:"prompt"`
	Model   string  `json:"model"`
	File    string  `json:"file"`
	Seconds float64 `json:"seconds"`
	Missing int     `json:"missing"`
	Error   string  `json:"error,omitempty"`
}

func runBench(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	src := fs.String("src", "", "source document")
	out := fs.String("out", "", "output directory")
	url := fs.String("url", "", "OpenAI-compatible endpoint (e.g. https://host/v1)")
	keyEnv := fs.String("key-env", "OPENCODE_LLMGW_KEY", "env var holding the API key")
	models := fs.String("models", "", "comma-separated model names")
	timeout := fs.Duration("timeout", 10*time.Minute, "timeout per request")
	jobs := fs.Int("j", 5, "requests in flight")
	var prompts listFlag
	fs.Var(&prompts, "prompt", "TAG=FILE or TAG=PROFILE, repeatable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *src == "" || *out == "" || *url == "" || *models == "" || len(prompts) == 0 {
		return errors.New("run needs -src, -out, -url, -models and -prompt")
	}
	srcMD, err := readSource(*src)
	if err != nil {
		return err
	}
	type job struct{ tag, instruction, model string }
	var todo []job
	for _, p := range prompts {
		tag, ref, ok := strings.Cut(p, "=")
		if !ok || tag == "" || ref == "" {
			return fmt.Errorf("-prompt %q: want TAG=FILE or TAG=PROFILE", p)
		}
		file := ""
		if _, err := os.Stat(ref); err == nil {
			file = ref
		}
		ins, err := rewrite.Instruction(ref, file)
		if err != nil {
			return err
		}
		for _, m := range strings.Split(*models, ",") {
			if m = strings.TrimSpace(m); m != "" {
				todo = append(todo, job{tag, ins, m})
			}
		}
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}

	runs := make([]Run, len(todo))
	sem := make(chan struct{}, max(1, *jobs))
	var wg sync.WaitGroup
	var logMu sync.Mutex
	for i, j := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			base := filepath.Join(*out, j.tag+"-"+strings.ReplaceAll(j.model, "/", "_"))
			cfg := rewrite.Config{URL: *url, Model: j.model, APIKey: os.Getenv(*keyEnv), Timeout: *timeout}
			start := time.Now()
			r := Run{Prompt: j.tag, Model: j.model, File: base + ".md"}
			md, err := rewrite.Rewrite(cfg, j.instruction, srcMD)
			r.Seconds = float64(time.Since(start).Milliseconds()) / 1000
			if err == nil {
				err = os.WriteFile(r.File, []byte(md+"\n"), 0o644)
			}
			if err == nil {
				err = narak.WriteMarkdown(base+".hwpx", md)
			}
			if err != nil {
				r.Error = err.Error()
			} else {
				r.Missing = len(rewrite.MissingFacts(srcMD, md))
			}
			runs[i] = r
			logMu.Lock()
			fmt.Fprintf(stderr, "%s\t%s\t%.1fs\tmissing=%d\t%s\n", j.tag, j.model, r.Seconds, r.Missing, r.Error)
			logMu.Unlock()
		}()
	}
	wg.Wait()
	b, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*out, "runs.json"), append(b, '\n'), 0o644)
}

func runScore(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("score", flag.ContinueOnError)
	src := fs.String("src", "", "source document")
	checker := fs.String("checker", "", "dok3-writer-kr check-writing script (optional)")
	jsonOut := fs.String("json", "", "also write the scores as JSON here")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *src == "" || fs.NArg() == 0 {
		return errors.New("score needs -src and at least one Markdown file")
	}
	srcMD, err := readSource(*src)
	if err != nil {
		return err
	}
	s := newSource(srcMD)
	var scores []Score
	for _, f := range fs.Args() {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		errs := -1
		if *checker != "" {
			if errs, err = checkWriting(*checker, f); err != nil {
				return err
			}
		}
		scores = append(scores, scoreReport(strings.TrimSuffix(filepath.Base(f), ".md"), s, string(b), errs))
	}
	rank(scores)
	if *jsonOut != "" {
		b, err := json.MarshalIndent(scores, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*jsonOut, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	_, err = io.WriteString(stdout, formatTable(scores))
	return err
}

// checkWriting runs the writer-kr checker on path and returns its error
// count. The checker exits 1 when it finds errors; that is not a failure.
func checkWriting(script, path string) (int, error) {
	cmd := exec.Command("bash", script, "--json", path)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return 0, fmt.Errorf("check-writing %s: %w", path, err)
	}
	var res struct {
		Errors int `json:"errors"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		return 0, fmt.Errorf("check-writing %s: decode: %w", path, err)
	}
	return res.Errors, nil
}

// formatTable renders the ranking and the per-item detail as Markdown.
func formatTable(scores []Score) string {
	var b strings.Builder
	b.WriteString("| 순위 | 결과 | 레이아웃 | 품질 | 보기 편함 | 총점 |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, s := range scores {
		fmt.Fprintf(&b, "| %d | %s | %.1f | %.1f | %.1f | %.1f |\n", s.Rank, s.Name, s.Axes[0].Total, s.Axes[1].Total, s.Axes[2].Total, s.Total)
	}
	if len(scores) == 0 {
		return b.String()
	}
	b.WriteString("\n| 항목 | 배점 |")
	for _, s := range scores {
		b.WriteString(" " + s.Name + " |")
	}
	b.WriteString("\n| --- | --- |" + strings.Repeat(" --- |", len(scores)) + "\n")
	for ai, axis := range scores[0].Axes {
		for ii, it := range axis.Items {
			fmt.Fprintf(&b, "| %s: %s | %.0f |", axis.Name, it.Name, it.Max)
			for _, s := range scores {
				got := s.Axes[ai].Items[ii]
				if got.Raw == "" {
					fmt.Fprintf(&b, " %.1f |", got.Points)
				} else {
					fmt.Fprintf(&b, " %.1f (%s) |", got.Points, got.Raw)
				}
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
