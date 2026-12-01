package hts

import "testing"

func TestVisLenIgnoresANSI(t *testing.T) {
	plain := visLen("hello")
	colored := visLen("\x1b[36mhello\x1b[0m")
	if plain != 5 || colored != 5 {
		t.Fatalf("plain=%d colored=%d", plain, colored)
	}
}

func TestClipFitsWidth(t *testing.T) {
	s := clip("abcdefghijklmnopqrstuvwxyz", 8)
	if visLen(s) != 8 {
		t.Fatalf("got %q len %d", s, visLen(s))
	}
	if s[len(s)-len("…"):] != "…" && !hasEllipsis(s) {
		t.Fatalf("expected ellipsis: %q", s)
	}
}

func hasEllipsis(s string) bool {
	return len(s) >= 3 && s[len(s)-3:] == "…" || len([]rune(s)) > 0 && []rune(s)[len([]rune(s))-1] == '…'
}

func TestClipKeepsShort(t *testing.T) {
	if clip("ok", 10) != "ok" {
		t.Fatal()
	}
}
