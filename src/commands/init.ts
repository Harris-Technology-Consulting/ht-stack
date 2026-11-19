import { join, resolve } from "node:path";
import { ensureGitRepo } from "../lib/git.ts";
import { detectForgeRemote, saveForgeRemote, isForgeName } from "../lib/forge.ts";
import {
  emptyManifest,
  loadManifest,
  MANIFEST_NAME,
  saveManifest,
} from "../lib/manifest.ts";
import {
  pathExists,
  promptPath,
  readTextIfExists,
  writeFileIfAbsent,
  writeText,
} from "../lib/fs.ts";
import {
  ensureTenantScaffold,
  gitignoreSecretsSnippet,
  loadPreference,
  defaultPreference,
  type TenantPreference,
} from "../lib/tenant.ts";
import { canPrompt, askText, askChoice, askYesNo, askMulti, askSecret } from "../lib/prompt.ts";
import { LINEAR_FIELDS, LINEAR_TOKEN, loadLinearFields, saveBeadsLocal, saveLinearFields } from "../lib/sdlc.ts";
import { defaultKb, detectRepoSources, loadKb, saveKb, saveSecretEnv, type KbConfig } from "../lib/kb.ts";
import { loadProfileFile, type InitProfile } from "../lib/profile.ts";
import {
  normalizeModules,
  type CommandResult,
  type EngagementShape,
  type GlobalFlags,
  type HarnessName,
  type ModuleName,
} from "../lib/types.ts";
import { cmdEnable } from "./enable.ts";
import { cmdSetup } from "./setup.ts";
import { cmdDiscover } from "./discover.ts";
import { out } from "../lib/color.ts";

async function collectInteractive(flags: GlobalFlags): Promise<InitProfile> {
  console.log(`${out.bold(out.cyan("HT Stack setup"))} ${out.dim("— Knowledge, Data, Lifecycle in this checkout.")}`);
  console.log(out.dim("  ↑/↓ to move · space to toggle · enter for next step · ctrl+c to cancel\n"));

  const target = await askText("Target repo path", flags.cwd);
  const engagement = await askChoice<EngagementShape>(
    "Engagement shape",
    [
      { value: "existing", hint: "plug into the repo and data they already have" },
      { value: "discovery", hint: "needs unclear — intake first, wire systems later" },
      { value: "greenfield", hint: "new repo + DB they create; we scaffold app + data" },
    ],
    "existing",
  );
  const modules: ModuleName[] = ["knowledge", "lifecycle"];
  if (engagement !== "discovery") {
    if (await askYesNo("Enable Data (warehouse pointers, enrich-in-place)?", true)) {
      modules.push("data");
    }
  }

  const runner = await askChoice(
    "Runner",
    [
      { value: "local", hint: "agents run on an operator machine" },
      { value: "cloud", hint: "their own cloud agent driver (BYO)" },
    ] as const,
    "local",
  );
  const detected = detectForgeRemote(resolve(target));
  if (detected?.forge && detected.forge !== "unknown") {
    console.log(out.dim(`  Detected origin → ${detected.forge}:${detected.owner}/${detected.name}`));
  }
  const forge = await askChoice(
    "Forge",
    [
      { value: "github", hint: "gh CLI or GITHUB_TOKEN" },
      { value: "gitlab", hint: "glab CLI or GITLAB_TOKEN" },
      { value: "bitbucket", hint: "BITBUCKET_TOKEN / app password" },
    ] as const,
    detected && isForgeName(detected.forge) ? detected.forge : "github",
  );
  const { linearFields, linearLocal } = modules.includes("lifecycle")
    ? await askLinear(resolve(target))
    : { linearFields: {}, linearLocal: {} };
  const { kb, notionToken } = modules.includes("knowledge") ? await askKb(resolve(target)) : { kb: null, notionToken: "" };
  const harnesses = await askMulti<HarnessName>(
    "Install pointers for which editors? (skip if none)",
    [
      { value: "cursor", hint: "AGENTS.md + Cursor rules" },
      { value: "claude", hint: "CLAUDE.md" },
      { value: "codex", hint: "AGENTS.md" },
      { value: "t3", hint: "same files as Cursor" },
    ],
    [],
    { min: 0 },
  );
  const setup = harnesses.length > 0;
  const runDiscover = true;

  return {
    target,
    engagement,
    preference: { ownership: "client", harnesses, runner, forge, model: "" },
    modules,
    setup,
    runDiscover,
    linearFields,
    linearLocal,
    kb,
    notionToken,
  };
}

async function askKb(root: string): Promise<{ kb: KbConfig; notionToken: string }> {
  console.log(out.dim("  Knowledge lives in knowledge/. Existing product docs are linked, not copied."));
  const kb = loadKb(root) ?? defaultKb(root);
  const detected = [...new Set([...kb.existing.repo, ...detectRepoSources(root)])];
  if (detected.length) {
    kb.existing.repo = await askMulti("Existing docs to link from knowledge/", detected, detected);
  }
  kb.existing.other = await askText("Other Existing docs (Confluence URL, optional)", kb.existing.other);
  return { kb, notionToken: "" };
}

async function askLinear(
  root: string,
): Promise<{ linearFields: Record<string, string>; linearLocal: Record<string, string> }> {
  console.log(out.dim("  Lifecycle = beads (agents) + Linear (humans)."));
  console.log(out.dim("  No Linear account? https://linear.app/signup"));
  console.log(out.dim("  Then: Settings → API → personal key. Create a team if you have none."));
  const existing = loadLinearFields(root);
  const linearFields: Record<string, string> = {};
  for (const f of LINEAR_FIELDS) linearFields[f.key] = await askText(f.label, existing[f.key] ?? "");
  const linearLocal: Record<string, string> = {};
  if (await askYesNo(`Save your ${LINEAR_TOKEN.label} now? (gitignored .beads/config.local.yaml)`, true)) {
    linearLocal[LINEAR_TOKEN.key] = await askSecret(LINEAR_TOKEN.label);
  }
  return { linearFields, linearLocal };
}

const MODULE_HINTS: Record<ModuleName, string> = {
  knowledge: "knowledge/ slivers; links to Existing docs",
  data: "their warehouse; enrich-in-place",
  lifecycle: "beads + Linear — tickets, PRs, CI loop",
  kb: "legacy name for knowledge",
  docs: "legacy name for knowledge",
  notion: "legacy name for knowledge",
  sdlc: "legacy name for lifecycle",
  beads: "legacy name for lifecycle",
  linear: "legacy name for lifecycle",
  agents: "not a layer — use hts setup",
  build: "not a layer",
  app: "not a layer",
};

function collectHeadless(flags: GlobalFlags): InitProfile {
  if (flags.profile) return loadProfileFile(flags.profile);
  return {
    target: flags.cwd,
    preference: {
      ownership: "client",
      harnesses: ["cursor"],
      runner: "local",
      forge: "github",
      model: "",
    },
    modules: [],
    setup: false,
    runDiscover: false,
  };
}

export async function cmdInit(flags: GlobalFlags, _args: string[]): Promise<CommandResult> {
  const interactive = canPrompt(flags);
  let plan: InitProfile;

  if (interactive) {
    const existingPref = loadPreference(flags.cwd);
    if (existingPref) {
      const rerun = await askYesNo(
        `Found existing .hts/config.yaml (${existingPref.ownership} · ${existingPref.harnesses.join(", ")}). Re-run questionnaire?`,
        false,
      );
      plan = rerun
        ? await collectInteractive(flags)
        : {
            target: flags.cwd,
            preference: existingPref,
            modules: [],
            setup: false,
            runDiscover: false,
          };
    } else {
      plan = await collectInteractive(flags);
    }
  } else {
    plan = collectHeadless(flags);
  }

  const targetRoot = resolve(plan.target || flags.cwd);
  const effectiveFlags: GlobalFlags = { ...flags, cwd: targetRoot };

  const { root, created } = ensureGitRepo(targetRoot);
  const existing = loadManifest(root);
  const createdFiles: string[] = [];

  if (!existing) {
    createdFiles.push(saveManifest(root, emptyManifest()));
  }

  const preference = defaultPreference({
    ...loadPreference(root),
    ...plan.preference,
    ownership: "client",
  });
  const forcePref = interactive || Boolean(flags.profile);
  const tenant = ensureTenantScaffold(root, preference, { forcePreference: forcePref });
  createdFiles.push(...tenant.created);

  const remote = detectForgeRemote(root);
  if (remote && remote.forge !== "unknown") {
    createdFiles.push(saveForgeRemote(root, remote));
  }

  const gitignore = join(root, ".gitignore");
  const ignoreSnippet = gitignoreSecretsSnippet();

  if (!pathExists(gitignore)) {
    writeFileIfAbsent(gitignore, `${ignoreSnippet}\n`);
    createdFiles.push(gitignore);
  } else {
    const cur = readTextIfExists(gitignore) || "";
    let next = cur;
    if (!cur.includes(".beads/config.local.yaml")) {
      next = next.endsWith("\n") ? `${next}\n${ignoreSnippet}\n` : `${next}\n\n${ignoreSnippet}\n`;
    } else if (cur.includes(".hts/") && !cur.includes(".hts/secrets.env")) {
      next = next
        .split("\n")
        .map((line) => (line.trim() === ".hts/" ? ".hts/secrets.env" : line))
        .join("\n");
      if (!next.includes(".hts/discovery/intake.md")) {
        next = next.endsWith("\n")
          ? `${next}.hts/discovery/intake.md\n`
          : `${next}\n.hts/discovery/intake.md\n`;
      }
    } else if (!cur.includes(".hts/secrets.env")) {
      next = next.endsWith("\n")
        ? `${next}\n.hts/secrets.env\n.hts/discovery/intake.md\n`
        : `${next}\n\n.hts/secrets.env\n.hts/discovery/intake.md\n`;
    }
    if (next !== cur) {
      writeText(gitignore, next);
      createdFiles.push(`${gitignore} (updated)`);
    }
  }

  const master = readTextIfExists(promptPath("master.md"));
  if (master) {
    const dest = join(root, ".hts", "prompts", "master.md");
    if (writeFileIfAbsent(dest, master) === "created") createdFiles.push(dest);
  }

  const warnings: string[] = [];
  plan.modules = normalizeModules(plan.modules);
  if (plan.modules.includes("lifecycle") && plan.linearFields && Object.values(plan.linearFields).some(Boolean)) {
    createdFiles.push(saveLinearFields(root, plan.linearFields));
  }
  if (plan.modules.includes("knowledge") && plan.kb) {
    createdFiles.push(saveKb(root, plan.kb));
  }

  const profileOut = join(root, ".hts", "profile.yaml");
  const mods = plan.modules;
  writeText(
    profileOut,
    [
      `# Generated by hts init — safe to commit if it has no secrets`,
      `target: ${JSON.stringify(root)}`,
      plan.engagement ? `engagement: ${plan.engagement}` : null,
      `ownership: ${tenant.preference.ownership}`,
      `harnesses: [${tenant.preference.harnesses.join(", ")}]`,
      `runner: ${tenant.preference.runner}`,
      `model: ${JSON.stringify(tenant.preference.model)}`,
      `forge: ${tenant.preference.forge}`,
      `setup: ${plan.setup ? "true" : "false"}`,
      `discover: ${plan.runDiscover ? "true" : "false"}`,
      `modules:`,
      ...(mods.length ? mods : []).map((m) => `  - ${m}`),
      "",
    ]
      .filter((x) => x !== null)
      .join("\n"),
  );
  createdFiles.push(profileOut);

  const followUps: string[] = [];
  if (plan.modules.length) {
    const enableResult = await cmdEnable(effectiveFlags, plan.modules);
    followUps.push(enableResult.message);
    warnings.push(...(enableResult.warnings ?? []));
    createdFiles.push(`enable: ${plan.modules.join(",")}`);
  }

  if (plan.modules.includes("knowledge") && plan.notionToken) {
    saveSecretEnv(root, "NOTION_API_KEY", plan.notionToken);
  }
  if (plan.modules.includes("lifecycle") && plan.linearLocal && Object.values(plan.linearLocal).some(Boolean)) {
    saveBeadsLocal(root, plan.linearLocal);
    followUps.push(`${out.green("✓")} Saved ${LINEAR_TOKEN.label} to .beads/config.local.yaml ${out.dim("(gitignored)")}`);
  }

  if (plan.setup) {
    const setupResult = await cmdSetup(effectiveFlags, tenant.preference.harnesses);
    followUps.push(setupResult.message);
  }

  if (plan.runDiscover) {
    const discoverResult = await cmdDiscover(effectiveFlags, []);
    followUps.push(discoverResult.message.split("\n")[0] || "discover scaffolded");
  }

  const hadManifest = Boolean(existing);
  const lines = [
    hadManifest
      ? `${out.green("✓")} HT Stack ready in ${out.bold(root)} ${out.dim(`(${MANIFEST_NAME} present)`)}`
      : `${out.green("✓")} Initialized HT Stack in ${out.bold(root)}${created ? out.dim(" (git init)") : ""}`,
    plan.engagement ? `engagement=${plan.engagement}` : null,
    `ownership=${tenant.preference.ownership} harnesses=${tenant.preference.harnesses.join(",")} runner=${tenant.preference.runner}`,
    "Client owns data; enrichment/apps are added in their environment.",
    ...followUps,
    "",
    out.bold("Secrets checklist") + out.dim(" (values never committed):"),
    "  - Linear API key → .beads/config.local.yaml",
    "  - Data (Snowflake/Postgres/…) → .hts/secrets.env (client warehouse)",
    "  - Linear: https://linear.app/signup → API key → .beads/config.local.yaml",
  ];

  return {
    ok: true,
    command: "init",
    message: lines.filter((l) => l !== null).join("\n"),
    warnings,
    data: {
      root,
      gitCreated: created,
      manifestCreated: !hadManifest,
      createdFiles,
      preference: tenant.preference,
      engagement: plan.engagement ?? null,
      modules: plan.modules,
      setup: plan.setup,
      runDiscover: Boolean(plan.runDiscover),
      interactive,
      headless: flags.headless,
      profile: flags.profile ?? null,
    },
    next: [
      ...(plan.modules.includes("lifecycle") ? ["hts sync --dry-run"] : []),
      "Fill .hts/data.yaml if data module enabled (client pointers)",
      "Add secrets where they belong (see checklist)",
      "hts doctor",
      "hts prime",
    ],
  };
}
