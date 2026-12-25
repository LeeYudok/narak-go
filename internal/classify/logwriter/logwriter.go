package logwriter

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Writer appends timestamped log lines to a date-partitioned file
// (classify_YYYYMMDD.log) under dir. Safe for concurrent use.
type Writer struct {
	mu   sync.Mutex
	dir  string
	f    *os.File
	date string
}

// New creates the log dir (if needed) and opens today's log file for append.
func New(dir string) (*Writer, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("로그 폴더 생성 실패 %s: %w", dir, err)
	}
	w := &Writer{dir: dir, date: time.Now().Format("20060102")}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) open() error {
	name := filepath.Join(w.dir, "classify_"+w.date+".log")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("로그 파일 열기 실패 %s: %w", name, err)
	}
	w.f = f
	return nil
}

// Write appends "[HH:MM:SS] msg" to the current day's log, reopening the new
// day's file if the date has rolled over.
func (w *Writer) Write(msg string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	if d := now.Format("20060102"); d != w.date {
		w.date = d
		if err := w.open(); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w.f, "[%s] %s\n", now.Format("15:04:05"), msg)
	return err
}

// Close closes the current log file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}
