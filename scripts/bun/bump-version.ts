import { open, readFile, rename, rm, writeFile } from "node:fs/promises";
import { resolve } from "node:path";

export function bumpChangelog(changelog: string, kind: string, date: string) {
  const parts = ["major", "minor", "patch"];
  const part = parts.indexOf(kind);
  if (part < 0) throw new Error("usage: bun run ./scripts/bun/bump-version.ts major|minor|patch");

  const heading = /^## \[Unreleased\]\r?\n/m.exec(changelog);
  const release = /^## \[(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)\](?: - \d{4}-\d{2}-\d{2})?\r?$/m.exec(changelog);
  if (!heading || !release || heading.index >= release.index) {
    throw new Error("CHANGELOG.md must start with an Unreleased section followed by a numbered release");
  }
  const start = heading.index + heading[0].length;
  const notes = changelog.slice(start, release.index).trim();
  if (!notes) throw new Error("Add release notes to Unreleased before bumping the version");

  const version = release.slice(1).map((value, index) => {
    if (index < part) return value;
    return index === part ? String(BigInt(value) + 1n) : "0";
  }).join(".");
  const newline = heading[0].endsWith("\r\n") ? "\r\n" : "\n";
  const content = changelog.slice(0, start) + newline
    + [`## [${version}] - ${date}`, "", notes, "", ""].join(newline)
    + changelog.slice(release.index);
  return { version, content };
}

async function main() {
  const [kind, ...extra] = Bun.argv.slice(2);
  if (!kind || extra.length || !["major", "minor", "patch"].includes(kind)) {
    throw new Error("usage: bun run ./scripts/bun/bump-version.ts major|minor|patch");
  }
  const path = resolve(import.meta.dir, "../../CHANGELOG.md");
  const lockPath = path + ".lock";
  const lock = await open(lockPath, "wx");
  const temporary = path + "." + crypto.randomUUID() + ".tmp";
  try {
    const old = await readFile(path, "utf8");
    const next = bumpChangelog(old, kind, new Date().toISOString().slice(0, 10));
    await writeFile(temporary, next.content, { flag: "wx" });
    await rename(temporary, path);
    console.log(`nk ${next.version}`);
  } finally {
    await lock.close();
    await rm(lockPath);
    await rm(temporary, { force: true });
  }
}

if (import.meta.main) {
  try {
    await main();
  } catch (error) {
    console.error(error instanceof Error ? error.message : error);
    process.exitCode = 1;
  }
}
