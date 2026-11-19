import { LINEAR_FIELDS } from "./sdlc.ts";
import { parseSections } from "./sections.ts";
import { parseKb, type KbConfig } from "./kb.ts";
import { HtsError } from "./errors.ts";
import { readTextIfExists, pathExists } from "./fs.ts";
import type { EngagementShape, ModuleName } from "./types.ts";
import { ENGAGEMENT_SHAPES, KNOWN_MODULES, normalizeModules } from "./types.ts";
import {
  defaultPreference,
  type ForgeName,
  type OwnershipBucket,
  type RunnerMode,
  type TenantPreference,
  OWNERSHIP_BUCKETS,
  RUNNERS,
  FORGES,
  parseHarnessList,
} from "./tenant.ts";

export type InitProfile = {
  target?: string;
  engagement?: EngagementShape;
  preference: Partial<TenantPreference>;
  modules: ModuleName[];
  setup: boolean;
  runDiscover?: boolean;
  /** Shared, non-secret Linear settings → .hts/linear.yaml. */
  linearFields?: Record<string, string>;
  /** Personal values (API key) → .beads/config.local.yaml. Never read from profiles. */
  linearLocal?: Record<string, string>;
  /** Knowledge base pointers → .hts/kb.yaml. */
  kb?: KbConfig | null;
  /** Notion token → .hts/secrets.env. Never read from profiles. */
  notionToken?: string;
};

export function defaultsForEngagement(shape: EngagementShape): {
  ownership: OwnershipBucket;
  modules: ModuleName[];
  runDiscover: boolean;
} {
  switch (shape) {
    case "discovery":
      return {
        ownership: "client",
        modules: ["lifecycle", "knowledge"],
        runDiscover: true,
      };
    case "greenfield":
      return {
        ownership: "client",
        modules: ["lifecycle", "knowledge", "data"],
        runDiscover: false,
      };
    case "existing":
    default:
      return {
        ownership: "client",
        modules: ["lifecycle", "knowledge", "data"],
        runDiscover: false,
      };
  }
}

/** Minimal YAML-ish profile for --headless -f */
export function parseProfile(raw: string): InitProfile {
  const preference = defaultPreference();
  const modules: ModuleName[] = [];
  let target: string | undefined;
  let setup = true;
  let engagement: EngagementShape | undefined;
  let runDiscover = false;

  const targetM = /(?:^|\n)target:\s*(.+)/.exec(raw);
  if (targetM) target = targetM[1].replace(/['"]/g, "").trim();

  const eng = /(?:^|\n)engagement:\s*([a-z]+)/.exec(raw);
  if (eng && (ENGAGEMENT_SHAPES as readonly string[]).includes(eng[1])) {
    engagement = eng[1] as EngagementShape;
    const d = defaultsForEngagement(engagement);
    preference.ownership = d.ownership;
    runDiscover = d.runDiscover;
  }

  const ownership = /(?:^|\n)ownership:\s*([a-z-]+)/.exec(raw);
  if (ownership && (OWNERSHIP_BUCKETS as readonly string[]).includes(ownership[1])) {
    preference.ownership = ownership[1] as OwnershipBucket;
  }
  const harnesses = parseHarnessList(raw);
  if (harnesses.length) preference.harnesses = harnesses;
  const runner = /(?:^|\n)runner:\s*([a-z]+)/.exec(raw);
  if (runner && (RUNNERS as readonly string[]).includes(runner[1])) {
    preference.runner = runner[1] as RunnerMode;
  }
  const model = /(?:^|\n)model:\s*"([^"]*)"/.exec(raw);
  if (model) preference.model = model[1];
  const forge = /(?:^|\n)forge:\s*([a-z]+)/.exec(raw);
  if (forge && (FORGES as readonly string[]).includes(forge[1])) {
    preference.forge = forge[1] as ForgeName;
  }
  const setupM = /(?:^|\n)setup:\s*(true|false)/.exec(raw);
  if (setupM) setup = setupM[1] === "true";
  const discM = /(?:^|\n)discover:\s*(true|false)/.exec(raw);
  if (discM) runDiscover = discM[1] === "true";

  const modBlock = /(?:^|\n)modules:\s*\n((?:\s*-\s*.+\n?)*)/.exec(raw);
  if (modBlock) {
    for (const line of modBlock[1].split("\n")) {
      const m = /^\s*-\s*([a-z]+)/.exec(line);
      if (m && (KNOWN_MODULES as readonly string[]).includes(m[1])) {
        modules.push(m[1] as ModuleName);
      }
    }
  } else if (engagement) {
    modules.push(...defaultsForEngagement(engagement).modules);
  }

  const section = parseSections(raw).sections.linear ?? {};
  const linearFields = Object.fromEntries(
    LINEAR_FIELDS.filter((f) => section[f.key]).map((f) => [f.key, section[f.key]!]),
  );

  return {
    target,
    engagement,
    preference,
    modules: normalizeModules(modules),
    setup,
    runDiscover,
    linearFields,
    kb: parseKb(raw),
  };
}

export function loadProfileFile(path: string): InitProfile {
  if (!pathExists(path)) {
    throw new HtsError(`profile not found: ${path}`, {
      hint: "check the -f path, or copy templates/hts/profile.yaml as a starting point",
      exitCode: 2,
    });
  }
  return parseProfile(readTextIfExists(path) || "");
}
