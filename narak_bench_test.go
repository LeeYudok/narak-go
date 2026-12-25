package narak

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// makeRichDoc builds a realistic business document (~50 paragraphs + 3 tables of 10x5).
func makeRichDoc(id int) *Document {
	var blocks []Block
	for p := 0; p < 50; p++ {
		blocks = append(blocks, Block{
			Paragraph: &Paragraph{
				Text: fmt.Sprintf("문서 #%03d - 제%d항 업무 보고 본문 내용입니다. 순수 Go 표준 라이브러리 기반 변환 성능 측정용 샘플 문단.", id, p+1),
			},
		})
		if p == 10 || p == 25 || p == 40 {
			tbl := &Table{Rows: 10, Cols: 5}
			for r := 0; r < 10; r++ {
				for c := 0; c < 5; c++ {
					tbl.Cells = append(tbl.Cells, Cell{
						Row:     r,
						Col:     c,
						RowSpan: 1,
						ColSpan: 1,
						Text:    fmt.Sprintf("D%d-R%dC%d 값", id, r+1, c+1),
					})
				}
			}
			blocks = append(blocks, Block{Table: tbl})
		}
	}
	return &Document{
		Sections: []Section{{Name: "section0", Blocks: blocks}},
	}
}

func TestBench100_HWPFamily(t *testing.T) {
	const count = 100
	formats := []string{".hwp", ".hwpx", ".hml"}

	for _, ext := range formats {
		dir := t.TempDir()
		paths := make([]string, count)

		tGen0 := time.Now()
		for i := 0; i < count; i++ {
			p := filepath.Join(dir, fmt.Sprintf("doc_%03d%s", i, ext))
			if err := Write(p, makeRichDoc(i)); err != nil {
				t.Fatalf("Write %s: %v", p, err)
			}
			paths[i] = p
		}
		genElapsed := time.Since(tGen0)

		tConv0 := time.Now()
		for i, p := range paths {
			out := filepath.Join(dir, fmt.Sprintf("doc_%03d.md", i))
			if err := Convert(p, out); err != nil {
				t.Fatalf("Convert %s -> %s: %v", p, out, err)
			}
		}
		convElapsed := time.Since(tConv0)

		t.Logf("[%s] 100 files | generate: %v (avg %v/file) | convert->md: %v (avg %v/file)",
			ext,
			genElapsed.Round(time.Millisecond),
			(genElapsed / count).Round(time.Microsecond),
			convElapsed.Round(time.Millisecond),
			(convElapsed / count).Round(time.Microsecond),
		)
	}
}

func TestPAEBoundedParallel_100Files(t *testing.T) {
	const (
		count   = 100
		workers = 2
	)
	dir := t.TempDir()
	srcPaths := make([]string, count)
	for i := 0; i < count; i++ {
		p := filepath.Join(dir, fmt.Sprintf("doc_%03d.hwpx", i))
		if err := Write(p, makeRichDoc(i)); err != nil {
			t.Fatalf("Write %s: %v", p, err)
		}
		srcPaths[i] = p
	}

	// 1. Sequential baseline for determinism comparison.
	seqDir := filepath.Join(dir, "seq")
	_ = os.MkdirAll(seqDir, 0o755)
	tSeq0 := time.Now()
	for i, src := range srcPaths {
		dst := filepath.Join(seqDir, fmt.Sprintf("doc_%03d.md", i))
		if err := Convert(src, dst); err != nil {
			t.Fatalf("seq Convert %d: %v", i, err)
		}
	}
	seqElapsed := time.Since(tSeq0)

	// 2. Bounded parallel execution (max 2 concurrent workers).
	parDir := filepath.Join(dir, "par")
	_ = os.MkdirAll(parDir, 0o755)
	sem := make(chan struct{}, workers)
	var (
		wg       sync.WaitGroup
		active   atomic.Int32
		peak     atomic.Int32
		errCount atomic.Int32
	)

	tPar0 := time.Now()
	for i, src := range srcPaths {
		sem <- struct{}{}
		wg.Add(1)
		go func(idx int, inPath string) {
			defer wg.Done()
			defer func() { <-sem }()

			cur := active.Add(1)
			for {
				p := peak.Load()
				if cur <= p || peak.CompareAndSwap(p, cur) {
					break
				}
			}
			defer active.Add(-1)

			dst := filepath.Join(parDir, fmt.Sprintf("doc_%03d.md", idx))
			if err := Convert(inPath, dst); err != nil {
				errCount.Add(1)
				t.Errorf("par Convert %d: %v", idx, err)
			}
		}(i, src)
	}
	wg.Wait()
	parElapsed := time.Since(tPar0)

	if errCount.Load() != 0 {
		t.Fatalf("parallel errors: %d", errCount.Load())
	}
	if peak.Load() > workers {
		t.Fatalf("concurrency cap violated: peak=%d > workers=%d", peak.Load(), workers)
	}

	// 3. Verify byte-for-byte idempotency between sequential and parallel outputs.
	for i := 0; i < count; i++ {
		bSeq, err := os.ReadFile(filepath.Join(seqDir, fmt.Sprintf("doc_%03d.md", i)))
		if err != nil {
			t.Fatalf("read seq %d: %v", i, err)
		}
		bPar, err := os.ReadFile(filepath.Join(parDir, fmt.Sprintf("doc_%03d.md", i)))
		if err != nil {
			t.Fatalf("read par %d: %v", i, err)
		}
		if !bytes.Equal(bSeq, bPar) {
			t.Fatalf("non-deterministic output at file %d", i)
		}
	}

	t.Logf("[PAE bounded parallel] 100 .hwpx->.md | workers=%d peak=%d | seq=%v par=%v | byte-identical=OK",
		workers, peak.Load(), seqElapsed.Round(time.Millisecond), parElapsed.Round(time.Millisecond))
}

func TestBench100_MDToHWP(t *testing.T) {
	const (
		count   = 100
		workers = 2
	)
	dir := t.TempDir()
	mdPaths := make([]string, count)
	for i := 0; i < count; i++ {
		p := filepath.Join(dir, fmt.Sprintf("doc_%03d.md", i))
		if err := Write(p, makeRichDoc(i)); err != nil {
			t.Fatalf("Write md %d: %v", i, err)
		}
		mdPaths[i] = p
	}

	// Sequential .md -> .hwp
	seqDir := filepath.Join(dir, "seq")
	_ = os.MkdirAll(seqDir, 0o755)
	tSeq0 := time.Now()
	for i, src := range mdPaths {
		dst := filepath.Join(seqDir, fmt.Sprintf("doc_%03d.hwp", i))
		if err := Convert(src, dst); err != nil {
			t.Fatalf("seq md->hwp %d: %v", i, err)
		}
	}
	seqElapsed := time.Since(tSeq0)

	// Bounded parallel (2 workers) .md -> .hwp
	parDir := filepath.Join(dir, "par")
	_ = os.MkdirAll(parDir, 0o755)
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	tPar0 := time.Now()
	for i, src := range mdPaths {
		sem <- struct{}{}
		wg.Add(1)
		go func(idx int, inPath string) {
			defer wg.Done()
			defer func() { <-sem }()
			dst := filepath.Join(parDir, fmt.Sprintf("doc_%03d.hwp", idx))
			if err := Convert(inPath, dst); err != nil {
				t.Errorf("par md->hwp %d: %v", idx, err)
			}
		}(i, src)
	}
	wg.Wait()
	parElapsed := time.Since(tPar0)

	t.Logf("[.md -> .hwp] 100 files | seq: %v (avg %v/file) | par(%d): %v (avg %v/file)",
		seqElapsed.Round(time.Millisecond),
		(seqElapsed / count).Round(time.Microsecond),
		workers,
		parElapsed.Round(time.Millisecond),
		(parElapsed / count).Round(time.Microsecond),
	)
}

// BenchmarkMarkdownBatch uses -cpu=1,4 to compare serial and concurrent reads.
func BenchmarkMarkdownBatch(b *testing.B) {
	for _, ext := range []string{".hwp", ".hwpx"} {
		b.Run(ext, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "batch"+ext)
			unit := []byte("업무 보고 내용입니다. 한글 문단 테스트입니다.\n\n| 항목 | 결과 |\n|---|---|\n| 항목1 | 정상 |\n\n")
			if err := WriteMarkdown(path, string(bytes.Repeat(unit, 500))); err != nil {
				b.Fatal(err)
			}
			want, err := ToMarkdown(path)
			if err != nil || want == "" {
				b.Fatalf("initial extraction failed: %v", err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					got, err := ToMarkdown(path)
					if err != nil || got != want {
						b.Errorf("inconsistent extraction: %v", err)
						return
					}
				}
			})
		})
	}
}
