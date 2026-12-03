package hts

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFakeBd(t *testing.T, dir string, body string) {
	t.Helper()
	p := filepath.Join(dir, "bd")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestParseConflictsListReadsMergeAndIDs(t *testing.T) {
	raw := `{"blockers":{"merging":true},"conflicts":2,"tables":{"issues":[{"issue_id":"bd-1"},{"id":"bd-2"}]}}`
	st, err := parseConflictsList(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Merging || st.Conflicts != 2 {
		t.Fatalf("state = %+v", st)
	}
	if !reflect.DeepEqual(st.IDs, []string{"bd-1", "bd-2"}) {
		t.Fatalf("ids = %v", st.IDs)
	}
}

func TestBdMovesBacklogOnlyForSyncAndDoltTransfer(t *testing.T) {
	moves := [][]string{{"sync"}, {"sync", "--no-adopt"}, {"dolt", "push"}, {"dolt", "pull"}}
	stays := [][]string{{}, {"list"}, {"show", "bd-1"}, {"dolt", "remote", "list"}, {"linear", "sync"}, {"heartbeat", "bd-1"}}
	for _, a := range moves {
		if !bdMovesBacklog(a) {
			t.Errorf("%v should move the backlog", a)
		}
	}
	for _, a := range stays {
		if bdMovesBacklog(a) {
			t.Errorf("%v should not move the backlog", a)
		}
	}
	if !bdLinearSync([]string{"linear", "sync", "--dry-run"}) || bdLinearSync([]string{"linear", "status"}) {
		t.Fatal("bdLinearSync misclassified")
	}
}

func TestBdGuard(t *testing.T) {
	halted := &haltMarker{HaltedAt: "2026-12-01T00:00:00Z", Report: "r.md"}
	cases := []struct {
		name      string
		args      []string
		halted    *haltMarker
		hasRemote bool
		refused   string
	}{
		{"sync while halted", []string{"sync"}, halted, true, "halted"},
		{"linear sync while halted", []string{"linear", "sync"}, halted, true, "halted"},
		{"read while halted", []string{"list"}, halted, true, ""},
		{"sync before init", []string{"sync"}, nil, false, "no shared remote"},
		{"dolt push before init", []string{"dolt", "push"}, nil, false, "no shared remote"},
		{"linear sync before init", []string{"linear", "sync"}, nil, false, ""},
		{"sync after init", []string{"sync"}, nil, true, ""},
	}
	for _, c := range cases {
		err := bdGuard(c.args, c.halted, c.hasRemote)
		if c.refused == "" {
			if err != nil {
				t.Errorf("%s: refused: %v", c.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.refused) {
			t.Errorf("%s: err = %v, want containing %q", c.name, err, c.refused)
		}
	}
}

func TestBdPassthroughReturnsBdExitCode(t *testing.T) {
	dir := t.TempDir()
	writeFakeBd(t, dir, `if [ "$1" = "--version" ]; then exit 0; fi
exit 3`)
	t.Setenv("PATH", dir)
	if code := runBdPassthrough(GlobalFlags{Cwd: dir}, []string{"list", "--status", "open"}); code != 3 {
		t.Fatalf("code = %d, want 3", code)
	}
}

func TestBdPassthroughRefusesSyncWithoutRemote(t *testing.T) {
	dir := t.TempDir()
	writeFakeBd(t, dir, `case "$1" in dolt) echo '[]';; esac`)
	t.Setenv("PATH", dir)
	if code := runBdPassthrough(GlobalFlags{Cwd: dir}, []string{"sync"}); code != 1 {
		t.Fatalf("code = %d, want 1 (refused)", code)
	}
}

// A `bd sync` that exits 2 writes the halt marker and report; afterwards sync is refused.
func TestBdPassthroughRecordsHaltOnSyncConflict(t *testing.T) {
	dir := t.TempDir()
	writeFakeBd(t, dir, `case "$1" in
  sync) echo "merge conflict on bd-9"; exit 2;;
  dolt) echo '[{"name":"origin"}]';;
  conflicts) if [ "$2" = list ]; then echo '{"blockers":{"merging":true},"conflicts":1,"tables":{}}'; else echo "field title: ours=A theirs=B"; fi;;
esac`)
	t.Setenv("PATH", dir)
	if code := runBdPassthrough(GlobalFlags{Cwd: dir}, []string{"sync"}); code != 2 {
		t.Fatalf("sync code = %d, want 2", code)
	}
	m, halted := readHaltMarker(dir)
	if !halted || m.Exit != 2 {
		t.Fatalf("marker = %+v halted=%v", m, halted)
	}
	report, err := os.ReadFile(haltReportPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"merge conflict on bd-9", `"conflicts":1`, "field title: ours=A theirs=B", "Agents do not decide this."} {
		if !strings.Contains(string(report), want) {
			t.Errorf("report missing %q", want)
		}
	}
	if code := runBdPassthrough(GlobalFlags{Cwd: dir}, []string{"sync"}); code != 1 {
		t.Fatalf("second sync code = %d, want 1 (halted)", code)
	}
	if code := runBdPassthrough(GlobalFlags{Cwd: dir}, []string{"list"}); code != 0 {
		t.Fatalf("read while halted code = %d, want 0", code)
	}
}

func seedHalt(t *testing.T, root string) {
	t.Helper()
	if err := writeReplicaFile(haltMarkerPath(root), `{"halted_at":"2026-12-01T00:00:00Z","exit":2,"report":"r.md"}`); err != nil {
		t.Fatal(err)
	}
}

func TestClearHaltWhenNotHalted(t *testing.T) {
	msg, err := clearReplicaHalt(t.TempDir(), func() (conflictState, error) { return conflictState{}, nil })
	if err != nil || msg != "Replica is not halted" {
		t.Fatalf("msg=%q err=%v", msg, err)
	}
}

func TestClearHaltRefusesWhileConflictsOpen(t *testing.T) {
	root := t.TempDir()
	seedHalt(t, root)
	_, err := clearReplicaHalt(root, func() (conflictState, error) {
		return conflictState{Conflicts: 1, IDs: []string{"bd-9"}}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "bd-9") {
		t.Fatalf("err = %v", err)
	}
	if _, halted := readHaltMarker(root); !halted {
		t.Fatal("marker removed while conflicts were open")
	}
}

func TestClearHaltRefusesOpenMerge(t *testing.T) {
	root := t.TempDir()
	seedHalt(t, root)
	_, err := clearReplicaHalt(root, func() (conflictState, error) {
		return conflictState{Merging: true}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "still open") {
		t.Fatalf("err = %v", err)
	}
}

func TestClearHaltRemovesMarkerWhenSettled(t *testing.T) {
	root := t.TempDir()
	seedHalt(t, root)
	msg, err := clearReplicaHalt(root, func() (conflictState, error) { return conflictState{}, nil })
	if err != nil || !strings.Contains(msg, "Halt cleared") {
		t.Fatalf("msg=%q err=%v", msg, err)
	}
	if _, halted := readHaltMarker(root); halted {
		t.Fatal("marker still present")
	}
}

// Everything after `bd` belongs to bd, including flags that hts would otherwise consume.
func TestParseInvocationPassesBdArgumentsThrough(t *testing.T) {
	inv, err := parseInvocation([]string{"bd", "list", "--json", "--headless"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Command != "bd" || !reflect.DeepEqual(inv.Args, []string{"list", "--json", "--headless"}) {
		t.Fatalf("command=%q args=%v", inv.Command, inv.Args)
	}
	if inv.Flags.JSON || inv.Flags.Headless {
		t.Fatalf("hts consumed bd flags: %+v", inv.Flags)
	}
}

func TestHaltCommandReportsStatus(t *testing.T) {
	dir := tmpDir(t)
	stdout, _, code := htsRun(t, dir, []string{"halt"}, nil)
	if code != 0 || !strings.Contains(stdout, "not halted") {
		t.Fatalf("code=%d stdout=%s", code, stdout)
	}
}

func TestHelpMentionsBdAndHalt(t *testing.T) {
	dir := tmpDir(t)
	stdout, _, code := htsRun(t, dir, []string{"help"}, nil)
	if code != 0 || !strings.Contains(stdout, "bd ") || !strings.Contains(stdout, "halt") || strings.Contains(stdout, "--beads") {
		t.Fatalf("code=%d stdout=%s", code, stdout)
	}
}
