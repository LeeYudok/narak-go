package pae

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narak"
)

var performanceCorpus = flag.String("perf-corpus", "", "directory containing reviewed HWP/HWPX benchmarks")

// BenchmarkCorpusToMarkdown measures conversion and file reads for each
// representative document. Fixture assembly is outside the timed loop.
func BenchmarkCorpusToMarkdown(b *testing.B) {
	if *performanceCorpus == "" {
		b.Skip("set -perf-corpus to run document benchmarks")
	}
	candidates, err := os.ReadDir(*performanceCorpus)
	if err != nil {
		b.Fatal(err)
	}
	count := 0
	for _, file := range candidates {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.Type().IsRegular() || (ext != ".hwp" && ext != ".hwpx") {
			continue
		}
		count++
		b.Run(file.Name(), func(b *testing.B) {
			path := filepath.Join(*performanceCorpus, file.Name())
			b.ReportAllocs()
			for b.Loop() {
				if _, err := narak.ToMarkdown(path); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	if count == 0 {
		b.Fatal("performance corpus has no HWP/HWPX files")
	}
}
