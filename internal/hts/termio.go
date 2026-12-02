package hts

import (
	"fmt"
	"os"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

// screen draws a replaceable block of lines on a TTY.
// In raw mode a bare \n does not return to column 0, so every line
// break we emit is \r\n. We wrap to the terminal width ourselves so
// the terminal never wraps for us (which would desync the row count).
type screen struct {
	in, out *os.File
	raw     *term.State
	rows    int
}

func newScreen() *screen {
	return &screen{in: os.Stdin, out: os.Stdout}
}

func (s *screen) width() int {
	w, _, err := term.GetSize(int(s.out.Fd()))
	if err != nil || w < 20 {
		return 80
	}
	return w
}

func (s *screen) height() int {
	_, h, err := term.GetSize(int(s.out.Fd()))
	if err != nil || h < 8 {
		return 24
	}
	return h
}

func (s *screen) enter() error {
	st, err := term.MakeRaw(int(s.in.Fd()))
	if err != nil {
		return err
	}
	s.raw = st
	fmt.Fprint(s.out, "\x1b[?25l")
	return nil
}

func (s *screen) leave() {
	fmt.Fprint(s.out, "\x1b[?25h")
	if s.raw != nil {
		_ = term.Restore(int(s.in.Fd()), s.raw)
		s.raw = nil
	}
}

func (s *screen) clear() {
	if s.rows <= 0 {
		return
	}
	fmt.Fprint(s.out, "\r")
	if s.rows > 1 {
		fmt.Fprintf(s.out, "\x1b[%dA", s.rows-1)
	}
	fmt.Fprint(s.out, "\x1b[J")
	s.rows = 0
}

func (s *screen) draw(lines []string) {
	s.clear()
	w := s.width()
	h := s.height()
	var fitted []string
	for _, line := range lines {
		fitted = append(fitted, clip(line, w))
	}
	if len(fitted) > h {
		fitted = fitted[:h]
	}
	for i, line := range fitted {
		fmt.Fprint(s.out, line)
		if i < len(fitted)-1 {
			fmt.Fprint(s.out, "\r\n")
		}
	}
	s.rows = len(fitted)
}

func visLen(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && !((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) {
				i++
			}
			if i < len(s) {
				i++
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError {
			continue
		}
		n++
	}
	return n
}

// clip truncates to at most width visible columns. Terminal wrap is not used.
func clip(s string, width int) string {
	if width < 1 {
		return ""
	}
	if visLen(s) <= width {
		return s
	}
	budget := width - 1
	var b []byte
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !((s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= 'a' && s[j] <= 'z')) {
				j++
			}
			if j < len(s) {
				j++
			}
			b = append(b, s[i:j]...)
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if n >= budget {
			break
		}
		b = append(b, s[i:i+size]...)
		i += size
		if r != utf8.RuneError {
			n++
		}
	}
	return string(b) + "…"
}

type keyEvent struct {
	name string
	ctrl bool
	r    rune
}

func readKey(in *os.File) (keyEvent, error) {
	var buf [4]byte
	if _, err := in.Read(buf[:1]); err != nil {
		return keyEvent{}, err
	}
	b := buf[0]
	switch b {
	case 3:
		return keyEvent{name: "c", ctrl: true}, nil
	case 13, 10:
		return keyEvent{name: "return"}, nil
	case 127, 8:
		return keyEvent{name: "backspace"}, nil
	case 9:
		return keyEvent{name: "tab"}, nil
	case 32:
		return keyEvent{name: "space", r: ' '}, nil
	case 27:
		if _, err := in.Read(buf[:1]); err != nil {
			return keyEvent{name: "escape"}, nil
		}
		if buf[0] != '[' {
			return keyEvent{name: "escape"}, nil
		}
		if _, err := in.Read(buf[:1]); err != nil {
			return keyEvent{name: "escape"}, nil
		}
		switch buf[0] {
		case 'A':
			return keyEvent{name: "up"}, nil
		case 'B':
			return keyEvent{name: "down"}, nil
		case 'C':
			return keyEvent{name: "right"}, nil
		case 'D':
			return keyEvent{name: "left"}, nil
		}
		return keyEvent{name: "escape"}, nil
	}
	if b < 32 {
		return keyEvent{}, nil
	}
	need := 1
	if b >= 0xF0 {
		need = 4
	} else if b >= 0xE0 {
		need = 3
	} else if b >= 0xC0 {
		need = 2
	}
	n := 1
	for n < need {
		if _, err := in.Read(buf[n : n+1]); err != nil {
			break
		}
		n++
	}
	r, _ := utf8.DecodeRune(buf[:n])
	if r == utf8.RuneError || unicode.IsControl(r) {
		return keyEvent{}, nil
	}
	return keyEvent{r: r}, nil
}
