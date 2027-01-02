#!/usr/bin/env bun
import { cp, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { basename, join, resolve } from "node:path";
import { parseArgs } from "node:util";

type Status = "pass" | "fail" | "skip";
type Result = { id: string; name: string; status: Status; detail?: string };
type Command = string[];
type Options = {
  corpus?: string;
  baseline?: string;
  performanceCorpus?: string;
  windowsEvidence?: string;
  writeWindowsEvidence?: string;
  fuzz: boolean;
};

const criteria = [
  { name: "정확성·실전 호환", points: 30, stages: ["gate", "corpus"] },
  { name: "압축 해제 상한", points: 10, stages: ["limits"] },
  { name: "파서 방어", points: 10, stages: ["rejection", "fuzz"] },
  { name: "기존 출력 보존", points: 5, stages: ["batch", "windows-runtime"] },
  { name: "성능·동시성", points: 20, stages: ["performance", "race"] },
  { name: "코드 품질·오프라인 배포", points: 25, stages: ["gate", "race", "coverage", "agents", "build-darwin", "build-linux", "build-windows"] },
];

const statusLabels = { pass: "통과", fail: "실패", skip: "미실행" };
const windowsTest = "TestPAE_Markdown_WindowsLockedOutput_Spec";

export function score(results: Pick<Result, "id" | "status">[]) {
  const byId = new Map(results.map((item) => [item.id, item.status]));
  const rows = criteria.map((item) => {
    const states = item.stages.map((id) => byId.get(id));
    const status = states.includes("fail") ? "fail" : states.every((value) => value === "pass") ? "pass" : "skip";
    return { name: item.name, points: item.points, status, awarded: status === "pass" ? item.points : 0 } as const;
  });
  return { rows, total: rows.reduce((sum, row) => sum + row.awarded, 0) };
}

type WindowsEvidence = { head: string; goEnvironment: string; output: string };

function passedTests(output: string): Set<string> {
  const passes = new Set<string>();
  for (const line of output.split("\n")) {
    if (!line.startsWith("{")) continue;
    const event = JSON.parse(line);
    if (event.Action === "pass" && typeof event.Test === "string") {
      passes.add(event.Package + ":" + event.Test);
    }
  }
  return passes;
}

function passedWindowsTest(output: string): boolean {
  return passedTests(output).has("narak/internal/markdown:" + windowsTest);
}

export function verifyWindowsEvidence(evidence: WindowsEvidence, head: string): boolean {
  return evidence.head === head && /^windows\n(?:amd64|arm64)$/.test(evidence.goEnvironment.replaceAll("\r\n", "\n"))
    && passedWindowsTest(evidence.output);
}

async function runPAE(options: Options): Promise<Result[]> {
  const root = resolve(import.meta.dir, "../..");
  const temp = await mkdtemp(join(tmpdir(), "nk-pae-"));
  const env = { ...process.env, GOPROXY: "off", GOSUMDB: "off", GOTOOLCHAIN: "local", CGO_ENABLED: "0",
    HWP3_UPDATE_GOLDEN: "" };
  const results: Result[] = [];

  async function run(command: Command, extraEnv: Record<string, string> = {}, capture = false) {
    const proc = Bun.spawn(command, { cwd: root, env: { ...env, ...extraEnv },
      stdout: capture ? "pipe" : "inherit", stderr: "inherit", stdin: "ignore" });
    const [code, output] = await Promise.all([
      proc.exited, capture ? new Response(proc.stdout as ReadableStream).text() : Promise.resolve(""),
    ]);
    return { code, output };
  }

  function add(id: string, name: string, status: Status, detail?: string) {
    results.push({ id, name, status, detail });
    console.log(`[${statusLabels[status]}] ${name}${detail ? ` (${detail})` : ""}`);
  }

  async function stage(id: string, name: string, commands: Command[], extraEnv: Record<string, string> = {}, skipCode?: number) {
    console.log(`\n[실행] ${name}`);
    try {
      for (const command of commands) {
        const { code } = await run(command, extraEnv);
        if (code !== 0) {
          add(id, name, code === skipCode ? "skip" : "fail", `종료 코드 ${code}`);
          return;
        }
      }
      add(id, name, "pass");
    } catch (error) {
      add(id, name, "fail", error instanceof Error ? error.message : String(error));
    }
  }

  async function needs(paths: string[]) {
    const present = await Promise.all(paths.map((path) => Bun.file(join(root, path)).exists()));
    return paths.filter((_, index) => !present[index]);
  }

  async function withFiles(id: string, name: string, paths: string[], commands: Command[], skipCode?: number) {
    const missing = await needs(paths);
    if (missing.length) {
      add(id, name, "skip", `미반영: ${missing.join(", ")}`);
      return;
    }
    await stage(id, name, commands, {}, skipCode);
  }

  async function withTests(id: string, name: string, paths: string[], targets: Record<string, string[]>) {
    const missing = await needs(paths);
    if (missing.length) {
      add(id, name, "skip", `미반영: ${missing.join(", ")}`);
      return;
    }
    console.log(`\n[실행] ${name}`);
    const tests = Object.values(targets).flat();
    const result = await run(["go", "test", "-json", "-count=1", ...Object.keys(targets), "-run",
      "^(" + tests.join("|") + ")$"], {}, true);
    const passes = passedTests(result.output);
    const unverified = Object.entries(targets).flatMap(([pkg, names]) =>
      names.filter((test) => !passes.has("narak/" + pkg.slice(2) + ":" + test)));
    if (result.code !== 0) console.log(result.output.trim());
    const status = result.code === 0 && !unverified.length ? "pass" : "fail";
    add(id, name, status, unverified.length ? `통과 증거 없음: ${unverified.join(", ")}` : undefined);
  }

  try {
    await stage("gate", "기존 오프라인 PAE", [["go", "run", "./scripts/go/buildcheck"]]);
    await stage("race", "전체 데이터 경합 검사", [["go", "test", "-race", "-count=1", "./..."]], { CGO_ENABLED: "1" });
    await stage("agents", "AGENTS.yaml 검증", [[process.execPath, "scripts/bun/check-agents-yaml.ts"]]);
    await stage("coverage", "핵심 패키지 커버리지 기록", [[
      "go", "test", "-cover", "-count=1", "./internal/hwp", "./internal/hwp3",
      "./internal/hwpx", "./internal/docir", "./internal/detect",
    ]]);
    for (const [os, arch] of [["darwin", "arm64"], ["linux", "amd64"], ["windows", "amd64"]]) {
      const output = join(temp, os, os === "windows" ? "nk.exe" : "nk");
      await stage(`build-${os}`, `오프라인 nk 빌드 ${os}/${arch}`,
        [["go", "build", "-o", output, "./cmd/nk"]], { GOOS: os, GOARCH: arch });
    }

    await withTests("corpus", "기준 문서·라운드트립", [
      "scripts/go/pae/corpus_test.go", "internal/hwp/view_text_corpus_test.go",
    ], {
      "./scripts/go/pae": ["TestPAE_HWPFamily_ReviewedCorpus_Spec", "TestPAE_HWPFamily_CorpusStructure_Spec",
        "TestPAE_HWPFamily_CorpusAttachment_Spec", "TestPAE_HWPFamily_CorpusRoundTrip_Spec", "TestPAE_HWPFamily_CorpusProtectedInputs_Spec"],
      "./internal/hwp": ["TestPAE_HWP_ViewTextCorpus_Spec"],
      "./internal/hwp3": ["TestPAE_HWP3_Read_Spec"],
    });
    if (options.corpus) {
      await stage("external-corpus", "추가 문서 Markdown 대조",
        [["go", "run", "./scripts/go/paecorpus", "-root", options.corpus]]);
    }

    await withTests("limits", "압축 해제 상한 회귀", ["internal/hwp/limits_test.go", "internal/hwpx/limits_test.go"], {
      "./internal/hwp": ["TestInflateLimitedBoundaries"],
      "./internal/hwpx": ["TestReadZipEntryLimitedBoundaries", "TestCheckZipEntryCountBoundaries"],
    });
    await withTests("rejection", "손상·암호화·DRM 오류 분류", [
      "internal/hwp/fuzz_test.go", "internal/hwp3/fuzz_test.go", "internal/hwpx/fuzz_test.go",
    ], {
      "./internal/hwp": ["TestPAE_HWP_DefensiveErrors_Spec"],
      "./internal/hwp3": ["TestPAE_HWP3_Encrypted_Spec", "TestDecodeRejects", "TestDecodeTruncated"],
      "./internal/hwpx": ["TestPAE_HWPX_DefensiveErrors_Spec"],
      "./internal/detect": ["TestPAE_HWP_ProtectedInputErrorKinds_Spec"],
    });
    if (options.fuzz) {
      const targets = [["hwp", "FuzzDecode"], ["hwp3", "FuzzDecode"], ["hwpx", "FuzzDecode"], ["hwpx", "FuzzDecodeSection"]];
      await withFiles("fuzz", "파서 퍼즈 30초씩", ["internal/hwp/fuzz_test.go", "internal/hwp3/fuzz_test.go", "internal/hwpx/fuzz_test.go"],
        targets.map(([pkg, target]) => ["go", "test", `./internal/${pkg}`, "-run", "^$", "-fuzz", `^${target}$`, "-fuzztime", "30s", "-parallel", "2"]));
    } else {
      add("fuzz", "파서 퍼즈 30초씩", "skip", "--fuzz로 실행");
    }
    await withTests("batch", "일괄 변환 실패·기존 출력 보존", [
      "cmd/nk/output_test.go", "cmd/convert-all/main_test.go", "internal/markdown/output_test.go",
    ], {
      "./cmd/nk": ["TestPAE_NK_PartialFailurePreservesOutput_Spec", "TestPAE_NK_ArchiveFailureDoesNotSkipLaterMembers_Spec"],
      "./cmd/convert-all": ["TestPAE_ConvertAll_FailurePreservesOutput_Spec"],
      "./internal/markdown": ["TestPAE_Markdown_PreservesExistingOutput_Spec", "TestPAE_Markdown_EmptyRetryPreservesOutput_Spec"],
    });

    const head = (await run(["git", "rev-parse", "HEAD"], {}, true)).output.trim();
    if (process.platform === "win32" && !(await needs(["internal/markdown/output_windows_test.go"])).length) {
      const result = await run(["go", "test", "-json", "-count=1", "./internal/markdown", "-run", `^${windowsTest}$`], {}, true);
      const pass = result.code === 0 && passedWindowsTest(result.output);
      console.log(result.output.trim());
      add("windows-runtime", "Windows 잠긴 출력 실기 확인", pass ? "pass" : "fail");
      if (pass && options.writeWindowsEvidence) {
        const goEnvironment = (await run(["go", "env", "GOOS", "GOARCH"], {}, true)).output.trim();
        const status = await run(["git", "status", "--porcelain"], {}, true);
        if (!head || status.code !== 0 || status.output.trim()) {
          throw new Error("Windows 증거는 변경 없는 커밋에서 기록해야 합니다.");
        }
        await writeFile(options.writeWindowsEvidence, JSON.stringify({ head, goEnvironment, output: result.output }, null, 2) + "\n",
          { flag: "wx" });
      }
    } else if (options.windowsEvidence) {
      const status = await run(["git", "status", "--porcelain"], {}, true);
      const pass = status.code === 0 && !status.output.trim() && verifyWindowsEvidence(await Bun.file(options.windowsEvidence).json(), head);
      add("windows-runtime", "Windows 잠긴 출력 실기 확인", pass ? "pass" : "fail", "동일 커밋 증거 파일");
    } else {
      add("windows-runtime", "Windows 잠긴 출력 실기 확인", "skip", "Windows에서 실행하거나 동일 커밋 증거 파일 지정");
    }

    if (options.baseline) {
      let corpus = options.performanceCorpus;
      const fixtures = [
        "scripts/go/pae/testdata/hwp-family/table-001.hwp",
        "scripts/go/pae/testdata/hwp-family/test-image.hwpx",
        "internal/hwp3/testdata/hwp3-empty-cell.hwp",
      ];
      const missing = corpus ? [] : await needs(fixtures);
      if (missing.length) {
        add("performance", "성능 기준선 대조", "skip", "대표 문서 미반영");
      } else {
        if (!corpus) {
          corpus = join(temp, "corpus");
          await mkdir(corpus);
          for (const path of fixtures) await cp(join(root, path), join(corpus, basename(path)), { recursive: false });
        }
        const { profile } = await Bun.file(options.baseline).json();
        await withFiles("performance", "성능 기준선 대조", ["scripts/bun/pae-performance.ts"],
          [[process.execPath, "scripts/bun/pae-performance.ts", "--corpus", corpus, "--baseline", options.baseline,
            "--runs", String(profile.runs), "--copies", String(profile.copies)]], 2);
      }
    } else {
      add("performance", "성능 기준선 대조", "skip", "--performance-baseline으로 실행");
    }
    return results;
  } finally {
    await rm(temp, { recursive: true });
  }
}

async function main() {
  const { values } = parseArgs({
    args: Bun.argv.slice(2),
    options: {
      help: { type: "boolean", short: "h" }, corpus: { type: "string" }, fuzz: { type: "boolean" },
      qualify: { type: "boolean" }, "performance-baseline": { type: "string" }, "performance-corpus": { type: "string" },
      "windows-evidence": { type: "string" }, "write-windows-evidence": { type: "string" },
    },
  });
  if (values.help) {
    console.log("Usage: bun run ./scripts/bun/pae.ts [--corpus DIR] [--fuzz] [--performance-baseline FILE] [--performance-corpus DIR] [--windows-evidence FILE | --write-windows-evidence FILE] [--qualify]");
    return 0;
  }
  if (values["windows-evidence"] && values["write-windows-evidence"]) {
    throw new Error("Specify an evidence file to read or one to write.");
  }
  if (values["write-windows-evidence"] && process.platform !== "win32") {
    throw new Error("Writing Windows evidence requires Windows.");
  }
  const path = (value?: string) => {
    if (value === "") throw new Error("Path options require a nonempty value.");
    return value === undefined ? undefined : resolve(value);
  };
  const results = await runPAE({
    corpus: path(values.corpus), baseline: path(values["performance-baseline"]), performanceCorpus: path(values["performance-corpus"]),
    windowsEvidence: path(values["windows-evidence"]), writeWindowsEvidence: path(values["write-windows-evidence"]),
    fuzz: Boolean(values.fuzz || values.qualify),
  });
  const summary = score(results);
  console.log("\nPAE 100점 평가 (#39)");
  for (const row of summary.rows) console.log(`${statusLabels[row.status]}  ${row.awarded}/${row.points}  ${row.name}`);
  console.log(`확인 점수 ${summary.total}/100`);
  if (results.some((item) => item.status === "fail")) return 1;
  return values.qualify && summary.total !== 100 ? 2 : 0;
}

if (import.meta.main) {
  try {
    process.exitCode = await main();
  } catch (error) {
    console.error(error instanceof Error ? error.message : error);
    process.exitCode = 2;
  }
}
