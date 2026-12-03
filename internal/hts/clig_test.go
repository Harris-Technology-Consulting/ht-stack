package hts

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const profileYAML = "engagement: discovery\nharnesses: [cursor]\nsetup: false\ndiscover: false\nmodules:\n  - knowledge\n"

func TestHelpWinsOverOtherErrors(t *testing.T) {
	dir := tmpDir(t)
	stdout, stderr, code := htsRun(t, dir, []string{"enable", "--bogus", "--help"}, nil)
	if code != 0 || !strings.Contains(stdout, "hts enable") {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
	// Missing required arguments must not hide help either.
	stdout, _, code = htsRun(t, dir, []string{"setup", "-h"}, nil)
	if code != 0 || !strings.Contains(stdout, "hts setup") {
		t.Fatalf("code %d %q", code, stdout)
	}
}

func TestUnknownFlagSuggestsClosest(t *testing.T) {
	_, stderr, code := htsRun(t, tmpDir(t), []string{"prime", "--prnt"}, nil)
	if code != 2 || !strings.Contains(stderr, "did you mean `--print`") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestHelpForUnknownCommandIsAnError(t *testing.T) {
	_, stderr, code := htsRun(t, tmpDir(t), []string{"help", "nope"}, nil)
	if code != 2 || !strings.Contains(stderr, "unknown command 'nope'") {
		t.Fatalf("code %d %q", code, stderr)
	}
	_, stderr, code = htsRun(t, tmpDir(t), []string{"nope", "--help"}, nil)
	if code != 2 || !strings.Contains(stderr, "unknown command 'nope'") {
		t.Fatalf("`nope --help` should still be an error: code %d %q", code, stderr)
	}
}

func TestBareCommandIsConciseAndHelpIsFull(t *testing.T) {
	dir := tmpDir(t)
	concise, _, code := htsRun(t, dir, nil, nil)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"Usage:", "Examples:", "Commands:", "hts --help"} {
		if !strings.Contains(concise, want) {
			t.Fatalf("concise help missing %q:\n%s", want, concise)
		}
	}
	if strings.Contains(concise, "Exit codes:") {
		t.Fatalf("concise help should leave exit codes to --help:\n%s", concise)
	}
	full, _, _ := htsRun(t, dir, []string{"--help"}, nil)
	for _, want := range []string{"Exit codes:", "Flags:", issuesURL, docsURL, "--no-color", "--no-input", "--quiet"} {
		if !strings.Contains(full, want) {
			t.Fatalf("full help missing %q:\n%s", want, full)
		}
	}
}

func TestCommandHelpListsExamplesBeforeFlags(t *testing.T) {
	stdout, _, _ := htsRun(t, tmpDir(t), []string{"prime", "--help"}, nil)
	ex, fl := strings.Index(stdout, "Examples:"), strings.Index(stdout, "Flags:")
	if ex < 0 || fl < 0 || ex > fl {
		t.Fatalf("examples should come before flags:\n%s", stdout)
	}
}

func TestShortVIsNotVersion(t *testing.T) {
	_, _, code := htsRun(t, tmpDir(t), []string{"-v"}, nil)
	if code != 2 {
		t.Fatalf("-v is ambiguous and must not be accepted, got code %d", code)
	}
	stdout, _, code := htsRun(t, tmpDir(t), []string{"--version"}, nil)
	if code != 0 || strings.TrimSpace(stdout) != Version {
		t.Fatalf("--version: code %d %q", code, stdout)
	}
}

func TestDeprecatedShortProfileStillWorksAndWarns(t *testing.T) {
	dir := tmpDir(t)
	profile := filepath.Join(dir, "p.yaml")
	_ = os.WriteFile(profile, []byte(profileYAML), 0o644)
	_, stderr, code := htsRun(t, dir, []string{"init", "--headless", "-f", profile, "--json"}, nil)
	if code != 0 {
		t.Fatalf("code %d %s", code, stderr)
	}
	if !strings.Contains(stderr, "-f is deprecated") || !strings.Contains(stderr, "--profile") {
		t.Fatalf("expected a deprecation warning, got %q", stderr)
	}
}

func TestProfileFromStdin(t *testing.T) {
	dir := tmpDir(t)
	cmd := exec.Command(htsBin, "init", "--no-input", "--profile", "-", "--json")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(profileYAML)
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v %s", err, b)
	}
	if !strings.Contains(string(b), `"knowledge"`) {
		t.Fatalf("profile from stdin was not applied: %s", b)
	}
}

func TestCwdMustBeADirectory(t *testing.T) {
	_, stderr, code := htsRun(t, tmpDir(t), []string{"-C", "/definitely/not/here", "doctor"}, nil)
	if code != 2 || !strings.Contains(stderr, "not a directory") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestNoColorFlagAndEnv(t *testing.T) {
	dir := tmpDir(t)
	force := map[string]string{"FORCE_COLOR": "1", "NO_COLOR": "", "HTS_NO_COLOR": "", "TERM": "xterm"}
	colored, _, _ := htsRun(t, dir, []string{"--help"}, force)
	if !strings.Contains(colored, "\x1b[") {
		t.Fatal("FORCE_COLOR should color help")
	}
	plain, _, _ := htsRun(t, dir, []string{"--help", "--no-color"}, force)
	if strings.Contains(plain, "\x1b[") {
		t.Fatal("--no-color must win")
	}
	plain, _, _ = htsRun(t, dir, []string{"--help"}, map[string]string{"FORCE_COLOR": "1", "NO_COLOR": "", "HTS_NO_COLOR": "1", "TERM": "xterm"})
	if strings.Contains(plain, "\x1b[") {
		t.Fatal("HTS_NO_COLOR must win")
	}
}

func TestQuietSkipsSuccessMessage(t *testing.T) {
	dir := tmpDir(t)
	stdout, stderr, code := htsRun(t, dir, []string{"init", "--no-input", "--quiet"}, nil)
	if code != 0 || strings.TrimSpace(stdout) != "" {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
	// Errors still show.
	_, stderr, code = htsRun(t, dir, []string{"enable", "nope", "--quiet"}, nil)
	if code != 2 || !strings.Contains(stderr, "unknown module") {
		t.Fatalf("errors must survive --quiet: %d %q", code, stderr)
	}
	// Query commands are not "success messages": --quiet leaves their output alone.
	stdout, _, _ = htsRun(t, dir, []string{"halt", "--quiet"}, nil)
	if !strings.Contains(stdout, "not halted") {
		t.Fatalf("halt output was dropped: %q", stdout)
	}
}

func TestNonInteractiveInitWithoutProfileWarns(t *testing.T) {
	_, stderr, code := htsRun(t, tmpDir(t), []string{"init", "--no-input"}, nil)
	if code != 0 || !strings.Contains(stderr, "no --profile given") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestInitListsFilesItWrote(t *testing.T) {
	dir := tmpDir(t)
	stdout, _, code := htsRun(t, dir, []string{"init", "--no-input"}, nil)
	if code != 0 || !strings.Contains(stdout, "Files written:") || !strings.Contains(stdout, filepath.Join(".hts", "config.yaml")) {
		t.Fatalf("code %d\n%s", code, stdout)
	}
}

func TestPrimePrintsWhenStdoutIsNotATerminal(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--no-input"}, nil)
	stdout, _, code := htsRun(t, dir, []string{"prime"}, nil)
	if code != 0 || !strings.Contains(stdout, "# HT Stack agent context") {
		t.Fatalf("piped prime must print the context, got code %d %q", code, stdout)
	}
}

func TestHaltArgumentTypoSuggestsClear(t *testing.T) {
	_, stderr, code := htsRun(t, tmpDir(t), []string{"halt", "clr"}, nil)
	if code != 2 || !strings.Contains(stderr, "did you mean `hts halt clear`") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestFailedWriteIsNotReportedAsSuccess(t *testing.T) {
	dir := tmpDir(t)
	// A file where the .hts directory should go makes every write under it fail.
	if err := os.WriteFile(filepath.Join(dir, ".hts"), []byte("in the way"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := htsRun(t, dir, []string{"init", "--no-input"}, nil)
	if code != 1 || !strings.Contains(stderr, "could not write files") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestSecretFilesAreOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	// Pre-existing, world-readable file: must be tightened, not just left alone.
	if err := os.MkdirAll(filepath.Join(dir, ".hts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretsPath(dir), []byte("OLD=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	saveSecretEnv(dir, "NOTION_API_KEY", "secret")
	if _, err := saveBeadsLocal(dir, map[string]string{"api_key": "lin_api_x"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{secretsPath(dir), beadsLocalPath(dir)} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s is %v, want 0600", p, info.Mode().Perm())
		}
	}
	if err := takeWriteFailures(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresURLNeverReachesArgv(t *testing.T) {
	env, err := pgEnvFromURL("postgres://app:s3cret@db.example.com:5433/sales?sslmode=require")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"PGHOST=db.example.com", "PGPORT=5433", "PGUSER=app", "PGPASSWORD=s3cret", "PGDATABASE=sales", "PGSSLMODE=require"}
	for _, w := range want {
		if !contains(env, w) {
			t.Fatalf("missing %s in %v", w, env)
		}
	}
	_, err = pgEnvFromURL("not a url with s3cret")
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("error must not echo the value: %v", err)
	}
}

func TestClosest(t *testing.T) {
	cases := []struct{ in, want string }{
		{"doctr", "doctor"}, {"enabel", "enable"}, {"prim", "prime"}, {"--prnt", ""},
		{"halt", "halt"}, {"zzz", ""}, {"", ""},
	}
	names := commandNames()
	for _, c := range cases {
		if c.in == "--prnt" {
			if got := closest(c.in, []string{"--print", "--json"}); got != "--print" {
				t.Fatalf("closest(%q) = %q", c.in, got)
			}
			continue
		}
		if got := closest(c.in, names); got != c.want {
			t.Fatalf("closest(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestBdExitCodeFromSignal(t *testing.T) {
	cmd := exec.Command("sh", "-c", "kill -TERM $$")
	err := cmd.Run()
	ee, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("expected an exit error, got %v", err)
	}
	if got := exitCodeOf(ee); got != 143 {
		t.Fatalf("killed by SIGTERM should exit 143, got %d", got)
	}
	cmd = exec.Command("sh", "-c", "exit 7")
	ee, _ = cmd.Run().(*exec.ExitError)
	if got := exitCodeOf(ee); got != 7 {
		t.Fatalf("got %d", got)
	}
}

func TestCrashIsReportedWithLogAndLink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	code := reportCrash("boom", "doctor", true)
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	var logs []string
	_ = filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), "crash-") {
			logs = append(logs, p)
		}
		return nil
	})
	if len(logs) != 1 {
		t.Fatalf("expected one crash log under %s, got %v", home, logs)
	}
	body, _ := os.ReadFile(logs[0])
	if !strings.Contains(string(body), "panic: boom") || !strings.Contains(string(body), "goroutine") {
		t.Fatalf("crash log missing the panic or stack:\n%s", body)
	}
	if info, _ := os.Stat(logs[0]); info.Mode().Perm() != 0o600 {
		t.Fatalf("crash log mode %v", info.Mode().Perm())
	}
}

// captureStderr runs fn with os.Stderr redirected and returns what was written.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = orig }()
	fn()
	_ = w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

func TestSpinnerAnimatesSlowStepsAndClearsItself(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("CI", "")
	progressOn = true
	defer func() { progressOn = false }()

	got := captureStderr(t, func() {
		stop := spin("Working…")
		time.Sleep(spinnerDelay + 3*spinnerInterval)
		stop()
		stop() // calling stop twice is safe
	})
	if !strings.Contains(got, "Working…") || !strings.Contains(got, spinnerFrames[0]) {
		t.Fatalf("expected spinner frames, got %q", got)
	}
	if !strings.HasSuffix(got, clearLine) {
		t.Fatalf("spinner must erase its line when it stops, got %q", got)
	}
}

func TestSpinnerStaysQuietForFastStepsAndNonTerminals(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("CI", "")

	progressOn = true
	fast := captureStderr(t, func() { spin("Quick")() })
	if fast != "" {
		t.Fatalf("a step faster than the delay should show nothing, got %q", fast)
	}

	progressOn = false // stderr not a terminal, --json, or --quiet
	slow := captureStderr(t, func() {
		stop := spin("Slow")
		time.Sleep(spinnerDelay + spinnerInterval)
		stop()
	})
	if slow != "" {
		t.Fatalf("no spinner when nobody is watching, got %q", slow)
	}
}

func TestSpinnerFallsBackToOneLineOnDumbTerminalsAndCI(t *testing.T) {
	progressOn = true
	defer func() { progressOn = false }()
	for _, env := range []map[string]string{{"TERM": "dumb", "CI": ""}, {"TERM": "xterm", "CI": "true"}} {
		for k, v := range env {
			t.Setenv(k, v)
		}
		got := captureStderr(t, func() {
			stop := spin("Plain")
			time.Sleep(spinnerDelay + spinnerInterval)
			stop()
		})
		if strings.TrimSpace(got) != "Plain" || strings.Contains(got, "\r") || strings.Contains(got, "\x1b[2K") {
			t.Fatalf("%v: want one plain line, got %q", env, got)
		}
	}
}
