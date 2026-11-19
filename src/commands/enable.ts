import { findGitRoot } from "../lib/git.ts";
import {
  emptyManifest,
  enableModules,
  loadManifest,
  saveManifest,
} from "../lib/manifest.ts";
import { ensureDataScaffold } from "../lib/data.ts";
import { applyLinearConfig, initBeads, loadLinearFields } from "../lib/sdlc.ts";
import { defaultPreference, loadPreference } from "../lib/tenant.ts";
import type { CommandResult, GlobalFlags, ModuleName } from "../lib/types.ts";
import { KNOWN_MODULES, LEGACY_MODULES, REMOVED_MODULES, normalizeModules, PLANNED_MODULES } from "../lib/types.ts";
import { seedKnowledge } from "../lib/kb.ts";
import { usageError } from "../lib/errors.ts";
import { out } from "../lib/color.ts";

function parseModules(args: string[]): ModuleName[] {
  const mods = args.filter((a) => !a.startsWith("-")) as ModuleName[];
  for (const m of mods) {
    if (!KNOWN_MODULES.includes(m)) {
      throw usageError(`unknown module '${m}'`, `known modules: knowledge, data, lifecycle`);
    }
  }
  if (mods.length === 0) {
    throw usageError("no modules given", "e.g. hts enable knowledge data lifecycle");
  }
  return mods;
}

function enableLifecycle(root: string, warnings: string[]): string[] {
  const pref = loadPreference(root) ?? defaultPreference();
  const actions = initBeads(root, pref.harnesses);
  actions.push(...applyLinearConfig(root));
  if (!loadLinearFields(root).team_id) {
    warnings.push("lifecycle: Linear team ID not set yet — https://linear.app/signup then set team_id in .hts/lifecycle.yaml");
  }
  return actions;
}

function enableKnowledge(root: string): string[] {
  const seeded = seedKnowledge(root);
  return [
    `knowledge: ${seeded.configPath}`,
    `knowledge: ${seeded.indexPath}`,
    seeded.existing.length
      ? `knowledge: linked Existing docs in ${seeded.existing.join(", ")}`
      : "knowledge: no Existing docs detected (fill knowledge/ as you go)",
  ];
}

export async function cmdEnable(flags: GlobalFlags, args: string[]): Promise<CommandResult> {
  const requested = parseModules(args);
  const modules = normalizeModules(requested);
  const root = findGitRoot(flags.cwd) || flags.cwd;
  let manifest = loadManifest(root) || emptyManifest();
  const actions: string[] = [];
  const planned: string[] = [];
  const warnings: string[] = [];
  for (const m of requested.filter((x) => LEGACY_MODULES.has(x))) {
    warnings.push(`${m}: now part of \`${LEGACY_MODULES.get(m)}\` — enabling that instead`);
  }
  for (const m of requested.filter((x) => REMOVED_MODULES.has(x))) {
    warnings.push(
      m === "agents" ? "agents is not a layer — run `hts setup cursor|claude|codex|t3`" : `${m} is not an HT Stack layer`,
    );
  }

  for (const mod of modules) {
    if (PLANNED_MODULES.has(mod)) {
      planned.push(mod);
      manifest = enableModules(manifest, [mod], "planned — stub enabled in manifest only");
      warnings.push(`${mod}: planned module — recorded in hts.stack.yaml only, no scaffold yet`);
      continue;
    }
    switch (mod) {
      case "lifecycle":
        actions.push(...enableLifecycle(root, warnings));
        break;
      case "knowledge":
        actions.push(...enableKnowledge(root));
        break;
      case "data": {
        const data = ensureDataScaffold(root);
        actions.push(...data.created.map((p) => `data: ${p}`));
        if (!data.created.length) actions.push("data: .hts/data.yaml already present");
        actions.push(`data: engine=${data.config.engine} enrich_schema=${data.config.schema_enrich} (enrich-in-place)`);
        break;
      }
    }
    manifest = enableModules(manifest, [mod]);
  }

  const path = saveManifest(root, manifest);
  const label = modules.length ? modules.map((m) => out.bold(m)).join(", ") : out.dim("(none)");
  return {
    ok: true,
    command: "enable",
    message: [
      `${out.green("✓")} Enabled ${label}`,
      ...actions.map((a) => `  ${out.dim("·")} ${a}`),
    ].join("\n"),
    warnings,
    data: { root, modules, actions, planned, warnings, manifest: path },
    next: ["hts doctor", "hts prime"],
  };
}
