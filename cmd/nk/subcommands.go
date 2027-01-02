package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"narak"
	"narak/cmd/internal/archive"
	"narak/cmd/internal/frontmatter"
	"narak/cmd/internal/imgocr"
	"narak/cmd/internal/rewrite"
	"narak/internal/classify"
	"narak/internal/detect"
	"narak/internal/docir"
	"narak/internal/markdown"
	"narak/internal/pdf"
)

func printUsage() {
	fmt.Fprintln(os.Stderr, `nk - pure-Go document converter, classifier, and detector

Usage:
  nk <command> [flags] <path...>

Commands:
  convert, c   Convert document(s) or directory to Markdown / target format
  classify, f  Sort files into format folders by content
  detect, d    Probe file format by content (tab-separated output)
  check, k     Check conversion quality (chars, tables, scanned detection)
  edit         Replace text and placeholders in HWP or HWPX
  compose      Compose official, summary, plan, press, or minutes HWP/HWPX
  preview      Render offline SVG/PDF page previews and layout report
  validate     Check HWP or HWPX document structure and layout lint
  version      Show version (also --version)
  help         Show this help

Examples:
  nk -r -m -i -o ./md ./docs
  nk -F chunks -o ./rag sample.hwpx
  nk d *.xls
  nk k *.pdf
  nk f -o ./sorted ./in`)
}

func runDetect(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: nk detect <file...>")
	}
	for _, p := range args {
		res, err := detect.ProbeFile(p)
		if err != nil {
			return err
		}
		fmt.Printf("%s\t%s\tmismatch=%t\t%s\n", res.Format, res.Container, res.ExtMismatch, p)
	}
	return nil
}

func runClassify(args []string) error {
	fset := flag.NewFlagSet("classify", flag.ContinueOnError)
	var outDir, rulesPath string
	var jobs int
	fset.StringVar(&outDir, "out", "", "output root directory")
	fset.StringVar(&outDir, "o", "", "output root directory (shorthand)")
	fset.StringVar(&rulesPath, "rules", "", "custom classify rules JSON path")
	fset.IntVar(&jobs, "jobs", 0, "worker count (0 = auto)")
	fset.IntVar(&jobs, "j", 0, "worker count (shorthand)")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if fset.NArg() < 1 {
		return fmt.Errorf("usage: nk classify [-o DIR] [-rules JSON] [-j N] <in-dir>")
	}
	inDir := fset.Arg(0)
	if outDir == "" {
		outDir = inDir
	}
	workers := jobs
	if workers <= 0 {
		workers = autoWorkers()
	}
	rules := classify.LoadRulesOrFallback(rulesPath)
	report, err := classify.ClassifyDirR(inDir, outDir, rules, workers)
	for _, line := range report {
		fmt.Println(line)
	}
	return err
}

type convertOpts struct {
	outDir           string
	format           string
	anchors          bool
	recursive        bool
	frontmatter      bool
	images           bool
	ocrCfg           imgocr.OCRConfig
	rules            []frontmatter.Rule
	manifest         string
	index            *manifestWriter
	logPath          string
	separateArchives bool
	workers          int
	// sinks receive the per-file log records (-log, -v). log is set by
	// convertTargets for the length of one run.
	sinks []recordSink
	log   convLog
}

func runConvert(args []string) error {
	fset := flag.NewFlagSet("convert", flag.ContinueOnError)
	var outDir, toFile, format, ocrURL, ocrModel, ocrKeyEnv, ocrCache, taxonomyPath, manifestPath, logPath string
	var recursive, fm, images, anchors, verbose bool
	var jobs, ocrMaxDim, ocrJobs int
	var rw rewriteOpts
	fset.StringVar(&outDir, "out", "", "output directory for converted .md files")
	fset.StringVar(&outDir, "o", "", "output directory (shorthand)")
	fset.StringVar(&toFile, "to", "", "target output file path for bidirectional conversion")
	fset.StringVar(&toFile, "t", "", "target output file path (shorthand)")
	fset.StringVar(&format, "format", "md", "output format: md | html | text | chunks | json")
	fset.StringVar(&format, "F", "md", "output format (shorthand)")
	fset.BoolVar(&anchors, "anchors", false, "insert block anchor comments (<!-- block: b-N -->)")
	fset.BoolVar(&recursive, "r", false, "recursively walk directories and extract archives")
	fset.BoolVar(&recursive, "recursive", false, "recursively walk directories and extract archives")
	fset.BoolVar(&fm, "frontmatter", false, "prepend YAML taxonomy frontmatter to .md output")
	fset.BoolVar(&fm, "m", false, "prepend YAML taxonomy frontmatter (shorthand)")
	fset.BoolVar(&images, "images", false, "extract embedded images and link in .md")
	fset.BoolVar(&images, "i", false, "extract embedded images (shorthand)")
	fset.StringVar(&ocrURL, "ocr-url", "", "Vision OCR endpoint URL")
	fset.StringVar(&ocrModel, "ocr-model", "", "Vision OCR model name")
	fset.StringVar(&ocrKeyEnv, "ocr-key-env", "OPENCODE_LLMGW_KEY", "env var for OCR API key")
	fset.StringVar(&ocrCache, "ocr-cache", "", "directory for SHA-256 OCR result cache")
	fset.IntVar(&ocrMaxDim, "ocr-max-dim", imgocr.DefaultMaxDim, "max image dimension in pixels for Vision OCR (0 = original)")
	fset.IntVar(&ocrJobs, "ocr-jobs", 2, "max concurrent Vision OCR requests per PDF")
	fset.StringVar(&taxonomyPath, "taxonomy", "", "external taxonomy rules JSON path")
	fset.StringVar(&manifestPath, "manifest", "", "write JSONL index manifest to path")
	fset.StringVar(&logPath, "log", "", "write a JSONL record per converted file (and a summary) to path")
	fset.BoolVar(&verbose, "v", false, "print a progress line per converted file (and a summary) to stderr")
	fset.IntVar(&jobs, "jobs", 0, "max concurrent workers (0 = auto)")
	fset.IntVar(&jobs, "j", 0, "max concurrent workers (shorthand)")
	fset.StringVar(&rw.profile, "rewrite", "", "with -t: let an LLM restructure the document first ("+strings.Join(rewrite.Profiles(), " | ")+")")
	fset.StringVar(&rw.promptFile, "rewrite-prompt", "", "with -t: LLM instruction file (instead of a -rewrite profile)")
	fset.StringVar(&rw.templatePath, "template", "", "with -t and -rewrite: HWPX cover/header template to append body to")
	fset.BoolVar(&rw.templateFill, "template-fill", false, "with -template and -rewrite: fill {{slot}} placeholders in template via LLM JSON")
	fset.StringVar(&rw.cfg.URL, "llm-url", "", "OpenAI-compatible endpoint for -rewrite (e.g. https://host/v1)")
	fset.StringVar(&rw.cfg.Model, "llm-model", "", "model or route name for -rewrite")
	fset.StringVar(&rw.keyEnv, "llm-key-env", "OPENCODE_LLMGW_KEY", "env var holding the -rewrite API key")
	fset.DurationVar(&rw.cfg.Timeout, "llm-timeout", 5*time.Minute, "timeout of the -rewrite request")
	fset.StringVar(&rw.mdOut, "llm-md", "", "with -rewrite: also save the Markdown the LLM returned to this path")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if fset.NArg() < 1 {
		return fmt.Errorf("usage: nk convert [-o DIR] [-t FILE [-rewrite PROFILE -llm-url URL -llm-model M]] [-r] [-m] [-i] [-j N] [-log FILE] [-v] <file-or-dir...>")
	}
	if toFile != "" && !rw.enabled() && fset.NArg() > 1 {
		return fmt.Errorf("nk convert: -t takes exactly one input, got %d", fset.NArg())
	}
	if rw.enabled() && toFile == "" {
		return fmt.Errorf("nk convert: -rewrite and -rewrite-prompt need -t")
	}

	workers := jobs
	if workers <= 0 {
		workers = autoWorkers()
	}
	runtime.GOMAXPROCS(workers)
	if toFile != "" {
		if rw.enabled() {
			rw.cfg.APIKey = os.Getenv(rw.keyEnv)
			rw.ocr = imgocr.OCRConfig{
				URL:      ocrURL,
				Model:    ocrModel,
				APIKey:   os.Getenv(ocrKeyEnv),
				CacheDir: ocrCache,
				MaxDim:   ocrMaxDim,
				Workers:  ocrJobs,
			}
			if rw.ocr.URL == "" {
				rw.ocr.URL = rw.cfg.URL
				rw.ocr.APIKey = rw.cfg.APIKey
			}
			if err := convertWithRewrite(fset.Args(), toFile, rw, os.Stderr); err != nil {
				return err
			}
		} else if rw.templatePath != "" {
			doc, rerr := narak.Read(fset.Arg(0))
			if rerr != nil {
				return rerr
			}
			if werr := narak.WriteMarkdownWithTemplate(toFile, rw.templatePath, docir.ToMarkdown(doc), nil); werr != nil {
				return werr
			}
		} else if err := narak.Convert(fset.Arg(0), toFile); err != nil {
			return err
		}
		fmt.Println("converted", strings.Join(fset.Args(), ", "), "->", toFile)
		return nil
	}
	var rules []frontmatter.Rule
	if taxonomyPath != "" {
		loaded, lerr := frontmatter.LoadRules(taxonomyPath)
		if lerr != nil {
			return lerr
		}
		rules = loaded
	}
	opts := convertOpts{
		outDir:      outDir,
		format:      format,
		anchors:     anchors,
		recursive:   recursive,
		frontmatter: fm,
		images:      images,
		ocrCfg: imgocr.OCRConfig{
			URL:      ocrURL,
			Model:    ocrModel,
			APIKey:   os.Getenv(ocrKeyEnv),
			CacheDir: ocrCache,
			MaxDim:   ocrMaxDim,
			Workers:  ocrJobs,
		},
		rules:    rules,
		manifest: manifestPath,
		logPath:  logPath,
		workers:  workers,
	}
	if verbose {
		opts.sinks = append(opts.sinks, humanSink{w: os.Stderr})
	}
	return convertTargets(fset.Args(), opts)
}

// convertInput is one file to convert: its path on disk and the name used for
// taxonomy and manifest entries.
type convertInput struct {
	full, rel string
}

// convertTargets converts every file or directory argument with one shared
// worker pool, so later arguments are never dropped. Every converted file
// produces one log record for opts.sinks, followed by one summary.
func convertTargets(args []string, opts convertOpts) error {
	var files []convertInput
	for _, arg := range args {
		found, err := collectInputs(arg, opts.recursive)
		if err != nil {
			return err
		}
		files = append(files, found...)
	}
	// Resolve all paths before opening a log or starting a worker.
	opts.separateArchives = len(files) > 1
	if err := validateOutputPaths(opts.logPath, opts.manifest, files); err != nil {
		return err
	}
	if err := checkOutputNames(files, opts); err != nil {
		return err
	}
	if opts.outDir != "" {
		if err := os.MkdirAll(opts.outDir, 0o755); err != nil {
			return fmt.Errorf("create output dir %s: %w", opts.outDir, err)
		}
	}
	for _, path := range []string{opts.logPath, opts.manifest} {
		if path != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
		}
	}
	if opts.logPath != "" {
		lf, err := os.Create(opts.logPath)
		if err != nil {
			return fmt.Errorf("create log %s: %w", opts.logPath, err)
		}
		defer lf.Close()
		opts.sinks = append(opts.sinks, jsonlSink{w: lf})
	}
	return runWithManifest(opts.manifest, func(index *manifestWriter) error {
		opts.index = index
		start := time.Now()
		opts.log = startConvLog(opts.sinks, start)
		err := convertFiles(files, opts)
		if lerr := opts.log.close(); lerr != nil && err == nil {
			return fmt.Errorf("write convert log: %w", lerr)
		}
		return err
	})
}

// convertFiles runs convertOne over files on a pool of opts.workers and
// collects the failures.
func convertFiles(files []convertInput, opts convertOpts) error {
	if len(files) == 0 {
		return nil
	}
	sem := make(chan struct{}, opts.workers)
	var wg sync.WaitGroup
	errs := make(chan error, len(files))
	for _, f := range files {
		sem <- struct{}{}
		wg.Add(1)
		go func(full, rel string) {
			defer wg.Done()
			defer func() { <-sem }()
			if cerr := convertOne(full, full, rel, opts); cerr != nil {
				errs <- cerr
			}
		}(f.full, f.rel)
	}
	wg.Wait()
	close(errs)
	var failed []error
	for e := range errs {
		failed = append(failed, e)
	}
	if len(failed) == 0 {
		return nil
	}
	if len(files) == 1 {
		return failed[0]
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i].Error() < failed[j].Error() })
	return &convertFailures{total: len(files), errs: failed}
}

// convertFailures reports every failed file of a multi-file convert, not
// just the first, sorted so the report does not depend on worker timing.
type convertFailures struct {
	total int
	errs  []error
}

func (e *convertFailures) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d of %d files failed:", len(e.errs), e.total)
	for _, err := range e.errs {
		b.WriteString("\n  - ")
		b.WriteString(err.Error())
	}
	return b.String()
}

// Unwrap exposes the per-file errors to errors.Is and errors.As.
func (e *convertFailures) Unwrap() []error { return e.errs }

// collectInputs lists the convertible files named by one argument: the file
// itself, or the supported files of a directory (walked when recursive).
func collectInputs(arg string, recursive bool) ([]convertInput, error) {
	info, err := os.Stat(arg)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", arg, err)
	}
	if !info.IsDir() {
		return []convertInput{{arg, filepath.Base(arg)}}, nil
	}
	var files []convertInput
	if recursive {
		err = fs.WalkDir(os.DirFS(arg), ".", func(p string, d fs.DirEntry, werr error) error {
			if werr != nil || d.IsDir() {
				return werr
			}
			full := filepath.Join(arg, p)
			if markdown.Supported(full) || archive.Detect(full) != archive.KindNone {
				files = append(files, convertInput{full, p})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return files, nil
	}
	entries, err := os.ReadDir(arg)
	if err != nil {
		return nil, fmt.Errorf("read dir %s: %w", arg, err)
	}
	for _, e := range entries {
		if !e.IsDir() && markdown.Supported(e.Name()) {
			files = append(files, convertInput{filepath.Join(arg, e.Name()), e.Name()})
		}
	}
	return files, nil
}

// convertOne converts the file at full and sends one log record for it.
// logPath is the path shown in the log: full itself, or "<archive>::<member>"
// for a file extracted from an archive (full is then a temporary path). With
// -r an archive is extracted and each supported member gets its own record;
// the archive itself gets one only when it cannot be extracted.
func convertOne(full, logPath, rel string, opts convertOpts) error {
	if opts.recursive && archive.Detect(full) != archive.KindNone {
		start := time.Now()
		err := convertArchive(full, logPath, rel, opts)
		var extractErr *archiveError
		if errors.As(err, &extractErr) {
			opts.log.send(newFileRecord(logPath, rel, "archive", nil, "", extractErr.err, start))
			return extractErr.err
		}
		return err
	}
	start := time.Now()
	rep, out, err := convertFile(full, rel, opts)
	opts.log.send(newFileRecord(logPath, rel, rep.Format.String(), rep.Warnings, out, err, start))
	return err
}

// archiveError marks a failure to open or extract the archive itself, as
// opposed to a failure of one of its members (which has its own record).
type archiveError struct {
	err error
}

func (e *archiveError) Error() string { return e.err.Error() }
func (e *archiveError) Unwrap() error { return e.err }

// convertArchive extracts the archive at full and converts each supported
// member, keeping the failures while continuing with other members.
func convertArchive(full, logPath, rel string, opts convertOpts) error {
	tmpDir, err := os.MkdirTemp("", "narak-arc-*")
	if err != nil {
		return &archiveError{err: err}
	}
	defer os.RemoveAll(tmpDir)
	if opts.outDir == "" {
		opts.outDir = filepath.Dir(full)
	}
	if opts.separateArchives {
		opts.outDir = filepath.Join(opts.outDir, filepath.Base(full)+".extracted")
		if err := os.MkdirAll(opts.outDir, 0o755); err != nil {
			return &archiveError{err: err}
		}
	}
	extracted, err := archive.Extract(full, tmpDir, archive.DefaultMaxBytes)
	if err != nil {
		return &archiveError{err: err}
	}
	var members []convertInput
	for _, ef := range extracted {
		if !markdown.Supported(ef) {
			continue
		}
		nested, err := filepath.Rel(tmpDir, ef)
		if err != nil {
			return &archiveError{err: err}
		}
		members = append(members, convertInput{full: ef, rel: "::" + filepath.ToSlash(nested)})
	}
	if err := checkOutputNames(members, opts); err != nil {
		return &archiveError{err: err}
	}
	var failures []error
	for _, m := range members {
		if err := convertOne(m.full, logPath+m.rel, rel+m.rel, opts); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// convertFile converts one document and runs the -i, -m, -manifest and -F
// steps on it. It returns the converter's report and the final output path.
func convertFile(full, rel string, opts convertOpts) (markdown.Report, string, error) {
	var meta frontmatter.Meta
	rep, err := markdown.ConvertFileWithOutput(full, opts.outDir, opts.images, func(mdPath string) error {
		return attachContent(mdPath, full, opts)
	}, func(mdPath string) (string, error) {
		m, err := prepareOutput(mdPath, full, rel, opts)
		if err != nil {
			return "", err
		}
		meta = m
		return formattedOutPath(mdPath, opts.format), nil
	})
	if err != nil {
		if !opts.images && errors.Is(err, markdown.ErrEmptyOutput) {
			if rep.PDFImagesOmitted {
				err = fmt.Errorf("%w (스캔 PDF의 그림은 -i 로 추출하거나 OCR을 설정하세요)", err)
			} else if n := countImages(full); n > 0 {
				err = fmt.Errorf("%w (글 없이 그림만 %d개 있습니다. -i 로 추출하세요)", err, n)
			}
		}
		return rep, "", fmt.Errorf("convert %s: %w", full, err)
	}
	if opts.manifest != "" {
		if err := opts.index.append(meta); err != nil {
			return rep, "", err
		}
	}
	mdPath := docir.MarkdownOutPath(full, opts.outDir)
	return rep, formattedOutPath(mdPath, opts.format), nil
}

// attachContent adds what the converter leaves out of the staged Markdown: the
// OCR text of a scanned PDF and, with -i, the embedded images.
func attachContent(mdPath, full string, opts convertOpts) error {
	if opts.ocrCfg.URL != "" && opts.ocrCfg.Model != "" {
		if err := ocrScannedPDF(mdPath, full, opts.ocrCfg); err != nil {
			return err
		}
	}
	if opts.images {
		stageOpts := opts
		stageOpts.outDir = filepath.Dir(mdPath)
		return appendImages(mdPath, full, stageOpts)
	}
	return nil
}

// countImages returns how many images -i would extract from the file at path.
func countImages(path string) int {
	tmp, err := os.MkdirTemp("", "nk-images-*")
	if err != nil {
		return 0
	}
	defer os.RemoveAll(tmp)
	imgs, err := imgocr.ExtractImages(path, tmp)
	if err != nil {
		return 0
	}
	return len(imgs)
}

func prepareOutput(mdPath, full, rel string, opts convertOpts) (frontmatter.Meta, error) {
	var meta frontmatter.Meta
	if opts.frontmatter || opts.manifest != "" {
		var err error
		meta, err = buildDocMeta(full, rel, mdPath, opts.rules)
		if err != nil {
			return meta, err
		}
		if opts.frontmatter {
			body, err := os.ReadFile(mdPath)
			if err != nil {
				return meta, err
			}
			if err := os.WriteFile(mdPath, append([]byte(frontmatter.FormatYAML(meta)), body...), 0o644); err != nil {
				return meta, err
			}
		}
	}
	if err := writeFormattedOutput(mdPath, rel, opts.format, opts.anchors); err != nil {
		return meta, err
	}
	return meta, nil
}

func appendImages(mdPath, srcPath string, opts convertOpts) error {
	outDir := opts.outDir
	if outDir == "" {
		outDir = filepath.Dir(mdPath)
	}
	stem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	assetsDir := filepath.Join(outDir, "assets", stem)
	imgs, err := imgocr.ExtractImages(srcPath, assetsDir)
	if err != nil || len(imgs) == 0 {
		return err
	}
	var b strings.Builder
	b.WriteString("\n\n## 첨부 이미지\n\n")
	for _, name := range imgs {
		fmt.Fprintf(&b, "![%s](%s)\n\n", name, docir.FileTarget(filepath.ToSlash(filepath.Join("assets", stem, name))))
		if opts.ocrCfg.URL != "" && opts.ocrCfg.Model != "" {
			if txt, oerr := imgocr.OCRImage(opts.ocrCfg, filepath.Join(assetsDir, name)); oerr == nil && txt != "" {
				for _, line := range strings.Split(txt, "\n") {
					fmt.Fprintf(&b, "> [OCR] %s\n", line)
				}
				b.WriteString("\n")
			}
		}
	}
	f, err := os.OpenFile(mdPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(b.String())
	return err
}

func ocrScannedPDF(mdPath, srcPath string, cfg imgocr.OCRConfig) error {
	probe, err := detect.ProbeFile(srcPath)
	if err != nil || probe.Format != detect.FormatPDF {
		return nil
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	doc, err := pdf.Open(data)
	if err != nil {
		return nil
	}
	images, _, err := doc.TextlessPageImages()
	if err != nil || len(images) == 0 {
		return err
	}
	inputs := make([]imgocr.PageInput, 0, len(images))
	for _, im := range images {
		inputs = append(inputs, imgocr.PageInput{
			Page:      im.Page,
			Extension: im.Extension,
			Data:      im.Data,
		})
	}
	texts, err := imgocr.OCRPages(cfg, inputs)
	if err != nil {
		return err
	}
	rawMD, err := os.ReadFile(mdPath)
	if err != nil {
		return err
	}
	merged := mergePDFOCR(string(rawMD), inputs, texts)
	return os.WriteFile(mdPath, []byte(merged), 0o644)
}

// mergePDFOCR inserts OCR transcriptions into a PDF's generated Markdown under
// each matching <!-- Page N --> section (or appends them when markers are absent).
func mergePDFOCR(md string, pages []imgocr.PageInput, texts []string) string {
	perPage := make(map[int][]string)
	var pageOrder []int
	for i, p := range pages {
		if i >= len(texts) {
			break
		}
		t := strings.TrimSpace(texts[i])
		if t == "" {
			continue
		}
		if _, seen := perPage[p.Page]; !seen {
			pageOrder = append(pageOrder, p.Page)
		}
		perPage[p.Page] = append(perPage[p.Page], t)
	}
	if len(pageOrder) == 0 {
		return md
	}
	out := md
	var unmatched []string
	for _, pageNo := range pageOrder {
		body := strings.Join(perPage[pageNo], "\n\n")
		marker := fmt.Sprintf("<!-- Page %d -->", pageNo)
		idx := strings.Index(out, marker)
		if idx < 0 {
			unmatched = append(unmatched, marker+"\n\n"+body)
			continue
		}
		nextMarker := strings.Index(out[idx+len(marker):], "<!-- Page ")
		var insertAt int
		if nextMarker >= 0 {
			insertAt = idx + len(marker) + nextMarker
		} else {
			insertAt = len(out)
		}
		prefix := strings.TrimRight(out[:insertAt], "\n")
		suffix := strings.TrimLeft(out[insertAt:], "\n")
		if suffix == "" {
			out = prefix + "\n\n" + body + "\n"
		} else {
			out = prefix + "\n\n" + body + "\n\n" + suffix
		}
	}
	if len(unmatched) > 0 {
		trimmed := strings.TrimRight(out, "\n")
		if trimmed == "" {
			out = strings.Join(unmatched, "\n\n") + "\n"
		} else {
			out = trimmed + "\n\n" + strings.Join(unmatched, "\n\n") + "\n"
		}
	}
	return out
}

func buildDocMeta(srcPath, rel, mdPath string, rules []frontmatter.Rule) (frontmatter.Meta, error) {
	body, err := os.ReadFile(mdPath)
	if err != nil {
		return frontmatter.Meta{}, err
	}
	probe, _ := detect.ProbeFile(srcPath)
	st, err := os.Stat(srcPath)
	if err != nil {
		return frontmatter.Meta{}, err
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return frontmatter.Meta{}, err
	}
	h := sha256.New()
	_, cerr := io.Copy(h, f)
	f.Close()
	if cerr != nil {
		return frontmatter.Meta{}, cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	bstr := string(body)
	title := frontmatter.ExtractTitle(rel, bstr)
	summary := frontmatter.ExtractSummary(bstr)
	kws := frontmatter.ExtractKeywords(rel, title, summary, bstr, 10)
	l1, l2, l3, docType, by, conf, sec := frontmatter.Classify3DepthWithRules(rel, summary, bstr, kws, rules)
	return frontmatter.Meta{
		DocID:           sum,
		Title:           title,
		Source:          filepath.ToSlash(rel),
		Format:          probe.Format.String(),
		ExtMismatch:     probe.ExtMismatch,
		SizeBytes:       st.Size(),
		TaxonomyVersion: frontmatter.TaxonomyVersion,
		CategoryPath:    l1 + "/" + l2 + "/" + l3,
		CategoryL1:      l1,
		CategoryL2:      l2,
		CategoryL3:      l3,
		SecondaryPaths:  sec,
		DocType:         docType,
		DocTypeBy:       by,
		Confidence:      conf,
		Summary:         summary,
		Tags:            kws,
	}, nil
}
