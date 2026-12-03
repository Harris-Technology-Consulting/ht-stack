package hts

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var htsBin string

func TestMain(m *testing.M) {
	_, file, _, _ := runtime.Caller(0)
	modRoot := filepath.Join(filepath.Dir(file), "..", "..")
	tmp, err := os.MkdirTemp("", "htsbin")
	if err != nil {
		panic(err)
	}
	htsBin = filepath.Join(tmp, "hts")
	cmd := exec.Command("go", "build", "-o", htsBin, "./cmd/hts")
	cmd.Dir = modRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(string(out) + err.Error())
	}
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

func htsRun(t *testing.T, cwd string, args []string, extraEnv map[string]string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(htsBin, args...)
	cmd.Dir = cwd
	cmd.Env = mergeEnv(extraEnv)
	var outb, errb strings.Builder
	cmd.Stdout = &outb
	cmd.Stderr = &errb
	err := cmd.Run()
	code = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	return outb.String(), errb.String(), code
}

func mergeEnv(extra map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	for k, v := range extra {
		out = append(out, k+"="+v)
		seen[k] = true
	}
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if !seen[k] {
			out = append(out, e)
		}
	}
	return out
}

func tmpDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func TestUnknownCommand(t *testing.T) {
	dir := tmpDir(t)
	_, stderr, code := htsRun(t, dir, []string{"doctr"}, nil)
	if code != 2 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(stderr, "error: unknown command 'doctr'") || !strings.Contains(stderr, "hts doctor") {
		t.Fatal(stderr)
	}
}

func TestUnknownModule(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	_, stderr, code := htsRun(t, dir, []string{"enable", "nope"}, nil)
	if code != 2 {
		t.Fatalf("code %d %s", code, stderr)
	}
	if !strings.Contains(stderr, "unknown module 'nope'") || !strings.Contains(stderr, "known modules:") {
		t.Fatal(stderr)
	}
}

func TestNoANSIWhenNotTTY(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	stdout, _, _ := htsRun(t, dir, []string{"doctor"}, nil)
	if strings.Contains(stdout, "\x1b[") {
		t.Fatal("ansi leaked")
	}
}

func TestVersionJSON(t *testing.T) {
	dir := tmpDir(t)
	stdout, _, code := htsRun(t, dir, []string{"version", "--json"}, nil)
	if code != 0 {
		t.Fatal(code)
	}
	var j struct {
		OK   bool `json:"ok"`
		Data struct {
			Version string `json:"version"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &j); err != nil {
		t.Fatal(err, stdout)
	}
	if !j.OK || j.Data.Version != "0.1.0" {
		t.Fatalf("%+v", j)
	}
}

func TestGitlabForgeFirstClass(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	cfg := filepath.Join(dir, ".hts", "config.yaml")
	b, _ := os.ReadFile(cfg)
	s := strings.Replace(string(b), "forge: github", "forge: gitlab", 1)
	_ = os.WriteFile(cfg, []byte(s), 0o644)
	stdout, _, code := htsRun(t, dir, []string{"doctor", "--json"}, nil)
	if code != 0 {
		t.Fatal(code, stdout)
	}
	if strings.Contains(stdout, "only github is implemented") {
		t.Fatal(stdout)
	}
	var j struct {
		Data struct {
			Checks []struct {
				ID string `json:"id"`
			} `json:"checks"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &j)
	n := 0
	for _, c := range j.Data.Checks {
		if strings.HasPrefix(c.ID, "forge:") {
			n++
		}
	}
	if n == 0 {
		t.Fatal("no forge checks")
	}
}

func TestInitWritesPreference(t *testing.T) {
	dir := tmpDir(t)
	stdout, stderr, code := htsRun(t, dir, []string{"init", "--json"}, nil)
	if code != 0 {
		t.Fatal(code, stdout, stderr)
	}
	var j struct {
		OK   bool `json:"ok"`
		Data struct {
			Preference struct {
				Ownership string `json:"ownership"`
			} `json:"preference"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &j); err != nil {
		t.Fatal(err, stdout)
	}
	if !j.OK || j.Data.Preference.Ownership != "client" {
		t.Fatalf("%+v", j)
	}
	if _, err := os.Stat(filepath.Join(dir, ".hts", "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".hts", "secrets.env.example")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hts.stack.yaml")); err != nil {
		t.Fatal(err)
	}
	gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if !strings.Contains(string(gi), ".hts/secrets.env") || !strings.Contains(string(gi), ".beads/config.local.yaml") {
		t.Fatal(string(gi))
	}
}

func TestInitEnableDoctor(t *testing.T) {
	dir := tmpDir(t)
	stdout, _, code := htsRun(t, dir, []string{"init", "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout)
	}
	var initJ struct {
		OK   bool `json:"ok"`
		Data struct {
			ManifestCreated bool `json:"manifestCreated"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &initJ)
	if !initJ.OK || !initJ.Data.ManifestCreated {
		t.Fatalf("%+v", initJ)
	}
	stdout, _, code = htsRun(t, dir, []string{"enable", "knowledge", "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout)
	}
	var en struct {
		OK   bool `json:"ok"`
		Data struct {
			Modules []string `json:"modules"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &en)
	if !en.OK || !contains(en.Data.Modules, "knowledge") {
		t.Fatalf("%+v", en)
	}
	stdout, _, code = htsRun(t, dir, []string{"doctor", "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout)
	}
	var doc struct {
		OK   bool `json:"ok"`
		Data struct {
			EnabledModules []string `json:"enabledModules"`
			Preference     struct {
				Harnesses []string `json:"harnesses"`
			} `json:"preference"`
			Secrets []struct {
				ID      string `json:"id"`
				Present bool   `json:"present"`
			} `json:"secrets"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &doc)
	if !doc.OK || !contains(doc.Data.EnabledModules, "knowledge") {
		t.Fatalf("%+v", doc)
	}
	if len(doc.Data.Preference.Harnesses) != 1 || doc.Data.Preference.Harnesses[0] != "cursor" {
		t.Fatalf("%v", doc.Data.Preference.Harnesses)
	}
	_ = os.WriteFile(filepath.Join(dir, ".hts", "secrets.env"), []byte("NOTION_API_KEY=super-secret-value\n"), 0o644)
	stdout, _, _ = htsRun(t, dir, []string{"doctor", "--json"}, nil)
	if strings.Contains(stdout, "super-secret-value") {
		t.Fatal("leaked secret")
	}
	_ = json.Unmarshal([]byte(stdout), &doc)
	found := false
	for _, s := range doc.Data.Secrets {
		if s.ID == "hts_secrets_file" && s.Present {
			found = true
		}
	}
	if !found {
		t.Fatal(doc.Data.Secrets)
	}
}

func TestEnableData(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	stdout, _, code := htsRun(t, dir, []string{"enable", "data", "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, ".hts", "data.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs", "data-enrichment.md")); err != nil {
		t.Fatal(err)
	}
	stdout, _, _ = htsRun(t, dir, []string{"doctor", "--json"}, nil)
	var doc struct {
		Data struct {
			EnabledModules []string `json:"enabledModules"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &doc)
	if !contains(doc.Data.EnabledModules, "data") {
		t.Fatal(doc.Data.EnabledModules)
	}
}

func TestHeadlessProfile(t *testing.T) {
	dir := tmpDir(t)
	profile := filepath.Join(dir, "profile.yaml")
	_ = os.WriteFile(profile, []byte("ownership: client\nharness: claude\nrunner: local\nforge: github\nsetup: true\nmodules:\n  - docs\n"), 0o644)
	stdout, stderr, code := htsRun(t, dir, []string{"init", "--headless", "--profile", profile, "--json"}, nil)
	if code != 0 {
		t.Fatal(code, stdout, stderr)
	}
	var j struct {
		OK   bool `json:"ok"`
		Data struct {
			Preference struct {
				Ownership string   `json:"ownership"`
				Harnesses []string `json:"harnesses"`
			} `json:"preference"`
			Modules []string `json:"modules"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &j)
	if !j.OK || j.Data.Preference.Ownership != "client" {
		t.Fatalf("%+v", j)
	}
	if len(j.Data.Preference.Harnesses) != 1 || j.Data.Preference.Harnesses[0] != "claude" {
		t.Fatalf("%v", j.Data.Preference.Harnesses)
	}
	if len(j.Data.Modules) != 1 || j.Data.Modules[0] != "knowledge" {
		t.Fatalf("%v", j.Data.Modules)
	}
	if _, err := os.Stat(filepath.Join(dir, ".hts", "knowledge.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", "hts", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestMultiHarnessProfile(t *testing.T) {
	dir := tmpDir(t)
	profile := filepath.Join(dir, "profile.yaml")
	_ = os.WriteFile(profile, []byte("ownership: client\nharnesses: [cursor, claude]\nsetup: true\nmodules:\n  - docs\n"), 0o644)
	stdout, _, code := htsRun(t, dir, []string{"init", "--headless", "--profile", profile, "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout)
	}
	var j struct {
		Data struct {
			Preference struct {
				Harnesses []string `json:"harnesses"`
			} `json:"preference"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &j)
	if strings.Join(j.Data.Preference.Harnesses, ",") != "cursor,claude" {
		t.Fatal(j.Data.Preference.Harnesses)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cursor", "rules", "hts.mdc")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", "hts", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, ".hts", "config.yaml"))
	if !strings.Contains(string(cfg), "harnesses: [cursor, claude]") {
		t.Fatal(string(cfg))
	}
}

func TestSetupHarnesses(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	stdout, _, _ := htsRun(t, dir, []string{"setup", "claude", "codex", "--json"}, nil)
	var j struct {
		Data struct {
			Harnesses []string `json:"harnesses"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &j)
	if strings.Join(j.Data.Harnesses, ",") != "claude,codex" {
		t.Fatal(j.Data.Harnesses)
	}
	_, stderr, code := htsRun(t, dir, []string{"setup", "cursor", "vim"}, nil)
	if code != 2 || !strings.Contains(stderr, "unknown harness 'vim'") {
		t.Fatal(code, stderr)
	}
}

func TestSyncIsRetired(t *testing.T) {
	dir := tmpDir(t)
	_, stderr, code := htsRun(t, dir, []string{"sync"}, nil)
	if code != 2 || !strings.Contains(stderr, "unknown command 'sync'") {
		t.Fatal(code, stderr)
	}
	if !strings.Contains(stderr, "hts bd sync") {
		t.Fatalf("a removed command should say what replaced it: %s", stderr)
	}
}

func TestKnowledgeDetect(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	_ = os.MkdirAll(filepath.Join(dir, "handbook", "runbooks"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "handbook", "runbooks", "recon.md"), []byte("# Recon\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "mkdocs.yml"), []byte("site_name: x\ndocs_dir: handbook\n"), 0o644)
	stdout, _, _ := htsRun(t, dir, []string{"enable", "docs", "notion", "--json"}, nil)
	var en struct {
		Data struct {
			Modules []string `json:"modules"`
		} `json:"data"`
		Warnings []string `json:"warnings"`
	}
	_ = json.Unmarshal([]byte(stdout), &en)
	if strings.Join(en.Data.Modules, ",") != "knowledge" {
		t.Fatal(en.Data.Modules)
	}
	if !strings.Contains(strings.Join(en.Warnings, " "), "now part of `knowledge`") {
		t.Fatal(en.Warnings)
	}
	kb, _ := os.ReadFile(filepath.Join(dir, ".hts", "knowledge.yaml"))
	if !strings.Contains(string(kb), "handbook") {
		t.Fatal(string(kb))
	}
	if _, err := os.Stat(filepath.Join(dir, "knowledge", "index.md")); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorPrimeKnowledge(t *testing.T) {
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	htsRun(t, dir, []string{"enable", "knowledge", "--json"}, nil)
	stdout, _, _ := htsRun(t, dir, []string{"doctor", "--json"}, nil)
	var doc struct {
		OK   bool `json:"ok"`
		Data struct {
			Checks []struct {
				ID    string `json:"id"`
				Level string `json:"level"`
			} `json:"checks"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &doc)
	if !doc.OK {
		t.Fatal(stdout)
	}
	ok := false
	for _, c := range doc.Data.Checks {
		if c.ID == "knowledge:tree" && c.Level == "ok" {
			ok = true
		}
	}
	if !ok {
		t.Fatal(stdout)
	}
	prime, _, _ := htsRun(t, dir, []string{"prime", "--print"}, nil)
	if !strings.Contains(prime, "knowledge/index.md") {
		t.Fatal(prime)
	}
}

func bdInstalled() bool {
	return exec.Command("bd", "--version").Run() == nil
}

func TestLegacyLinearMapsToLifecycle(t *testing.T) {
	if !bdInstalled() {
		t.Skip("bd not installed")
	}
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	stdout, _, _ := htsRun(t, dir, []string{"enable", "linear", "--json"}, nil)
	var en struct {
		Data struct {
			Modules []string `json:"modules"`
		} `json:"data"`
		Warnings []string `json:"warnings"`
	}
	_ = json.Unmarshal([]byte(stdout), &en)
	if strings.Join(en.Data.Modules, ",") != "lifecycle" {
		t.Fatal(en.Data.Modules)
	}
	if !strings.Contains(strings.Join(en.Warnings, " "), "now part of `lifecycle`") {
		t.Fatal(en.Warnings)
	}
	if _, err := os.Stat(filepath.Join(dir, ".beads", "metadata.json")); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := htsRun(t, dir, []string{"doctor", "--json"}, map[string]string{"LINEAR_API_KEY": "", "LINEAR_TEAM_ID": ""})
	if code != 1 {
		t.Fatal(code, stdout)
	}
	var doc struct {
		Data struct {
			Checks []struct {
				ID    string `json:"id"`
				Level string `json:"level"`
			} `json:"checks"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &doc)
	var fails []string
	for _, c := range doc.Data.Checks {
		if c.Level == "fail" {
			fails = append(fails, c.ID)
		}
	}
	if strings.Join(fails, ",") != "lifecycle:linear,secret:linear" {
		t.Fatal(fails)
	}
}

func TestProfileLinearTeam(t *testing.T) {
	if !bdInstalled() {
		t.Skip("bd not installed")
	}
	dir := tmpDir(t)
	run := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, _ := cmd.CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	run("git", "init", "-q")
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# client\n"), 0o644)
	run("git", "add", "-A")
	cmd := exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "existing")
	cmd.Dir = dir
	_ = cmd.Run()
	head := run("git", "rev-parse", "HEAD")
	profile := filepath.Join(dir, "profile.yaml")
	_ = os.WriteFile(profile, []byte("ownership: client\nharnesses: [claude]\nlinear:\n  team_id: \"team-uuid-123\"\nstore:\n  type: \"none\"\nsetup: false\nmodules:\n  - sdlc\n  - docs\n"), 0o644)
	stdout, stderr, code := htsRun(t, dir, []string{"init", "--headless", "--profile", profile, "--json"}, nil)
	if code != 0 {
		t.Fatal(code, stdout, stderr)
	}
	var j struct {
		Data struct {
			Modules []string `json:"modules"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &j)
	if strings.Join(j.Data.Modules, ",") != "lifecycle,knowledge" {
		t.Fatal(j.Data.Modules)
	}
	if run("git", "rev-parse", "HEAD") != head {
		t.Fatal("bd commit not undone")
	}
	lc, _ := os.ReadFile(filepath.Join(dir, ".hts", "lifecycle.yaml"))
	if !strings.Contains(string(lc), `team_id: "team-uuid-123"`) {
		t.Fatal(string(lc))
	}
	if run("bd", "config", "get", "linear.team_id") != "team-uuid-123" {
		t.Fatal("team id")
	}
	if run("bd", "config", "get", "linear.outbound_state_map.in_progress") != "In Progress" {
		t.Fatal("state map")
	}
	stdout, _, _ = htsRun(t, dir, []string{"doctor", "--json"}, map[string]string{"LINEAR_API_KEY": ""})
	var noKey struct {
		Data struct {
			Checks []struct {
				ID    string `json:"id"`
				Level string `json:"level"`
			} `json:"checks"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(stdout), &noKey)
	for _, c := range noKey.Data.Checks {
		if c.ID == "secret:linear" && c.Level != "fail" {
			t.Fatal(c)
		}
	}
	stdout, _, _ = htsRun(t, dir, []string{"doctor", "--json"}, map[string]string{"LINEAR_API_KEY": "lin_api_secret_xyz"})
	if strings.Contains(stdout, "lin_api_secret_xyz") {
		t.Fatal("leaked")
	}
	var withKey struct {
		OK bool `json:"ok"`
	}
	_ = json.Unmarshal([]byte(stdout), &withKey)
	if !withKey.OK {
		t.Fatal(stdout)
	}
}
