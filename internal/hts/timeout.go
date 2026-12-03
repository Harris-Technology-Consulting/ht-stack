package hts

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// networkTimeout returns how long to wait on a network or database call. HTS_TIMEOUT overrides the
// default; it takes a Go duration such as "45s" or "2m". A bad value falls back to the default.
func networkTimeout(def time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv("HTS_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return def
}

// timeoutHint explains how to wait longer after a timeout.
const timeoutHint = "set HTS_TIMEOUT (for example HTS_TIMEOUT=2m) to wait longer"

// runCmdTimeout is runCmd with a deadline. When the deadline passes the process is killed and the
// result carries a timeout message in stderr.
func runCmdTimeout(name string, args []string, cwd string, extraEnv []string, d time.Duration) cmdOut {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = cwd
	if extraEnv != nil {
		cmd.Env = extraEnv
	}
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	res := cmdOut{ok: err == nil, stdout: strings.TrimSpace(stdout.String()), stderr: strings.TrimSpace(stderr.String())}
	if ctx.Err() == context.DeadlineExceeded {
		res.ok = false
		res.stderr = name + " timed out after " + d.String()
	}
	return res
}
