import { expect, test } from "bun:test";
import { parseBenchmarks, parseRSS, regressions, summarize } from "./pae-performance";

test("summarizes repeats and keeps a conservative ceiling", () => {
  expect(summarize([100, 110, 110, 90, 125])).toEqual({ median: 110, min: 90, max: 125, ceiling: 140 });
  expect(() => summarize([100])).toThrow("three");
});

test("normalizes macOS bytes and Linux KiB", () => {
  expect(parseRSS("  1048576 maximum resident set size\n", "darwin")).toBe(1024);
  expect(parseRSS("RSS_KIB=1024\n", "linux")).toBe(1024);
  expect(() => parseRSS("ordinary stderr", "linux")).toThrow("RSS");
});

test("parses repeated Go benchmem measurements", () => {
  expect(parseBenchmarks("BenchmarkCorpusToMarkdown/table.hwp-14\t3\t100 ns/op\t200 B/op\t5 allocs/op\n")).toEqual({
    "BenchmarkCorpusToMarkdown/table.hwp ns/op": [100],
    "BenchmarkCorpusToMarkdown/table.hwp B/op": [200],
    "BenchmarkCorpusToMarkdown/table.hwp allocs/op": [5],
  });
});

test("detects a median above the reference ceiling and output drift", () => {
  const profile = { platform: "darwin", arch: "arm64", cpu: "fixture", cpus: 2, goVersion: "fixture", inputs: [], runs: 3, copies: 2, benchTime: "200ms", workerCounts: [1, 2] };
  const baseline = { profile, gitHead: "before", outputDigests: { representative: "hash" }, throughputDocsPerSecond: {}, metrics: { metric: summarize([100, 100, 100]) } };
  const current = { ...baseline, gitHead: "after", metrics: { metric: summarize([121, 121, 121]) } };
  expect(regressions(baseline, current)).toHaveLength(1);
  expect(() => regressions(baseline, { ...current, profile: { ...profile, arch: "amd64" } })).toThrow("not run");
  expect(() => regressions(baseline, { ...current, outputDigests: { representative: "changed" } })).toThrow("output");
});
