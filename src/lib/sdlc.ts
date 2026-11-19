import { spawnSync } from "node:child_process";
import { basename, join } from "node:path";
import { HtsError } from "./errors.ts";
import { pathExists, readTextIfExists, writeText } from "./fs.ts";
import { runGit } from "./git.ts";
import { moduleEnabled, type HarnessName, type StackManifest } from "./types.ts";
import { parseSections, serializeSections } from "./sections.ts";

/**
 * SDLC integration = beads (agent issue graph) + Linear (the client's own workspace).
 * Optional as a whole, but not configurable piecemeal: there is no alternative tracker.
 */

export const lifecycleConfigPath = (root: string) => join(root, ".hts", "lifecycle.yaml");
export const linearConfigPath = (root: string) => {
  const next = lifecycleConfigPath(root);
  const old = join(root, ".hts", "linear.yaml");
  return pathExists(next) || !pathExists(old) ? next : old;
};
export const beadsLocalPath = (root: string) => join(root, ".beads", "config.local.yaml");

export const LINEAR_FIELDS = [
  { key: "team_id", label: "Linear team ID (UUID)", required: true, env: "LINEAR_TEAM_ID" },
  { key: "project_id", label: "Linear project ID (optional)", required: false, env: "" },
] as const;
export const LINEAR_TOKEN = { key: "api_key", label: "Linear API key", env: ["LINEAR_API_KEY", "LINEAR_OAUTH_CLIENT_SECRET"] };

/** True when SDLC integration is on — including legacy manifests that enabled `beads` or `linear`. */
export const sdlcEnabled = (manifest: StackManifest | null) => moduleEnabled(manifest, "lifecycle");

const nonEmpty = (o: Record<string, string>) => Object.fromEntries(Object.entries(o).filter(([, v]) => v));

export function loadLinearFields(root: string): Record<string, string> {
  const fromLifecycle = parseSections(readTextIfExists(lifecycleConfigPath(root)) || "").sections.linear;
  const fromLinear = parseSections(readTextIfExists(join(root, ".hts", "linear.yaml")) || "").sections.linear;
  const fromBoard = parseSections(readTextIfExists(join(root, ".hts", "board.yaml")) || "").sections.linear;
  return { ...fromBoard, ...fromLinear, ...fromLifecycle };
}

export function saveLinearFields(root: string, fields: Record<string, string>): string {
  const path = lifecycleConfigPath(root);
  const { sections } = parseSections(readTextIfExists(path) || "");
  sections.linear = { ...sections.linear, ...nonEmpty(fields) };
  writeText(path, serializeSections("# Lifecycle — Linear board ids. No secrets — API key goes in .beads/config.local.yaml.", sections));
  return path;
}

/** Merges values into .beads/config.local.yaml (gitignored). Refuses to rewrite a file it can't fully parse. */
export function saveBeadsLocal(root: string, values: Record<string, string>): string {
  const path = beadsLocalPath(root);
  const { sections, understood } = parseSections(readTextIfExists(path) || "");
  if (!understood) {
    throw new HtsError(`${path} has structure hts can't safely rewrite`, {
      hint: `add these keys by hand under \`linear:\` — ${Object.keys(values).join(", ")}`,
    });
  }
  sections.linear = { ...sections.linear, ...nonEmpty(values) };
  writeText(path, serializeSections("# Local beads overrides — gitignored. Holds personal tokens; never commit.", sections));
  return path;
}

// ---------- bd plumbing ----------

export function hasBd(): boolean {
  return spawnSync("bd", ["--version"], { encoding: "utf8" }).status === 0;
}

export function runBd(args: string[], cwd: string): { ok: boolean; stdout: string; stderr: string } {
  const res = spawnSync("bd", args, { cwd, encoding: "utf8", env: { ...process.env, BD_NON_INTERACTIVE: "1" } });
  if (res.error) {
    throw new HtsError("`bd` (beads) is not installed or not on PATH", {
      hint: "install beads: curl -fsSL https://raw.githubusercontent.com/steveyegge/beads/main/scripts/install.sh | bash",
    });
  }
  return { ok: res.status === 0, stdout: (res.stdout || "").trim(), stderr: (res.stderr || "").trim() };
}

function bdFailure(what: string, res: { stdout: string; stderr: string }): HtsError {
  const detail = (res.stderr || res.stdout).split("\n").find((l) => l.trim()) ?? "unknown error";
  return new HtsError(`${what}: ${detail}`, { hint: "run the bd command directly to see full output" });
}

export function beadsPrefix(root: string): string {
  return basename(root).toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "") || "issues";
}

const RECIPE: Record<HarnessName, string> = { cursor: "cursor", claude: "claude", codex: "codex", t3: "cursor" };

/**
 * Idempotently initializes beads in a target repo. bd init auto-commits; hts undoes that commit so the
 * files stay staged for the operator to review — hts never commits to a client repo on its own.
 */
export function initBeads(root: string, harnesses: HarnessName[]): string[] {
  const actions: string[] = [];
  if (pathExists(join(root, ".beads", "metadata.json"))) {
    actions.push("beads: .beads/ already initialized");
  } else {
    const before = runGit(["rev-parse", "--verify", "-q", "HEAD"], root).stdout;
    const res = runBd(
      ["init", "--non-interactive", "--init-if-missing", "--skip-agents", "--skip-hooks", "--prefix", beadsPrefix(root)],
      root,
    );
    if (!res.ok) throw bdFailure("bd init failed", res);
    const after = runGit(["rev-parse", "--verify", "-q", "HEAD"], root).stdout;
    const subject = runGit(["log", "-1", "--format=%s"], root).stdout;
    if (after && after !== before && subject.startsWith("bd init")) {
      if (before) runGit(["reset", "-q", "--soft", before], root);
      else runGit(["update-ref", "-d", "HEAD"], root);
      actions.push("beads: initialized (bd's files are staged, not committed — review and commit them)");
    } else {
      actions.push("beads: initialized");
    }
    actions.push(`beads: issue prefix ${beadsPrefix(root)}-*; git hooks skipped (opt in with \`bd hooks install\`)`);
  }
  for (const recipe of [...new Set(harnesses.map((h) => RECIPE[h]))]) {
    const res = runBd(["setup", recipe], root);
    actions.push(res.ok ? `beads: agent guidance for ${recipe}` : `beads: bd setup ${recipe} failed — ${res.stderr.split("\n")[0]}`);
  }
  return actions;
}

const LINEAR_STATE_DEFAULTS: Record<string, string> = {
  "state_map.backlog": "open",
  "state_map.unstarted": "open",
  "state_map.started": "in_progress",
  "state_map.completed": "closed",
  "state_map.canceled": "closed",
  // Teams with several "started" states (In Progress, In Review) need an explicit outbound target.
  "outbound_state_map.in_progress": "In Progress",
};

/** Pushes .hts/linear.yaml into bd's config and fills state-mapping defaults where unset. */
export function applyLinearConfig(root: string): string[] {
  const fields = loadLinearFields(root);
  const actions: string[] = [];
  for (const f of LINEAR_FIELDS) {
    if (!fields[f.key]) continue;
    const key = `linear.${f.key}`;
    const res = runBd(["config", "set", key, fields[f.key]], root);
    if (!res.ok) throw bdFailure(`bd config set ${key} failed`, res);
    actions.push(`linear: ${key} = ${fields[f.key]}`);
  }
  for (const [suffix, value] of Object.entries(LINEAR_STATE_DEFAULTS)) {
    const key = `linear.${suffix}`;
    const current = runBd(["config", "get", "--json", key], root);
    if (current.ok && JSON.parse(current.stdout || "{}").value) continue;
    runBd(["config", "set", key, value], root);
  }
  actions.push("linear: state mapping defaults set where unset (customize with bd config set linear.state_map.*)");
  return actions;
}

export type SdlcCheck = { id: string; level: "ok" | "warn" | "fail"; detail: string; hint?: string };

/** Presence checks only — never returns secret values. */
export function checkSdlc(root: string): SdlcCheck[] {
  const checks: SdlcCheck[] = [];
  const bdOk = hasBd();
  const beadsOk = pathExists(join(root, ".beads", "metadata.json"));
  checks.push(
    !bdOk
      ? { id: "lifecycle:beads", level: "fail", detail: "`bd` (beads) is not on PATH", hint: "install beads: https://github.com/steveyegge/beads" }
      : !beadsOk
        ? { id: "lifecycle:beads", level: "fail", detail: "beads is not initialized in this repo", hint: "run `hts enable lifecycle`" }
        : { id: "lifecycle:beads", level: "ok", detail: "beads initialized" },
  );

  const fields = loadLinearFields(root);
  const local = parseSections(readTextIfExists(beadsLocalPath(root)) || "").sections.linear ?? {};
  const beadsEnv = readTextIfExists(join(root, ".beads", ".env")) || "";
  const inBeadsEnv = (name: string) => new RegExp(`^\\s*${name}\\s*=\\s*\\S`, "m").test(beadsEnv);
  const teamOk = Boolean(fields.team_id || local.team_id || process.env.LINEAR_TEAM_ID || inBeadsEnv("LINEAR_TEAM_ID"));
  checks.push(
    teamOk
      ? { id: "lifecycle:linear", level: "ok", detail: "Linear team configured (tenant-owned workspace)" }
      : {
          id: "lifecycle:linear",
          level: "fail",
          detail: "Linear team ID missing",
          hint: "Sign up at https://linear.app/signup if needed. Then set team_id under `linear:` in .hts/lifecycle.yaml (and API key in .beads/config.local.yaml).",
        },
  );
  const tokenOk = Boolean(local[LINEAR_TOKEN.key] || LINEAR_TOKEN.env.some((e) => process.env[e] || inBeadsEnv(e)));
  checks.push(
    tokenOk
      ? { id: "secret:linear", level: "ok", detail: "Linear API key present (value not shown)" }
      : {
          id: "secret:linear",
          level: "fail",
          detail: "no Linear API key",
          hint: "Create a Linear personal API key (Settings → API), then `hts init` or add linear.api_key to .beads/config.local.yaml",
        },
  );
  return checks;
}
