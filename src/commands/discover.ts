import { findGitRoot } from "../lib/git.ts";
import { seedKnowledge } from "../lib/kb.ts";
import type { CommandResult, GlobalFlags } from "../lib/types.ts";

/**
 * Re-runnable detect step (also runs inside `hts enable knowledge` / init).
 * Finds Existing docs and seeds `knowledge/` with links. Not an interview.
 */
export async function cmdDiscover(flags: GlobalFlags, _args: string[]): Promise<CommandResult> {
  const root = findGitRoot(flags.cwd) || flags.cwd;
  const seeded = seedKnowledge(root);
  const message = [
    "Detected Existing docs and seeded Knowledge (idempotent).",
    "",
    `Config: ${seeded.configPath}`,
    `Index:  ${seeded.indexPath}`,
    seeded.existing.length ? `Linked: ${seeded.existing.join(", ")}` : "Linked: (none — fill knowledge/ as you go)",
    "",
    "Re-run after docs appear. This is the same detect step init uses.",
  ].join("\n");

  return {
    ok: true,
    command: "discover",
    message,
    data: { root, ...seeded, headless: flags.headless, profile: flags.profile ?? null },
    next: ["hts prime", "hts doctor"],
  };
}
