package hts

import (
	"fmt"
	"os"
	"sync"
	"time"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const (
	// A step that finishes faster than this never shows a spinner, so quick runs do not flicker.
	spinnerDelay    = 200 * time.Millisecond
	spinnerInterval = 80 * time.Millisecond
	clearLine       = "\r\x1b[2K"
)

// animationOn reports whether moving output is appropriate: a person at a terminal, not CI, not a
// dumb terminal. Everywhere else a spinner would only fill logs with control characters.
func animationOn() bool {
	return progressOn && os.Getenv("TERM") != "dumb" && os.Getenv("CI") == ""
}

// spin shows a loading indicator on stderr until the returned stop function is called.
//
//	stop := spin("Publishing beads…")
//	defer stop()
//
// In a terminal it animates. On a terminal that cannot animate (TERM=dumb, CI) it prints one plain
// line. When stderr is not a terminal, or under --json or --quiet, it prints nothing. stop is safe
// to call more than once. Do not prompt while a spinner is running; stop it first.
func spin(message string) (stop func()) {
	if !progressOn {
		return func() {}
	}
	if !animationOn() {
		fmt.Fprintln(os.Stderr, errc.Dim(message))
		return func() {}
	}

	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-done:
			return
		case <-time.After(spinnerDelay):
		}
		ticker := time.NewTicker(spinnerInterval)
		defer ticker.Stop()
		for i := 0; ; i++ {
			fmt.Fprintf(os.Stderr, "%s%s %s", clearLine, errc.Cyan(spinnerFrames[i%len(spinnerFrames)]), errc.Dim(message))
			select {
			case <-ticker.C:
			case <-done:
				fmt.Fprint(os.Stderr, clearLine)
				return
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			<-finished
		})
	}
}
