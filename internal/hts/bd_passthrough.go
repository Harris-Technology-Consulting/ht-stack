package hts

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

// bdMovesBacklog reports whether a bd invocation sends or receives the shared backlog.
func bdMovesBacklog(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "sync":
		return true
	case "dolt":
		return len(args) > 1 && (args[1] == "push" || args[1] == "pull")
	}
	return false
}

// bdLinearSync reports whether a bd invocation is the Board stage (beads ↔ Linear).
func bdLinearSync(args []string) bool {
	return len(args) > 1 && args[0] == "linear" && args[1] == "sync"
}

// bdGuard refuses the two things hts must not allow silently: moving the backlog while halted,
// and moving it before init has set up the shared remote.
func bdGuard(args []string, halted *haltMarker, hasRemote bool) error {
	if halted != nil && (bdMovesBacklog(args) || bdLinearSync(args)) {
		return haltedError(*halted, "")
	}
	if bdMovesBacklog(args) && !hasRemote {
		return htsErr("beads has no shared remote yet, so this checkout cannot publish or pull the backlog",
			"run `hts init` (or `hts enable lifecycle`) in a terminal to set up the shared remote", 1)
	}
	return nil
}

// runBdPassthrough runs bd in the checkout with the same arguments and returns its exit code.
// Its only additions are the guard above, and recording a halt when `bd sync` exits 2.
func runBdPassthrough(flags GlobalFlags, args []string) int {
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	if !hasBd() {
		return fail(flags, "bd", htsErr("bd is not installed or not on PATH", "install beads (bd), then rerun `hts bd`", 1))
	}
	var halted *haltMarker
	if m, ok := readHaltMarker(root); ok {
		halted = &m
	}
	hasRemote := bdMovesBacklog(args) && len(beadsDoltRemotes(root)) > 0
	if err := bdGuard(args, halted, hasRemote); err != nil {
		return fail(flags, "bd", err)
	}

	isSync := len(args) > 0 && args[0] == "sync"
	cmd := exec.Command("bd", args...)
	cmd.Dir = root
	cmd.Env = bdPassthroughEnv()
	cmd.Stdin = os.Stdin
	// Give bd the real terminal so its colors, progress, and prompts behave as they do when run
	// directly. Only `bd sync` is captured (and tee'd), because a conflict report needs its output.
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if isSync {
		cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
		cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	}

	// Ctrl-C reaches bd directly (same process group); hts must outlive it to report bd's exit code.
	// Termination signals sent to hts alone are forwarded.
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)

	code := 0
	if err := cmd.Start(); err != nil {
		return fail(flags, "bd", htsErr("could not run bd: "+err.Error(), "", 1))
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sigs:
				if s != syscall.SIGINT {
					_ = cmd.Process.Signal(s)
				}
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	close(done)
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return fail(flags, "bd", htsErr("could not run bd: "+err.Error(), "", 1))
		}
		code = exitCodeOf(ee)
	}

	if isSync && code == bdSyncConflict {
		m, ids, err := recordHalt(root, code, buf.String())
		if err != nil {
			return fail(flags, "bd", err)
		}
		detail := ""
		if len(ids) > 0 {
			detail = " (issues: " + joinIDs(ids) + ")"
		}
		msg, hint, _ := errHint(haltedError(m, detail))
		printError(msg, hint)
	}
	return code
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ", "
		}
		out += id
	}
	return out
}

// exitCodeOf maps a finished process to a shell-style exit code: its own code, or 128+signal when
// a signal killed it (ExitCode alone reports -1 there, which would exit as 255).
func exitCodeOf(ee *exec.ExitError) int {
	if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ee.ExitCode()
}

// bdPassthroughEnv is bd's environment for `hts bd`. bd is only forced non-interactive when there
// is no terminal on stdin; a person at a terminal keeps bd's prompts.
func bdPassthroughEnv() []string {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		return os.Environ()
	}
	return bdEnv()
}
