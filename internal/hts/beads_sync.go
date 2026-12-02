package hts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// bdSyncConflict is the `bd sync` exit code for a merge conflict: bd halted and pushed nothing.
const bdSyncConflict = 2

// conflictState is the parsed `bd conflicts list --json` result.
type conflictState struct {
	Merging   bool
	Conflicts int
	Raw       string
	IDs       []string
}

// bdConflictsList runs `bd conflicts list --json` in root and parses the result.
func bdConflictsList(root string) (conflictState, error) {
	stdout, stderr, err := bdCapture(root, "conflicts", "list", "--json")
	if err != nil {
		return conflictState{}, fmt.Errorf("%v (%s)", err, beadsFirstLine(stderr+"\n"+stdout))
	}
	return parseConflictsList(stdout)
}

func parseConflictsList(raw string) (conflictState, error) {
	var doc struct {
		Blockers struct {
			Merging bool `json:"merging"`
		} `json:"blockers"`
		Conflicts int             `json:"conflicts"`
		Tables    json.RawMessage `json:"tables"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return conflictState{}, fmt.Errorf("parse bd conflicts list --json: %w", err)
	}
	return conflictState{
		Merging:   doc.Blockers.Merging,
		Conflicts: doc.Conflicts,
		Raw:       strings.TrimSpace(raw),
		IDs:       conflictedIssueIDs(doc.Tables),
	}, nil
}

// conflictedIssueIDs best-effort extracts issue IDs from the "tables" section of
// `bd conflicts list --json`. It only affects how precise the halt message is.
func conflictedIssueIDs(tables json.RawMessage) []string {
	if len(tables) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(tables, &v); err != nil {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	var walk func(any)
	walk = func(n any) {
		switch x := n.(type) {
		case map[string]any:
			for k, val := range x {
				switch k {
				case "issue_id", "issue":
					if s, ok := val.(string); ok {
						add(s)
					}
				case "issue_ids", "ids", "issues":
					if arr, ok := val.([]any); ok {
						for _, e := range arr {
							switch ev := e.(type) {
							case string:
								add(ev)
							case map[string]any:
								if s, ok := ev["id"].(string); ok {
									add(s)
								}
							}
						}
					}
				}
				walk(val)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(v)
	sort.Strings(ids)
	return ids
}

// bdConflictsSnapshot returns `bd conflicts show --json`, falling back to the text form.
func bdConflictsSnapshot(root string) string {
	stdout, _, err := bdCapture(root, "conflicts", "show", "--json")
	if err == nil && stdout != "" {
		return stdout
	}
	stdout, stderr, err := bdCapture(root, "conflicts", "show")
	if err != nil {
		return fmt.Sprintf("(bd conflicts show failed: %v %s)", err, beadsFirstLine(stderr))
	}
	return stdout
}

// bdCapture runs bd with args in root, returning trimmed stdout and stderr separately.
func bdCapture(root string, args ...string) (stdout, stderr string, err error) {
	cmd := exec.Command("bd", args...)
	cmd.Dir = root
	cmd.Env = bdEnv()
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	err = cmd.Run()
	return strings.TrimSpace(so.String()), strings.TrimSpace(se.String()), err
}

// beadsFirstLine returns the first non-blank line of s, or "" if there is none.
func beadsFirstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			return t
		}
	}
	return ""
}
