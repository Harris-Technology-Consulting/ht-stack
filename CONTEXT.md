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

**Agent**:
An AI process that works issues in a Replica. Agents run Replica sync themselves; an Operator is not in that loop.
_Avoid_: bot

**Replica**:
One checkout's copy of the shared issue graph. Replicas converge through the repo's git remote.
_Avoid_: clone, client, machine

**Claim**:
An Agent's hold on an issue while it works it. A Claim counts only once Replica sync has published it and the Agent has confirmed it still holds it; until then another Agent may hold the same issue. A Claim also carries a lease, renewed by its Agent on every Replica sync; a Claim whose lease has lapsed can be reclaimed by beads (`bd reclaim`).
_Avoid_: assignment, lock

**Replica sync**:
An Agent reconciling its Replica with the shared issue graph so every Agent sees the same work. After reconciling, the Agent checks every Claim it holds; if beads now shows another Agent holding the issue, the Agent drops it and reports the loss rather than keep working it.
_Avoid_: dolt sync, push/pull (when you mean this)

**Board sync**:
Mirroring the issue graph with Linear so humans can see and steer the work. When the two disagree, beads' own rules decide.
_Avoid_: sync (unqualified)

**Halt**:
A Replica sync stopping because Replicas disagree in a way nothing may settle automatically. A Halt is reported, never guessed at; a human decides. A Halt is surfaced on the Board as a Linear comment or status change, and the Replica is marked halted so Agents stop syncing it.
_Avoid_: conflict (when you mean the stop), failure

**Stall**:
A Replica sync that cannot finish for a reason other than disagreement: a busy writer, a stuck working set, or an auth or network failure. Retried on the next trigger; reported if it repeats.
_Avoid_: Halt (a Halt is disagreement)

**Board**:
The Linear team a repo's Lifecycle mirrors. One per repo.
_Avoid_: project, workspace

**Harness setup**:
Writing a short pointer into the files that editor already loads (`AGENTS.md`, `CLAUDE.md`, Cursor rules) so the agent opens Knowledge. Append if the file exists; create a stub if it does not. Not a layer. The pointer links into Knowledge; it does not copy it.
_Avoid_: agents (as a layer)
