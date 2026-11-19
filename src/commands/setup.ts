import { HtsError, usageError } from "../lib/errors.ts";
import { out } from "../lib/color.ts";
import { join } from "node:path";
import { findGitRoot } from "../lib/git.ts";
import { packageRoot, pathExists, readText, readTextIfExists, writeText, ensureDir } from "../lib/fs.ts";
import type { CommandResult, GlobalFlags, HarnessName } from "../lib/types.ts";
import { HARNESSES } from "../lib/types.ts";

function parseHarnesses(args: string[]): HarnessName[] {
  const names = args.filter((a) => !a.startsWith("-"));
  if (!names.length) {
    throw usageError("missing harness", `usage: hts setup <${HARNESSES.join("|")}> [more…]`);
  }
  for (const n of names) {
    if (!(HARNESSES as readonly string[]).includes(n)) {
      throw usageError(`unknown harness '${n}'`, `known harnesses: ${HARNESSES.join(", ")}`);
    }
  }
  return [...new Set(names)] as HarnessName[];
}


const KNOWLEDGE_MARK = "ht-stack:knowledge";
const KNOWLEDGE_BLOCK = [
  `<!-- ${KNOWLEDGE_MARK} -->`,
  "Read [`knowledge/index.md`](knowledge/index.md) first. That tree is HT Stack Knowledge: short slivers plus links to existing product docs. Do not copy those docs in.",
  `<!-- /${KNOWLEDGE_MARK} -->`,
  "",
].join("\n");

function injectKnowledgePointer(file: string, written: string[]): void {
  const cur = readTextIfExists(file) || "";
  if (cur.includes(KNOWLEDGE_MARK)) return;
  const stub = `# Agent instructions\n\n${KNOWLEDGE_BLOCK}`;
  writeText(file, cur.trim() ? `${cur.trimEnd()}\n\n${KNOWLEDGE_BLOCK}` : stub);
  written.push(file);
}

export async function cmdSetup(flags: GlobalFlags, args: string[]): Promise<CommandResult> {
  const harnesses = parseHarnesses(args);
  const root = findGitRoot(flags.cwd) || flags.cwd;
  const written: string[] = [];

  const skillSrc = join(packageRoot(), "templates", "agents", "hts", "SKILL.md");
  if (!pathExists(skillSrc)) {
    throw new HtsError(`skill template missing at ${skillSrc}`, { hint: "reinstall hts — templates ship with the CLI" });
  }
  const skillBody = readText(skillSrc);

  for (const harness of harnesses) {

  if (harness === "cursor" || harness === "t3") {
    const dest = join(root, ".agents", "skills", "hts", "SKILL.md");
    ensureDir(join(dest, ".."));
    writeText(dest, skillBody);
    written.push(dest);

    const ruleDest = join(root, ".cursor", "rules", "hts.mdc");
    writeText(
      ruleDest,
      [
        "---",
        "description: Prefer HT Stack (hts) CLI for AI-process setup in this repo",
        "globs:",
        "alwaysApply: true",
        "---",
        "",
        "# HT Stack",
        "",
        "Use `hts` for init/enable/doctor/prime/setup. Run `hts prime` for factory context.",
        "Do not commit secrets. Prefer `.beads/config.local.yaml` for local Linear keys.",
        "",
      ].join("\n"),
    );
    written.push(ruleDest);
    injectKnowledgePointer(join(root, "AGENTS.md"), written);
  }

  if (harness === "claude") {
    const dest = join(root, ".claude", "skills", "hts", "SKILL.md");
    writeText(dest, skillBody);
    written.push(dest);
    injectKnowledgePointer(join(root, "CLAUDE.md"), written);
  }

  if (harness === "codex") {
    injectKnowledgePointer(join(root, "AGENTS.md"), written);
    const dest = join(root, ".agents", "skills", "hts", "SKILL.md");
    writeText(dest, skillBody);
    written.push(dest);
    const agents = join(root, ".agents", "skills", "hts", "agents", "openai.yaml");
    writeText(
      agents,
      ["interface:", "  display_name: HT Stack", "  short_description: hts CLI for AI-process setup", ""].join(
        "\n",
      ),
    );
    written.push(agents);
  }
  }

  const files = [...new Set(written)];
  return {
    ok: true,
    command: "setup",
    message: [
      `${out.green("✓")} Configured ${harnesses.map((h) => out.bold(h)).join(", ")} adapter${harnesses.length > 1 ? "s" : ""}`,
      ...files.map((w) => `  ${out.dim("·")} ${w}`),
    ].join("\n"),
    data: { root, harnesses, written: files },
    next: ["hts prime", "hts doctor"],
  };
}
