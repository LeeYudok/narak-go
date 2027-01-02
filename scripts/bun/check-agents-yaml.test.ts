import { expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { validateAgentsYaml } from "./check-agents-yaml";

function withTempRepo(yaml: string, files: string[] = []): { dir: string; yamlPath: string; cleanup: () => void } {
  const dir = mkdtempSync(join(tmpdir(), "nk-agents-yaml-"));
  for (const rel of files) {
    const full = join(dir, rel);
    mkdirSync(join(full, ".."), { recursive: true });
    writeFileSync(full, "ok\n");
  }
  const yamlPath = join(dir, "AGENTS.yaml");
  writeFileSync(yamlPath, yaml);
  return { dir, yamlPath, cleanup: () => rmSync(dir, { recursive: true, force: true }) };
}

test("repository AGENTS.yaml is valid", () => {
  const root = resolve(import.meta.dir, "../..");
  const res = validateAgentsYaml(join(root, "AGENTS.yaml"), root);
  expect(res.errors).toEqual([]);
  expect(res.ok).toBe(true);
  expect(res.summary).toContain("[OK]");
});

test("allows x- custom top-level keys", () => {
  const fx = withTempRepo(`
schema_version: '1.0'
meta:
  updated: '2026-12-26'
nodes:
  - {id: a, path: src/a.go}
edges: []
x-custom:
  note: ok
`, ["src/a.go"]);
  try {
    const res = validateAgentsYaml(fx.yamlPath, fx.dir);
    expect(res.errors).toEqual([]);
    expect(res.ok).toBe(true);
  } finally {
    fx.cleanup();
  }
});

test("reports unknown top-level key and missing required key", () => {
  const fx = withTempRepo(`
schema_version: '1.0'
meta: {}
typo_key: true
`);
  try {
    const res = validateAgentsYaml(fx.yamlPath, fx.dir);
    expect(res.ok).toBe(false);
    expect(res.errors.some((e) => e.includes("unknown top-level key 'typo_key'"))).toBe(true);
    expect(res.errors.some((e) => e.includes("missing top-level key 'nodes'"))).toBe(true);
    expect(res.errors.some((e) => e.includes("missing top-level key 'edges'"))).toBe(true);
  } finally {
    fx.cleanup();
  }
});

test("catches unquoted version and date traps", () => {
  const fx = withTempRepo(`
schema_version: 1.10
meta:
  updated: 2026-12-26
nodes: []
edges: []
`);
  try {
    const res = validateAgentsYaml(fx.yamlPath, fx.dir);
    expect(res.ok).toBe(false);
    expect(res.errors.some((e) => e.includes("schema_version") && e.includes("expected string"))).toBe(true);
    expect(res.errors.some((e) => e.includes("unquoted date (2026-12-26)"))).toBe(true);
  } finally {
    fx.cleanup();
  }
});

test("catches graph, port, path, and command errors", () => {
  const fx = withTempRepo(`
schema_version: '1.0'
meta: {}
nodes:
  - {id: dup, port: '8080'}
  - {id: dup, path: scripts/missing.ts}
edges:
  - {from: dup, to: ghost}
ports:
  - {port: 80.5}
commands:
  checks:
    run: 'bun run ./scripts/nope.ts'
`, ["scripts/exists.ts"]);
  try {
    const res = validateAgentsYaml(fx.yamlPath, fx.dir);
    expect(res.ok).toBe(false);
    expect(res.errors.some((e) => e.includes("duplicate node id 'dup'"))).toBe(true);
    expect(res.errors.some((e) => e.includes("edges[0].to: unknown node 'ghost'"))).toBe(true);
    expect(res.errors.some((e) => e.includes("node 'dup': port must be int"))).toBe(true);
    expect(res.errors.some((e) => e.includes("ports[0]: port must be int"))).toBe(true);
    expect(res.errors.some((e) => e.includes("path not found 'scripts/missing.ts'"))).toBe(true);
    expect(res.errors.some((e) => e.includes("path not found 'scripts/nope.ts'"))).toBe(true);
  } finally {
    fx.cleanup();
  }
});

test("reports invalid YAML syntax", () => {
  const fx = withTempRepo("schema_version: [\n");
  try {
    const res = validateAgentsYaml(fx.yamlPath, fx.dir);
    expect(res.ok).toBe(false);
    expect(res.errors[0]).toContain("cannot load");
  } finally {
    fx.cleanup();
  }
});
