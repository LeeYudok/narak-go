package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
)

type coverageCounts struct {
	covered int64
	total   int64
}

type coverageBlock struct {
	statements int64
	covered    bool
}

func profileCoverage(r io.Reader) ([3]coverageCounts, error) {
	var areas [3]coverageCounts
	sc := bufio.NewScanner(r)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "mode: set" {
		return areas, fmt.Errorf("expected a Go coverage profile in set mode")
	}
	blocks := make(map[string]coverageBlock)
	for line := 2; sc.Scan(); line++ {
		fields := strings.Fields(sc.Text())
		if len(fields) != 3 {
			return areas, fmt.Errorf("coverage profile line %d: expected location, statements and count", line)
		}
		key := fields[0]
		file, position, ok := strings.Cut(key, ":")
		if !ok || position == "" || !strings.HasPrefix(file, "narak/") || !strings.HasSuffix(file, ".go") {
			return areas, fmt.Errorf("coverage profile line %d: invalid location %q", line, key)
		}
		statements, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil || statements < 0 || (fields[2] != "0" && fields[2] != "1") {
			return areas, fmt.Errorf("coverage profile line %d: invalid statement or execution count", line)
		}
		prev, seen := blocks[key]
		if seen && prev.statements != statements {
			return areas, fmt.Errorf("coverage profile line %d: inconsistent statement count at %s", line, key)
		}
		blocks[key] = coverageBlock{statements: statements, covered: prev.covered || fields[2] == "1"}
	}
	if err := sc.Err(); err != nil {
		return areas, err
	}
	for key, block := range blocks {
		rel := strings.TrimPrefix(key, "narak/")
		// Exclude vendored Windows-only COM bindings (go-ole) so Windows
		// matches the Linux/macOS first-party coverage baseline.
		if strings.HasPrefix(rel, "cmd/internal/ole/") {
			continue
		}
		area := classify(path.Dir(rel))
		areas[area].total += block.statements
		if block.covered {
			areas[area].covered += block.statements
		}
	}
	return areas, nil
}

// Thresholds are integer tenths of a percent. Ratios are compared before
// rounding so a displayed 85.0% cannot hide a shortfall.
func checkCoverage(r io.Reader, output io.Writer, floors [3]int64, overallFloor int64) (bool, error) {
	areas, err := profileCoverage(r)
	if err != nil {
		return false, err
	}
	var overall coverageCounts
	passed := true
	for area, counts := range areas {
		if counts.total == 0 {
			return false, fmt.Errorf("coverage profile contains no %s statements", Area(area))
		}
		overall.covered += counts.covered
		overall.total += counts.total
		passed = printCoverage(output, Area(area).String(), counts, floors[area]) && passed
	}
	return printCoverage(output, "total", overall, overallFloor) && passed, nil
}

func printCoverage(output io.Writer, area string, counts coverageCounts, floor int64) bool {
	passed := counts.covered*1000 >= counts.total*floor
	status := "PASS"
	if !passed {
		status = "FAIL"
	}
	fmt.Fprintf(output, "%s %s %.2f%% (%d/%d), minimum %.1f%%\n", status, area,
		100*float64(counts.covered)/float64(counts.total), counts.covered, counts.total, float64(floor)/10)
	return passed
}

func executeCoverage(profile string, stdout, stderr io.Writer) int {
	f, err := os.Open(profile)
	if err != nil {
		fmt.Fprintln(stderr, "coverage:", err)
		return 2
	}
	defer f.Close()
	// Milestone #7 baseline. Use the lower Linux/macOS measurement
	// for each area and round down to one decimal place.
	passed, err := checkCoverage(f, stdout, [3]int64{
		AreaCore: 851, AreaAdapter: 799, AreaTool: 782,
	}, 834)
	if err != nil {
		fmt.Fprintln(stderr, "coverage:", err)
		return 2
	}
	if !passed {
		return 1
	}
	return 0
}
