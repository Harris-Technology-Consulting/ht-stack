---
name: hts
description: Use when spinning up or extending AI-process tooling with HT Stack (hts CLI) — init, enable modules, discovery intake, doctor, prime, or harness setup (cursor/claude/codex/t3).
---

# HT Stack (`hts`)

Prefer the `hts` CLI over inventing parallel setup scripts.

## First step

```bash
hts doctor
hts prime --print
```

## Common flow

```bash
hts init
hts enable knowledge data lifecycle
hts setup cursor   # or claude | codex | t3
hts discover       # if needs are unclear
```

## Rules

- Secrets stay out of git (`.beads/config.local.yaml`, host secret stores).
- Do not vendor the `ht-stack` factory into client apps — only `hts.stack.yaml` + harness files.
- Use `--json` / `--no-input` (alias `--headless`) for agents and CI.
- With `lifecycle` enabled, beads (`bd`) is the agent issue tracker. Run it as `hts bd <args>`. `hts bd` is `bd` with the same arguments, except that it refuses to move the backlog while the checkout is halted or before `hts init` has set up the shared remote.
- Replica sync: run `hts bd sync` when you start, after you claim, and after you create or close an issue.
- Claim: run `hts bd update <id> --claim` (or `hts bd ready --claim`), then `hts bd sync`, then `hts bd show <id> --json`. The claim counts only once `assignee` in that output is you.
- Leases: a claim lapses unless renewed. While you work an issue, run `hts bd heartbeat <id>` at each sync and at least every 5 minutes. `lease_expires_at` in `hts bd show <id> --json` shows when yours lapses. At the start of a session, run `hts bd reclaim --older-than 30m` to free stale leases.
- Before you keep working an issue, run `hts bd show <id> --json`. If `assignee` is not you, stop work on it and pick other ready work.
- Close finished issues with `hts bd close <id>`. Never delete issues.
- If `hts bd sync` exits 2, or `hts bd` says the checkout is halted, stop syncing this checkout and tell the Operator to read the halt report. Do not resolve the conflict yourself.
