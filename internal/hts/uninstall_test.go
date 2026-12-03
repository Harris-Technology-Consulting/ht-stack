package hts

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// fakeBd puts a stand-in `bd` on PATH. It records every invocation so tests can check which
// `bd setup <recipe> --remove` calls uninstall made.
func fakeBd(t *testing.T) (env map[string]string, logPath string) {
	t.Helper()
	dir := t.TempDir()
	logPath = filepath.Join(dir, "bd.log")
	script := `#!/bin/sh
echo "$@" >> "` + logPath + `"
case "$1" in
  --version) echo "bd 0.0.0-test" ;;
  init) mkdir -p .beads && echo '{}' > .beads/metadata.json && : > .beads/issues.jsonl ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"PATH": dir + string(os.PathListSeparator) + os.Getenv("PATH")}, logPath
}

// listFiles returns every regular file under root, relative and sorted, skipping .git.
func listFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() && rel == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func writeTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// initCheckout runs `hts init` with a profile that installs agent guidance for two harnesses,
// the knowledge base, the data module, and the lifecycle module.
func initCheckout(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	// The profile lives outside the checkout, as it would for a real user.
	profile := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(profile, []byte(strings.Join([]string{
		"engagement: greenfield",
		"harnesses: [cursor, claude]",
		"setup: true",
		"discover: false",
		"modules:",
		"  - knowledge",
		"  - data",
		"  - lifecycle",
		"",
	}, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := htsRun(t, dir, []string{"init", "--headless", "--profile", profile, "--quiet"}, env)
	if code != 0 {
		t.Fatal("init failed", code, stdout, stderr)
	}
}

func TestUninstallRestoresBaseline(t *testing.T) {
	dir := t.TempDir()

	// Files the user owns. Uninstall must leave every one of them exactly as it was.
	userFiles := map[string]string{
		"AGENTS.md":              "# My agents\n\nUse pnpm, not npm.\n",
		".gitignore":             "node_modules/\n",
		"knowledge/runbook.md":   "# Runbook\n",
		"docs/handbook.md":       "# Handbook\n",
		".cursor/rules/mine.mdc": "---\n---\nmine\n",
	}
	for rel, body := range userFiles {
		writeTestFile(t, dir, rel, body)
	}

	env, bdLog := fakeBd(t)
	initCheckout(t, dir, env)

	// Make sure init really wrote hts's files, so the test is meaningful.
	for _, rel := range []string{
		manifestName, ".hts/config.yaml", "knowledge/index.md", "docs/data-enrichment.md",
		"CLAUDE.md", ".cursor/rules/hts.mdc", ".agents/skills/hts/SKILL.md", ".beads/metadata.json",
	} {
		if !pathExists(filepath.Join(dir, rel)) {
			t.Fatalf("init did not write %s", rel)
		}
	}

	// A dry run changes nothing.
	stdout, stderr, code := htsRun(t, dir, []string{"uninstall", "--dry-run"}, env)
	if code != 0 {
		t.Fatal("dry run failed", code, stdout, stderr)
	}
	if !strings.Contains(stdout, manifestName) {
		t.Fatalf("dry run should list the manifest:\n%s", stdout)
	}
	if !pathExists(filepath.Join(dir, manifestName)) {
		t.Fatal("dry run removed files")
	}

	// Without a terminal and without --yes, uninstall refuses rather than guessing.
	_, stderr, code = htsRun(t, dir, []string{"uninstall"}, env)
	if code != 2 || !strings.Contains(stderr, "--yes") {
		t.Fatalf("want usage error asking for --yes, got code %d: %s", code, stderr)
	}
	if !pathExists(filepath.Join(dir, manifestName)) {
		t.Fatal("refused uninstall still removed files")
	}

	stdout, stderr, code = htsRun(t, dir, []string{"uninstall", "--yes"}, env)
	if code != 0 {
		t.Fatal("uninstall failed", code, stdout, stderr)
	}

	want := []string{
		".beads/issues.jsonl", // bd's own files stay: the backlog is not hts's to delete
		".beads/metadata.json",
		".cursor/rules/mine.mdc",
		".gitignore",
		"AGENTS.md",
		"docs/handbook.md",
		"knowledge/runbook.md",
	}
	got := listFiles(t, dir)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("leftover files\n got: %v\nwant: %v", got, want)
	}
	for rel, body := range userFiles {
		if b := readText(filepath.Join(dir, rel)); b != body {
			t.Errorf("%s changed:\n got: %q\nwant: %q", rel, b, body)
		}
	}

	// bd removed its own guidance for each harness hts configured.
	log := readText(bdLog)
	for _, call := range []string{"setup cursor --remove", "setup claude --remove"} {
		if !strings.Contains(log, call) {
			t.Errorf("expected bd call %q, bd log:\n%s", call, log)
		}
	}
}

func TestUninstallKeepSecrets(t *testing.T) {
	dir := t.TempDir()
	env, _ := fakeBd(t)
	initCheckout(t, dir, env)
	writeTestFile(t, dir, ".hts/secrets.env", "NOTION_API_KEY=hunter2\n")

	stdout, stderr, code := htsRun(t, dir, []string{"uninstall", "--yes", "--keep-secrets"}, env)
	if code != 0 {
		t.Fatal("uninstall failed", code, stdout, stderr)
	}
	if b := readText(filepath.Join(dir, ".hts", "secrets.env")); b != "NOTION_API_KEY=hunter2\n" {
		t.Fatalf("secrets were not kept: %q", b)
	}
	if pathExists(filepath.Join(dir, ".hts", "config.yaml")) {
		t.Fatal("--keep-secrets should still remove the other .hts files")
	}
	if pathExists(filepath.Join(dir, manifestName)) {
		t.Fatal("manifest should be removed")
	}
}

func TestUninstallPlanNamesSecretsWithoutValues(t *testing.T) {
	dir := t.TempDir()
	env, _ := fakeBd(t)
	initCheckout(t, dir, env)
	writeTestFile(t, dir, ".hts/secrets.env", "NOTION_API_KEY=hunter2\n")

	stdout, _, code := htsRun(t, dir, []string{"uninstall", "--dry-run"}, env)
	if code != 0 {
		t.Fatal(code, stdout)
	}
	if !strings.Contains(stdout, "NOTION_API_KEY") {
		t.Fatalf("plan should name the secret:\n%s", stdout)
	}
	if strings.Contains(stdout, "hunter2") {
		t.Fatalf("plan must never print secret values:\n%s", stdout)
	}
}

func TestUninstallRefusesWhenHalted(t *testing.T) {
	dir := t.TempDir()
	env, _ := fakeBd(t)
	initCheckout(t, dir, env)
	writeTestFile(t, dir, ".beads/hts-replica/halt.json", `{"halted_at":"2026-01-01T00:00:00Z","exit":1}`)

	stdout, stderr, code := htsRun(t, dir, []string{"uninstall", "--yes"}, env)
	if code != 1 || !strings.Contains(stderr, "halted") {
		t.Fatalf("want halted refusal, got code %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if !pathExists(filepath.Join(dir, manifestName)) {
		t.Fatal("halted checkout must not be changed")
	}
}

func TestUninstallOutsideCheckoutExplains(t *testing.T) {
	dir := t.TempDir()
	env, _ := fakeBd(t)
	_, stderr, code := htsRun(t, dir, []string{"uninstall", "--yes"}, env)
	if code != 1 || !strings.Contains(stderr, "--self") {
		t.Fatalf("want a hint about --self, got code %d: %s", code, stderr)
	}
}

func TestStripKnowledgeBlock(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{
			name: "hts created the file",
			in:   "# Agent instructions\n\n" + knowledgeBlock,
			want: "# Agent instructions\n",
		},
		{
			name: "user text above the pointer is kept",
			in:   "# My agents\n\nUse pnpm, not npm.\n\n" + knowledgeBlock,
			want: "# My agents\n\nUse pnpm, not npm.\n",
		},
		{
			name: "no pointer, nothing changes",
			in:   "# My agents\n",
			want: "# My agents\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := stripKnowledgeBlock(c.in); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestWarehouseLinkStripsBackToIndex(t *testing.T) {
	for _, repos := range [][]string{nil, {"docs"}} {
		plain := indexBody(repos)
		withLink := plain + warehouseIndexBlock()
		if got := normalizeText(strings.Replace(withLink, warehouseIndexBlock(), "", 1)); got != normalizeText(plain) {
			t.Fatalf("repos %v: stripping the link gave %q, want %q", repos, got, plain)
		}
	}
}
