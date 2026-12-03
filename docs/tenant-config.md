# Tenant config + secrets

How preference and secrets are laid out for a tenant repo.

## Ownership

New inits always write `ownership: client`. The tenant owns forge, board, wiki, warehouse, and agent licenses. Older configs may still contain `factory` or `harris-product`; `hts init` overwrites to `client` when it rewrites preference.

## Opinionated vs preference

| Kind | Examples | Rule |
| --- | --- | --- |
| **Opinionated** (HT Stack) | `hts.stack.yaml` layout, prompts, `hts doctor` checks, loop playbook | Shipped defaults; safe to overwrite with `hts` upgrades when documented |
| **Preference** (tenant/user) | harness, runner (`local` \| `cloud`), forge host, modules on/off, board/wiki targets | Never silently override |

BYO agents: harness/runner are preference. The model stays with the harness. HT Stack supplies context, not the model.

## Where config lives

| Concern | Path | Git |
| --- | --- | --- |
| Modules on/off | `hts.stack.yaml` | commit |
| Preference (harness, runner, forge, ownership) | `.hts/config.yaml` | commit team defaults if shared; else local |
| HT Stack secrets (Notion token, etc.) | `.hts/secrets.env` | **never** |
| Example secret keys | `.hts/secrets.env.example` | commit |
| Knowledge tree + Existing docs links | `.hts/knowledge.yaml` | commit |
| Notion token (kb store) | `.hts/secrets.env` | **never** |
| Linear team / project ID (lifecycle) | `.hts/lifecycle.yaml` | commit |
| Linear API key (lifecycle) | `.beads/config.local.yaml` or `.beads/.env` | **never** |
| Cloud runners | Host / Cursor Cloud / harness env | not in git |

Secrets live with the consumer: Linear for `bd` under `.beads/`; Notion/hts under `.hts/`.

## Dual runner

- `runner: local` — agent on an operator machine; PRs via that user’s forge CLI/token (`gh` / `glab` / Bitbucket).
- `runner: cloud` — agent in a cloud harness; BYO cloud driver (their Cursor/Claude/… org).

Default PR path = tenant agent git auth. Humans merge until trusted.

## Forge

`github`, `gitlab`, and `bitbucket` are first-class. `hts init` detects forge from the local `origin` remote when present and writes `.hts/forge.yaml`. Doctor checks CLI/token presence (`gh` / `glab` / `BITBUCKET_TOKEN`) without printing secrets. Run `hts` in a local checkout — no remote clone step.

## Guided entry: `hts init`

Interactive `hts init` (TTY, not `--headless` / `--json`) asks:

1. Target repo path
2. Ownership bucket
3. Harness + runner + forge (defaults from local origin when detected)
4. Modules to enable
5. Whether to run `hts setup <harness>`

It writes preference, enables modules, optional setup, and a reusable `.hts/profile.yaml` for later `--no-input --profile` runs.

## Doctor

`hts doctor` checks that required files/keys **exist** (and that secret files are gitignored). It must **never print secret values**.

## Lifecycle (`lifecycle`)

Optional as a whole, not piecemeal: if a repo takes it, it gets **beads + Linear**. No alternative tracker — Linear’s AI integration is the reason. The Linear workspace is tenant-owned, like the rest of their systems.

`hts enable lifecycle` runs `bd init` (non-interactive, idempotent), installs bd agent guidance for the chosen harnesses, and pushes `.hts/lifecycle.yaml` plus state-mapping defaults into bd’s config. `bd init` commits on its own; hts undoes that commit so the files stay **staged** for the operator — hts never commits to a client repo.

`hts bd <args>` runs `bd` in the checkout with the same arguments. Replica sync is `hts bd sync`; Board sync is `hts bd linear sync`. Linear config is written by `hts enable lifecycle`. Older manifests that enabled `sdlc`, `beads`, or `linear` are read as `lifecycle`.

## Knowledge (`knowledge`)

Configured in `.hts/knowledge.yaml`. The tree is `knowledge/` (agent-facing slivers). Existing product docs (`docs/`, `kb/`, …) are linked, not copied. `hts discover` re-runs detection. Older `kb` / `docs` / `notion` names map to `knowledge`.

## See also

- [Engagement model](./engagement-model.md) — tenant-owned data, enrich-in-place, shapes
