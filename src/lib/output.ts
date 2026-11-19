import { err, out } from "./color.ts";
import { HtsError } from "./errors.ts";
import type { CommandResult, GlobalFlags } from "./types.ts";

export function warn(message: string): void {
  console.error(`${err.yellow(err.bold("warning:"))} ${message}`);
}

export function printError(message: string, hint?: string): void {
  console.error(`${err.red(err.bold("error:"))} ${message}`);
  if (hint) console.error(`  ${err.dim("hint:")} ${hint}`);
}

/** Prints a command result. A result with ok=false (e.g. doctor failures) exits 1 without an extra error line. */
export function emit(flags: GlobalFlags, result: CommandResult): void {
  if (!result.ok) process.exitCode = 1;
  if (flags.json) {
    console.log(JSON.stringify(result, null, 2));
    return;
  }
  for (const w of result.warnings ?? []) warn(w);
  console.log(result.message);
  if (result.next?.length) {
    console.log("");
    console.log(out.bold("Next:"));
    for (const step of result.next) console.log(`  ${out.cyan(step)}`);
  }
}

export function fail(flags: GlobalFlags, command: string, error: unknown): never {
  const isHts = error instanceof HtsError;
  const message = error instanceof Error ? error.message : String(error);
  const hint = isHts ? error.hint : undefined;
  const code = isHts ? error.exitCode : 1;
  if (flags.json) {
    console.log(JSON.stringify({ ok: false, command, message, ...(hint ? { hint } : {}) }, null, 2));
  } else {
    printError(message, hint);
    if (!isHts && error instanceof Error && process.env.HTS_DEBUG && error.stack) {
      console.error(err.gray(error.stack));
    }
  }
  process.exit(code);
}
