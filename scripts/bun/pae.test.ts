import { expect, test } from "bun:test";
import { score, verifyWindowsEvidence } from "./pae";

test("awards no points for missing or incomplete verification", () => {
  const result = score([{ id: "gate", status: "pass" }, { id: "build-windows", status: "pass" }]);
  expect(result.total).toBe(0);
  expect(result.rows.every((row) => row.status === "skip")).toBe(true);
});

test("fails a criterion with a failing stage even if another stage has not run", () => {
  const result = score([{ id: "rejection", status: "fail" }, { id: "limits", status: "pass" }]);
  expect(result.total).toBe(10);
  expect(result.rows.find((row) => row.name === "파서 방어")?.status).toBe("fail");
});

test("awards 100 only when all required stages pass", () => {
  const stages = [
    "gate", "corpus", "limits", "rejection", "fuzz", "batch", "windows-runtime", "performance",
    "race", "coverage", "agents", "build-darwin", "build-linux", "build-windows",
  ];
  expect(score(stages.map((id) => ({ id, status: "pass" }))).total).toBe(100);
});

test("requires same commit and a genuine Windows test pass event", () => {
  const evidence = {
    head: "expected", goEnvironment: "windows\namd64",
    output: JSON.stringify({ Action: "pass", Package: "narak/internal/markdown", Test: "TestPAE_Markdown_WindowsLockedOutput_Spec" }),
  };
  expect(verifyWindowsEvidence(evidence, "expected")).toBe(true);
  expect(verifyWindowsEvidence(evidence, "different")).toBe(false);
  expect(verifyWindowsEvidence({ ...evidence, output: "PASS" }, "expected")).toBe(false);
});
