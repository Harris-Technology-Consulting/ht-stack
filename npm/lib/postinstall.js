"use strict";

const fs = require("node:fs");
const { resolveBinary, platformKey } = require("./resolve");

const bin = resolveBinary();
if (bin) {
  try {
    fs.chmodSync(bin, 0o755);
  } catch {
    // ignore chmod failures on exotic filesystems
  }
  process.exit(0);
}

const key = platformKey();
console.warn(
  `hts: no binary for ${key}. Supported: darwin-arm64, darwin-x64, linux-arm64, linux-x64.`,
);
console.warn(
  "hts: if this is a supported platform, check that optionalDependencies installed from GitHub Packages.",
);
// Do not fail the whole install — CI on unsupported hosts should still resolve the package.
process.exit(0);
