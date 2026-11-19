import { describe, expect, test } from "bun:test";
import { moveCursor, toggleAll, toggleAt, type ListState } from "../src/lib/prompt.ts";
import { parseHarnessList } from "../src/lib/tenant.ts";
import { parseSections } from "../src/lib/sections.ts";

const start = (): ListState => ({ cursor: 0, selected: new Set() });

describe("list prompt state", () => {
  test("cursor wraps both directions", () => {
    expect(moveCursor(start(), -1, 4).cursor).toBe(3);
    expect(moveCursor({ ...start(), cursor: 3 }, 1, 4).cursor).toBe(0);
  });

  test("space toggles the item under the cursor", () => {
    const on = toggleAt(start(), 2);
    expect([...on.selected]).toEqual([2]);
    expect([...toggleAt(on, 2).selected]).toEqual([]);
  });

  test("a selects all, then clears all", () => {
    const all = toggleAll(toggleAt(start(), 1), 3);
    expect([...all.selected].sort()).toEqual([0, 1, 2]);
    expect(toggleAll(all, 3).selected.size).toBe(0);
  });

  test("moving clears a validation error", () => {
    expect(moveCursor({ ...start(), error: "pick one" }, 1, 2).error).toBeUndefined();
  });
});

describe("parseHarnessList", () => {
  test("inline, block, and legacy forms", () => {
    expect(parseHarnessList("harnesses: [cursor, claude]\n")).toEqual(["cursor", "claude"]);
    expect(parseHarnessList("harnesses:\n  - codex\n  - t3\n")).toEqual(["codex", "t3"]);
    expect(parseHarnessList("harness: claude\n")).toEqual(["claude"]);
    expect(parseHarnessList("harnesses: [cursor, vim]\n")).toEqual(["cursor"]);
  });
});

describe("parseSections", () => {
  test("reads two-level yaml and flags structure it can't round-trip", () => {
    const ok = parseSections('# c\nlinear:\n  team_id: "t-1"\n  api_key: lin\n');
    expect(ok.sections.linear).toEqual({ team_id: "t-1", api_key: "lin" });
    expect(ok.understood).toBe(true);
    expect(parseSections("linear:\n  nested:\n    deep: 1\n").understood).toBe(false);
  });
});
