package main

import (
	"bytes"
	"strings"
	"testing"
)

const testProfile = `mode: set
narak/narak.go:10.20,10.30 2 1
narak/narak.go:10.20,10.30 2 0
narak/narak.go:11.20,11.30 1 0
narak/internal/filedel/tools.go:10.20,10.30 4 1
narak/internal/convertmcp/server.go:10.20,10.30 5 0
narak/internal/gitea/client.go:10.20,10.30 1 1
narak/cmd/nk/main.go:10.20,10.30 1 1
narak/cmd/internal/ole/com.go:10.20,10.30 9 0
narak/cmd/internal/ole/oleutil/oleutil.go:10.20,10.30 5 0
narak/scripts/go/rulecheck/coverage.go:10.20,10.30 1 1
`

func TestCoverageProfileByArea(t *testing.T) {
	got, err := profileCoverage(strings.NewReader(testProfile))
	want := [3]coverageCounts{
		AreaCore:    {covered: 2, total: 3},
		AreaAdapter: {covered: 5, total: 10},
		AreaTool:    {covered: 2, total: 2},
	}
	if err != nil || got != want {
		t.Fatalf("profile = %+v (%v), want %+v", got, err, want)
	}
}

func TestCoverageFloor(t *testing.T) {
	for _, tc := range []struct {
		name    string
		core    int64
		overall int64
		want    bool
	}{
		{"exact adapter threshold", 666, 600, true},
		{"core below floor despite rounding", 667, 600, false},
		{"combined below floor", 666, 601, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			ok, err := checkCoverage(strings.NewReader(testProfile), &out, [3]int64{tc.core, 500, 1000}, tc.overall)
			if err != nil || ok != tc.want {
				t.Errorf("coverage = %v (%v), want %v\n%s", ok, err, tc.want, out.String())
			}
		})
	}
}

func TestCoverageRejectsIncompleteProfiles(t *testing.T) {
	for _, input := range []string{
		"",
		"mode: count\n",
		"mode: set\nnarak/a.go:1.1,1.2 1 2\n",
		"mode: set\nnarak/a.go:1.1,1.2 1 0\nnarak/a.go:1.1,1.2 2 1\n",
		"mode: set\nnarak/a.go:1.1,1.2 1 1\n",
	} {
		if _, err := checkCoverage(strings.NewReader(input), &bytes.Buffer{}, [3]int64{}, 0); err == nil {
			t.Errorf("accepted profile %q", input)
		}
	}
}
