#!/usr/bin/env bun
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";

export type ValidationResult = {
  ok: boolean;
  errors: string[];
  summary: string;
};

const TOP_KEYS = new Set([
  "schema_version", "meta", "team", "environments", "nodes", "edges", "ports",
  "commands", "secret_files", "secret_facts", "env_keys", "policies",
  "known_issues", "docs", "runtime_facts", "verifications", "corrections",
  "procedures",
]);

const REQUIRED_KEYS = ["schema_version", "meta", "nodes", "edges"];

const STRING_KEYS = new Set([
  "schema_version", "updated", "recorded", "version", "sha256", "id", "from",
  "to", "rel", "type", "path", "summary", "source", "rule", "mode", "date",
  "checked", "verified", "verified_at", "schedule",
]);

const PATH_KEYS = new Set([
  "path", "module", "files", "unit", "seed", "migrations", "static_docs",
  "llm_entry", "rules", "script", "version_file", "decisions_log",
  "confidential_subdir", "validator", "reuses", "source_paths",
]);

const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?$/;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value) && !(value instanceof Date);
}

function isRepoPath(p: unknown): p is string {
  return typeof p === "string" && p.length > 0 &&
    !p.startsWith("/") && !p.startsWith("~") && !p.startsWith("-") &&
    !p.includes("://") && !p.includes(" ") && !p.includes("(") &&
    !p.includes("<") && !p.includes("*");
}

function isGitIgnored(baseDir: string, relPath: string): boolean {
  try {
    const proc = Bun.spawnSync(["git", "-C", baseDir, "check-ignore", "-q", "--no-index", relPath], {
      stdout: "ignore",
      stderr: "ignore",
    });
    return proc.exitCode === 0;
  } catch {
    return false;
  }
}

function checkUnquotedDates(raw: string, errors: string[]) {
  const lines = raw.split(/\r?\n/);
  for (let idx = 0; idx < lines.length; idx++) {
    const trimmed = lines[idx].trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const lineNo = idx + 1;

    // Key-value line: e.g. `updated: 2026-12-26` (skip inline comments).
    const kv = trimmed.match(/^(?:-\s+)?([A-Za-z0-9_.-]+):\s+([^'"\[{][^#]*?)\s*(?:#.*)?$/);
    if (kv && ISO_DATE_RE.test(kv[2].trim())) {
      errors.push(`line ${lineNo} (${kv[1]}): unquoted date (${kv[2].trim()}); quote it`);
      continue;
    }

    // Sequence item line: e.g. `- 2026-12-26`.
    const seq = trimmed.match(/^-\s+([^'"\[{][^#]*?)\s*(?:#.*)?$/);
    if (seq && ISO_DATE_RE.test(seq[1].trim())) {
      errors.push(`line ${lineNo}: unquoted date (${seq[1].trim()}); quote it`);
    }
  }
}

export function validateAgentsYaml(filePath: string, baseDir: string): ValidationResult {
  const errors: string[] = [];
  let raw: string;
  try {
    raw = readFileSync(filePath, "utf8");
  } catch (err) {
    return {
      ok: false,
      errors: [`cannot load ${filePath}: ${err instanceof Error ? err.message : String(err)}`],
      summary: "",
    };
  }

  let doc: unknown;
  try {
    doc = Bun.YAML.parse(raw);
  } catch (err) {
    return {
      ok: false,
      errors: [`cannot load ${filePath}: ${err instanceof Error ? err.message : String(err)}`],
      summary: "",
    };
  }

  if (!isRecord(doc)) {
    return { ok: false, errors: ["top level must be a mapping"], summary: "" };
  }

  // 1. Top-level keys.
  for (const key of Object.keys(doc).sort()) {
    if (!TOP_KEYS.has(key) && !key.startsWith("x-")) {
      errors.push(`unknown top-level key '${key}' (indentation slip? use an x- prefix for custom sections)`);
    }
  }
  for (const key of REQUIRED_KEYS) {
    if (!(key in doc)) {
      errors.push(`missing top-level key '${key}'`);
    }
  }

  // 2. Implicit-type traps (unquoted dates/versions/octals).
  checkUnquotedDates(raw, errors);

  const walkTypes = (node: unknown, where: string) => {
    if (Array.isArray(node)) {
      for (let i = 0; i < node.length; i++) {
        const item = node[i];
        if (item instanceof Date) {
          errors.push(`${where}[${i}]: parsed as date (${item.toISOString()}); quote it`);
        }
        walkTypes(item, `${where}[${i}]`);
      }
      return;
    }
    if (!isRecord(node)) return;
    for (const [k, v] of Object.entries(node)) {
      const here = where ? `${where}.${k}` : k;
      if (v instanceof Date) {
        errors.push(`${here}: parsed as date (${v.toISOString()}); quote it`);
      } else if (STRING_KEYS.has(k) && v !== null && v !== undefined && typeof v !== "string") {
        errors.push(`${here}: expected string, got ${typeof v} (${JSON.stringify(v)}); quote it`);
      }
      walkTypes(v, here);
    }
  };
  walkTypes(doc, "");

  // 3. Graph integrity.
  const rawNodes = Array.isArray(doc.nodes) ? doc.nodes : [];
  const nodes = rawNodes.filter(isRecord);
  const idCounts = new Map<string, number>();
  for (const node of nodes) {
    const id = node.id;
    if (typeof id !== "string" || !id) {
      errors.push(`node without id: ${JSON.stringify(node.label ?? node)}`);
      continue;
    }
    idCounts.set(id, (idCounts.get(id) ?? 0) + 1);
  }
  for (const [id, count] of [...idCounts.entries()].sort((a, b) => a[0].localeCompare(b[0]))) {
    if (count > 1) errors.push(`duplicate node id '${id}'`);
  }
  const rawEdges = Array.isArray(doc.edges) ? doc.edges : [];
  for (let i = 0; i < rawEdges.length; i++) {
    const edge = rawEdges[i];
    if (!isRecord(edge)) {
      errors.push(`edges[${i}]: expected mapping`);
      continue;
    }
    for (const side of ["from", "to"] as const) {
      const target = edge[side];
      if (typeof target !== "string" || !idCounts.has(target)) {
        errors.push(`edges[${i}].${side}: unknown node '${String(target)}'`);
      }
    }
  }

  // 4. Ports must be integers.
  for (const node of nodes) {
    if ("port" in node && !Number.isInteger(node.port)) {
      errors.push(`node '${String(node.id)}': port must be int`);
    }
  }
  const rawPorts = Array.isArray(doc.ports) ? doc.ports : [];
  for (let i = 0; i < rawPorts.length; i++) {
    const port = rawPorts[i];
    if (isRecord(port) && !Number.isInteger(port.port)) {
      errors.push(`ports[${i}]: port must be int`);
    }
  }

  // 5. Repo-relative paths must exist.
  const checkPath = (p: unknown, where: string) => {
    if (isRepoPath(p) && !existsSync(join(baseDir, p)) && !isGitIgnored(baseDir, p)) {
      errors.push(`${where}: path not found '${p}'`);
    }
  };

  const walkPaths = (node: unknown, where: string, inNode: boolean) => {
    if (Array.isArray(node)) {
      for (let i = 0; i < node.length; i++) {
        walkPaths(node[i], `${where}[${i}]`, inNode);
      }
      return;
    }
    if (!isRecord(node)) return;
    for (const [k, v] of Object.entries(node)) {
      const here = `${where}.${k}`;
      if (inNode && PATH_KEYS.has(k)) {
        const items = Array.isArray(v) ? v : [v];
        for (const item of items) checkPath(item, here);
      } else {
        walkPaths(v, here, inNode);
      }
    }
  };

  for (const node of nodes) {
    walkPaths(node, `node '${String(node.id)}'`, true);
  }
  walkPaths(doc.meta ?? {}, "meta", true);
  const secretFiles = Array.isArray(doc.secret_files) ? doc.secret_files : [];
  for (const sf of secretFiles) {
    if (isRecord(sf) && (sf.host ?? "local") === "local") {
      checkPath(sf.path, "secret_files");
    }
  }
  for (const key of ["policies", "known_issues"] as const) {
    const items = Array.isArray(doc[key]) ? doc[key] : [];
    for (const item of items) {
      if (!isRecord(item)) continue;
      checkPath(item.source, `${key} '${String(item.id)}'.source`);
      if (Array.isArray(item.files)) {
        for (const f of item.files) checkPath(f, `${key} '${String(item.id)}'.files`);
      }
    }
  }
  const docs = Array.isArray(doc.docs) ? doc.docs : [];
  for (const item of docs) {
    checkPath(isRecord(item) ? item.path : item, "docs");
  }

  // 6. Commands referencing repo files must exist.
  let topEntries = new Set<string>();
  try {
    topEntries = new Set(readdirSync(baseDir));
  } catch {
    // Missing base dir is already handled above.
  }

  const walkCmds = (node: unknown, where: string) => {
    if (Array.isArray(node)) {
      for (let i = 0; i < node.length; i++) walkCmds(node[i], `${where}[${i}]`);
      return;
    }
    if (isRecord(node)) {
      for (const [k, v] of Object.entries(node)) walkCmds(v, `${where}.${k}`);
      return;
    }
    if (typeof node !== "string") return;
    const words = node.trim().split(/\s+/);
    if (!words.length || !words[0]) return;
    let tok = words[0];
    if ((words[0] === "bun" || words[0] === "go") && (words[1] === "run" || words[1] === "test") && words.length > 2) {
      tok = words[2];
    } else if (["bun", "python3", "python", "node", "sh", "bash", "uv"].includes(words[0]) && words.length > 1) {
      tok = words[1];
    }
    if (tok.startsWith("./")) tok = tok.slice(2);
    if (tok.includes("/") && topEntries.has(tok.split("/")[0])) {
      checkPath(tok, `commands${where}`);
    }
  };
  walkCmds(doc.commands ?? {}, "");

  const summary = `[OK] ${filePath}: ${idCounts.size} nodes, ${rawEdges.length} edges, ${rawPorts.length} ports, ${Array.isArray(doc.policies) ? doc.policies.length : 0} policies`;
  return { ok: errors.length === 0, errors, summary };
}

if (import.meta.main) {
  const baseDir = resolve(import.meta.dir, "../..");
  const filePath = Bun.argv[2] ? resolve(Bun.argv[2]) : join(baseDir, "AGENTS.yaml");
  const result = validateAgentsYaml(filePath, baseDir);
  if (!result.ok) {
    for (const err of result.errors) console.error(`[FAIL] ${err}`);
    console.error(`${result.errors.length} problem(s) in ${filePath}`);
    process.exitCode = 1;
  } else {
    console.log(result.summary);
  }
}
