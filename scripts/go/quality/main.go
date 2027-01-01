// Command quality scores nk's Markdown output per document format.
//
// Each document under -root may have a <file>.ref.txt next to it: its text as
// an independent tool reads it. A document without one only counts for
// stability. A <file>.fields.tsv lists the values of a form and the headings
// they belong under. See docs/QUALITY.md for the criteria.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const refSuffix = ".ref.txt"

type result struct {
	format string
	file   string
	card   scorecard
	hasRef bool
	note   string

	hasFields  bool
	fields     fieldCounts
	fieldNotes []string
}

type options struct {
	root    string
	nk      string
	timeout time.Duration
	workers int
	worst   int
	min     float64
}

func main() {
	var o options
	flag.StringVar(&o.root, "root", "", "directory with one subdirectory per format")
	flag.StringVar(&o.nk, "nk", "", "nk binary to score (default: build ./cmd/nk)")
	flag.DurationVar(&o.timeout, "timeout", 30*time.Second, "time limit per document")
	flag.IntVar(&o.workers, "j", max(1, runtime.NumCPU()/2), "documents converted at once")
	flag.IntVar(&o.worst, "worst", 0, "also list the N lowest documents of each format")
	flag.Float64Var(&o.min, "min", 0, "fail if any format scores below this")
	flag.Parse()
	if o.root == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ok, err := run(o, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "quality:", err)
		os.Exit(2)
	}
	if !ok {
		os.Exit(1)
	}
}

func run(o options, w io.Writer) (bool, error) {
	files, err := documents(o.root)
	if err != nil {
		return false, err
	}
	if len(files) == 0 {
		return false, errors.New("no documents under " + o.root)
	}
	tmp, err := os.MkdirTemp("", "nk-quality-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(tmp)
	if o.nk == "" {
		o.nk = filepath.Join(tmp, "nk.exe")
		if out, err := exec.Command("go", "build", "-o", o.nk, "./cmd/nk").CombinedOutput(); err != nil {
			return false, fmt.Errorf("build nk: %w: %s", err, out)
		}
	}
	results := make([]result, len(files))
	errs := make([]error, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range max(1, o.workers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i], errs[i] = evaluate(o, files[i], filepath.Join(tmp, fmt.Sprint(i)))
			}
		}()
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return false, err
	}
	return report(w, results, o), nil
}

// documents lists the files one level below root, as format/name.
func documents(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.Count(filepath.ToSlash(rel), "/") == 1 &&
			!strings.HasSuffix(rel, refSuffix) && !strings.HasSuffix(rel, fieldsSuffix) && !strings.HasPrefix(d.Name(), ".") {
			files = append(files, rel)
		}
		return nil
	})
	return files, err
}

func evaluate(o options, rel, out string) (result, error) {
	r := result{format: filepath.Dir(rel), file: filepath.Base(rel)}
	src := filepath.Join(o.root, rel)
	refBytes, err := os.ReadFile(src + refSuffix)
	r.hasRef = err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	var fields []field
	fieldBytes, err := os.ReadFile(src + fieldsSuffix)
	r.hasFields = err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	if r.hasFields {
		if fields, err = parseFields(string(fieldBytes)); err != nil {
			return r, fmt.Errorf("%s: %w", rel+fieldsSuffix, err)
		}
		r.fields, r.fieldNotes = placeFields("", fields) // until the conversion succeeds
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		return r, err
	}
	defer os.RemoveAll(out)

	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	defer cancel()
	var log bytes.Buffer
	cmd := exec.CommandContext(ctx, o.nk, "-j", "1", "-i", "-o", out, src)
	cmd.Stdout, cmd.Stderr = &log, &log
	runErr := cmd.Run()
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return r, fmt.Errorf("run nk: %w", runErr)
	}
	// Exit code 1 is nk's own error. Anything else is a crash.
	switch {
	case ctx.Err() != nil:
		r.note = "시간 초과"
	case exit != nil && exit.ExitCode() != 1:
		r.note = fmt.Sprintf("비정상 종료(%d)", exit.ExitCode())
	}
	if r.note != "" {
		r.card.set(critStable, 0)
	} else {
		r.card.set(critStable, 1)
	}
	if runErr != nil {
		if r.note == "" {
			r.note = "변환 실패: " + lastLine(log.String())
		}
		if r.hasRef {
			scoreText(&r.card, "", string(refBytes), spreadsheet(r.format))
		}
		return r, nil
	}
	mds, err := filepath.Glob(filepath.Join(globEscape(out), "*.md"))
	if err != nil {
		return r, err
	}
	if len(mds) != 1 {
		return r, fmt.Errorf("%s: %d Markdown files", rel, len(mds))
	}
	md, err := os.ReadFile(mds[0])
	if err != nil {
		return r, err
	}
	if r.hasRef {
		scoreText(&r.card, string(md), string(refBytes), spreadsheet(r.format))
	}
	if r.hasFields {
		r.fields, r.fieldNotes = placeFields(string(md), fields)
	}
	scoreClean(&r.card, string(md))
	scoreTables(&r.card, string(md))
	scoreLinks(&r.card, string(md), func(target string) bool {
		if r.format == "html" {
			return true // the page points at files it came without
		}
		_, err := os.Stat(filepath.Join(out, target))
		return err == nil
	})
	return r, nil
}

func spreadsheet(format string) bool {
	return format == "xls" || format == "xlsx" || format == "ods"
}

func globEscape(s string) string {
	return strings.NewReplacer(`[`, `\[`, `*`, `\*`, `?`, `\?`).Replace(s)
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// report prints one row per format and tells whether all reach o.min.
func report(w io.Writer, results []result, o options) bool {
	byFormat := map[string][]result{}
	for _, r := range results {
		byFormat[r.format] = append(byFormat[r.format], r)
	}
	formats := make([]string, 0, len(byFormat))
	for f := range byFormat {
		formats = append(formats, f)
	}
	sort.Strings(formats)
	fmt.Fprintf(w, "| 포맷 | 문서 | 글 비교 | 점수 | 90점 미만 |")
	for _, n := range critNames {
		fmt.Fprintf(w, " %s |", n)
	}
	fmt.Fprintf(w, " 정밀도(참고) |\n|---|---:|---:|---:|---:|%s\n", strings.Repeat("---:|", int(critCount)+1))
	pass := true
	for _, f := range formats {
		rs := byFormat[f]
		sort.SliceStable(rs, func(i, j int) bool { return rs[i].card.total() < rs[j].card.total() })
		var sum, precision float64
		var refs, low int
		var shares [critCount]float64
		var n [critCount]int
		for _, r := range rs {
			t := r.card.total()
			sum += t
			if r.card.applies[critText] {
				refs++
				precision += r.card.precision
			}
			if t < 90 {
				low++
			}
			for c := range shares {
				if r.card.applies[c] {
					shares[c] += r.card.share[c]
					n[c]++
				}
			}
		}
		score := sum / float64(len(rs))
		pass = pass && score >= o.min
		fmt.Fprintf(w, "| %s | %d | %d | %.1f | %d |", f, len(rs), refs, score, low)
		for c := range shares {
			if n[c] == 0 {
				fmt.Fprint(w, " - |")
				continue
			}
			fmt.Fprintf(w, " %.1f%% |", 100*shares[c]/float64(n[c]))
		}
		fmt.Fprintf(w, " %.1f%% |\n", 100*precision/float64(max(1, refs)))
	}
	for _, f := range formats {
		for i, r := range byFormat[f] {
			if i >= o.worst || r.card.total() >= 99.95 {
				break
			}
			fmt.Fprintf(w, "\n%5.1f %s/%s", r.card.total(), f, r.file)
			for c := range critNames {
				if r.card.applies[c] && r.card.share[c] < 0.995 {
					fmt.Fprintf(w, " [%s %.0f%%]", critNames[c], 100*r.card.share[c])
				}
			}
			if r.note != "" {
				fmt.Fprintf(w, " %s", r.note)
			}
		}
	}
	if o.worst > 0 {
		fmt.Fprintln(w)
	}
	reportFields(w, formats, byFormat, o.worst)
	return pass
}

// reportFields prints where the values of forms turned up. It is apart from
// the score, which stays comparable with runs on documents without fields.
func reportFields(w io.Writer, formats []string, byFormat map[string][]result, worst int) {
	head := "\n| 포맷 | 서식 문서 | 제목 있는 값 | 맞는 칸 | 다른 칸 | 없음 | 제목 없는 값 | 찾음 |\n|---|---:|---:|---:|---:|---:|---:|---:|\n"
	for _, f := range formats {
		var n fieldCounts
		docs := 0
		for _, r := range byFormat[f] {
			if r.hasFields {
				docs++
				n.add(r.fields)
			}
		}
		if docs == 0 {
			continue
		}
		fmt.Fprintf(w, "%s| %s | %d | %d | %d (%.1f%%) | %d | %d | %d | %d |\n", head, f, docs,
			sum(n.headed), n.headed[placeRight], 100*float64(n.headed[placeRight])/float64(max(1, sum(n.headed))),
			n.headed[placeWrong], n.headed[placeMissing], sum(n.bare), n.bare[placeRight])
		head = ""
	}
	for _, f := range formats {
		for _, r := range byFormat[f] {
			for i, note := range r.fieldNotes {
				if i >= worst {
					if worst > 0 {
						fmt.Fprintf(w, "%s/%s 외 %d건\n", f, r.file, len(r.fieldNotes)-worst)
					}
					break
				}
				fmt.Fprintf(w, "%s/%s %s\n", f, r.file, note)
			}
		}
	}
}
