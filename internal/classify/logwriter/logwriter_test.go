package logwriter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// New returns a writer that appends date-partitioned log lines under dir.
func TestNew_WritesDatePartitionedFile(t *testing.T) {
	dir := t.TempDir()
	lw, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer lw.Close()

	if err := lw.Write("INFO 감시 시작"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := lw.Write("ERROR 오류 발생"); err != nil {
		t.Fatalf("Write: %v", err)
	}

	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var logFiles []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "classify_") && strings.HasSuffix(e.Name(), ".log") {
			logFiles = append(logFiles, e.Name())
		}
	}
	if len(logFiles) != 1 {
		t.Fatalf("로그 파일 %d개 발견, 1개 기대: %v", len(logFiles), logFiles)
	}
	data, err := os.ReadFile(filepath.Join(dir, logFiles[0]))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "감시 시작") || !strings.Contains(s, "오류 발생") {
		t.Errorf("로그에 두 줄 모두 포함돼야 함: %q", s)
	}
	if !strings.Contains(s, "INFO") || !strings.Contains(s, "ERROR") {
		t.Errorf("레벨 포함: %q", s)
	}
	if strings.Index(s, "[") < 0 {
		t.Errorf("타임스탬프 [] 없음: %q", s)
	}
}

// 여러 Write 호출이 모두 같은 날짜 파일에 누적되어야 한다.
func TestNew_AccumulatesMultipleWrites(t *testing.T) {
	dir := t.TempDir()
	lw, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := lw.Write("INFO msg"); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	defer lw.Close()
	ents, _ := os.ReadDir(dir)
	var n int
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".log") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("파일 %d개, 1개 기대", n)
	}
}
