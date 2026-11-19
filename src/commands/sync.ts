import { spawnSync } from "node:child_process";
import { writeSync } from "node:fs";
import { applyLinearConfig, checkSdlc, sdlcEnabled } from "../lib/sdlc.ts";
import { HtsError, usageError } from "../lib/errors.ts";
import { findGitRoot } from "../lib/git.ts";
import { loadManifest } from "../lib/manifest.ts";
import { out } from "../lib/color.ts";
import type { CommandResult, GlobalFlags } from "../lib/types.ts";

const PASSTHROUGH = new Set(["--pull", "--push", "--dry-run"]);

export async function cmdSync(flags: GlobalFlags, args: string[]): Promise<CommandResult> {
  for (const a of args) {
    if (!PASSTHROUGH.has(a)) throw usageError(`unknown sync option '${a}'`, "usage: hts sync [--pull | --push] [--dry-run]");
  }
  const root = findGitRoot(flags.cwd) || flags.cwd;
  if (!sdlcEnabled(loadManifest(root))) {
    throw usageError("lifecycle is not enabled in this repo", "run `hts enable lifecycle` (beads + Linear)");
  }
  const problems = checkSdlc(root).filter((c) => c.level === "fail");
  if (problems.length) {
    throw new HtsError(problems.map((p) => p.detail).join("; "), { hint: problems[0]!.hint });
  }

  const applied = applyLinearConfig(root);
  const bdArgs = ["linear", "sync", ...args];
  // Synchronous write so the line lands before bd’s inherited output, even when piped.
  if (!flags.json) writeSync(1, `${out.cyan("→")} bd ${bdArgs.join(" ")}\n`);
  const res = spawnSync("bd", bdArgs, {
    cwd: root,
    encoding: "utf8",
    stdio: flags.json ? "pipe" : "inherit",
    env: { ...process.env, BD_NON_INTERACTIVE: "1" },
  });
  if (res.status !== 0) {
    const detail = flags.json ? (res.stderr || res.stdout || "").trim().split("\n")[0] : "see bd output above";
    throw new HtsError(`Linear sync failed (${detail})`, { hint: "debug with `bd linear status`" });
  }
  return {
    ok: true,
    command: "sync",
    message: `${out.green("✓")} ${args.includes("--dry-run") ? "Previewed" : "Synced"} beads ↔ ${out.bold("Linear")}`,
    data: { root, applied, args, ...(flags.json ? { output: res.stdout } : {}) },
  };
}
