"use strict";

const fs = require("node:fs");
const path = require("node:path");

const PLATFORM_PACKAGES = {
  "darwin-arm64": "@harris-technology-consulting/ht-stack-darwin-arm64",
  "darwin-x64": "@harris-technology-consulting/ht-stack-darwin-x64",
  "linux-arm64": "@harris-technology-consulting/ht-stack-linux-arm64",
  "linux-x64": "@harris-technology-consulting/ht-stack-linux-x64",
};

function platformKey() {
  const os = process.platform;
  let arch = process.arch;
  if (arch === "amd64") arch = "x64";
  if (arch === "aarch64") arch = "arm64";
  return `${os}-${arch}`;
}

function resolveBinary() {
  const key = platformKey();
  const pkg = PLATFORM_PACKAGES[key];
  if (!pkg) {
    return null;
  }

  try {
    const pkgJson = require.resolve(`${pkg}/package.json`);
    const candidate = path.join(path.dirname(pkgJson), "bin", "hts");
    if (fs.existsSync(candidate)) {
      return candidate;
    }
  } catch {
    // optionalDependency may be missing on unsupported platforms
  }

  const vendor = path.join(__dirname, "..", "vendor", "hts");
  if (fs.existsSync(vendor)) {
    return vendor;
  }

  return null;
}

module.exports = { platformKey, resolveBinary, PLATFORM_PACKAGES };
