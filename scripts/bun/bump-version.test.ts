import { expect, test } from "bun:test";
import { bumpChangelog } from "./bump-version";

const changelog = "# 변경 이력\n\n## [Unreleased]\n\n- 새 기능\n\n## [1.2.3]\n\n- 이전 기능\n";

test.each([["patch", "1.2.4"], ["minor", "1.3.0"], ["major", "2.0.0"]])(
  "%s bumps the version and moves the pending notes",
  (kind, version) => {
    const bumped = bumpChangelog(changelog, kind, "2026-12-08");
    expect(bumped).toEqual({
      version,
      content: changelog.replace("- 새 기능", `## [${version}] - 2026-12-08\n\n- 새 기능`),
    });
    expect(() => bumpChangelog(bumped.content, "patch", "2026-12-08")).toThrow("release notes");
  },
);
