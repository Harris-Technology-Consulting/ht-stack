# HT Stack

CLI and factory for spinning up AI-process tooling on a target repo.

`hts` installs once, then `hts init` into a project. It ships context, modules, and harness adapters. It does not sell or bundle the model. Plug into whatever agent runtime you already run (Claude, Codex, Cursor, T3, …).

## Status

- Repo: [`Harris-Technology-Consulting/ht-stack`](https://github.com/Harris-Technology-Consulting/ht-stack)
- CLI: `init`, `enable`, `discover`, `doctor`, `prime`, `setup`, `bd`, `halt`, `version`
- Install script prefers a Release binary; otherwise clones this repo and builds with Go
- Agent prompts live in `prompts/`

## Install

### curl (binary from GitHub Releases)

```bash
curl -fsSL https://raw.githubusercontent.com/Harris-Technology-Consulting/ht-stack/master/scripts/install.sh | bash
```

Put `~/.local/bin` on your `PATH`, then `hts version`.

### npm (GitHub Packages)

Scope `@harris-technology-consulting` publishes to GitHub Packages (not npmjs.org).

```bash
# once per machine / CI
echo '@harris-technology-consulting:registry=https://npm.pkg.github.com' >> ~/.npmrc
# token needs read:packages (and repo if the package is private)
echo '//npm.pkg.github.com/:_authToken=YOUR_GH_TOKEN' >> ~/.npmrc

npm install -g @harris-technology-consulting/ht-stack
hts version
```

Publish maintainers: build `dist/hts-*`, then `NODE_AUTH_TOKEN=… npm run publish:npm` (`write:packages`).

**Dev (this checkout):**

```bash
go test ./...
./scripts/link-local.sh   # ~/.local/bin/hts built from this tree
hts version
```

Rerun the curl install to switch back to the published binary.

### Uninstall

To remove what hts created in a project, run this inside the checkout:

```bash
hts uninstall --dry-run        # list what would be removed; remove nothing
hts uninstall                  # confirm, then remove
hts uninstall --keep-secrets   # keep .hts/secrets.env
```

It removes `hts.stack.yaml` and all of `.hts/` (edits you made inside it included), the agent skills and rules hts wrote, and the HT Stack pointer in `AGENTS.md`/`CLAUDE.md` and its `.gitignore` lines. `knowledge/index.md` and `docs/data-enrichment.md` go only if they are still exactly what hts wrote. `.beads/` (your backlog), `.git`, and your own docs are never touched. It refuses while the checkout is halted.

To remove hts itself from this machine as well, run `hts uninstall --self` (this also removes the binary, crash logs, and the source the installer kept). If npm installed hts, run `npm uninstall -g @harris-technology-consulting/ht-stack` instead.

## Quick start

```bash
# run inside a local checkout
cd their-app && hts init
```

Engagement shapes: `existing` | `discovery` | `greenfield`. Run in a local folder/checkout. Tenants own their data; enrichment and apps run in their environment. Model choice stays with the harness.

## Commands

| Command | Purpose |
| --- | --- |
| `hts init` | Scaffold or plug into a git repo |
| `hts enable` | Turn modules on (idempotent) |
| `hts discover` | Detect Existing docs and seed `knowledge/` (same step init runs; re-runnable) |
| `hts doctor` | Healthcheck |
| `hts prime` | Copy factory context for agents to the clipboard (`--print` to print it instead) |
| `hts setup` | Install agent skill/hooks for one or more harnesses |
| `hts bd <args>` | Run beads in this checkout with the same arguments. Refuses backlog transfers while halted or before init. Board sync is `hts bd linear sync` |
| `hts halt` | Show a halted checkout; `hts halt clear` once a human has settled it |
| `hts config` | Read and change any setting: `list`, `get <key>`, `set <key> [value]`, `unset <key>`. Values are checked before they are written. Secrets are prompted for or read from stdin, never passed as arguments |

`hts` with no arguments shows a short overview. `hts --help` shows every flag, the exit codes, and links. `hts <command> --help` shows one command, with examples first. `-h` works anywhere on the line.

### Flags

| Flag | Meaning |
| --- | --- |
| `--json` | Machine-readable output |
| `-q`, `--quiet` | Skip success messages and next steps. Errors and warnings still show |
| `--no-color` | Turn color off |
| `--no-input` | Never prompt (same as `--headless`) |
| `--headless` | Non-interactive, for tests and CI |
| `-C`, `--cwd <path>` | Run as if started in that directory |
| `--profile <file>` | Profile for non-interactive `init`. `-` reads it from stdin |
| `-h`, `--help` | Help |

`-f` still works for `--profile` but prints a deprecation warning. `-f` conventionally means `--force`, so it will be freed up.

`hts prime` copies to the clipboard in a terminal. When its output is piped or redirected it prints the context instead, so `hts prime | pbcopy` and agent harnesses work.

### Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | Failed. The error says what to try next |
| `2` | Usage error: unknown command, bad flag, or wrong arguments |
| `130` | Cancelled with Ctrl-C |
| other | `hts bd` exits with whatever `bd` exits with (`128+N` when `bd` was killed by signal `N`) |

### Environment variables

| Variable | Effect |
| --- | --- |
| `NO_COLOR`, `HTS_NO_COLOR` | Turn color off |
| `FORCE_COLOR` | Keep color on when output is not a terminal |
| `HTS_TIMEOUT` | How long to wait on `gh`, Linear, `psql`, and `duckdb` (a duration such as `45s` or `2m`) |
| `LINEAR_API_KEY`, `DATABASE_URL`, … | Credentials, read as a fallback for `.hts/secrets.env`. See Secrets below. Prefer the file locally |

Output goes to stdout. Errors, warnings, and progress go to stderr. Progress lines only show when stderr is a terminal.

### Crashes

An unexpected error prints a short message, saves the details to a log under your user cache directory (`~/Library/Caches/hts` on macOS, `~/.cache/hts` on Linux), and prints a prefilled link to [open an issue](https://github.com/Harris-Technology-Consulting/ht-stack/issues).

## Modules

| Module | Brand | Notes |
| --- | --- | --- |
| `knowledge` | Knowledge | `knowledge/` slivers; links to Existing docs |
| `data` | Data | Tenant warehouse pointers; `hts discover` writes `knowledge/warehouse.md` from INFORMATION_SCHEMA |
| `lifecycle` | Lifecycle | beads (agents) + Linear (humans): tickets, PRs, CI loop |

Footprint stays small (`hts.stack.yaml` + harness files). Do not vendor this factory into apps.

## Agents

```bash
hts setup cursor claude   # cursor | claude | codex | t3
```

Adapters into licenses you already pay for. HT Stack is context, tickets, prompts, and modules — not the brain.

### Changing settings

```bash
hts config list                              # every setting, its value, and the file it lives in
hts config set linear.team_id <uuid>         # then: hts enable lifecycle
hts config set linear.api_key                # prompts (or pipe it in: < key.txt); never on the command line
hts config set data.engine duckdb
hts config get preference.runner
hts config unset linear.project_id
```

Secrets (`secret.NAME`, `linear.api_key`) are never accepted as arguments, so they stay out of shell history and `ps`.

## Secrets + tenant config

See [`docs/tenant-config.md`](docs/tenant-config.md) and [`docs/engagement-model.md`](docs/engagement-model.md).

- Preference (harness, runner, forge; ownership always client): `.hts/config.yaml`
- Detected origin (optional): `.hts/forge.yaml`
- HT Stack secrets: `.hts/secrets.env` (gitignored); example at `.hts/secrets.env.example`
- Linear API key (`lifecycle`): `.beads/config.local.yaml` or `.beads/.env` (gitignored); team ID in `.hts/lifecycle.yaml`
- Cloud runners: same keys in harness/Cloud env (the only reason `hts` reads credentials from the environment at all)
- `hts` writes these files readable by you only (`0600`) and never takes secrets as flags
- `hts doctor` checks presence; never prints values

## Modes

- **In-repo** — default; plug into a local git root, non-destructive
- **Discovery-first** — scaffold intake when needs aren’t clear yet
