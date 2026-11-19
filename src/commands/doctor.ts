import { join } from "node:path";
import { spawnSync } from "node:child_process";
import { findGitRoot } from "../lib/git.ts";
import { loadManifest, MANIFEST_NAME } from "../lib/manifest.ts";
import { pathExists, readTextIfExists } from "../lib/fs.ts";
import {
  checkSecrets,
  loadPreference,
  secretsPath,
  tenantConfigPath,
} from "../lib/tenant.ts";
import { dataConfigPath, loadDataConfig, dataSecretEnvKeys } from "../lib/data.ts";
import { checkSdlc, sdlcEnabled } from "../lib/sdlc.ts";
import { checkKb } from "../lib/kb.ts";
import { moduleEnabled } from "../lib/types.ts";
import type { CommandResult, GlobalFlags } from "../lib/types.ts";
import { checkForge } from "../lib/forge.ts";
import { out } from "../lib/color.ts";

type Level = "ok" | "warn" | "fail";
type Check = { id: string; ok: boolean; level: Level; detail: string; hint?: string };

function check(id: string, level: Level, detail: string, hint?: string): Check {
  return { id, ok: level !== "fail", level, detail, ...(hint ? { hint } : {}) };
}

function hasCmd(cmd: string): boolean {
  const res = spawnSync(cmd, ["--version"], { encoding: "utf8" });
  return res.status === 0;
}

function gitignoresSecrets(root: string): boolean {
  const gi = readTextIfExists(join(root, ".gitignore")) || "";
  return gi.includes(".hts/secrets.env") || gi.includes(".hts/");
}

function envOrFileHas(root: string, keys: string[]): boolean {
  for (const k of keys) {
    const v = process.env[k];
    if (typeof v === "string" && v.length > 0) return true;
  }
  const raw = readTextIfExists(secretsPath(root)) || "";
  return keys.some((k) => new RegExp(`^${k}=.`, "m").test(raw));
}

export async function cmdDoctor(flags: GlobalFlags, _args: string[]): Promise<CommandResult> {
  const root = findGitRoot(flags.cwd) || flags.cwd;
  const manifest = loadManifest(root);
  const preference = loadPreference(root);
  const checks: Check[] = [];

  const gitRoot = findGitRoot(flags.cwd);
  checks.push(
    gitRoot
      ? check("git", "ok", `git root ${root}`)
      : check("git", "fail", `not a git repo: ${flags.cwd}`, "run `hts init` here, or `hts -C <repo> doctor`"),
  );

  checks.push(
    manifest
      ? check("manifest", "ok", `${MANIFEST_NAME} present`)
      : check("manifest", "fail", `${MANIFEST_NAME} missing`, "run `hts init`"),
  );

  checks.push(
    preference
      ? check(
          "preference",
          "ok",
          `ownership=${preference.ownership} harnesses=${preference.harnesses.join(",")} runner=${preference.runner} forge=${preference.forge}`,
        )
      : check("preference", "fail", `${tenantConfigPath(root)} missing`, "run `hts init`"),
  );

  const enabled = Object.entries(manifest?.modules || {})
    .filter(([, v]) => v?.enabled)
    .map(([k]) => k);
  if (sdlcEnabled(manifest)) {
    for (const c of checkSdlc(root)) checks.push(check(c.id, c.level, c.detail, c.hint));
  }
  if (moduleEnabled(manifest, "knowledge")) {
    for (const c of checkKb(root)) checks.push(check(c.id, c.level, c.detail, c.hint));
  }

  checks.push(
    enabled.length
      ? check("modules", "ok", `enabled: ${enabled.join(", ")}`)
      : check("modules", "warn", "no modules enabled yet", "run `hts enable knowledge data lifecycle`"),
  );

  const dataEnabled = Boolean(manifest?.modules?.data?.enabled);

  const secretChecks = checkSecrets(root);
  for (const s of secretChecks) {
    if (!s.required && !s.present) continue;
    checks.push(
      s.present
        ? check(`secret:${s.id}`, "ok", s.detail)
        : check(`secret:${s.id}`, "fail", s.detail, `add it to ${s.source}`),
    );
  }

  if (dataEnabled) {
    const data = loadDataConfig(root);
    checks.push(
      data
        ? check("data", "ok", `engine=${data.engine} enrich=${data.schema_enrich || "HT_ENRICHED"} (client-owned)`)
        : check("data", "fail", `${dataConfigPath(root)} missing`, "run `hts enable data`"),
    );
    if (data) {
      const pointed = Boolean(data.account || data.host || data.database);
      checks.push(
        pointed
          ? check("data:pointers", "ok", "connection pointers set")
          : check("data:pointers", "warn", "connection pointers empty", "fill account/host/database in .hts/data.yaml"),
      );
      const keys = dataSecretEnvKeys(data.engine);
      checks.push(
        envOrFileHas(root, keys)
          ? check("secret:data", "ok", `${data.engine} credentials present (values not shown)`)
          : check("secret:data", "warn", `no ${data.engine} credentials yet`, `set one of ${keys.join(", ")} in .hts/secrets.env or env`),
      );
    }
  }

  const secretsFile = secretsPath(root);
  if (pathExists(secretsFile)) {
    checks.push(
      gitignoresSecrets(root)
        ? check("secrets:gitignore", "ok", ".hts/secrets.env is gitignored")
        : check("secrets:gitignore", "fail", ".hts/secrets.env is NOT gitignored — secrets could be committed", "add `.hts/secrets.env` to .gitignore"),
    );
  }

  if (preference?.forge) {
    for (const c of checkForge(root, preference.forge)) {
      checks.push(check(c.id, c.level, c.detail, c.hint));
    }
  }

  const failed = checks.filter((c) => c.level === "fail");
  const warned = checks.filter((c) => c.level === "warn");
  const ok = failed.length === 0;
  const width = Math.max(...checks.map((c) => c.id.length));
  const icon = { ok: out.green("✓"), warn: out.yellow("!"), fail: out.red("✗") };
  const lines = checks.flatMap((c) => {
    const detail = c.level === "fail" ? out.red(c.detail) : c.level === "warn" ? out.yellow(c.detail) : c.detail;
    const row = `${icon[c.level]} ${out.bold(c.id.padEnd(width))}  ${detail}`;
    return c.hint ? [row, `  ${" ".repeat(width)}  ${out.dim(`→ ${c.hint}`)}`] : [row];
  });
  const summary = [
    failed.length ? out.red(`${failed.length} failed`) : null,
    warned.length ? out.yellow(`${warned.length} warning${warned.length === 1 ? "" : "s"}`) : null,
    out.green(`${checks.length - failed.length - warned.length} ok`),
  ]
    .filter(Boolean)
    .join(", ");
  lines.push("", ok ? `${out.green("✓")} ${summary}` : `${out.red("✗")} ${summary}`);

  return {
    ok,
    command: "doctor",
    message: lines.join("\n"),
    data: {
      root,
      checks,
      enabledModules: enabled,
      preference,
      secrets: secretChecks.map((s) => ({
        id: s.id,
        required: s.required,
        present: s.present,
        source: s.source,
      })),
    },
    next: ok ? ["hts prime"] : undefined,
  };
}
