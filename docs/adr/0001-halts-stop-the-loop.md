---
status: accepted
---

# Halts stop the loop; nothing resolves conflicts automatically

When Replicas disagree in a way beads cannot settle (the Halt case in CONTEXT.md), the Replica stops syncing, a report goes to the Board, and a human decides. We rejected an agent that resolves merge conflicts on its own: beads' only wholesale strategies (`bd vc merge --strategy ours|theirs`) silently discard the other side, and after a halt the merge is aborted, so `bd conflicts list` is empty and an agent has nothing to inspect. Beads' own rules (last-write-wins on issue fields, auto-settling metadata) still decide everything they cover.
