# Engagement model

Tenants own their data. HT Stack adds process, enrichment layers, and apps **in their environment**. It does not copy tenant lakes into a separate HT Stack warehouse.

## What they already have vs what HT Stack adds

| Layer | Usually… | HT Stack job |
| --- | --- | --- |
| Data (Snowflake, Postgres, …) | **Tenant-owned** | Point + roles + enrich-in-place |
| Board / wiki / forge / agent licenses | **Tenant-owned** | Connect; BYO brain |
| `hts`, prompts, modules, loop playbooks | **Shipped here** | Install into their repo footprint |
| Enrichment schemas / apps | **Built here, hosted by them** | Code + schemas in their cloud/DB |

## Ownership

`hts init` always sets `ownership: client` in `.hts/config.yaml`. The tenant owns the repo, data, Linear/Notion, and agent licenses. Legacy values (`factory`, `harris-product`) may still parse if present; new runs do not ask or write them.

## Engagement shapes (`hts init`)

### `existing` — plug into a stack they have

Repo + warehouse already exist. Lifecycle uses beads + their Linear workspace (they adopt Linear if they don’t have it).
Default modules: `lifecycle`, `knowledge`, `data`.
Default ownership: `client`.

### `discovery` — needs unclear / little access yet

Intake first; may not enable `data` until a warehouse exists.
Default modules: `lifecycle`, `knowledge`.
Often follow with `hts discover`.

### `greenfield` — new repo + new DB they create

They create forge/DB accounts; HT Stack scaffolds Knowledge + Lifecycle (+ Data if asked).
Default modules: `lifecycle`, `knowledge`, `data`.
Default ownership: `client`.

## Data module

Config: `.hts/data.yaml` (engine, account/host/database, source + enrich schema names).
Secrets: `.hts/secrets.env` — never git. DuckDB needs no secrets.

- **Raw / source** stay tenant-controlled.
- **`hts discover`** scans `INFORMATION_SCHEMA` and writes `knowledge/warehouse.md` (schema only, no rows). Re-runnable.
- **Enrichment** may land in a dedicated schema (default `HT_ENRICHED`) in **their** account. Scan covers it when it exists.
- Local stand-in: `engine: duckdb` plus `warehouse/seed.sql`.

## Lifecycle sync (GitHub)

When `lifecycle` is enabled and `origin` points at GitHub, `hts` wires a Dolt remote from that origin (`git+ssh://…` or `git+https://…`). Cloud agents share the issue graph via:

```bash
bd dolt push    # first machine / after local work
bd bootstrap    # fresh clone / cloud sandbox
bd dolt pull && bd dolt push
```

Data lives under `refs/dolt/data` on the same GitHub repo — not in normal source branches.

## Anti-patterns

- Copying tenant lakes into an HT Stack–owned warehouse
- Vendoring this factory into client apps
- Silently overriding harness/runner preference
- Committing secrets or workspace IDs
