# HT Stack

CLI and factory for spinning up AI-process tooling on a target repo.

`hts` installs once, then `hts init` into a project. It ships context, modules, and harness adapters. It does not sell or bundle the model. Plug into whatever agent runtime you already run (Claude, Codex, Cursor, T3, …).

## Status

- Repo: [`Harris-Technology-Consulting/ht-stack`](https://github.com/Harris-Technology-Consulting/ht-stack)
- CLI: `init`, `enable`, `discover`, `doctor`, `prime`, `setup`, `sync`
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
| `hts prime` | Print factory context for agents |
| `hts setup` | Install agent skill/hooks for one or more harnesses |
| `hts bd <args>` | Run beads in this checkout with the same arguments. Refuses backlog transfers while halted or before init. Board sync is `hts bd linear sync` |
| `hts halt` | Show a halted checkout; `hts halt clear` once a human has settled it |

Flags: `--headless`, `-f profile.yaml`, `--json`.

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

## Secrets + tenant config

See [`docs/tenant-config.md`](docs/tenant-config.md) and [`docs/engagement-model.md`](docs/engagement-model.md).

- Preference (harness, runner, forge; ownership always client): `.hts/config.yaml`
- Detected origin (optional): `.hts/forge.yaml`
- HT Stack secrets: `.hts/secrets.env` (gitignored); example at `.hts/secrets.env.example`
- Linear API key (`lifecycle`): `.beads/config.local.yaml` or `.beads/.env` (gitignored); team ID in `.hts/lifecycle.yaml`
- Cloud runners: same keys in harness/Cloud env
- `hts doctor` checks presence; never prints values

## Modes

- **In-repo** — default; plug into a local git root, non-destructive
- **Discovery-first** — scaffold intake when needs aren’t clear yet
