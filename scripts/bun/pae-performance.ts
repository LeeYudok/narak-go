import { cp, mkdir, mkdtemp, readdir, rm, writeFile } from "node:fs/promises";
import { arch, cpus, platform, tmpdir } from "node:os";
import { basename, extname, join, resolve } from "node:path";
import { parseArgs } from "node:util";

type Samples = Record<string, number[]>;
type Measurement = { median: number; min: number; max: number; ceiling: number };
type Profile = {
  platform: string;
  arch: string;
  cpu: string;
  cpus: number;
  goVersion: string;
  inputs: Array<{ name: string; digest: string; bytes: number }>;
  runs: number;
  copies: number;
  benchTime: string;
  workerCounts: number[];
};
type Report = {
  profile: Profile;
  gitHead: string;
  outputDigests: Record<string, string>;
  throughputDocsPerSecond: Record<string, number>;
  metrics: Record<string, Measurement>;
};

class ProfileMismatch extends Error {}

const evaluationFloor = 0.15;
const benchmarkTime = "200ms";
const workers = [1, 2];

export function summarize(samples: number[]): Measurement {
  if (samples.length < 3 || samples.some((n) => !Number.isFinite(n) || n < 0)) {
    throw new Error("At least three finite nonnegative samples are required.");
  }
  const sorted = [...samples].sort((a, b) => a - b);
  const middle = Math.floor(sorted.length / 2);
  const median = sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2;
  const min = sorted[0], max = sorted[sorted.length - 1];
  return { median, min, max, ceiling: median + Math.max(median * evaluationFloor, 2 * (max - median)) };
}

export function parseRSS(text: string, os: string): number {
  const match = os === "darwin"
    ? /^\s*(\d+)\s+maximum resident set size\s*$/m.exec(text)
    : /^RSS_KIB=(\d+)$/m.exec(text);
  if (!match) throw new Error("Could not read maximum RSS from OS time.");
  return Number(match[1]) / (os === "darwin" ? 1024 : 1);
}

export function parseBenchmarks(output: string): Samples {
  const samples: Samples = {};
  const line = /^(BenchmarkCorpusToMarkdown\/\S+)-\d+\s+\d+\s+([\d.]+) ns\/op\s+([\d.]+) B\/op\s+([\d.]+) allocs\/op$/;
  for (const row of output.split(/\r?\n/)) {
    const match = line.exec(row.trim());
    if (!match) continue;
    for (const [i, unit] of ["ns/op", "B/op", "allocs/op"].entries()) {
      addSample(samples, `${match[1]} ${unit}`, Number(match[i + 2]));
    }
  }
  if (Object.keys(samples).length === 0) throw new Error("No benchmem results were parsed.");
  return samples;
}

export function regressions(baseline: Report, current: Report): string[] {
  if (JSON.stringify(baseline.profile) !== JSON.stringify(current.profile)) {
    throw new ProfileMismatch("Performance comparison not run: environment, corpus or measurement settings differ.");
  }
  if (JSON.stringify(baseline.outputDigests) !== JSON.stringify(current.outputDigests)) {
    throw new Error("Conversion output differs from the baseline.");
  }
  const failures: string[] = [];
  for (const [name, expected] of Object.entries(baseline.metrics)) {
    const measured = current.metrics[name];
    if (!measured || !Number.isFinite(expected.ceiling)) throw new Error(`Incomplete baseline metric: ${name}`);
    if (measured.median > expected.ceiling) {
      failures.push(`${name}: median ${measured.median.toFixed(2)} > ceiling ${expected.ceiling.toFixed(2)}`);
    }
  }
  if (Object.keys(baseline.metrics).length !== Object.keys(current.metrics).length) {
    throw new Error("Baseline and current metric sets differ.");
  }
  return failures;
}

function addSample(samples: Samples, key: string, value: number) {
  (samples[key] ??= []).push(value);
}

async function measure(corpus: string, runs: number, copies: number): Promise<Report> {
  const os = platform();
  if (os !== "darwin" && os !== "linux") throw new ProfileMismatch("Performance comparison not run: maximum RSS measurement supports macOS and Linux.");
  const root = resolve(import.meta.dir, "../..");
  const temp = await mkdtemp(join(tmpdir(), "nk-perf-"));
  const env = { ...process.env, GOTOOLCHAIN: "local", GOPROXY: "off", GOSUMDB: "off", CGO_ENABLED: "0" };
  const run = (args: string[]) => {
    const result = Bun.spawnSync(args, { cwd: root, env, stdout: "pipe", stderr: "pipe", stdin: "ignore" });
    if (result.exitCode !== 0) throw new Error(`${basename(args[0])} exited ${result.exitCode}: ${result.stderr.toString().trim()}`);
    return { stdout: result.stdout.toString(), stderr: result.stderr.toString() };
  };
  try {
    const entries = (await readdir(corpus, { withFileTypes: true }))
      .filter((e) => e.isFile() && [".hwp", ".hwpx"].includes(extname(e.name).toLowerCase()))
      .map((e) => e.name).sort();
    if (entries.length === 0) throw new Error("No HWP/HWPX files in performance corpus.");
    const inputs = await Promise.all(entries.map(async (name) => {
      const bytes = await Bun.file(join(corpus, name)).arrayBuffer();
      return { name, digest: new Bun.CryptoHasher("sha256").update(bytes).digest("hex"), bytes: bytes.byteLength };
    }));
    const profile: Profile = {
      platform: os, arch: arch(), cpu: cpus()[0]?.model ?? "unknown", cpus: cpus().length,
      goVersion: run(["go", "version"]).stdout.trim(), inputs, runs, copies,
      benchTime: benchmarkTime, workerCounts: workers,
    };
    const nk = join(temp, "nk");
    run(["go", "build", "-o", nk, "./cmd/nk"]);
    const bulk = join(temp, "batch");
    await mkdir(bulk);
    for (let i = 0; i < copies; i++) {
      for (const name of entries) await cp(join(corpus, name), join(bulk, `${i}-${name}`));
    }

    const samples: Samples = {};
    const outputDigests: Record<string, string> = {};
    for (const [name, input, count] of [["representative", corpus, entries.length], ["batch", bulk, entries.length * copies]] as const) {
      for (const jobs of workers) {
        for (let index = 0; index <= runs; index++) {
          const out = join(temp, `${name}-${jobs}-${index}`);
          const time = os === "darwin" ? ["/usr/bin/time", "-l"] : ["/usr/bin/time", "-f", "RSS_KIB=%M"];
          const start = performance.now();
          const result = run([...time, nk, "-j", String(jobs), "-o", out, input]);
          const elapsed = performance.now() - start;
          const output = (await readdir(out)).filter((file) => file.endsWith(".md")).sort();
          if (output.length !== count) throw new Error(`${name} produced ${output.length} Markdown files, expected ${count}`);
          const hash = new Bun.CryptoHasher("sha256");
          for (const file of output) {
            const value = await Bun.file(join(out, file)).arrayBuffer();
            hash.update(JSON.stringify([file, value.byteLength])).update(value);
          }
          const digest = hash.digest("hex");
          if (outputDigests[name] && outputDigests[name] !== digest) {
            throw new Error(`${name} Markdown differs across repeats or worker counts`);
          }
          outputDigests[name] = digest;
          if (index > 0) {
            const group = `${name} workers=${jobs}`;
            addSample(samples, `${group} wall ms`, elapsed);
            addSample(samples, `${group} peak RSS KiB`, parseRSS(result.stderr, os));
          }
          await rm(out, { recursive: true });
        }
      }
    }
    const bench = run(["go", "test", "./scripts/go/pae", "-run", "^$", "-bench", "^BenchmarkCorpusToMarkdown$",
      "-benchmem", "-benchtime", benchmarkTime, "-count", String(runs), "-args", "-perf-corpus", corpus]);
    Object.assign(samples, parseBenchmarks(bench.stdout));
    const metrics = Object.fromEntries(Object.entries(samples).map(([name, values]) => {
      if (values.length !== runs) throw new Error(`Expected ${runs} samples for ${name}, got ${values.length}`);
      return [name, summarize(values)];
    }));
    const throughputDocsPerSecond: Record<string, number> = {};
    for (const [name, count] of [["representative", inputs.length], ["batch", inputs.length * copies]] as const) {
      for (const jobs of workers) {
        const group = `${name} workers=${jobs}`;
        throughputDocsPerSecond[group] = count * 1000 / metrics[`${group} wall ms`].median;
      }
    }
    return { profile, gitHead: run(["git", "rev-parse", "HEAD"]).stdout.trim(), outputDigests, throughputDocsPerSecond, metrics };
  } finally {
    await rm(temp, { recursive: true });
  }
}

function integer(value: string | undefined, fallback: number, minimum: number): number {
  const result = value === undefined ? fallback : Number(value);
  if (!Number.isSafeInteger(result) || result < minimum) throw new Error(`Expected integer at least ${minimum}`);
  return result;
}

async function main() {
  const { values } = parseArgs({
    args: Bun.argv.slice(2),
    options: {
      corpus: { type: "string" }, runs: { type: "string" }, copies: { type: "string" },
      baseline: { type: "string" }, "write-baseline": { type: "string" },
    },
  });
  if (!values.corpus || (values.baseline && values["write-baseline"])) {
    throw new Error("Usage: bun run ./scripts/bun/pae-performance.ts --corpus <directory> [--runs 5] [--copies 250] [--baseline <json> | --write-baseline <json>]");
  }
  const report = await measure(resolve(values.corpus), integer(values.runs, 5, 3), integer(values.copies, 250, 2));
  console.log(JSON.stringify(report, null, 2));
  if (values["write-baseline"]) {
    await writeFile(values["write-baseline"], JSON.stringify(report, null, 2) + "\n", { flag: "wx" });
  }
  if (values.baseline) {
    const baseline = await Bun.file(values.baseline).json() as Report;
    const failures = regressions(baseline, report);
    if (failures.length) throw new Error(`Performance regression:\n${failures.join("\n")}`);
    console.error("Performance baseline comparison passed.");
  }
}

if (import.meta.main) {
  try {
    await main();
  } catch (error) {
    console.error(error instanceof Error ? error.message : error);
    process.exitCode = error instanceof ProfileMismatch ? 2 : 1;
  }
}
