/** User-facing error: printed as `error: <message>` plus an optional hint, no stack trace. */
export class HtsError extends Error {
  readonly hint?: string;
  readonly exitCode: number;

  constructor(message: string, opts: { hint?: string; exitCode?: number } = {}) {
    super(message);
    this.name = "HtsError";
    this.hint = opts.hint;
    this.exitCode = opts.exitCode ?? 1;
  }
}

/** Bad flags / arguments — exit code 2. */
export function usageError(message: string, hint?: string): HtsError {
  return new HtsError(message, { hint, exitCode: 2 });
}
