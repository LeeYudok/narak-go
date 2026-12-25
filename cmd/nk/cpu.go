package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// autoWorkers measures current idle CPU capacity and returns half of the idle
// cores, with a guaranteed minimum of 1. On platforms without /proc/stat it
// falls back safely to max(1, NumCPU()/2).
func autoWorkers() int {
	numCPU := runtime.NumCPU()
	if numCPU < 1 {
		numCPU = 1
	}
	if idleRatio, ok := sampleLinuxIdleRatio(100 * time.Millisecond); ok {
		return workersFromIdle(numCPU, idleRatio)
	}
	return workersFromIdle(numCPU, 1.0)
}

func workersFromIdle(numCPU int, idleRatio float64) int {
	if idleRatio < 0 {
		idleRatio = 0
	}
	if idleRatio > 1 {
		idleRatio = 1
	}
	idleCores := int(float64(numCPU) * idleRatio)
	w := idleCores / 2
	if w < 1 {
		return 1
	}
	return w
}

func sampleLinuxIdleRatio(interval time.Duration) (float64, bool) {
	idle1, total1, ok := readProcStatCPU()
	if !ok {
		return 0, false
	}
	time.Sleep(interval)
	idle2, total2, ok := readProcStatCPU()
	if !ok || total2 <= total1 {
		return 0, false
	}
	return float64(idle2-idle1) / float64(total2-total1), true
}

func readProcStatCPU() (idle, total uint64, ok bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	firstLine, _, _ := strings.Cut(string(b), "\n")
	fields := strings.Fields(firstLine)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}
	var vals []uint64
	for _, f := range fields[1:] {
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		vals = append(vals, v)
		total += v
	}
	// idle (index 3) + iowait (index 4, if present)
	idle = vals[3]
	if len(vals) > 4 {
		idle += vals[4]
	}
	return idle, total, true
}
