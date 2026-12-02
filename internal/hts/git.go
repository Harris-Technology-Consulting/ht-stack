package hts

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func findGitRoot(start string) string {
	cur := start
	for {
		if pathExists(filepath.Join(cur, ".git")) {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

type cmdOut struct {
	ok     bool
	stdout string
	stderr string
}

func runCmd(name string, args []string, cwd string, extraEnv []string) cmdOut {
	cmd := exec.Command(name, args...)
	cmd.Dir = cwd
	if extraEnv != nil {
		cmd.Env = extraEnv
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return cmdOut{ok: err == nil, stdout: strings.TrimSpace(stdout.String()), stderr: strings.TrimSpace(stderr.String())}
}

// runInteractive attaches the current TTY so tools like `gh auth login` can prompt.
func runInteractive(name string, args []string, cwd string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = cwd
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runGit(args []string, cwd string) cmdOut {
	return runCmd("git", args, cwd, nil)
}

func hasCmd(name string) bool {
	return runCmd(name, []string{"--version"}, "", nil).ok
}

func ensureGitRepo(cwd string) (root string, created bool, err error) {
	if existing := findGitRoot(cwd); existing != "" {
		return existing, false, nil
	}
	init := runGit([]string{"init"}, cwd)
	if !init.ok {
		detail := init.stderr
		if detail == "" {
			detail = init.stdout
		}
		return "", false, htsErr("git init failed in "+cwd+": "+detail, "check the directory exists and is writable, and that git is installed", 1)
	}
	return cwd, true, nil
}
