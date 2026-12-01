# HT Stack

Three layers in a tenant git repo — Knowledge, Data, Lifecycle — so whatever AI they already run can operate on them. `hts` stamps the convention into a local checkout. It is not the model.

## Language

**HT Stack**:
The three-layer convention plus the CLI that installs it.
_Avoid_: agent platform

**Operator**:
The person who runs `hts` in a local git checkout.
_Avoid_: user, customer, client (when you mean the person)

**Layer**:
One of Knowledge, Data, Lifecycle. CLI module ids are the same words, lowercase.
_Avoid_: module (except as the `hts enable` id)

**Knowledge**:
The `knowledge/` tree: short, agent-facing slivers about how this product works. Filled over time. Links out to Existing docs when those exist. Not tickets, not Linear, not beads.
_Avoid_: wiki, docs (when you mean this tree)

**Existing docs**:
Whatever documentation already lives in the product repo or wiki. Untouched by HT Stack. Knowledge may link into it; it is not the Knowledge tree.
_Avoid_: knowledge, source of truth (when you mean both)

**Data**:
The tenant’s warehouse. `hts discover` scans INFORMATION_SCHEMA and writes a generated Knowledge sliver (`knowledge/warehouse.md`) — schema only, no rows. An enrich-in-place schema (`HT_ENRICHED`) is reserved in that same account.
_Avoid_: lake, analytics platform

**Lifecycle**:
Opinionated software development: beads is the agent issue graph; Linear is the human board (visibility, comments, priority). Tickets, PRs, CI loop.
_Avoid_: SDLC, work

**Harness setup**:
Writing a short pointer into the files that editor already loads (`AGENTS.md`, `CLAUDE.md`, Cursor rules) so the agent opens Knowledge. Append if the file exists; create a stub if it does not. Not a layer. The pointer links into Knowledge; it does not copy it.
_Avoid_: agents (as a layer)
