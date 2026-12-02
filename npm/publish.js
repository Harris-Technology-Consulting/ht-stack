#!/usr/bin/env node
"use strict";

/**
 * Publish platform packages + the meta package to GitHub Packages.
 *
 * Requires:
 *   NODE_AUTH_TOKEN or GH_TOKEN / GITHUB_TOKEN with write:packages
 *   Built assets in dist/hts-{darwin,linux}-{arm64,x64}
 *
 * Usage:
 *   node npm/publish.js
 */

const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawnSync } = require("node:child_process");

const ROOT = path.join(__dirname, "..");
const VERSION = require(path.join(ROOT, "package.json")).version;
const SCOPE = "@harris-technology-consulting";
const META = `${SCOPE}/ht-stack`;

const PLATFORMS = [
  { npmOs: "darwin", npmCpu: "arm64", asset: "hts-darwin-arm64" },
  { npmOs: "darwin", npmCpu: "x64", asset: "hts-darwin-x64" },
  { npmOs: "linux", npmCpu: "arm64", asset: "hts-linux-arm64" },
  { npmOs: "linux", npmCpu: "x64", asset: "hts-linux-x64" },
];

function die(msg) {
  console.error(msg);
  process.exit(1);
}

function run(cmd, args, opts = {}) {
  const res = spawnSync(cmd, args, { stdio: "inherit", ...opts });
  if (res.status !== 0) {
    die(`command failed: ${cmd} ${args.join(" ")}`);
  }
}

const token = process.env.NODE_AUTH_TOKEN || process.env.GH_TOKEN || process.env.GITHUB_TOKEN;
if (!token) {
  die("Set NODE_AUTH_TOKEN (or GH_TOKEN) with write:packages before publishing.");
}

const npmrc = path.join(os.homedir(), ".npmrc-ht-stack-publish");
fs.writeFileSync(
  npmrc,
  [
    `${SCOPE}:registry=https://npm.pkg.github.com`,
    `//npm.pkg.github.com/:_authToken=${token}`,
    "",
  ].join("\n"),
  { mode: 0o600 },
);

const staging = fs.mkdtempSync(path.join(os.tmpdir(), "hts-npm-"));
console.log(`staging: ${staging}`);

for (const p of PLATFORMS) {
  const asset = path.join(ROOT, "dist", p.asset);
  if (!fs.existsSync(asset)) {
    die(`missing ${asset} — build release assets first`);
  }
  const name = `${SCOPE}/ht-stack-${p.npmOs}-${p.npmCpu}`;
  const dir = path.join(staging, `ht-stack-${p.npmOs}-${p.npmCpu}`);
  fs.mkdirSync(path.join(dir, "bin"), { recursive: true });
  fs.copyFileSync(asset, path.join(dir, "bin", "hts"));
  fs.chmodSync(path.join(dir, "bin", "hts"), 0o755);
  fs.writeFileSync(
    path.join(dir, "package.json"),
    JSON.stringify(
      {
        name,
        version: VERSION,
        description: `hts binary for ${p.npmOs}-${p.npmCpu}`,
        os: [p.npmOs],
        cpu: [p.npmCpu],
        files: ["bin/"],
        bin: { hts: "bin/hts" },
        license: "UNLICENSED",
        repository: {
          type: "git",
          url: "https://github.com/Harris-Technology-Consulting/ht-stack.git",
        },
        publishConfig: {
          registry: "https://npm.pkg.github.com",
          access: "restricted",
        },
      },
      null,
      2,
    ) + "\n",
  );
  console.log(`publishing ${name}@${VERSION}`);
  run("npm", ["publish", "--userconfig", npmrc], { cwd: dir });
}

console.log(`publishing ${META}@${VERSION}`);
run("npm", ["publish", "--userconfig", npmrc], { cwd: ROOT });

try {
  fs.unlinkSync(npmrc);
} catch {
  // ignore
}
console.log("done");
