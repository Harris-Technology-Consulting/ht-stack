package hts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// haltMarker is written when `bd sync` halts. While it exists, `hts bd` refuses backlog transfers
// and Board sync for this checkout. Only a human clears it, with `hts halt clear`.
type haltMarker struct {
	HaltedAt string `json:"halted_at"`
	Exit     int    `json:"exit"`
	Report   string `json:"report"`
}

func replicaStateDir(root string) string { return filepath.Join(root, ".beads", "hts-replica") }
func haltMarkerPath(root string) string  { return filepath.Join(replicaStateDir(root), "halt.json") }
func haltReportPath(root string) string {
	return filepath.Join(replicaStateDir(root), "halt-report.md")
}

// readHaltMarker reports whether this checkout is halted, and the marker if it is.
func readHaltMarker(root string) (haltMarker, bool) {
	raw, err := os.ReadFile(haltMarkerPath(root))
	if err != nil {
		return haltMarker{}, false
	}
	var m haltMarker
	if err := json.Unmarshal(raw, &m); err != nil {
		// An unreadable marker still means halted: fail closed.
		return haltMarker{HaltedAt: "unknown"}, true
	}
	return m, true
}

func writeReplicaFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

// recordHalt writes the halt report and marker after `bd sync` exits 2. It returns the marker and
// the conflicted issue IDs. Nothing is resolved here: a human decides.
func recordHalt(root string, exit int, bdOut string) (haltMarker, []string, error) {
	st, cerr := bdConflictsList(root)
	raw := st.Raw
	if cerr != nil {
		raw = "(bd conflicts list --json failed: " + cerr.Error() + ")"
	}
	now := time.Now().UTC()
	reportPath := haltReportPath(root)
	body := haltReportBody(now, exit, bdOut, raw, bdConflictsSnapshot(root))
	if err := writeReplicaFile(reportPath, body); err != nil {
		return haltMarker{}, nil, htsErr("could not write the halt report: "+err.Error(), "fix the permissions on "+replicaStateDir(root), 1)
	}
	m := haltMarker{HaltedAt: now.Format(time.RFC3339), Exit: exit, Report: reportPath}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return haltMarker{}, nil, err
	}
	if err := writeReplicaFile(haltMarkerPath(root), string(b)+"\n"); err != nil {
		return haltMarker{}, nil, htsErr("could not write the halt marker: "+err.Error(), "fix the permissions on "+replicaStateDir(root), 1)
	}
	return m, st.IDs, nil
}

// haltedError is the error for a halted checkout.
func haltedError(m haltMarker, detail string) error {
	return htsErr(
		"Replica halted"+detail+": beads found a disagreement it will not settle on its own. Agents stopped syncing this checkout",
		"a human decides. Read "+m.Report+" (halted "+m.HaltedAt+"), settle it, then run `hts halt clear` and `hts bd sync`",
		1,
	)
}

// haltReportBody is the markdown report a human reads after a halt.
func haltReportBody(at time.Time, exit int, bdOut, conflictsJSON, show string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Replica halt\n\nHalted at %s (bd sync exit %d).\n\n", at.Format(time.RFC3339), exit)
	b.WriteString("Nothing was pushed from this Replica. Agents stop syncing it until a human clears the halt.\n\n")
	b.WriteString("## bd sync output\n\n```\n" + strings.TrimSpace(bdOut) + "\n```\n\n")
	b.WriteString("## bd conflicts list --json\n\n```json\n" + strings.TrimSpace(conflictsJSON) + "\n```\n\n")
	b.WriteString("## bd conflicts show\n\n```\n" + strings.TrimSpace(show) + "\n```\n\n")
	b.WriteString("## Next\n\n")
	b.WriteString("1. Read both sides above. If the conflict list is empty, bd aborted the merge and only the sync output holds the detail.\n")
	b.WriteString("2. Decide the correct value. Agents do not decide this.\n")
	b.WriteString("3. Settle it in beads (`hts bd conflicts resolve <id> --ours|--theirs`, then `hts bd conflicts resolve --conclude`), or fix the divergence another way.\n")
	b.WriteString("4. Run `hts halt clear`, then `hts bd sync`.\n")
	return b.String()
}

// clearReplicaHalt removes the halt marker once no conflict or open merge remains.
func clearReplicaHalt(root string, conflicts func() (conflictState, error)) (string, error) {
	m, halted := readHaltMarker(root)
	if !halted {
		return "Replica is not halted", nil
	}
	st, err := conflicts()
	if err != nil {
		return "", htsErr("could not read conflicts: "+err.Error(), "inspect with `hts bd conflicts list`", 1)
	}
	if st.Conflicts > 0 {
		msg := fmt.Sprintf("%d conflict(s) still open", st.Conflicts)
		if len(st.IDs) > 0 {
			msg += ": " + strings.Join(st.IDs, ", ")
		}
		return "", htsErr(msg, "settle them with `hts bd conflicts resolve`, then rerun `hts halt clear`", 1)
	}
	if st.Merging {
		return "", htsErr("a merge is still open", "run `hts bd conflicts resolve --conclude`, then rerun `hts halt clear`", 1)
	}
	if err := os.Remove(haltMarkerPath(root)); err != nil {
		return "", htsErr("could not clear the halt marker: "+err.Error(), "remove "+haltMarkerPath(root)+" by hand", 1)
	}
	return "Halt cleared (halted " + m.HaltedAt + "). Run `hts bd sync` to publish", nil
}
