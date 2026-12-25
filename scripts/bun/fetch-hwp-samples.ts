#!/usr/bin/env bun
/**
 * fetch-hwp-samples.ts
 *
 * 지정한 공개 페이지(들)에서 .hwp / .hwpx / .hml 링크를 가볍게 탐색해
 * 요청 간 딜레이(기본 2000ms)와 최대 파일 수 제한을 지키며 샘플 문서를 내려받는다.
 *
 * 사용 예:
 *   bun run ./scripts/bun/fetch-hwp-samples.ts \
 *     --out ~/.cache/narak-samples \
 *     --max 5 \
 *     --delay 2000 \
 *     https://example.go.kr/board/list
 */

import { mkdir, stat, writeFile } from "node:fs/promises";
import { basename, join } from "node:path";
import { homedir } from "node:os";

export interface Options {
  outDir: string;
  maxFiles: number;
  delayMs: number;
  urls: string[];
}

export function parseArgs(argv: string[]): Options {
  const opts: Options = {
    outDir: join(homedir(), ".cache", "narak-samples"),
    maxFiles: 5,
    delayMs: 2000,
    urls: [],
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--out" && argv[i + 1]) {
      opts.outDir = argv[++i].replace(/^~(?=\/|$)/, homedir());
    } else if (a === "--max" && argv[i + 1]) {
      opts.maxFiles = Math.max(1, Number(argv[++i]) || 5);
    } else if (a === "--delay" && argv[i + 1]) {
      opts.delayMs = Math.max(500, Number(argv[++i]) || 2000);
    } else if (a.startsWith("http://") || a.startsWith("https://")) {
      opts.urls.push(a);
    }
  }
  return opts;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

export async function exists(p: string): Promise<boolean> {
  try {
    await stat(p);
    return true;
  } catch {
    return false;
  }
}

export function extractHwpLinks(html: string, baseUrl: string): string[] {
  const found = new Set<string>();
  const re = /href\s*=\s*["']([^"']+\.(?:hwp|hwpx|hml)(?:\?[^"']*)?)["']/gi;
  let m: RegExpExecArray | null;
  while ((m = re.exec(html)) !== null) {
    try {
      const abs = new URL(m[1], baseUrl).toString();
      found.add(abs);
    } catch {
      // ignore malformed URLs
    }
  }
  return [...found];
}

export function safeFilename(urlStr: string, idx: number): string {
  try {
    const u = new URL(urlStr);
    const raw = decodeURIComponent(basename(u.pathname));
    const cleaned = raw.replace(/[^a-zA-Z0-9가-힣._-]/g, "_");
    if (cleaned && /\.(hwp|hwpx|hml)$/i.test(cleaned)) {
      return cleaned;
    }
  } catch {
    // fallback below
  }
  return `sample-${idx}.hwp`;
}

/**
 * A page URL is downloaded as-is (instead of scanned for links) when it
 * already points at a document or the server did not answer with HTML.
 */
export function isDirectFile(pageUrl: string, contentType: string): boolean {
  return /\.(hwp|hwpx|hml)(\?|$)/i.test(pageUrl) || !contentType.includes("html");
}

/** Side effects of a run, injectable so tests need no network or delay. */
export interface Deps {
  fetch: (url: string, init: { headers: Record<string, string> }) => Promise<Response>;
  sleep: (ms: number) => Promise<unknown>;
  log: (msg: string) => void;
  error: (msg: string) => void;
}

export const defaultDeps: Deps = {
  fetch: (url, init) => fetch(url, init),
  sleep,
  log: (msg) => console.log(msg),
  error: (msg) => console.error(msg),
};

/**
 * Downloads up to opts.maxFiles documents from opts.urls into opts.outDir and
 * returns how many are ready there (downloaded now or already present).
 */
export async function run(opts: Options, deps: Deps = defaultDeps): Promise<number> {
  await mkdir(opts.outDir, { recursive: true });
  const headers = {
    "User-Agent": "narak-go-sample-fetcher/1.0 (polite; delayed)",
  };

  let downloaded = 0;
  for (const pageUrl of opts.urls) {
    if (downloaded >= opts.maxFiles) break;
    deps.log(`[page] ${pageUrl}`);
    const res = await deps.fetch(pageUrl, { headers });
    if (!res.ok) {
      deps.error(`  skip page (HTTP ${res.status})`);
      await deps.sleep(opts.delayMs);
      continue;
    }

    const ct = res.headers.get("content-type") ?? "";
    const links = isDirectFile(pageUrl, ct)
      ? [pageUrl]
      : extractHwpLinks(await res.text(), pageUrl);

    deps.log(`  found ${links.length} candidate link(s)`);
    for (const fileUrl of links) {
      if (downloaded >= opts.maxFiles) break;
      const fname = safeFilename(fileUrl, downloaded + 1);
      const dest = join(opts.outDir, fname);
      if (await exists(dest)) {
        deps.log(`  [skip-exists] ${dest}`);
        downloaded++;
        continue;
      }

      await deps.sleep(opts.delayMs);
      deps.log(`  [get] ${fileUrl}`);
      const fres = await deps.fetch(fileUrl, { headers });
      if (!fres.ok) {
        deps.error(`    failed (HTTP ${fres.status})`);
        continue;
      }
      const buf = new Uint8Array(await fres.arrayBuffer());
      await writeFile(dest, buf);
      deps.log(`    saved ${dest} (${buf.byteLength} bytes)`);
      downloaded++;
    }
    await deps.sleep(opts.delayMs);
  }

  deps.log(`done: ${downloaded} file(s) ready in ${opts.outDir}`);
  return downloaded;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.urls.length === 0) {
    console.error(
      "Usage: bun run ./scripts/bun/fetch-hwp-samples.ts [--out DIR] [--max N] [--delay MS] <url...>"
    );
    process.exit(2);
  }
  await run(opts);
}

if (import.meta.main) {
  main().catch((err) => {
    console.error("error:", err);
    process.exit(1);
  });
}
