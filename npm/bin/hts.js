#!/usr/bin/env node
"use strict";

const os = require("node:os");
const { spawnSync } = require("node:child_process");
const { resolveBinary } = require("../lib/resolve");

const bin = resolveBinary();
if (!bin) {
  console.error(
    "hts: no platform binary found. Reinstall @harris-technology-consulting/ht-stack, or run scripts/install.sh / link-local.sh.",
  );
  process.exit(1);
}

const result = spawnSync(bin, process.argv.slice(2), { stdio: "inherit" });
if (result.error) {
  console.error(`hts: failed to run ${bin}: ${result.error.message}`);
  process.exit(1);
}
// Killed by a signal: exit the way a shell reports it (128 + signal number), not a bare 1.
if (result.signal) {
  const num = os.constants.signals[result.signal];
  process.exit(num ? 128 + num : 1);
}
process.exit(result.status ?? 1);
