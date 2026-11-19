import { readTextIfExists, promptPath } from "../lib/fs.ts";
import { findGitRoot } from "../lib/git.ts";
import { loadManifest, MANIFEST_NAME } from "../lib/manifest.ts";
import { loadPreference } from "../lib/tenant.ts";
import { detectForgeRemote } from "../lib/forge.ts";
import { loadDataConfig } from "../lib/data.ts";
import { loadKb } from "../lib/kb.ts";
import { moduleEnabled } from "../lib/types.ts";
import type { CommandResult, GlobalFlags } from "../lib/types.ts";

export async function cmdPrime(flags: GlobalFlags, _args: string[]): Promise<CommandResult> {
  const root = findGitRoot(flags.cwd) || flags.cwd;
  const manifest = loadManifest(root);
  const preference = loadPreference(root);
  const data = loadDataConfig(root);
  const master =
    readTextIfExists(promptPath("master.md")) ||
    "HT Stack master prompt missing from factory install.";

  const enabled = Object.entries(manifest?.modules || {})
    .filter(([, v]) => v?.enabled)
    .map(([k]) => k);

  const detected = detectForgeRemote(root);
  const prefBlock = preference
    ? [
        "## Preference (tenant-owned — do not silently override)",
        `- ownership: ${preference.ownership}`,
        `- harnesses: ${preference.harnesses.join(", ")}`,
        `- runner: ${preference.runner}`,
        `- forge: ${preference.forge}`,
        detected && detected.forge !== "unknown"
          ? `- origin: ${detected.forge}:${detected.owner}/${detected.name}`
          : "- origin: (none / unrecognized)",
        "- model: leave to the harness (not an hts preference)",
      ].join("\n")
    : "## Preference\n- missing — run `hts init`";

  const dataBlock = enabled.includes("data")
    ? [
        "## Data (client-owned — enrich-in-place)",
        data
          ? [
              `- engine: ${data.engine}`,
              `- database: ${data.database || "(fill .hts/data.yaml)"}`,
              `- schema_source: ${data.schema_source || "(client raw)"}`,
              `- schema_enrich: ${data.schema_enrich || "HT_ENRICHED"}`,
              "- Do not copy tenant data into an HT Stack–owned warehouse.",
            ].join("\n")
          : "- data module enabled but .hts/data.yaml missing — run `hts enable data`",
      ].join("\n")
    : "## Data\n- module not enabled";

  const kb = moduleEnabled(manifest, "knowledge") ? loadKb(root) : null;
  const kbBlock = kb
    ? [
        "## Knowledge",
        "Read knowledge/index.md (agent-facing slivers). Link to Existing docs; do not copy them in.",
        `- tree: ${kb.tree}/`,
        ...kb.existing.repo.map((r) => `- existing: ${r}/`),
        ...(kb.existing.other ? [`- existing: ${kb.existing.other}`] : []),
        ...(kb.existing.repo.length || kb.existing.other ? [] : ["- existing: (none linked)"]),
      ].join("\n")
    : "## Knowledge\n- module not enabled";

  const context = [
    "# HT Stack agent context (hts prime)",
    "",
    `Target root: ${root}`,
    `Manifest: ${manifest ? MANIFEST_NAME : "missing — run hts init"}`,
    `Enabled modules: ${enabled.length ? enabled.join(", ") : "(none)"}`,
    `Headless: ${flags.headless}`,
    "",
    prefBlock,
    "",
    dataBlock,
    "",
    kbBlock,
    "",
    "## Opinionated (HT Stack)",
    "- Clients own data; we add enrichment/apps in their environment",
    "- Use `hts` and `bd` CLIs; do not invent parallel trackers",
    "- Secrets: Linear → `.beads/config.local.yaml`; data/Notion → `.hts/secrets.env` or cloud env",
    "- Never commit secrets or workspace IDs",
    "- PRs via tenant git forge auth (gh / glab / Bitbucket token)",
    "",
    "## Master prompt",
    master.trim(),
    "",
  ].join("\n");

  if (!flags.json) {
    console.log(context);
    return {
      ok: true,
      command: "prime",
      message: "(printed)",
      data: { root, enabledModules: enabled, preference, data, chars: context.length },
    };
  }

  return {
    ok: true,
    command: "prime",
    message: "HT Stack context ready",
    data: { root, enabledModules: enabled, preference, data, context },
  };
}
