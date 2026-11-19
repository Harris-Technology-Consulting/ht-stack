import { spawnSync } from "node:child_process";
import { join } from "node:path";
import { runGit } from "./git.ts";
import { readTextIfExists, writeText, ensureDir } from "./fs.ts";
import { secretsPath, type ForgeName, FORGES } from "./tenant.ts";
import { parseSections, serializeSections } from "./sections.ts";

export type ForgeRemote = {
  forge: ForgeName | "unknown";
  host: string;
  owner: string;
  name: string;
  url: string;
};

export type ForgeAuthCheck = {
  id: string;
  level: "ok" | "warn" | "fail";
  detail: string;
  hint?: string;
};

export const forgeConfigPath = (root: string) => join(root, ".hts", "forge.yaml");

/** Parse a git remote URL into forge + owner/name. */
export function parseRemoteUrl(url: string): ForgeRemote {
  const trimmed = url.trim();
  let host = "";
  let path = "";

  const ssh = /^(?:ssh:\/\/)?git@([^:\/]+)[:\/](.+?)(?:\.git)?$/i.exec(trimmed);
  const https = /^https?:\/\/([^\/]+)\/(.+?)(?:\.git)?$/i.exec(trimmed);
  if (ssh) {
    host = ssh[1]!.toLowerCase();
    path = ssh[2]!;
  } else if (https) {
    host = https[1]!.toLowerCase();
    path = https[2]!;
  } else {
    return { forge: "unknown", host: "", owner: "", name: "", url: trimmed };
  }

  const parts = path.replace(/^\/+/, "").split("/").filter(Boolean);
  const name = (parts.pop() || "").replace(/\.git$/i, "");
  const owner = parts.join("/");
  return { forge: forgeFromHost(host), host, owner, name, url: trimmed };
}

export function forgeFromHost(host: string): ForgeName | "unknown" {
  const h = host.toLowerCase();
  if (h === "github.com" || h.endsWith(".github.com")) return "github";
  if (h === "gitlab.com" || h.includes("gitlab")) return "gitlab";
  if (h === "bitbucket.org" || h.includes("bitbucket")) return "bitbucket";
  return "unknown";
}

export function originUrl(root: string): string | null {
  const res = runGit(["remote", "get-url", "origin"], root);
  if (res.ok && res.stdout) return res.stdout;
  const list = runGit(["remote", "-v"], root);
  if (!list.ok || !list.stdout) return null;
  const line = list.stdout.split("\n").find((l) => /\(fetch\)/.test(l));
  if (!line) return null;
  const m = /^\S+\s+(\S+)/.exec(line);
  return m?.[1] ?? null;
}

export function detectForgeRemote(root: string): ForgeRemote | null {
  const url = originUrl(root);
  if (!url) return null;
  return parseRemoteUrl(url);
}

function hasCmd(cmd: string, args: string[] = ["--version"]): boolean {
  return spawnSync(cmd, args, { encoding: "utf8" }).status === 0;
}

function envOrSecretsHas(root: string, keys: string[]): boolean {
  for (const k of keys) {
    const v = process.env[k];
    if (typeof v === "string" && v.length > 0) return true;
  }
  const raw = readTextIfExists(secretsPath(root)) || "";
  return keys.some((k) => new RegExp(`^${k}=.`, "m").test(raw));
}

/** Presence-only auth checks for the chosen forge. Never returns secret values. */
export function checkForgeAuth(root: string, forge: ForgeName): ForgeAuthCheck[] {
  switch (forge) {
    case "github": {
      const cli = hasCmd("gh");
      const token = envOrSecretsHas(root, ["GITHUB_TOKEN", "GH_TOKEN"]);
      if (cli) return [{ id: "forge:auth", level: "ok", detail: "GitHub: `gh` CLI available" }];
      if (token) return [{ id: "forge:auth", level: "ok", detail: "GitHub: token present (value not shown)" }];
      return [
        {
          id: "forge:auth",
          level: "warn",
          detail: "GitHub: no `gh` CLI or GITHUB_TOKEN/GH_TOKEN",
          hint: "install GitHub CLI (`gh auth login`) or set GITHUB_TOKEN in env / .hts/secrets.env",
        },
      ];
    }
    case "gitlab": {
      const cli = hasCmd("glab");
      const token = envOrSecretsHas(root, ["GITLAB_TOKEN", "GL_TOKEN", "GITLAB_ACCESS_TOKEN"]);
      if (cli) return [{ id: "forge:auth", level: "ok", detail: "GitLab: `glab` CLI available" }];
      if (token) return [{ id: "forge:auth", level: "ok", detail: "GitLab: token present (value not shown)" }];
      return [
        {
          id: "forge:auth",
          level: "warn",
          detail: "GitLab: no `glab` CLI or GITLAB_TOKEN",
          hint: "install GitLab CLI (`glab auth login`) or set GITLAB_TOKEN in env / .hts/secrets.env",
        },
      ];
    }
    case "bitbucket": {
      const token = envOrSecretsHas(root, [
        "BITBUCKET_TOKEN",
        "BITBUCKET_ACCESS_TOKEN",
        "BITBUCKET_APP_PASSWORD",
      ]);
      if (token) {
        return [{ id: "forge:auth", level: "ok", detail: "Bitbucket: token/app password present (value not shown)" }];
      }
      return [
        {
          id: "forge:auth",
          level: "warn",
          detail: "Bitbucket: no BITBUCKET_TOKEN / BITBUCKET_APP_PASSWORD",
          hint: "set BITBUCKET_TOKEN or BITBUCKET_APP_PASSWORD (+ BITBUCKET_USERNAME) in env / .hts/secrets.env",
        },
      ];
    }
  }
}

export function checkForge(root: string, forge: ForgeName): ForgeAuthCheck[] {
  const checks: ForgeAuthCheck[] = [];
  const detected = detectForgeRemote(root);
  if (detected && detected.forge !== "unknown") {
    const label = `${detected.forge}:${detected.owner}/${detected.name}`;
    if (detected.forge === forge) {
      checks.push({ id: "forge:remote", level: "ok", detail: `origin → ${label}` });
    } else {
      checks.push({
        id: "forge:remote",
        level: "warn",
        detail: `preference forge=${forge} but origin looks like ${label}`,
        hint: "rerun `hts init` or set forge to match origin in .hts/config.yaml",
      });
    }
  } else if (detected?.url) {
    checks.push({
      id: "forge:remote",
      level: "warn",
      detail: `origin present but host not recognized as github/gitlab/bitbucket (${detected.host || detected.url})`,
      hint: "set forge manually in .hts/config.yaml; self-hosted hosts need forge preference set explicitly",
    });
  } else {
    checks.push({
      id: "forge:remote",
      level: "warn",
      detail: "no git origin remote yet",
      hint: "add `git remote add origin <url>` when the tenant repo is on a forge",
    });
  }
  checks.push(...checkForgeAuth(root, forge));
  return checks;
}

export function saveForgeRemote(root: string, remote: ForgeRemote): string {
  ensureDir(join(root, ".hts"));
  const path = forgeConfigPath(root);
  const { sections } = parseSections(readTextIfExists(path) || "");
  sections.forge = {
    ...sections.forge,
    name: remote.forge === "unknown" ? "" : remote.forge,
    host: remote.host,
    owner: remote.owner,
    repo: remote.name,
    url: remote.url,
  };
  writeText(
    path,
    serializeSections(
      "# Detected git forge remote (no secrets). Preference forge lives in .hts/config.yaml.",
      sections,
    ),
  );
  return path;
}

export function isForgeName(v: string): v is ForgeName {
  return (FORGES as readonly string[]).includes(v);
}
