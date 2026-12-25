import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import { mkdtemp, rm } from "node:fs/promises";

class HookError extends Error {}

// Reviewed binary fixtures the scanner cannot read. Lines follow
// `shasum -a 256` output: "<sha256>  <path>".
export const allowListPath = "scripts/privacy-binary-allow.list";
const binarySkipKinds = new Set(["지원하지 않는 인코딩 또는 바이너리", "바이너리 형식 또는 Git LFS 포인터"]);

function gitBytes(...args: string[]): Uint8Array {
  const result = Bun.spawnSync(["git", ...args], {
    stderr: "ignore",
    env: { ...process.env, GIT_NO_LAZY_FETCH: "1", GIT_NO_REPLACE_OBJECTS: "1" },
  });
  if (result.exitCode !== 0) throw new HookError(`Git 읽기 실패 (${args[0]})`);
  return result.stdout;
}

function git(...args: string[]): string {
  return new TextDecoder().decode(gitBytes(...args));
}

// parseAllowList maps each allowed path to the SHA-256 its content must have.
export function parseAllowList(text: string): Map<string, string> {
  const allowed = new Map<string, string>();
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const match = /^([a-f0-9]{64}) [ *](\S.*)$/.exec(line);
    if (!match) throw new HookError(`바이너리 허용 목록 형식이 올바르지 않습니다 (${allowListPath})`);
    const [, digest, path] = match;
    if (allowed.has(path)) throw new HookError(`바이너리 허용 목록에 같은 경로가 두 번 있습니다 (${allowListPath})`);
    allowed.set(path, digest);
  }
  return allowed;
}

// allowedLabels returns the scanner labels of changed blobs whose path is
// listed and whose content hash matches. rawDiff is `git ... --raw -z` output.
export function allowedLabels(
  allowList: Map<string, string>, rawDiff: string, digestOf: (oid: string) => string, suffix = "",
): Set<string> {
  const labels = new Set<string>();
  const entries = rawDiff.split("\0");
  for (let index = 0; index < entries.length - 1; index += 2) {
    const [, mode, , oid] = entries[index].split(" ");
    const path = entries[index + 1];
    const digest = allowList.get(path);
    if (mode === "000000" || mode === "160000" || !digest || !oid) continue;
    if (digestOf(oid) === digest) labels.add(JSON.stringify(path) + suffix);
  }
  return labels;
}

// addedLineNumbers maps each path in a `--unified=0` patch (a/ b/ prefixes)
// to the new-side line numbers the patch adds or rewrites.
export function addedLineNumbers(patch: string): Map<string, Set<number>> {
  const added = new Map<string, Set<number>>();
  let current: Set<number> | undefined;
  for (const line of patch.split("\n")) {
    if (line.startsWith("diff --git ")) {
      current = undefined;
    } else if (line.startsWith("+++ ")) {
      const target = line.slice(4);
      current = target.startsWith("b/") ? new Set() : undefined;
      if (current) added.set(target.slice(2), current);
    } else if (current && line.startsWith("@@ ")) {
      const hunk = /^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@/.exec(line);
      if (!hunk) continue;
      const start = Number(hunk[1]);
      const count = hunk[2] === undefined ? 1 : Number(hunk[2]);
      for (let offset = 0; offset < count; offset++) current.add(start + offset);
    }
  }
  return added;
}

// unresolvedItems checks scanner output that did not pass cleanly. It returns
// the reasons the output is still unacceptable; an empty list means every
// skip was an allowed binary and every candidate sits on a line this change
// did not add. added is keyed by scanner label ("path" plus any " @ commit").
// With own set (a 12-digit commit prefix), items labelled with another commit
// are left to that commit: a merge's --range also lists the commits it brings
// in, which are either already on the remote or checked on their own turn.
export function unresolvedItems(
  output: string, allowed: Set<string>, added: Map<string, Set<number>>, own = "",
): string[] {
  const problems: string[] = [];
  let skips = 0, candidates = 0;
  let summary: RegExpExecArray | null = null;
  for (const line of output.split(/\r?\n/)) {
    summary ??= /^자동 검사 \d+건 · 후보 (\d+)건 · 미검사 (\d+)건$/.exec(line);
    const [head, kind, ...rest] = line.split(" | ");
    const label = rest.join(" | ");
    const other = own ? / @ ([0-9a-f]{12})(?::\d+)?$/.exec(label) : null;
    const elsewhere = other !== null && other[1] !== own;
    if (head === "미검사" && kind !== undefined) {
      skips++;
      if (elsewhere) continue;
      if (!binarySkipKinds.has(kind) || !allowed.has(label)) problems.push(`허용되지 않은 미검사 항목 (${kind})`);
    } else if (head === "후보" && kind !== undefined) {
      candidates++;
      if (elsewhere) continue;
      const at = /^(.*):(\d+)$/.exec(label);
      const lines = at ? added.get(at[1]) : undefined;
      if (!at || !lines || lines.has(Number(at[2]))) problems.push(`이번 변경의 민감정보 후보 (${kind})`);
    }
  }
  if (!summary) return ["검사 요약을 읽을 수 없습니다"];
  if (Number(summary[1]) !== candidates || Number(summary[2]) !== skips) problems.push("검사 항목 수가 요약과 다릅니다");
  return problems;
}

// commonAdded keeps, per path of the first parent's patch, only the lines every
// parent's patch adds. For a merge this is what the merge itself introduces;
// content brought in from one side is unchanged relative to that side. Paths
// stay listed with an empty set so their candidates count as existing lines.
export function commonAdded(perParent: Map<string, Set<number>>[]): Map<string, Set<number>> {
  const [first, ...rest] = perParent;
  const result = new Map<string, Set<number>>();
  for (const [path, lines] of first ?? new Map<string, Set<number>>()) {
    const kept = [...lines].filter((line) => rest.every((other) => other.get(path)?.has(line)));
    result.set(path, new Set(kept));
  }
  return result;
}

function labelled(added: Map<string, Set<number>>, suffix = ""): Map<string, Set<number>> {
  return new Map([...added].map(([path, lines]) => [JSON.stringify(path) + suffix, lines]));
}

const unifiedPatch = ["--no-ext-diff", "--no-textconv", "--unified=0", "--src-prefix=a/", "--dst-prefix=b/"];

function sha256(bytes: Uint8Array): string {
  return new Bun.CryptoHasher("sha256").update(bytes).digest("hex");
}

// allowListAt reads the allow list as of the index (":") or a commit ("<sha>:").
function allowListAt(prefix: string): Map<string, string> {
  const object = prefix + allowListPath;
  const exists = Bun.spawnSync(["git", "cat-file", "-e", object], { stdout: "ignore", stderr: "ignore" });
  return exists.exitCode === 0 ? parseAllowList(git("cat-file", "blob", object)) : new Map();
}

function labelsFor(allowList: Map<string, string>, rawDiff: string, suffix = ""): Set<string> {
  return allowList.size
    ? allowedLabels(allowList, rawDiff, (oid) => sha256(gitBytes("cat-file", "blob", oid)), suffix)
    : new Set();
}

export function companyPatterns(text: string): RegExp[] {
  return text.split(/\r?\n/).flatMap((line) => {
    const pattern = line.trim();
    if (!pattern || pattern.startsWith("#")) return [];
    try {
      return pattern.startsWith("(?i)")
        ? [new RegExp(pattern.slice(4), "i")]
        : [new RegExp(pattern)];
    } catch {
      throw new HookError("회사 식별자 규칙에 지원하지 않는 정규식이 있습니다");
    }
  });
}

export function addedLines(patch: string): string[] {
  const lines: string[] = [];
  let inHunk = false;
  for (const line of patch.split("\n")) {
    if (line.startsWith("diff --git ")) inHunk = false;
    if (line.startsWith("@@ ")) inHunk = true;
    if (inHunk && line.startsWith("+")) lines.push(line.slice(1));
  }
  return lines;
}

function checkCompany(patterns: RegExp[], lines: string[], location: string) {
  if (lines.some((line) => patterns.some((pattern) => pattern.test(line)))) {
    throw new HookError(`회사 식별자 후보 감지 (${location}). 후보 값은 표시하지 않습니다.`);
  }
}

async function scannerPath(): Promise<string> {
  const paths = process.env.NARAK_PRIVACY_SCANNER
    ? [process.env.NARAK_PRIVACY_SCANNER]
    : [".codex", ".agents"].map((dir) => join(homedir(), dir, "skills/dok3-privacy-gate/scripts/scan.ts"));
  for (const path of paths) if (await Bun.file(path).exists()) return path;
  throw new HookError("dok3-privacy-gate 검사기를 설치하거나 NARAK_PRIVACY_SCANNER를 지정하세요");
}

function scan(
  scanner: string, allowed: Set<string>, added: Map<string, Set<number>>, own: string, ...args: string[]
) {
  const result = Bun.spawnSync([process.execPath, scanner, ...args], {
    stdout: "pipe", stderr: "inherit", stdin: "ignore",
  });
  const output = result.stdout.toString();
  process.stdout.write(output);
  if (result.exitCode === 0) return;
  if ((result.exitCode === 1 || result.exitCode === 2) && unresolvedItems(output, allowed, added, own).length === 0) {
    console.log("남은 항목은 이번 변경이 추가하지 않은 줄의 후보이거나 허용 목록과 해시가 일치한 바이너리라 통과했습니다");
    return;
  }
  throw new HookError("민감정보 검사 후보 또는 미검사 항목으로 Git 작업을 중단했습니다");
}

async function scanTag(scanner: string, patterns: RegExp[], object: string) {
  const tag = git("cat-file", "tag", object);
  const message = tag.slice(tag.indexOf("\n\n") + 2);
  checkCompany(patterns, message.split("\n"), "태그 메시지");
  const directory = await mkdtemp(join(tmpdir(), "nk-privacy-"));
  try {
    const path = join(directory, "tag-message.txt");
    await Bun.write(path, message);
    scan(scanner, new Set(), new Map(), "", "--files", path);
  } finally {
    await rm(directory, { recursive: true });
  }
}

async function main() {
  const [mode, remote] = Bun.argv.slice(2);
  if (mode !== "pre-commit" && mode !== "pre-push") throw new HookError("지원하지 않는 Git 훅입니다");
  const scanner = await scannerPath();
  const config = process.env.NARAK_COMPANY_PATTERNS ?? join(homedir(), ".config/dok3/public-leak-patterns.txt");
  if (!await Bun.file(config).exists()) throw new HookError("회사 식별자 규칙 파일을 지정하세요");
  const patterns = companyPatterns(await Bun.file(config).text());
  if (!patterns.length) throw new HookError("회사 식별자 규칙이 비어 있습니다");

  if (mode === "pre-commit") {
    const args = ["diff", "--cached", "--no-renames", "--diff-filter=ACMRT"];
    checkCompany(patterns, [
      ...addedLines(git(...args, "--no-ext-diff", "--no-textconv", "--unified=0")),
      ...git(...args, "--name-only", "-z").split("\0"),
    ], "스테이징된 변경");
    const staged = git("diff", "--cached", "--raw", "--no-abbrev", "--no-renames", "--no-relative", "-z");
    const patch = git("-c", "core.quotePath=false", "diff", "--cached", "--no-renames", "--diff-filter=ACMRT", ...unifiedPatch);
    scan(scanner, labelsFor(allowListAt(":"), staged), labelled(addedLineNumbers(patch)), "", "--staged");
    return;
  }

  if (!remote || remote.startsWith("-")) throw new HookError("푸시 원격 이름이 올바르지 않습니다");
  const checked = new Set<string>();
  const updates = (await Bun.stdin.text()).trim().split("\n").filter(Boolean);
  for (const update of updates) {
    const [, local, , old] = update.split(" ");
    if (!local || !old || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(local)
      || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(old)) throw new HookError("푸시 참조를 읽을 수 없습니다");
    if (/^0+$/.test(local) || local === old) continue;
    if (git("cat-file", "-t", local).trim() === "tag") await scanTag(scanner, patterns, local);
    const head = git("rev-parse", "--verify", local + "^{commit}").trim();
    const range = /^0+$/.test(old) ? [head, "--not", "--remotes=" + remote] : [head, "--not", old, "--remotes=" + remote];
    for (const commit of git("rev-list", ...range).trim().split("\n").filter(Boolean)) {
      if (checked.has(commit)) continue;
      checked.add(commit);
      const args = ["show", "--diff-merges=first-parent", "--no-renames", "--diff-filter=ACMRT"];
      checkCompany(patterns, [
        ...git("show", "-s", "--format=%B", commit).split("\n"),
        ...addedLines(git(...args, "--format=", "--no-ext-diff", "--no-textconv", "--unified=0", commit)),
        ...git(...args, "--format=", "--name-only", "-z", commit).split("\0"),
      ], `커밋 ${commit.slice(0, 12)}`);
      const [, parent, ...others] = git("rev-list", "--parents", "-n", "1", commit).trim().split(" ");
      const changed = git("log", "-1", "--root", "--diff-merges=first-parent", "--format=", "--no-renames",
        "--no-abbrev", "--no-relative", "--raw", "-z", commit);
      const suffix = " @ " + commit.slice(0, 12);
      const allowed = labelsFor(allowListAt(commit + ":"), changed, suffix);
      const patches = parent
        ? [parent, ...others].map((base) => git("-c", "core.quotePath=false", "diff", "--no-renames",
          "--diff-filter=ACMRT", ...unifiedPatch, base, commit))
        : [git("-c", "core.quotePath=false", "show", "--no-renames", "--diff-filter=ACMRT", "--format=",
          ...unifiedPatch, commit)];
      const added = labelled(commonAdded(patches.map(addedLineNumbers)), suffix);
      const own = commit.slice(0, 12);
      if (parent) scan(scanner, allowed, added, own, "--range", parent + ".." + commit);
      else scan(scanner, allowed, added, own, "--history");
    }
  }
}

if (import.meta.main) {
  try {
    await main();
  } catch (error) {
    console.error(error instanceof HookError ? error.message : "민감정보 검사를 완료하지 못했습니다");
    process.exitCode = 1;
  }
}
