import { emitKeypressEvents } from "node:readline";
import { stdin as input, stdout as output } from "node:process";
import { out } from "./color.ts";
import { HtsError } from "./errors.ts";

export function canPrompt(flags: { headless: boolean; json: boolean }): boolean {
  return !flags.headless && !flags.json && Boolean(input.isTTY && output.isTTY);
}

export type Choice<T extends string> = { value: T; label?: string; hint?: string };
type Key = { name?: string; ctrl?: boolean; sequence?: string };

const toChoices = <T extends string>(choices: readonly (T | Choice<T>)[]): Choice<T>[] =>
  choices.map((c) => (typeof c === "string" ? { value: c } : c));

// ---------- pure state transitions (unit-tested) ----------

export type ListState = { cursor: number; selected: Set<number>; error?: string };

export function moveCursor(state: ListState, delta: number, length: number): ListState {
  return { ...state, cursor: (state.cursor + delta + length) % length, error: undefined };
}

export function toggleAt(state: ListState, index: number): ListState {
  const selected = new Set(state.selected);
  if (selected.has(index)) selected.delete(index);
  else selected.add(index);
  return { ...state, selected, error: undefined };
}

export function toggleAll(state: ListState, length: number): ListState {
  const all = state.selected.size === length;
  return { ...state, selected: new Set(all ? [] : Array.from({ length }, (_, i) => i)), error: undefined };
}

// ---------- terminal plumbing ----------

let keypressReady = false;

function cancel(): never {
  output.write("\x1b[?25h\n");
  throw new HtsError("setup cancelled", { hint: "rerun `hts init` when ready", exitCode: 130 });
}

/** Renders a frame, redraws in place on each key, and collapses to a one-line summary when done. */
function interact<T>(opts: {
  render: () => string[];
  onKey: (str: string | undefined, key: Key) => { done: true; value: T } | void;
  summary: (value: T) => string;
}): Promise<T> {
  if (!keypressReady) {
    emitKeypressEvents(input);
    keypressReady = true;
  }
  const width = () => Math.max(20, (output.columns || 80) - 1);
  let drawn = 0;
  const draw = (lines: string[]) => {
    // ESC[0A moves up one line in most terminals, so only move when the frame spans several lines.
    if (drawn > 1) output.write(`\x1b[${drawn - 1}A`);
    if (drawn > 0) output.write("\r\x1b[J");
    output.write(lines.map((l) => (visibleLength(l) > width() ? truncate(l, width()) : l)).join("\n"));
    drawn = lines.length;
  };

  return new Promise<T>((resolve, reject) => {
    const finish = (fn: () => void) => {
      input.off("keypress", handler);
      input.setRawMode?.(false);
      input.pause();
      output.write("\x1b[?25h");
      fn();
    };
    const handler = (str: string | undefined, key: Key = {}) => {
      if (key.ctrl && key.name === "c") {
        return finish(() => {
          try {
            cancel();
          } catch (e) {
            reject(e);
          }
        });
      }
      const result = opts.onKey(str, key);
      if (result) {
        draw([opts.summary(result.value)]);
        output.write("\n");
        drawn = 0;
        return finish(() => resolve(result.value));
      }
      draw(opts.render());
    };
    output.write("\x1b[?25l");
    input.setRawMode?.(true);
    input.resume();
    input.on("keypress", handler);
    draw(opts.render());
  });
}

const ANSI = /\x1b\[[0-9;]*m/g;
const visibleLength = (s: string) => s.replace(ANSI, "").length;
function truncate(s: string, max: number): string {
  const plain = s.replace(ANSI, "");
  return plain.length > max ? `${plain.slice(0, max - 1)}…` : s;
}

const question = (q: string) => `${out.cyan("?")} ${out.bold(q)}`;
const answered = (q: string, a: string) => `${out.green("✓")} ${out.bold(q)} ${out.dim("·")} ${out.cyan(a)}`;
const footer = (text: string) => out.dim(`  ${text}`);

// ---------- prompts ----------

export async function askText(q: string, defaultValue: string): Promise<string> {
  let value = "";
  return interact<string>({
    render: () => [
      `${question(q)} ${value ? value : out.dim(defaultValue || "")}${out.cyan("▏")}`,
      footer("type to edit · enter to continue"),
    ],
    onKey: (str, key) => {
      if (key.name === "return" || key.name === "enter") return { done: true, value: value.trim() || defaultValue };
      if (key.name === "backspace") value = value.slice(0, -1);
      else if (str && !key.ctrl && str >= " " && key.name !== "escape") value += str;
    },
    summary: (v) => answered(q, v || out.dim("(empty)")),
  });
}

export async function askChoice<T extends string>(
  q: string,
  choices: readonly (T | Choice<T>)[],
  defaultValue: T,
): Promise<T> {
  const items = toChoices(choices);
  let state: ListState = { cursor: Math.max(0, items.findIndex((c) => c.value === defaultValue)), selected: new Set() };
  return interact<T>({
    render: () => [
      question(q),
      ...items.map((c, i) => {
        const active = i === state.cursor;
        const label = c.label ?? c.value;
        return `${active ? out.cyan("❯") : " "} ${active ? out.cyan(label) : label}${c.hint ? out.dim(`  ${c.hint}`) : ""}`;
      }),
      footer("↑/↓ to move · enter to select"),
    ],
    onKey: (_str, key) => {
      if (key.name === "up" || key.name === "k") state = moveCursor(state, -1, items.length);
      else if (key.name === "down" || key.name === "j") state = moveCursor(state, 1, items.length);
      else if (key.name === "return" || key.name === "enter") return { done: true, value: items[state.cursor]!.value };
    },
    summary: (v) => answered(q, items.find((c) => c.value === v)?.label ?? v),
  });
}

export async function askMulti<T extends string>(
  q: string,
  choices: readonly (T | Choice<T>)[],
  defaults: readonly T[],
  opts: { min?: number } = {},
): Promise<T[]> {
  const items = toChoices(choices);
  let state: ListState = {
    cursor: 0,
    selected: new Set(items.flatMap((c, i) => (defaults.includes(c.value) ? [i] : []))),
  };
  const min = opts.min ?? 0;
  return interact<T[]>({
    render: () => [
      question(q),
      ...items.map((c, i) => {
        const active = i === state.cursor;
        const on = state.selected.has(i);
        const box = on ? out.green("◼") : out.dim("◻");
        const label = c.label ?? c.value;
        return `${active ? out.cyan("❯") : " "} ${box} ${active ? out.cyan(label) : label}${c.hint ? out.dim(`  ${c.hint}`) : ""}`;
      }),
      state.error ? `  ${out.yellow(state.error)}` : footer("↑/↓ move · space toggle · a all · enter continue"),
    ],
    onKey: (_str, key) => {
      if (key.name === "up" || key.name === "k") state = moveCursor(state, -1, items.length);
      else if (key.name === "down" || key.name === "j") state = moveCursor(state, 1, items.length);
      else if (key.name === "space") state = toggleAt(state, state.cursor);
      else if (key.name === "a") state = toggleAll(state, items.length);
      else if (key.name === "return" || key.name === "enter") {
        if (state.selected.size < min) {
          state = { ...state, error: `select at least ${min} (space to toggle)` };
          return;
        }
        return { done: true, value: items.filter((_, i) => state.selected.has(i)).map((c) => c.value) };
      }
    },
    summary: (v) => answered(q, v.length ? v.map((x) => items.find((c) => c.value === x)?.label ?? x).join(", ") : "(none)"),
  });
}

export async function askYesNo(q: string, defaultYes: boolean): Promise<boolean> {
  let yes = defaultYes;
  return interact<boolean>({
    render: () => [
      `${question(q)} ${yes ? out.cyan(out.bold("Yes")) : out.dim("Yes")} ${out.dim("/")} ${!yes ? out.cyan(out.bold("No")) : out.dim("No")}`,
      footer("←/→ or y/n · enter to continue"),
    ],
    onKey: (_str, key) => {
      if (["left", "right", "up", "down", "tab"].includes(key.name ?? "")) yes = !yes;
      else if (key.name === "y") return { done: true, value: true };
      else if (key.name === "n") return { done: true, value: false };
      else if (key.name === "return" || key.name === "enter") return { done: true, value: yes };
    },
    summary: (v) => answered(q, v ? "Yes" : "No"),
  });
}

/** Masked input. Returns "" when skipped with an empty Enter. */
export async function askSecret(q: string): Promise<string> {
  let value = "";
  return interact<string>({
    render: () => [
      `${question(q)} ${value ? "•".repeat(Math.min(value.length, 24)) : out.dim("(enter to skip)")}${out.cyan("▏")}`,
      footer("paste or type · hidden · enter to continue"),
    ],
    onKey: (str, key) => {
      if (key.name === "return" || key.name === "enter") return { done: true, value: value.trim() };
      if (key.name === "backspace") value = value.slice(0, -1);
      else if (str && !key.ctrl && str >= " " && key.name !== "escape") value += str;
    },
    summary: (v) => answered(q, v ? "saved" : out.dim("skipped")),
  });
}
