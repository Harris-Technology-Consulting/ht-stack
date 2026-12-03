package hts

import "fmt"

// cmdHalt shows whether this checkout is halted, or clears the halt once a human has settled it.
func cmdHalt(flags GlobalFlags, args []string) (Result, error) {
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	switch {
	case len(args) == 0:
		m, halted := readHaltMarker(root)
		if !halted {
			return Result{OK: true, Command: "halt", Message: "Replica is not halted", Data: map[string]any{"halted": false}}, nil
		}
		return Result{
			OK: true, Command: "halt",
			Message: fmt.Sprintf("Replica halted since %s. Read %s", m.HaltedAt, m.Report),
			Data:    map[string]any{"halted": true, "halted_at": m.HaltedAt, "report": m.Report},
			Next:    []string{"Settle the conflicts (see the report), then run `hts halt clear`"},
		}, nil
	case len(args) == 1 && args[0] == "clear":
		msg, err := clearReplicaHalt(root, func() (conflictState, error) { return bdConflictsList(root) })
		if err != nil {
			return Result{}, err
		}
		return Result{OK: true, Command: "halt", Message: out.Green("✓") + " " + msg, Data: map[string]any{"root": root}}, nil
	}
	return Result{}, usageError("usage: hts halt | hts halt clear", "`hts halt` shows a halt; `hts halt clear` clears it once conflicts are settled")
}
