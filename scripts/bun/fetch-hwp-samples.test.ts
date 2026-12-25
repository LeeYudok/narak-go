import { describe, expect, spyOn, test } from "bun:test";
import { mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import {
  type Deps,
  defaultDeps,
  exists,
  extractHwpLinks,
  isDirectFile,
  parseArgs,
  run,
  safeFilename,
} from "./fetch-hwp-samples.ts";

const defaultOut = join(homedir(), ".cache", "narak-samples");

describe("parseArgs", () => {
  const cases: {
    name: string;
    argv: string[];
    want: { outDir?: string; maxFiles?: number; delayMs?: number; urls?: string[] };
  }[] = [
    { name: "defaults", argv: [], want: { outDir: defaultOut, maxFiles: 5, delayMs: 2000, urls: [] } },
    { name: "out with tilde path", argv: ["--out", "~/x/y"], want: { outDir: `${homedir()}/x/y` } },
    { name: "bare tilde", argv: ["--out", "~"], want: { outDir: homedir() } },
    { name: "tilde-user is not expanded", argv: ["--out", "~bob/x"], want: { outDir: "~bob/x" } },
    { name: "plain out", argv: ["--out", "/tmp/s"], want: { outDir: "/tmp/s" } },
    { name: "max", argv: ["--max", "3"], want: { maxFiles: 3 } },
    { name: "max zero falls back to default", argv: ["--max", "0"], want: { maxFiles: 5 } },
    { name: "max negative clamps to 1", argv: ["--max", "-2"], want: { maxFiles: 1 } },
    { name: "max not a number", argv: ["--max", "abc"], want: { maxFiles: 5 } },
    { name: "delay", argv: ["--delay", "3000"], want: { delayMs: 3000 } },
    { name: "delay clamps to 500ms", argv: ["--delay", "100"], want: { delayMs: 500 } },
    { name: "delay not a number", argv: ["--delay", "x"], want: { delayMs: 2000 } },
    {
      name: "urls collected in order",
      argv: ["https://a.go.kr/list", "ftp://b/x.hwp", "notaurl", "http://c.kr/f.hwp"],
      want: { urls: ["https://a.go.kr/list", "http://c.kr/f.hwp"] },
    },
    { name: "flag without value is ignored", argv: ["--max"], want: { maxFiles: 5, urls: [] } },
    {
      name: "flag value is consumed even if it looks like a url",
      argv: ["--out", "https://x.kr/", "https://y.kr/"],
      want: { outDir: "https://x.kr/", urls: ["https://y.kr/"] },
    },
  ];
  for (const c of cases) {
    test(c.name, () => {
      const got = parseArgs(c.argv);
      expect(got).toMatchObject(c.want);
    });
  }
});

describe("extractHwpLinks", () => {
  const base = "https://www.example.go.kr/board/list?page=1";

  test("resolves, filters and de-duplicates links", () => {
    const html = `
      <a href="/files/a.hwp">a</a>
      <a href='b.HWPX'>b</a>
      <a HREF = "https://cdn.example.kr/c.hml?dl=1">c</a>
      <a href="/files/a.hwp">dup</a>
      <a href="/files/d.pdf">pdf</a>
      <a href="/files/e.hwp.zip">zip</a>
      <img src="/files/f.hwp">
    `;
    expect(extractHwpLinks(html, base)).toEqual([
      "https://www.example.go.kr/files/a.hwp",
      "https://www.example.go.kr/board/b.HWPX",
      "https://cdn.example.kr/c.hml?dl=1",
    ]);
  });

  test("no links", () => {
    expect(extractHwpLinks("<p>nothing here</p>", base)).toEqual([]);
  });

  test("malformed urls are skipped", () => {
    const html = `<a href="http://[bad/x.hwp">bad</a><a href="/ok.hwp">ok</a>`;
    expect(extractHwpLinks(html, base)).toEqual(["https://www.example.go.kr/ok.hwp"]);
  });
});

describe("safeFilename", () => {
  const cases: [string, string, number, string][] = [
    ["plain name", "https://x.kr/a/report.hwp", 1, "report.hwp"],
    ["query string dropped", "https://x.kr/a.hwpx?id=7", 1, "a.hwpx"],
    ["upper-case extension kept", "https://x.kr/A.HWP", 1, "A.HWP"],
    ["percent-encoded Korean kept", "https://x.kr/%EB%B3%B4%EA%B3%A0%EC%84%9C.hml", 1, "보고서.hml"],
    ["unsafe characters replaced", "https://x.kr/my%20file(1).hwp", 1, "my_file_1_.hwp"],
    ["encoded path separators neutralised", "https://x.kr/..%2F..%2Fevil.hwp", 1, ".._.._evil.hwp"],
    ["no document extension", "https://x.kr/download?id=1", 3, "sample-3.hwp"],
    ["bad percent escape", "https://x.kr/%E0%A4%A.hwp", 4, "sample-4.hwp"],
    ["not a url", "not a url", 2, "sample-2.hwp"],
  ];
  for (const [name, url, idx, want] of cases) {
    test(name, () => {
      expect(safeFilename(url, idx)).toBe(want);
    });
  }
});

describe("isDirectFile", () => {
  const cases: [string, string, boolean][] = [
    ["https://x.kr/a.hwp", "text/html", true],
    ["https://x.kr/a.HWPX?x=1", "text/html", true],
    ["https://x.kr/a.hml", "", true],
    ["https://x.kr/list", "text/html; charset=utf-8", false],
    ["https://x.kr/list", "application/octet-stream", true],
    ["https://x.kr/list", "", true],
    ["https://x.kr/a.hwp.html", "text/html", false],
  ];
  for (const [url, ct, want] of cases) {
    test(`${url} [${ct}]`, () => {
      expect(isDirectFile(url, ct)).toBe(want);
    });
  }
});

describe("CLI", () => {
  test("without urls prints usage and exits 2", () => {
    const script = join(import.meta.dir, "fetch-hwp-samples.ts");
    const proc = Bun.spawnSync([process.execPath, "run", script]);
    expect(proc.exitCode).toBe(2);
    expect(proc.stderr.toString()).toContain("Usage: bun run ./scripts/bun/fetch-hwp-samples.ts");
  });
});

describe("exists", () => {
  test("file, directory and missing path", async () => {
    const dir = await mkdtemp(join(tmpdir(), "fetch-hwp-"));
    try {
      const f = join(dir, "a.hwp");
      await writeFile(f, "x");
      expect(await exists(f)).toBe(true);
      expect(await exists(dir)).toBe(true);
      expect(await exists(join(dir, "missing.hwp"))).toBe(false);
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });
});

// fakeSite serves a fixed set of URLs; anything else is a 404. It records
// every request and sleep so a run can be checked without network or delay.
function fakeSite(pages: Record<string, { body: string | Uint8Array; type?: string; status?: number }>) {
  const requests: string[] = [];
  const sleeps: number[] = [];
  const logs: string[] = [];
  const errors: string[] = [];
  const deps: Deps = {
    fetch: async (url, init) => {
      requests.push(url);
      expect(init.headers["User-Agent"]).toContain("narak-go-sample-fetcher");
      const p = pages[url];
      if (!p) return new Response("not found", { status: 404 });
      return new Response(p.body, {
        status: p.status ?? 200,
        headers: { "content-type": p.type ?? "application/octet-stream" },
      });
    },
    sleep: async (ms) => {
      sleeps.push(ms);
    },
    log: (m) => logs.push(m),
    error: (m) => errors.push(m),
  };
  return { deps, requests, sleeps, logs, errors };
}

describe("run", () => {
  let dir = "";
  const withDir = async (fn: () => Promise<void>) => {
    dir = await mkdtemp(join(tmpdir(), "fetch-hwp-run-"));
    try {
      await fn();
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  };

  test("scans an HTML page and saves its document links", () =>
    withDir(async () => {
      const site = fakeSite({
        "https://ex.go.kr/list": {
          type: "text/html; charset=utf-8",
          body: '<a href="/f/a.hwp">a</a><a href="b.hwpx">b</a><a href="/x.pdf">x</a>',
        },
        "https://ex.go.kr/f/a.hwp": { body: new Uint8Array([1, 2, 3]) },
        "https://ex.go.kr/b.hwpx": { body: "PK" },
      });
      const n = await run({ outDir: dir, maxFiles: 5, delayMs: 700, urls: ["https://ex.go.kr/list"] }, site.deps);
      expect(n).toBe(2);
      expect((await readdir(dir)).sort()).toEqual(["a.hwp", "b.hwpx"]);
      expect([...(await readFile(join(dir, "a.hwp")))]).toEqual([1, 2, 3]);
      expect(site.requests).toEqual(["https://ex.go.kr/list", "https://ex.go.kr/f/a.hwp", "https://ex.go.kr/b.hwpx"]);
      // one delay before each download and one after the page
      expect(site.sleeps).toEqual([700, 700, 700]);
      expect(site.logs.at(-1)).toBe(`done: 2 file(s) ready in ${dir}`);
    }));

  test("downloads a direct document URL without scanning it", () =>
    withDir(async () => {
      const site = fakeSite({ "https://ex.go.kr/doc.hwp": { body: "HWP", type: "text/html" } });
      const n = await run({ outDir: dir, maxFiles: 5, delayMs: 500, urls: ["https://ex.go.kr/doc.hwp"] }, site.deps);
      expect(n).toBe(1);
      expect(await readFile(join(dir, "doc.hwp"), "utf8")).toBe("HWP");
      expect(site.logs).toContain("  found 1 candidate link(s)");
    }));

  test("a non-HTML page is saved as a file", () =>
    withDir(async () => {
      const site = fakeSite({ "https://ex.go.kr/download?id=7": { body: "BIN", type: "application/x-hwp" } });
      const n = await run({ outDir: dir, maxFiles: 5, delayMs: 500, urls: ["https://ex.go.kr/download?id=7"] }, site.deps);
      expect(n).toBe(1);
      expect(await readdir(dir)).toEqual(["sample-1.hwp"]);
    }));

  test("stops at maxFiles across pages", () =>
    withDir(async () => {
      const site = fakeSite({
        "https://ex.go.kr/p1": { type: "text/html", body: '<a href="1.hwp"></a><a href="2.hwp"></a><a href="3.hwp"></a>' },
        "https://ex.go.kr/1.hwp": { body: "1" },
        "https://ex.go.kr/2.hwp": { body: "2" },
        "https://ex.go.kr/3.hwp": { body: "3" },
      });
      const n = await run(
        { outDir: dir, maxFiles: 2, delayMs: 500, urls: ["https://ex.go.kr/p1", "https://ex.go.kr/p2"] },
        site.deps,
      );
      expect(n).toBe(2);
      expect((await readdir(dir)).sort()).toEqual(["1.hwp", "2.hwp"]);
      expect(site.requests).not.toContain("https://ex.go.kr/p2");
      expect(site.requests).not.toContain("https://ex.go.kr/3.hwp");
    }));

  test("existing files are counted and not fetched again", () =>
    withDir(async () => {
      await writeFile(join(dir, "a.hwp"), "old");
      const site = fakeSite({
        "https://ex.go.kr/p": { type: "text/html", body: '<a href="a.hwp"></a>' },
        "https://ex.go.kr/a.hwp": { body: "new" },
      });
      const n = await run({ outDir: dir, maxFiles: 5, delayMs: 500, urls: ["https://ex.go.kr/p"] }, site.deps);
      expect(n).toBe(1);
      expect(await readFile(join(dir, "a.hwp"), "utf8")).toBe("old");
      expect(site.requests).toEqual(["https://ex.go.kr/p"]);
      expect(site.logs).toContain(`  [skip-exists] ${join(dir, "a.hwp")}`);
    }));

  test("failed page and failed file are reported and skipped", () =>
    withDir(async () => {
      const site = fakeSite({
        "https://ex.go.kr/bad": { body: "x", status: 503, type: "text/html" },
        "https://ex.go.kr/ok": { type: "text/html", body: '<a href="gone.hwp"></a><a href="here.hwp"></a>' },
        "https://ex.go.kr/here.hwp": { body: "ok" },
      });
      const n = await run(
        { outDir: dir, maxFiles: 5, delayMs: 500, urls: ["https://ex.go.kr/bad", "https://ex.go.kr/ok"] },
        site.deps,
      );
      expect(n).toBe(1);
      expect(await readdir(dir)).toEqual(["here.hwp"]);
      expect(site.errors).toEqual(["  skip page (HTTP 503)", "    failed (HTTP 404)"]);
    }));

  test("creates a missing output directory", () =>
    withDir(async () => {
      const out = join(dir, "nested", "out");
      const site = fakeSite({ "https://ex.go.kr/a.hwp": { body: "A" } });
      expect(await run({ outDir: out, maxFiles: 1, delayMs: 500, urls: ["https://ex.go.kr/a.hwp"] }, site.deps)).toBe(1);
      expect(await readdir(out)).toEqual(["a.hwp"]);
    }));
});

describe("defaultDeps", () => {
  test("log and error go to the console", () => {
    const log = spyOn(console, "log").mockImplementation(() => {});
    const err = spyOn(console, "error").mockImplementation(() => {});
    try {
      defaultDeps.log("hello");
      defaultDeps.error("oops");
      expect(log).toHaveBeenCalledWith("hello");
      expect(err).toHaveBeenCalledWith("oops");
    } finally {
      log.mockRestore();
      err.mockRestore();
    }
  });

  test("sleep waits at least the given time", async () => {
    const t0 = performance.now();
    await defaultDeps.sleep(30);
    expect(performance.now() - t0).toBeGreaterThanOrEqual(25);
  });

  test("fetch uses the global fetch with the given headers", async () => {
    const orig = globalThis.fetch;
    const seen: [string, RequestInit | undefined][] = [];
    globalThis.fetch = (async (url: string, init?: RequestInit) => {
      seen.push([url, init]);
      return new Response("ok");
    }) as typeof fetch;
    try {
      const res = await defaultDeps.fetch("https://ex.go.kr/a.hwp", { headers: { "User-Agent": "ua" } });
      expect(await res.text()).toBe("ok");
      expect(seen).toEqual([["https://ex.go.kr/a.hwp", { headers: { "User-Agent": "ua" } }]]);
    } finally {
      globalThis.fetch = orig;
    }
  });
});

describe("CLI end to end", () => {
  test("downloads from a local server and reports the count", async () => {
    const server = Bun.serve({
      port: 0,
      hostname: "127.0.0.1",
      fetch(req) {
        const path = new URL(req.url).pathname;
        if (path === "/list") {
          return new Response('<a href="/files/one.hwp">1</a>', { headers: { "content-type": "text/html" } });
        }
        if (path === "/files/one.hwp") return new Response("HWPDATA");
        return new Response("no", { status: 404 });
      },
    });
    const dir = await mkdtemp(join(tmpdir(), "fetch-hwp-cli-"));
    try {
      const url = `http://127.0.0.1:${server.port}/list`;
      // spawn, not spawnSync: the server runs on this process's event loop.
      const proc = Bun.spawn({
        cmd: [process.execPath, join(import.meta.dir, "fetch-hwp-samples.ts"), "--out", dir, "--delay", "500", url],
        stdout: "pipe",
        stderr: "pipe",
      });
      const [code, out] = await Promise.all([proc.exited, new Response(proc.stdout).text()]);
      expect(code).toBe(0);
      expect(out).toContain(`done: 1 file(s) ready in ${dir}`);
      expect(await readFile(join(dir, "one.hwp"), "utf8")).toBe("HWPDATA");
    } finally {
      server.stop(true);
      await rm(dir, { recursive: true, force: true });
    }
  }, 15000);

  test("a network error ends the run with exit 1", async () => {
    const server = Bun.serve({ port: 0, hostname: "127.0.0.1", fetch: () => new Response("") });
    const port = server.port;
    server.stop(true); // nothing listens on port now
    const dir = await mkdtemp(join(tmpdir(), "fetch-hwp-cli-"));
    try {
      const proc = Bun.spawn({
        cmd: [process.execPath, join(import.meta.dir, "fetch-hwp-samples.ts"), "--out", dir, `http://127.0.0.1:${port}/list`],
        stdout: "pipe",
        stderr: "pipe",
      });
      const [code, err] = await Promise.all([proc.exited, new Response(proc.stderr).text()]);
      expect(code).toBe(1);
      expect(err).toContain("error:");
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  }, 15000);
});
