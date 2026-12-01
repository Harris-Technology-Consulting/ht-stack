package hts

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func cmdSync(flags GlobalFlags, args []string) (Result, error) {
	passthrough := map[string]bool{"--pull": true, "--push": true, "--dry-run": true}
	for _, a := range args {
		if !passthrough[a] {
			return Result{}, usageError("unknown sync option '"+a+"'", "usage: hts sync [--pull | --push] [--dry-run]")
		}
	}
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	if !sdlcEnabled(loadManifest(root)) {
		return Result{}, usageError("lifecycle is not enabled in this repo", "run `hts enable lifecycle` (beads + Linear)")
	}
	var problems []Check
	for _, c := range checkSdlc(root) {
		if c.Level == "fail" {
			problems = append(problems, c)
		}
	}
	if len(problems) > 0 {
		var details []string
		for _, p := range problems {
			details = append(details, p.Detail)
		}
		return Result{}, htsErr(strings.Join(details, "; "), problems[0].Hint, 1)
	}
	applied, err := applyLinearConfig(root)
	if err != nil {
		return Result{}, err
	}
	bdArgs := append([]string{"linear", "sync"}, args...)
	if !flags.JSON {
		fmt.Fprint(os.Stdout, out.Cyan("→")+" bd "+strings.Join(bdArgs, " ")+"\n")
	}
	cmd := exec.Command("bd", bdArgs...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "BD_NON_INTERACTIVE=1")
	var outBuf, errBuf strings.Builder
	if flags.JSON {
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	if err := cmd.Run(); err != nil {
		detail := "see bd output above"
		if flags.JSON {
			s := strings.TrimSpace(errBuf.String() + "\n" + outBuf.String())
			if line := strings.Split(s, "\n")[0]; line != "" {
				detail = line
			}
		}
		return Result{}, htsErr("Linear sync failed ("+detail+")", "debug with `bd linear status`", 1)
	}
	verb := "Synced"
	if contains(args, "--dry-run") {
		verb = "Previewed"
	}
	data := map[string]any{"root": root, "applied": applied, "args": args}
	if flags.JSON {
		data["output"] = outBuf.String()
	}
	return Result{
		OK: true, Command: "sync",
		Message: out.Green("✓") + " " + verb + " beads ↔ " + out.Bold("Linear"),
		Data:    data,
	}, nil
}
