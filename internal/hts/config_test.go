package hts

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const teamUUID = "6f1c2e3a-0000-4000-8000-000000000000"

// htsRunStdin is htsRun with a stdin that is not a terminal, so `config set secret.X` reads a pipe.
func htsRunStdin(t *testing.T, dir, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(htsBin, args...)
	cmd.Dir = dir
	cmd.Env = mergeEnv(nil)
	cmd.Stdin = strings.NewReader(stdin)
	var o, e strings.Builder
	cmd.Stdout, cmd.Stderr = &o, &e
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return o.String(), e.String(), ee.ExitCode()
		}
		t.Fatal(err)
	}
	return o.String(), e.String(), 0
}

func initForConfig(t *testing.T) string {
	t.Helper()
	dir := tmpDir(t)
	if _, stderr, code := htsRun(t, dir, []string{"init", "--no-input", "--quiet"}, nil); code != 0 {
		t.Fatalf("init failed: %d %s", code, stderr)
	}
	return dir
}

func TestConfigSetGetUnsetLinearTeam(t *testing.T) {
	dir := initForConfig(t)
	if _, stderr, code := htsRun(t, dir, []string{"config", "set", "linear.team_id", teamUUID}, nil); code != 0 {
		t.Fatalf("set: %d %s", code, stderr)
	}
	lc, _ := os.ReadFile(filepath.Join(dir, ".hts", "lifecycle.yaml"))
	if !strings.Contains(string(lc), `team_id: "`+teamUUID+`"`) {
		t.Fatalf("lifecycle.yaml:\n%s", lc)
	}
	stdout, _, code := htsRun(t, dir, []string{"config", "linear.team_id"}, nil)
	if code != 0 || strings.TrimSpace(stdout) != teamUUID {
		t.Fatalf("read back: %d %q", code, stdout)
	}
	if _, _, code := htsRun(t, dir, []string{"config", "unset", "linear.team_id"}, nil); code != 0 {
		t.Fatal("unset failed")
	}
	if _, stderr, code := htsRun(t, dir, []string{"config", "get", "linear.team_id"}, nil); code != 1 || !strings.Contains(stderr, "is not set") {
		t.Fatalf("after unset want exit 1 'is not set', got %d %q", code, stderr)
	}
}

func TestConfigValidatesValues(t *testing.T) {
	dir := initForConfig(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"config", "set", "linear.team_id", "not-a-uuid"}, "must be a Linear team UUID"},
		{[]string{"config", "set", "preference.runner", "clod"}, "did you mean `cloud`"},
		{[]string{"config", "set", "preference.harnesses", "cursor,vim"}, "'vim' is not a valid value"},
		{[]string{"config", "set", "data.engine", "mysql"}, "not a valid value for data.engine"},
		{[]string{"config", "set", "knowledge.tree", "../escape"}, "must be a relative folder"},
		{[]string{"config", "set", "linear.team_id", ""}, "empty value"},
	}
	for _, c := range cases {
		_, stderr, code := htsRun(t, dir, c.args, nil)
		if code != 2 || !strings.Contains(stderr, c.want) {
			t.Fatalf("%v: want exit 2 containing %q, got %d %q", c.args, c.want, code, stderr)
		}
	}
	// Nothing was written for the rejected values.
	if _, err := os.Stat(filepath.Join(dir, ".hts", "lifecycle.yaml")); err == nil {
		b, _ := os.ReadFile(filepath.Join(dir, ".hts", "lifecycle.yaml"))
		if strings.Contains(string(b), "not-a-uuid") {
			t.Fatalf("invalid value was written:\n%s", b)
		}
	}
}

func TestConfigUnknownKeySuggestsClosest(t *testing.T) {
	dir := initForConfig(t)
	_, stderr, code := htsRun(t, dir, []string{"config", "set", "linear.teamid", teamUUID}, nil)
	if code != 2 || !strings.Contains(stderr, "unknown setting 'linear.teamid'") || !strings.Contains(stderr, "did you mean `linear.team_id`") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestConfigSecretsNeverAcceptedAsArguments(t *testing.T) {
	dir := initForConfig(t)
	for _, args := range [][]string{
		{"config", "set", "secret.NOTION_API_KEY", "hunter2-not-here"},
		{"config", "set", "linear.api_key", "lin_hunter2"},
		{"config", "linear.api_key", "lin_hunter2"},
	} {
		_, stderr, code := htsRun(t, dir, args, nil)
		if code != 2 || strings.Contains(stderr, "hunter2") || !strings.Contains(stderr, "can't be given on the command line") {
			t.Fatalf("%v: want refusal without echoing the value, got %d %q", args, code, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".hts", "secrets.env")); err == nil {
		t.Fatal("a refused secret must not create secrets.env")
	}
}

func TestConfigSecretFromStdinStaysHidden(t *testing.T) {
	dir := initForConfig(t)
	if _, stderr, code := htsRunStdin(t, dir, "s3cret-value\n", "config", "set", "secret.NOTION_API_KEY"); code != 0 {
		t.Fatalf("set from stdin: %d %s", code, stderr)
	}
	p := filepath.Join(dir, ".hts", "secrets.env")
	raw, _ := os.ReadFile(p)
	if !strings.Contains(string(raw), "NOTION_API_KEY=s3cret-value") {
		t.Fatalf("secrets.env:\n%s", raw)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Fatalf("secrets.env mode %v, want 0600", info.Mode().Perm())
	}

	stdout, _, code := htsRun(t, dir, []string{"config", "get", "secret.NOTION_API_KEY"}, nil)
	if code != 0 || strings.Contains(stdout, "s3cret-value") || !strings.Contains(stdout, "value hidden") {
		t.Fatalf("get must not print the value: %d %q", code, stdout)
	}
	list, _, _ := htsRun(t, dir, []string{"config", "list", "--json"}, nil)
	if strings.Contains(list, "s3cret-value") {
		t.Fatal("list leaked the secret value")
	}
	if !strings.Contains(list, "secret.NOTION_API_KEY") {
		t.Fatal("list should name the secret")
	}

	if _, _, code := htsRun(t, dir, []string{"config", "unset", "secret.NOTION_API_KEY"}, nil); code != 0 {
		t.Fatal("unset failed")
	}
	raw, _ = os.ReadFile(p)
	if strings.Contains(string(raw), "NOTION_API_KEY") {
		t.Fatalf("unset should remove the line:\n%s", raw)
	}
}

func TestConfigSecretWithoutValueOnEmptyStdinFails(t *testing.T) {
	dir := initForConfig(t)
	_, stderr, code := htsRunStdin(t, dir, "", "config", "set", "linear.api_key")
	if code != 2 || !strings.Contains(stderr, "no value on stdin") {
		t.Fatalf("code %d %q", code, stderr)
	}
}

func TestConfigDataKeepsTemplateComments(t *testing.T) {
	dir := initForConfig(t)
	if _, stderr, code := htsRun(t, dir, []string{"config", "set", "data.engine", "duckdb"}, nil); code != 0 {
		t.Fatalf("set engine: %d %s", code, stderr)
	}
	if _, _, code := htsRun(t, dir, []string{"config", "set", "data.account", "acme-123"}, nil); code != 0 {
		t.Fatal("set account failed")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, ".hts", "data.yaml"))
	body := string(raw)
	if !strings.Contains(body, "engine: duckdb  # snowflake | postgres") {
		t.Fatalf("engine line lost its comment:\n%s", body)
	}
	if !strings.Contains(body, `account: "acme-123"`) {
		t.Fatalf("account not written:\n%s", body)
	}
	if !strings.Contains(body, "# Pointers to your warehouse") {
		t.Fatalf("header comment lost:\n%s", body)
	}
	stdout, _, _ := htsRun(t, dir, []string{"config", "data.account"}, nil)
	if strings.TrimSpace(stdout) != "acme-123" {
		t.Fatalf("read back %q", stdout)
	}
}

func TestConfigPreferenceListAndRequiredKeys(t *testing.T) {
	dir := initForConfig(t)
	if _, stderr, code := htsRun(t, dir, []string{"config", "set", "preference.harnesses", "cursor,claude"}, nil); code != 0 {
		t.Fatalf("set harnesses: %d %s", code, stderr)
	}
	stdout, _, _ := htsRun(t, dir, []string{"config", "preference.harnesses"}, nil)
	if strings.TrimSpace(stdout) != "cursor, claude" {
		t.Fatalf("harnesses read back %q", stdout)
	}
	pref, _ := os.ReadFile(filepath.Join(dir, ".hts", "config.yaml"))
	if !strings.Contains(string(pref), "harnesses: [cursor, claude]") {
		t.Fatalf("config.yaml:\n%s", pref)
	}
	if _, stderr, code := htsRun(t, dir, []string{"config", "unset", "preference.runner"}, nil); code != 2 || !strings.Contains(stderr, "always has a value") {
		t.Fatalf("runner must not be unsettable: %d %q", code, stderr)
	}
}

func TestConfigKnowledgeTreeAndExisting(t *testing.T) {
	dir := initForConfig(t)
	if _, _, code := htsRun(t, dir, []string{"config", "set", "knowledge.tree", "docs/kb"}, nil); code != 0 {
		t.Fatal("set tree failed")
	}
	if _, _, code := htsRun(t, dir, []string{"config", "set", "knowledge.existing", "handbook, wiki"}, nil); code != 0 {
		t.Fatal("set existing failed")
	}
	tree, _, _ := htsRun(t, dir, []string{"config", "knowledge.tree"}, nil)
	existing, _, _ := htsRun(t, dir, []string{"config", "knowledge.existing"}, nil)
	if strings.TrimSpace(tree) != "docs/kb" || strings.TrimSpace(existing) != "handbook, wiki" {
		t.Fatalf("tree %q existing %q", tree, existing)
	}
}

func TestConfigNeedsAnInitializedCheckout(t *testing.T) {
	dir := tmpDir(t)
	_, stderr, code := htsRun(t, dir, []string{"config", "set", "linear.team_id", teamUUID}, nil)
	if code != 1 || !strings.Contains(stderr, "not an HT Stack checkout") {
		t.Fatalf("code %d %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".hts")); err == nil {
		t.Fatal("set must not create .hts/ in an uninitialized folder")
	}
}

func TestConfigListJSONAndHelp(t *testing.T) {
	dir := initForConfig(t)
	stdout, _, code := htsRun(t, dir, []string{"config", "--json"}, nil)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var res struct {
		Data struct {
			Settings []map[string]any `json:"settings"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("list --json is not JSON: %v\n%s", err, stdout)
	}
	names := map[string]bool{}
	for _, s := range res.Data.Settings {
		names[s["key"].(string)] = true
	}
	for _, want := range []string{"linear.team_id", "linear.api_key", "data.engine", "preference.runner", "knowledge.tree"} {
		if !names[want] {
			t.Fatalf("list is missing %s", want)
		}
	}
	help, _, _ := htsRun(t, dir, []string{"config", "--help"}, nil)
	if !strings.Contains(help, "linear.team_id") || !strings.Contains(help, "Settings:") {
		t.Fatalf("config help should list the settings:\n%s", help)
	}
}
