package main

import "testing"

func TestWorkersFromIdle(t *testing.T) {
	cases := []struct {
		cpus  int
		idle  float64
		wantW int
	}{
		{8, 1.0, 4},  // 100% idle on 8 cores -> 4
		{8, 0.5, 2},  // 50% idle (4 idle cores) -> half = 2
		{8, 0.25, 1}, // 25% idle (2 idle cores) -> half = 1
		{8, 0.05, 1}, // very busy -> minimum 1
		{1, 1.0, 1},  // single core -> minimum 1
	}
	for _, tc := range cases {
		if got := workersFromIdle(tc.cpus, tc.idle); got != tc.wantW {
			t.Errorf("workersFromIdle(%d, %.2f) = %d, want %d", tc.cpus, tc.idle, got, tc.wantW)
		}
	}
}
