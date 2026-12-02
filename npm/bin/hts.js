#!/usr/bin/env node
"use strict";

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
process.exit(result.status ?? 1);
