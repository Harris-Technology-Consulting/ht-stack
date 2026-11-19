import { readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { ensureDir, pathExists, readTextIfExists, writeFileIfAbsent, writeText } from "./fs.ts";
import { parseSections, serializeSections } from "./sections.ts";
import { secretsPath } from "./tenant.ts";

/**
 * Knowledge: `knowledge/` is the agent-facing tree. Existing docs elsewhere are
 * linked, never copied. Not tickets (that's Lifecycle).
 */

export type KbConfig = {
  tree: string;
  existing: { repo: string[]; other: string };
};

export const knowledgeConfigPath = (root: string) => join(root, ".hts", "knowledge.yaml");
export const kbConfigPath = knowledgeConfigPath;
export const KNOWLEDGE_TREE = "knowledge";
export const NOTION_TOKEN = { label: "Notion integration token", env: ["NOTION_API_KEY", "NOTION_TOKEN"] };

const CANDIDATE_DIRS = ["docs", "kb", "handbook", "wiki", "knowledge-base", "documentation"];
const HTS_GENERATED = new Set(["data-enrichment.md", "ht-stack.md"]);

function hasMarkdown(dir: string, depth = 3): boolean {
  if (depth < 0) return false;
  let entries: string[];
  try {
    entries = readdirSync(dir);
  } catch {
    return false;
  }
  for (const name of entries) {
    if (name.startsWith(".") || name === "node_modules") continue;
    const p = join(dir, name);
    if (/\.mdx?$/i.test(name) && !HTS_GENERATED.has(name)) return true;
    try {
      if (statSync(p).isDirectory() && hasMarkdown(p, depth - 1)) return true;
    } catch {
      // skip
    }
  }
  return false;
}

/** Existing product docs — not the Knowledge tree. */
export function detectRepoSources(root: string): string[] {
  const found: string[] = [];
  const mkdocs = readTextIfExists(join(root, "mkdocs.yml")) || readTextIfExists(join(root, "mkdocs.yaml")) || "";
  if (mkdocs) found.push(/(?:^|\n)docs_dir:\s*["']?([^"'\n#]+)/.exec(mkdocs)?.[1]?.trim() || "docs");
  for (const d of CANDIDATE_DIRS) found.push(d);
  return [...new Set(found)].filter((d) => d !== KNOWLEDGE_TREE && hasMarkdown(join(root, d)));
}

const list = (v?: string) => (v ?? "").split(",").map((s) => s.trim()).filter(Boolean);

export function parseKb(raw: string): KbConfig | null {
  const { sections } = parseSections(raw);
  if (!sections.tree && !sections.existing && !sections.sources && !sections.store) return null;
  const tree = sections.tree?.path || KNOWLEDGE_TREE;
  const fromExisting = list(sections.existing?.repo);
  const fromSources = list(sections.sources?.repo);
  const other = sections.existing?.other || sections.sources?.other || "";
  return {
    tree,
    existing: { repo: fromExisting.length ? fromExisting : fromSources, other },
  };
}

export function loadKb(root: string): KbConfig | null {
  const next = readTextIfExists(knowledgeConfigPath(root));
  if (next) return parseKb(next);
  const old = readTextIfExists(join(root, ".hts", "kb.yaml"));
  return old ? parseKb(old) : null;
}

export function saveKb(root: string, c: KbConfig): string {
  const path = knowledgeConfigPath(root);
  writeText(
    path,
    serializeSections(
      "# Knowledge: tree = agent-facing slivers. existing = product docs to link (read-only). Not tickets.",
      {
        tree: { path: c.tree || KNOWLEDGE_TREE },
        existing: { repo: c.existing.repo.join(", "), other: c.existing.other },
      },
      { keepEmpty: true },
    ),
  );
  return path;
}

export function defaultKb(root: string): KbConfig {
  return { tree: KNOWLEDGE_TREE, existing: { repo: detectRepoSources(root), other: "" } };
}

export function knowledgeIndexPath(root: string, tree = KNOWLEDGE_TREE): string {
  return join(root, tree, "index.md");
}

function indexBody(existing: string[]): string {
  const links = existing.length
    ? existing.map((d) => `- [${d}](../${d}/)`).join("\n")
    : "_None detected. Add links here when you find product docs._";
  return [
    "# Knowledge",
    "",
    "Short, agent-facing slivers for how this product works. Fill as you go.",
    "Existing product docs stay where they are — link out, do not copy them in.",
    "",
    "## Existing docs",
    "",
    links,
    "",
  ].join("\n");
}

/** Create `knowledge/` + index and record detected Existing docs. Idempotent. */
export function seedKnowledge(root: string, cfg?: KbConfig): { configPath: string; indexPath: string; existing: string[] } {
  const kb = cfg ?? loadKb(root) ?? defaultKb(root);
  if (!kb.existing.repo.length) kb.existing.repo = detectRepoSources(root);
  kb.tree = kb.tree || KNOWLEDGE_TREE;
  ensureDir(join(root, kb.tree));
  const indexPath = knowledgeIndexPath(root, kb.tree);
  writeFileIfAbsent(indexPath, indexBody(kb.existing.repo));
  const configPath = saveKb(root, kb);
  return { configPath, indexPath, existing: kb.existing.repo };
}

export function saveSecretEnv(root: string, key: string, value: string): string {
  const path = secretsPath(root);
  const lines = (readTextIfExists(path) || "# HT Stack secrets — gitignored. Never commit.\n").split("\n");
  const i = lines.findIndex((l) => new RegExp(`^\\s*${key}\\s*=`).test(l));
  if (i >= 0) lines[i] = `${key}=${value}`;
  else {
    if (lines[lines.length - 1] === "") lines.pop();
    lines.push(`${key}=${value}`, "");
  }
  writeText(path, lines.join("\n"));
  return path;
}

export type KbCheck = { id: string; level: "ok" | "warn" | "fail"; detail: string; hint?: string };

export function checkKb(root: string): KbCheck[] {
  const kb = loadKb(root);
  if (!kb) {
    return [{ id: "knowledge", level: "fail", detail: ".hts/knowledge.yaml missing", hint: "run `hts enable knowledge`" }];
  }
  const checks: KbCheck[] = [];
  const tree = kb.tree || KNOWLEDGE_TREE;
  const index = knowledgeIndexPath(root, tree);
  checks.push(
    pathExists(index)
      ? { id: "knowledge:tree", level: "ok", detail: `${tree}/ (agent-facing slivers)` }
      : { id: "knowledge:tree", level: "fail", detail: `${tree}/index.md missing`, hint: "run `hts enable knowledge` or `hts discover`" },
  );
  const missing = kb.existing.repo.filter((p) => !pathExists(join(root, p)));
  checks.push(
    missing.length
      ? { id: "knowledge:existing", level: "warn", detail: `linked Existing docs missing: ${missing.join(", ")}`, hint: "fix `repo:` under `existing:` in .hts/knowledge.yaml" }
      : kb.existing.repo.length
        ? { id: "knowledge:existing", level: "ok", detail: `links to ${kb.existing.repo.join(", ")}` }
        : { id: "knowledge:existing", level: "ok", detail: "no Existing docs linked (fine for greenfield)" },
  );
  return checks;
}
