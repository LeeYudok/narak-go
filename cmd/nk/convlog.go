package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// tsLayout is the local-time timestamp of every convert log record.
const tsLayout = "2006-01-02 15:04:05.000"

// Record statuses. warn means the file converted but something was skipped.
const (
	statusOK   = "ok"
	statusWarn = "warn"
	statusFail = "fail"
)

// fileRecord is the outcome of converting one file (or one archive member).
type fileRecord struct {
	Kind      string   `json:"kind"`
	TS        string   `json:"ts"`
	Path      string   `json:"path"`
	Rel       string   `json:"rel"`
	Format    string   `json:"format"`
	Status    string   `json:"status"`
	Error     string   `json:"error,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	ElapsedMS int64    `json:"elapsed_ms"`
	Out       string   `json:"out"`
	OutBytes  int64    `json:"out_bytes"`
}

// summaryRecord closes a convert run. It is always the last record.
type summaryRecord struct {
	Kind      string `json:"kind"`
	TS        string `json:"ts"`
	Total     int    `json:"total"`
	OK        int    `json:"ok"`
	Warn      int    `json:"warn"`
	Fail      int    `json:"fail"`
	ElapsedMS int64  `json:"elapsed_ms"`
}

// newFileRecord builds the record for one conversion that started at start.
// out is the final output path; it and its size are reported only when err
// is nil.
func newFileRecord(path, rel, format string, warnings []string, out string, err error, start time.Time) fileRecord {
	now := time.Now()
	r := fileRecord{
		Kind:      "file",
		TS:        now.Format(tsLayout),
		Path:      path,
		Rel:       rel,
		Format:    format,
		Status:    statusOK,
		Warnings:  warnings,
		ElapsedMS: now.Sub(start).Milliseconds(),
	}
	switch {
	case err != nil:
		r.Status, r.Error = statusFail, err.Error()
	case len(warnings) > 0:
		r.Status = statusWarn
	}
	if err == nil {
		r.Out = out
		if st, serr := os.Stat(out); serr == nil {
			r.OutBytes = st.Size()
		}
	}
	return r
}

// recordSink writes convert log records somewhere (a JSONL file, stderr).
type recordSink interface {
	file(r fileRecord) error
	summary(s summaryRecord) error
}

// jsonlSink writes one JSON object per line.
type jsonlSink struct {
	w io.Writer
}

func (s jsonlSink) file(r fileRecord) error       { return s.writeLine(r) }
func (s jsonlSink) summary(r summaryRecord) error { return s.writeLine(r) }

func (s jsonlSink) writeLine(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.w.Write(append(b, '\n'))
	return err
}

// humanSink writes one readable line per record (-v), e.g.
//
//	2026-12-06 14:03:11.204 ok   hwp   120ms a.hwp -> out/a.hwp.md
//
// A failed file ends with ": <error>" instead of the output path; a file
// with warnings appends ": <warnings joined by "; ">".
type humanSink struct {
	w io.Writer
}

func (s humanSink) file(r fileRecord) error {
	line := fmt.Sprintf("%s %-4s %-5s %dms %s", r.TS, r.Status, r.Format, r.ElapsedMS, r.Rel)
	switch {
	case r.Status == statusFail:
		line += ": " + r.Error
	case len(r.Warnings) > 0:
		line += " -> " + r.Out + ": " + strings.Join(r.Warnings, "; ")
	default:
		line += " -> " + r.Out
	}
	_, err := fmt.Fprintln(s.w, line)
	return err
}

func (s humanSink) summary(r summaryRecord) error {
	_, err := fmt.Fprintf(s.w, "%s done total=%d ok=%d warn=%d fail=%d %dms\n",
		r.TS, r.Total, r.OK, r.Warn, r.Fail, r.ElapsedMS)
	return err
}

// convLog collects file records from every worker through one channel and
// hands them to one writer goroutine, so worker lines never interleave and no
// state is shared between workers (AGENTS.md §2.5). The writer counts the
// records and writes the summary after the channel is closed.
type convLog struct {
	recs chan fileRecord
	done chan error
}

// startConvLog starts the writer goroutine. The run's elapsed time in the
// summary is measured from start.
func startConvLog(sinks []recordSink, start time.Time) convLog {
	l := convLog{recs: make(chan fileRecord, 64), done: make(chan error, 1)}
	go func() {
		sum := summaryRecord{Kind: "summary"}
		var firstErr error
		keep := func(err error) {
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
		for r := range l.recs {
			sum.Total++
			switch r.Status {
			case statusOK:
				sum.OK++
			case statusWarn:
				sum.Warn++
			default:
				sum.Fail++
			}
			for _, s := range sinks {
				keep(s.file(r))
			}
		}
		now := time.Now()
		sum.TS = now.Format(tsLayout)
		sum.ElapsedMS = now.Sub(start).Milliseconds()
		for _, s := range sinks {
			keep(s.summary(sum))
		}
		l.done <- firstErr
	}()
	return l
}

// send queues one record for the writer.
func (l convLog) send(r fileRecord) { l.recs <- r }

// close ends the run: the writer drains the queue, writes the summary, and
// returns the first write error.
func (l convLog) close() error {
	close(l.recs)
	return <-l.done
}
