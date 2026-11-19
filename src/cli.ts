#!/usr/bin/env bun
import { resolve } from "node:path";
import { cmdInit } from "./commands/init.ts";
import { cmdEnable } from "./commands/enable.ts";
import { cmdDoctor } from "./commands/doctor.ts";
import { cmdPrime } from "./commands/prime.ts";
import { cmdSetup } from "./commands/setup.ts";
import { cmdDiscover } from "./commands/discover.ts";
import { cmdSync } from "./commands/sync.ts";
import { emit, fail } from "./lib/output.ts";
import { out } from "./lib/color.ts";
import { usageError } from "./lib/errors.ts";
import type { GlobalFlags } from "./lib/types.ts";

const VERSION = "0.1.0";

const HELP = `hts — HT Stack CLI v${VERSION}

Usage:
  hts <command> [args] [flags]

Commands:
  init                 Interactive setup in a local checkout (path, harness, modules)
  enable <modules...>  Turn modules on (idempotent)
  discover             Discovery-first intake scaffold
  doctor               Healthcheck
  prime                Print factory context for agents
  setup <harness...>   Install agent adapters (cursor claude codex t3)
  sync                 Sync beads with Linear (--pull | --push | --dry-run)
  version              Print version
  help                 Show help

Flags:
  --json               Machine-readable output
  -C, --cwd <path>     Working directory
  -f, --profile <file> Profile path for non-interactive init
  --headless           Non-interactive (tests/CI; prefer a local folder)
  -h, --help           Show help

Examples:
  hts init                    # run inside the tenant checkout
  hts doctor --json
`;

const COMMANDS = ["init", "enable", "discover", "doctor", "prime", "setup", "sync", "version", "help"];

function suggest(command: string): string {
  const close = COMMANDS.find((c) => c.startsWith(command.slice(0, 2)));
  return close ? `did you mean \`hts ${close}\`? Run \`hts help\` for all commands` : "run `hts help` for all commands";
}

function colorHelp(text: string): string {
  return text
    .split("\n")
    .map((line) => {
      if (/^(Usage|Commands|Flags|Examples):$/.test(line)) return out.bold(line);
      if (line.startsWith("hts —")) return out.bold(out.cyan(line));
      const m = /^(  )(\S.*?)(\s{2,})(.*)$/.exec(line);
      if (m) return `${m[1]}${out.cyan(m[2])}${m[3]}${out.dim(m[4])}`;
      return line;
    })
    .join("\n");
}

function parseGlobal(argv: string[]): { flags: GlobalFlags; command?: string; args: string[] } {
  const flags: GlobalFlags = {
    json: false,
    headless: false,
    help: false,
    cwd: process.cwd(),
  };
  const positional: string[] = [];

  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]!;
    if (a === "--json") flags.json = true;
    else if (a === "--headless") flags.headless = true;
    else if (a === "-h" || a === "--help") flags.help = true;
    else if (a === "-C" || a === "--cwd") {
      const v = argv[++i];
      if (!v) throw usageError(`${a} requires a path`, `e.g. hts ${a} ../my-repo init`);
      flags.cwd = resolve(v);
    } else if (a === "-f" || a === "--profile") {
      const v = argv[++i];
      if (!v) throw usageError(`${a} requires a file`, `e.g. hts init --headless ${a} profile.yaml`);
      flags.profile = resolve(flags.cwd, v);
    } else if (a.startsWith("-") && positional[0] === "sync") {
      positional.push(a);
    } else if (a.startsWith("-")) {
      throw usageError(`unknown flag '${a}'`, "run `hts help` for the list of flags");
    } else {
      positional.push(a);
    }
  }

  const [command, ...args] = positional;
  return { flags, command, args };
}

async function main(): Promise<void> {
  let flags: GlobalFlags;
  let command: string | undefined;
  let args: string[];
  try {
    ({ flags, command, args } = parseGlobal(process.argv.slice(2)));
  } catch (e) {
    fail({ json: process.argv.includes("--json"), headless: false, help: false, cwd: process.cwd() }, "args", e);
  }

  if (flags.help || !command || command === "help") {
    if (flags.json) {
      emit(flags, { ok: true, command: "help", message: HELP, data: { version: VERSION } });
    } else {
      console.log(colorHelp(HELP));
    }
    return;
  }

  if (command === "version" || command === "--version" || command === "-v") {
    emit(flags, { ok: true, command: "version", message: VERSION, data: { version: VERSION } });
    return;
  }

  try {
    switch (command) {
      case "init":
        emit(flags, await cmdInit(flags, args));
        break;
      case "enable":
        emit(flags, await cmdEnable(flags, args));
        break;
      case "doctor":
        emit(flags, await cmdDoctor(flags, args));
        break;
      case "prime": {
        const result = await cmdPrime(flags, args);
        if (flags.json) emit(flags, result);
        // text mode already printed by cmdPrime
        break;
      }
      case "setup":
        emit(flags, await cmdSetup(flags, args));
        break;
      case "sync":
        emit(flags, await cmdSync(flags, args));
        break;
      case "discover":
        emit(flags, await cmdDiscover(flags, args));
        break;
      default:
        throw usageError(`unknown command '${command}'`, suggest(command));
    }
  } catch (e) {
    fail(flags, command, e);
  }
}

await main();
