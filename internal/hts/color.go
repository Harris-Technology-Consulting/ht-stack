package hts

import (
	"os"
	"strconv"

	"golang.org/x/term"
)

type painter struct{ on bool }

// colorDisabledByUser is set by --no-color.
var colorDisabledByUser bool

func newPainter(f *os.File) painter {
	if colorDisabledByUser || os.Getenv("NO_COLOR") != "" || os.Getenv("HTS_NO_COLOR") != "" {
		return painter{}
	}
	if os.Getenv("TERM") == "dumb" {
		return painter{}
	}
	if fc := os.Getenv("FORCE_COLOR"); fc != "" && fc != "0" {
		return painter{on: true}
	}
	return painter{on: term.IsTerminal(int(f.Fd()))}
}

func (p painter) wrap(code int, s string) string {
	if !p.on {
		return s
	}
	return "\x1b[" + strconv.Itoa(code) + "m" + s + "\x1b[0m"
}

func (p painter) Bold(s string) string   { return p.wrap(1, s) }
func (p painter) Dim(s string) string    { return p.wrap(2, s) }
func (p painter) Red(s string) string    { return p.wrap(31, s) }
func (p painter) Green(s string) string  { return p.wrap(32, s) }
func (p painter) Yellow(s string) string { return p.wrap(33, s) }
func (p painter) Cyan(s string) string   { return p.wrap(36, s) }
func (p painter) Gray(s string) string   { return p.wrap(90, s) }

var (
	out  = newPainter(os.Stdout)
	errc = newPainter(os.Stderr)
)

// configureColor re-reads the color decision once flags are known (--no-color).
func configureColor(noColor bool) {
	colorDisabledByUser = noColor
	out = newPainter(os.Stdout)
	errc = newPainter(os.Stderr)
}

func stdoutIsTTY() bool { return term.IsTerminal(int(os.Stdout.Fd())) }
func stderrIsTTY() bool { return term.IsTerminal(int(os.Stderr.Fd())) }
