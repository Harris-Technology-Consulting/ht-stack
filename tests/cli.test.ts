import { describe, expect, test } from "bun:test";
import { mkdtempSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const root = join(import.meta.dir, "..");
const hts = async (cwd: string, args: string[], env: Record<string, string> = {}) => {
  const proc = Bun.spawn(["bun", join(root, "src/cli.ts"), ...args], {
    cwd,
    env: { ...process.env, ...env },
    stdout: "pipe",
    stderr: "pipe",
  });
  const [stdout, stderr, exitCode] = await Promise.all([
    new Response(proc.stdout).text(),
    new Response(proc.stderr).text(),
    proc.exited,
  ]);
  return { stdout, stderr, exitCode };
};

describe("hts cli stub", () => {
  test("unknown command is a usage error with a hint", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    const res = await hts(dir, ["doctr"]);
    expect(res.exitCode).toBe(2);
    expect(res.stderr).toContain("error: unknown command 'doctr'");
    expect(res.stderr).toContain("hts doctor");
  });

  test("unknown module lists known modules", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    const res = await hts(dir, ["enable", "nope"]);
    expect(res.exitCode).toBe(2);
    expect(res.stderr).toContain("unknown module 'nope'");
    expect(res.stderr).toContain("known modules:");
  });

  test("no ANSI codes when output is not a TTY", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    const res = await hts(dir, ["doctor"]);
    expect(res.stdout).not.toContain("\x1b[");
  });

  test("version --json", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    const res = await hts(dir, ["version", "--json"]);
    expect(res.exitCode).toBe(0);
    const json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(json.data.version).toBe("0.1.0");
  });


  test("gitlab forge is first-class in doctor (no unimplemented warning)", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    const cfg = readFileSync(join(dir, ".hts", "config.yaml"), "utf8").replace(
      /forge:\s*\w+/,
      "forge: gitlab",
    );
    writeFileSync(join(dir, ".hts", "config.yaml"), cfg);
    const res = await hts(dir, ["doctor", "--json"]);
    expect(res.exitCode).toBe(0);
    expect(res.stdout).not.toContain("only github is implemented");
    const json = JSON.parse(res.stdout);
    const forgeChecks = json.data.checks.filter((c: { id: string }) => c.id.startsWith("forge:"));
    expect(forgeChecks.length).toBeGreaterThan(0);
  });

  test("init writes tenant preference + secret example", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    const res = await hts(dir, ["init", "--json"]);
    expect(res.exitCode).toBe(0);
    const json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(json.data.preference.ownership).toBe("client");
    expect(existsSync(join(dir, ".hts", "config.yaml"))).toBe(true);
    expect(existsSync(join(dir, ".hts", "secrets.env.example"))).toBe(true);
    expect(existsSync(join(dir, "hts.stack.yaml"))).toBe(true);
    const gi = readFileSync(join(dir, ".gitignore"), "utf8");
    expect(gi).toContain(".hts/secrets.env");
    expect(gi).toContain(".beads/config.local.yaml");
  });

  test("init + enable + doctor", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    let res = await hts(dir, ["init", "--json"]);
    expect(res.exitCode).toBe(0);
    let json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(json.data.manifestCreated).toBe(true);

    res = await hts(dir, ["enable", "knowledge", "--json"]);
    expect(res.exitCode).toBe(0);
    json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(json.data.modules).toContain("knowledge");

    res = await hts(dir, ["doctor", "--json"]);
    expect(res.exitCode).toBe(0);
    json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(json.data.enabledModules).toEqual(expect.arrayContaining(["knowledge"]));
    expect(json.data.preference.harnesses).toEqual(["cursor"]);
    // doctor must not echo secret values even if file exists
    writeFileSync(join(dir, ".hts", "secrets.env"), "NOTION_API_KEY=super-secret-value\n");
    res = await hts(dir, ["doctor", "--json"]);
    expect(res.stdout).not.toContain("super-secret-value");
    json = JSON.parse(res.stdout);
    expect(json.data.secrets.some((s: { id: string; present: boolean }) => s.id === "hts_secrets_file" && s.present)).toBe(
      true,
    );
  });

  test("enable data scaffolds enrich-in-place config", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    const res = await hts(dir, ["enable", "data", "--json"]);
    expect(res.exitCode).toBe(0);
    const json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(existsSync(join(dir, ".hts", "data.yaml"))).toBe(true);
    expect(existsSync(join(dir, "docs", "data-enrichment.md"))).toBe(true);
    const doc = await hts(dir, ["doctor", "--json"]);
    const djson = JSON.parse(doc.stdout);
    expect(djson.data.enabledModules).toContain("data");
  });

  test("init --headless -f profile enables modules without TTY", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    const profile = join(dir, "profile.yaml");
    writeFileSync(
      profile,
      [
        "ownership: client",
        "harness: claude", // legacy single-harness key still accepted
        "runner: local",
        "forge: github",
        "setup: true",
        "modules:",
        "  - docs",
        "",
      ].join("\n"),
    );
    const res = await hts(dir, ["init", "--headless", "-f", profile, "--json"]);
    expect(res.exitCode).toBe(0);
    const json = JSON.parse(res.stdout);
    expect(json.ok).toBe(true);
    expect(json.data.preference.ownership).toBe("client");
    expect(json.data.preference.harnesses).toEqual(["claude"]);
    expect(json.data.modules).toEqual(["knowledge"]);
    expect(existsSync(join(dir, ".hts", "knowledge.yaml"))).toBe(true);
    expect(existsSync(join(dir, ".claude", "skills", "hts", "SKILL.md"))).toBe(true);
  });
});


describe("multi-harness", () => {
  test("profile harnesses list sets up every harness", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    const profile = join(dir, "profile.yaml");
    writeFileSync(profile, ["ownership: client", "harnesses: [cursor, claude]", "setup: true", "modules:", "  - docs", ""].join("\n"));
    const res = await hts(dir, ["init", "--headless", "-f", profile, "--json"]);
    expect(res.exitCode).toBe(0);
    const json = JSON.parse(res.stdout);
    expect(json.data.preference.harnesses).toEqual(["cursor", "claude"]);
    expect(existsSync(join(dir, ".cursor", "rules", "hts.mdc"))).toBe(true);
    expect(existsSync(join(dir, ".claude", "skills", "hts", "SKILL.md"))).toBe(true);
    expect(readFileSync(join(dir, ".hts", "config.yaml"), "utf8")).toContain("harnesses: [cursor, claude]");
  });

  test("setup accepts several harnesses and rejects unknown ones", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    const ok = await hts(dir, ["setup", "claude", "codex", "--json"]);
    expect(JSON.parse(ok.stdout).data.harnesses).toEqual(["claude", "codex"]);
    const bad = await hts(dir, ["setup", "cursor", "vim"]);
    expect(bad.exitCode).toBe(2);
    expect(bad.stderr).toContain("unknown harness 'vim'");
  });
});

const hasBd = Boolean(Bun.which("bd"));
const bdTest = hasBd ? test : test.skip;
const BD_TIMEOUT = 60_000;
const bdIn = (cwd: string, args: string[]) => Bun.spawnSync(["bd", ...args], { cwd }).stdout.toString().trim();

describe("lifecycle (beads + Linear)", () => {
  bdTest(
    "legacy linear module maps to lifecycle and flags missing Linear settings",
    async () => {
      const dir = mkdtempSync(join(tmpdir(), "hts-"));
      await hts(dir, ["init", "--json"]);
      const en = JSON.parse((await hts(dir, ["enable", "linear", "--json"])).stdout);
      expect(en.data.modules).toEqual(["lifecycle"]);
      expect(en.warnings.join(" ")).toContain("now part of `lifecycle`");
      expect(existsSync(join(dir, ".beads", "metadata.json"))).toBe(true);
      const res = await hts(dir, ["doctor", "--json"], { LINEAR_API_KEY: "", LINEAR_TEAM_ID: "" });
      expect(res.exitCode).toBe(1);
      const fails = JSON.parse(res.stdout).data.checks.filter((c: { level: string }) => c.level === "fail").map((c: { id: string }) => c.id);
      expect(fails).toEqual(["lifecycle:linear", "secret:linear"]);
    },
    BD_TIMEOUT,
  );

  bdTest(
    "profile with linear team: bd initialized, config applied, bd's commit undone, env key satisfies doctor",
    async () => {
      const dir = mkdtempSync(join(tmpdir(), "hts-"));
      Bun.spawnSync(["git", "init", "-q"], { cwd: dir });
      writeFileSync(join(dir, "README.md"), "# client\n");
      Bun.spawnSync(["git", "add", "-A"], { cwd: dir });
      Bun.spawnSync(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "existing"], { cwd: dir });
      const head = Bun.spawnSync(["git", "rev-parse", "HEAD"], { cwd: dir }).stdout.toString().trim();

      const profile = join(dir, "profile.yaml");
      writeFileSync(
        profile,
        ["ownership: client", "harnesses: [claude]", "linear:", '  team_id: "team-uuid-123"', "store:", '  type: "none"', "setup: false", "modules:", "  - sdlc", "  - docs", ""].join("\n"),
      );
      const res = await hts(dir, ["init", "--headless", "-f", profile, "--json"]);
      expect(res.exitCode).toBe(0);
      expect(JSON.parse(res.stdout).data.modules).toEqual(["lifecycle", "knowledge"]);

      expect(Bun.spawnSync(["git", "rev-parse", "HEAD"], { cwd: dir }).stdout.toString().trim()).toBe(head);
      expect(readFileSync(join(dir, ".hts", "lifecycle.yaml"), "utf8")).toContain('team_id: "team-uuid-123"');
      expect(bdIn(dir, ["config", "get", "linear.team_id"])).toBe("team-uuid-123");
      expect(bdIn(dir, ["config", "get", "linear.outbound_state_map.in_progress"])).toBe("In Progress");

      const noKey = JSON.parse((await hts(dir, ["doctor", "--json"], { LINEAR_API_KEY: "" })).stdout);
      expect(noKey.data.checks.find((c: { id: string }) => c.id === "secret:linear").level).toBe("fail");
      const withKey = await hts(dir, ["doctor", "--json"], { LINEAR_API_KEY: "lin_api_secret_xyz" });
      expect(withKey.stdout).not.toContain("lin_api_secret_xyz");
      expect(JSON.parse(withKey.stdout).ok).toBe(true);
    },
    BD_TIMEOUT,
  );

  test("sync without lifecycle is a usage error", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    const res = await hts(dir, ["sync", "--dry-run"]);
    expect(res.exitCode).toBe(2);
    expect(res.stderr).toContain("lifecycle is not enabled");
  });
});

describe("knowledge", () => {
  test("detects existing repo knowledge and maps legacy docs/notion to knowledge", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    Bun.spawnSync(["mkdir", "-p", join(dir, "handbook", "runbooks")]);
    writeFileSync(join(dir, "handbook", "runbooks", "recon.md"), "# Recon\n");
    writeFileSync(join(dir, "mkdocs.yml"), "site_name: x\ndocs_dir: handbook\n");
    const en = JSON.parse((await hts(dir, ["enable", "docs", "notion", "--json"])).stdout);
    expect(en.data.modules).toEqual(["knowledge"]);
    expect(en.warnings.join(" ")).toContain("now part of `knowledge`");
    const kb = readFileSync(join(dir, ".hts", "knowledge.yaml"), "utf8");
    expect(kb).toContain("handbook");
    expect(existsSync(join(dir, "knowledge", "index.md"))).toBe(true);
  });

  test("doctor is ok with knowledge tree; prime points at knowledge/", async () => {
    const dir = mkdtempSync(join(tmpdir(), "hts-"));
    await hts(dir, ["init", "--json"]);
    await hts(dir, ["enable", "knowledge", "--json"]);
    const doc = JSON.parse((await hts(dir, ["doctor", "--json"])).stdout);
    expect(doc.ok).toBe(true);
    expect(doc.data.checks.some((c: { id: string; level: string }) => c.id === "knowledge:tree" && c.level === "ok")).toBe(true);
    const prime = await hts(dir, ["prime"]);
    expect(prime.stdout).toContain("knowledge/index.md");
  });
});
