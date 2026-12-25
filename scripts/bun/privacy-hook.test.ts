import { expect, test } from "bun:test";
import { addedLines, allowedLabels, companyPatterns, parseAllowList, unresolvedItems, addedLineNumbers, commonAdded } from "./privacy-hook";

test("company rules ignore comments and support case-insensitive matching", () => {
  const [rule] = companyPatterns("# comment\n\n(?i)sample-organization\n");
  expect(rule?.test("SAMPLE-ORGANIZATION")).toBe(true);
  expect(() => companyPatterns("[")).toThrow("정규식");
});

test("checks added content without scanning deleted lines or diff headers", () => {
  expect(addedLines("--- a/test\n+++ b/test\n@@ -1,2 +1,2 @@\n-old\n+++ new\n context\n")).toEqual(["++ new"]);
});

test("allow list follows shasum output and rejects malformed or duplicate lines", () => {
  const digest = "a".repeat(64);
  expect(parseAllowList(`# reviewed\n\n${digest}  docs/a b.hwp\n${digest} *c.hwpx\n`)).toEqual(
    new Map([["docs/a b.hwp", digest], ["c.hwpx", digest]]),
  );
  expect(() => parseAllowList("not-a-hash  a.hwp")).toThrow("형식");
  expect(() => parseAllowList(`${digest}  a.hwp\n${digest}  a.hwp`)).toThrow("두 번");
});

test("only listed paths with a matching content hash become allowed labels", () => {
  const good = "1".repeat(64), other = "2".repeat(64);
  const list = new Map([["ok.hwp", good], ["changed.hwp", good], ["deleted.hwp", good]]);
  const raw = [
    ":000000 100644 0000 oid-ok A", "ok.hwp",
    ":000000 100644 0000 oid-changed A", "changed.hwp",
    ":100644 000000 oid-old 0000 D", "deleted.hwp",
    ":000000 100644 0000 oid-ok A", "unlisted.hwp",
  ].join("\0") + "\0";
  const digests: Record<string, string> = { "oid-ok": good, "oid-changed": other };
  expect(allowedLabels(list, raw, (oid) => digests[oid] ?? "")).toEqual(new Set(['"ok.hwp"']));
  expect(allowedLabels(list, raw, (oid) => digests[oid] ?? "", " @ 0123456789ab")).toEqual(new Set(['"ok.hwp" @ 0123456789ab']));
});

test("added line numbers follow unified=0 hunk headers", () => {
  const patch = [
    "diff --git a/a.go b/a.go", "--- a/a.go", "+++ b/a.go",
    "@@ -10,2 +10,3 @@ func x()", "-old", "+new", "+new", "+new",
    "@@ -40 +41 @@", "-x", "+y",
    "@@ -50,3 +51,0 @@", "-gone",
    "diff --git a/new.txt b/new.txt", "--- /dev/null", "+++ b/new.txt", "@@ -0,0 +1,2 @@", "+a", "+b",
    "diff --git a/del.txt b/del.txt", "--- a/del.txt", "+++ /dev/null", "@@ -1 +0,0 @@", "-z",
  ].join("\n");
  expect(addedLineNumbers(patch)).toEqual(new Map([["a.go", new Set([10, 11, 12, 41])], ["new.txt", new Set([1, 2])]]));
});

test("output passes only when skips are allowed binaries and candidates sit on lines this change did not add", () => {
  const allowed = new Set(['"ok.hwp"']);
  const added = new Map([['"a.go"', new Set([10, 11])], ['"b.go" @ 0123456789ab', new Set([3])]]);
  const skip = (kind: string, label: string) => `미검사 | ${kind} | ${label}`;
  const found = (label: string) => `후보 | 인증정보 할당 | ${label}`;
  const summary = (candidates: number, skipped: number) => `자동 검사 3건 · 후보 ${candidates}건 · 미검사 ${skipped}건`;
  const binary = "지원하지 않는 인코딩 또는 바이너리";
  const check = (...lines: string[]) => unresolvedItems(lines.join("\n"), allowed, added);
  expect(check(skip(binary, '"ok.hwp"'), summary(0, 1))).toEqual([]);
  expect(check(found('"a.go":41'), found('"b.go" @ 0123456789ab:9'), summary(2, 0))).toEqual([]);
  expect(check(skip(binary, '"other.hwp"'), summary(0, 1))).toHaveLength(1);
  expect(check(skip("파일 읽기 실패", '"ok.hwp"'), summary(0, 1))).toHaveLength(1);
  expect(check(found('"a.go":11'), summary(1, 0))).toEqual(["이번 변경의 민감정보 후보 (인증정보 할당)"]);
  expect(check(found('"b.go" @ 0123456789ab:3'), summary(1, 0))).toHaveLength(1);
  expect(check(found('"unknown.go":1'), summary(1, 0))).toHaveLength(1);
  expect(check(found('".env"'), summary(1, 0))).toHaveLength(1);
  expect(check(found('"a.go":41'), summary(2, 0))).toEqual(["검사 항목 수가 요약과 다릅니다"]);
  expect(check(skip(binary, '"ok.hwp"'))).toEqual(["검사 요약을 읽을 수 없습니다"]);
});

test("push checks leave items of other commits to those commits", () => {
  const own = "aaaaaaaaaaaa", merged = "bbbbbbbbbbbb";
  const added = new Map([[`"a.go" @ ${own}`, new Set([5])]]);
  const found = (label: string) => `후보 | 내부 호스트 | ${label}`;
  const summary = (candidates: number) => `자동 검사 2건 · 후보 ${candidates}건 · 미검사 0건`;
  const check = (...lines: string[]) => unresolvedItems(lines.join("\n"), new Set(), added, own);
  expect(check(found(`"a.go" @ ${merged}:5`), found(`"b.go" @ ${merged}:1`), summary(2))).toEqual([]);
  expect(check(`미검사 | 파일 읽기 실패 | "x.bin" @ ${merged}`, "자동 검사 0건 · 후보 0건 · 미검사 1건")).toEqual([]);
  expect(check(found(`"a.go" @ ${own}:5`), found(`"b.go" @ ${merged}:1`), summary(2))).toHaveLength(1);
  expect(check(found(`"a.go" @ ${own}:6`), summary(1))).toEqual([]);
  expect(unresolvedItems([found(`"a.go" @ ${merged}:5`), summary(1)].join("\n"), new Set(), added)).toHaveLength(1);
});

test("a merge adds only the lines that are new against every parent", () => {
  const first = new Map([["a.go", new Set([1, 2, 3])], ["main.go", new Set([1])]]);
  const second = new Map([["a.go", new Set([2, 3, 9])]]);
  expect(commonAdded([first, second])).toEqual(new Map([["a.go", new Set([2, 3])], ["main.go", new Set()]]));
  expect(commonAdded([first])).toEqual(first);
  expect(commonAdded([])).toEqual(new Map());
});
