package hts

import "testing"

func TestMoveCursorWraps(t *testing.T) {
	s := ListState{Cursor: 0, Selected: map[int]bool{}}
	if moveCursor(s, -1, 4).Cursor != 3 {
		t.Fatal("wrap up")
	}
	s.Cursor = 3
	if moveCursor(s, 1, 4).Cursor != 0 {
		t.Fatal("wrap down")
	}
}

func TestToggleAt(t *testing.T) {
	s := ListState{Selected: map[int]bool{}}
	on := toggleAt(s, 2)
	if !on.Selected[2] {
		t.Fatal("expected 2 selected")
	}
	off := toggleAt(on, 2)
	if off.Selected[2] {
		t.Fatal("expected 2 cleared")
	}
}

func TestToggleAll(t *testing.T) {
	s := toggleAt(ListState{Selected: map[int]bool{}}, 1)
	all := toggleAll(s, 3)
	if len(all.Selected) != 3 {
		t.Fatalf("got %d", len(all.Selected))
	}
	if len(toggleAll(all, 3).Selected) != 0 {
		t.Fatal("expected clear")
	}
}

func TestMoveClearsError(t *testing.T) {
	s := ListState{Error: "pick one", Selected: map[int]bool{}}
	if moveCursor(s, 1, 2).Error != "" {
		t.Fatal("error should clear")
	}
}

func TestParseHarnessList(t *testing.T) {
	got := parseHarnessList("harnesses: [cursor, claude]\n")
	if len(got) != 2 || got[0] != "cursor" || got[1] != "claude" {
		t.Fatalf("%v", got)
	}
	got = parseHarnessList("harnesses:\n  - codex\n  - t3\n")
	if len(got) != 2 || got[0] != "codex" || got[1] != "t3" {
		t.Fatalf("%v", got)
	}
	got = parseHarnessList("harness: claude\n")
	if len(got) != 1 || got[0] != "claude" {
		t.Fatalf("%v", got)
	}
	got = parseHarnessList("harnesses: [cursor, vim]\n")
	if len(got) != 1 || got[0] != "cursor" {
		t.Fatalf("%v", got)
	}
}

func TestParseSections(t *testing.T) {
	okSecs, understood := parseSections("# c\nlinear:\n  team_id: \"t-1\"\n  api_key: lin\n")
	if !understood || okSecs["linear"]["team_id"] != "t-1" || okSecs["linear"]["api_key"] != "lin" {
		t.Fatalf("%v %v", okSecs, understood)
	}
	_, understood = parseSections("linear:\n  nested:\n    deep: 1\n")
	if understood {
		t.Fatal("expected not understood")
	}
}
