package hts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var linearFields = []struct {
	Key, Label, Env string
	Required        bool
}{
	{"team_id", "Linear team ID (UUID)", "LINEAR_TEAM_ID", true},
	{"project_id", "Linear project ID (optional)", "", false},
}

var linearToken = struct {
	Key, Label string
	Env        []string
}{"api_key", "Linear API key", []string{"LINEAR_API_KEY", "LINEAR_OAUTH_CLIENT_SECRET"}}

func lifecycleConfigPath(root string) string { return filepath.Join(root, ".hts", "lifecycle.yaml") }

func linearConfigPath(root string) string {
	next := lifecycleConfigPath(root)
	old := filepath.Join(root, ".hts", "linear.yaml")
	if pathExists(next) || !pathExists(old) {
		return next
	}
	return old
}

func beadsLocalPath(root string) string { return filepath.Join(root, ".beads", "config.local.yaml") }

func sdlcEnabled(m *StackManifest) bool { return moduleEnabled(m, "lifecycle") }

func nonEmpty(o map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range o {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func loadLinearFields(root string) map[string]string {
	fromLifecycle, _ := parseSections(readTextIfExists(lifecycleConfigPath(root)))
	fromLinear, _ := parseSections(readTextIfExists(filepath.Join(root, ".hts", "linear.yaml")))
	fromBoard, _ := parseSections(readTextIfExists(filepath.Join(root, ".hts", "board.yaml")))
	out := map[string]string{}
	for _, sec := range []map[string]map[string]string{fromBoard, fromLinear, fromLifecycle} {
		if sec["linear"] != nil {
			for k, v := range sec["linear"] {
				out[k] = v
			}
		}
	}
	return out
}

func saveLinearFields(root string, fields map[string]string) string {
	p := lifecycleConfigPath(root)
	sections, _ := parseSections(readTextIfExists(p))
	if sections["linear"] == nil {
		sections["linear"] = map[string]string{}
	}
	for k, v := range nonEmpty(fields) {
		sections["linear"][k] = v
	}
	writeText(p, serializeSections("# Lifecycle. Linear board ids. No secrets. API key goes in .beads/config.local.yaml.", sections, false))
	return p
}

func saveBeadsLocal(root string, values map[string]string) (string, error) {
	p := beadsLocalPath(root)
	sections, understood := parseSections(readTextIfExists(p))
	if !understood {
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		return "", htsErr(p+" has structure hts can't safely rewrite", "add these keys by hand under `linear:` — "+strings.Join(keys, ", "), 1)
	}
	if sections["linear"] == nil {
		sections["linear"] = map[string]string{}
	}
	for k, v := range nonEmpty(values) {
		sections["linear"][k] = v
	}
	writeSecret(p, serializeSections("# Local beads overrides — gitignored. Holds personal tokens; never commit.", sections, false))
	return p, nil
}

func hasBd() bool { return hasCmd("bd") }

func bdEnv() []string {
	env := os.Environ()
	return append(env, "BD_NON_INTERACTIVE=1")
}

func runBd(args []string, cwd string) cmdOut {
	return runCmd("bd", args, cwd, bdEnv())
}

func bdFailure(what string, res cmdOut) error {
	detail := "unknown error"
	for _, l := range strings.Split(res.stderr+"\n"+res.stdout, "\n") {
		if strings.TrimSpace(l) != "" {
			detail = strings.TrimSpace(l)
			break
		}
	}
	return htsErr(what+": "+detail, "run the bd command directly to see full output", 1)
}

func beadsPrefix(root string) string {
	base := strings.ToLower(filepath.Base(root))
	base = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(base, "-")
	base = strings.Trim(base, "-")
	if base == "" {
		return "issues"
	}
	return base
}

var recipe = map[string]string{"cursor": "cursor", "claude": "claude", "codex": "codex", "t3": "cursor"}

// looksLikeRemoteURL reports whether s is a plausible Dolt/git remote URL.
func looksLikeRemoteURL(s string) bool {
	return strings.Contains(s, "://") || strings.HasPrefix(s, "git@")
}

// parseBeadsDoltRemoteList extracts remote names from `bd dolt remote list` text output.
// Ignores empty lines and prose like "No remotes configured."; accepts name + URL lines only.
func parseBeadsDoltRemoteList(stdout string) []string {
	var names []string
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "no remotes") || strings.Contains(lower, "no remotes configured") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !looksLikeRemoteURL(fields[1]) {
			continue
		}
		names = append(names, fields[0])
	}
	return names
}

func parseBeadsDoltRemoteListJSON(stdout string) ([]string, bool) {
	var remotes []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &remotes); err != nil {
		return nil, false
	}
	names := make([]string, 0, len(remotes))
	for _, r := range remotes {
		if r.Name != "" {
			names = append(names, r.Name)
		}
	}
	return names, true
}

func beadsDoltRemotes(root string) []string {
	if res := runBd([]string{"dolt", "remote", "list", "--json"}, root); res.ok {
		if names, ok := parseBeadsDoltRemoteListJSON(res.stdout); ok {
			return names
		}
	}
	res := runBd([]string{"dolt", "remote", "list"}, root)
	if !res.ok {
		return nil
	}
	return parseBeadsDoltRemoteList(res.stdout)
}

func firstCmdLine(res cmdOut) string {
	for _, l := range strings.Split(res.stderr+"\n"+res.stdout, "\n") {
		if s := strings.TrimSpace(l); s != "" {
			return s
		}
	}
	return "unknown error"
}

func ensureBeadsDoltRemote(root string) []string {
	if !hasBd() || !pathExists(filepath.Join(root, ".beads", "metadata.json")) {
		return nil
	}
	existing := beadsDoltRemotes(root)
	if len(existing) > 0 {
		return []string{"beads: dolt remote already set (" + strings.Join(existing, ", ") + ")"}
	}
	remote := detectForgeRemote(root)
	if remote == nil || remote.Forge == "unknown" {
		return []string{"beads: no git origin yet — add origin, then re-run `hts enable lifecycle` (or `bd dolt remote add origin git+ssh://git@github.com/ORG/REPO.git`)"}
	}
	url := doltRemoteURL(*remote)
	if url == "" {
		return []string{"beads: could not derive Dolt remote URL from origin"}
	}
	res := runBd([]string{"dolt", "remote", "add", "origin", url, "--allow-git-origin"}, root)
	if !res.ok {
		out := res.stderr + res.stdout
		// bd may already have adopted origin interactively elsewhere
		if strings.Contains(out, "already") {
			return []string{"beads: dolt remote origin already present"}
		}
		// Newer bd refuses origin-matching URLs without --allow-git-origin;
		// push -y can still adopt from git origin.
		if strings.Contains(out, "matches the git origin") {
			return []string{"beads: dolt remote will adopt git origin on push (" + url + ")"}
		}
		return []string{"beads: dolt remote add failed — " + firstCmdLine(res)}
	}
	return []string{"beads: dolt remote origin → " + url}
}

// ensureBeadsDoltPublish pushes beads to the Dolt remote. The first publish needs the Operator's
// consent; headless runs never publish, so they leave a note instead.
func ensureBeadsDoltPublish(root string, interactive bool) []string {
	if !hasBd() || !pathExists(filepath.Join(root, ".beads", "metadata.json")) {
		return nil
	}
	hasRemote := len(beadsDoltRemotes(root)) > 0
	if !hasRemote {
		remote := detectForgeRemote(root)
		if remote == nil || remote.Forge == "unknown" {
			return []string{"beads: publish skipped (no remotes)"}
		}
		// No configured Dolt remote yet; `bd dolt push -y` can adopt from git origin.
	}
	if !interactive {
		return []string{"beads: not published (run `hts enable lifecycle` in a terminal to confirm the first publish)"}
	}
	ok, err := askYesNo("Publish beads to the shared remote now? Other machines and cloud agents see this backlog only after you do.", true)
	if err != nil || !ok {
		return []string{"beads: not published (declined); re-run `hts enable lifecycle` to publish"}
	}
	stop := spin("Publishing beads to the shared remote…")
	res := runBd([]string{"dolt", "push", "-y"}, root)
	stop()
	if res.ok {
		return []string{"beads: published to the shared remote"}
	}
	if isDoltPushNoBranchError(res.stderr + "\n" + res.stdout) {
		return doltPushNoBranchActions(currentBranchName(root))
	}
	return []string{"beads: publish failed — " + firstCmdLine(res) + " (check SSH/gh auth; then `hts bd sync`)"}
}

// currentBranchName returns the checkout's branch. Detached HEAD, an unborn
// branch, or a failed lookup all fall back to "main".
func currentBranchName(root string) string {
	res := runGit([]string{"rev-parse", "--abbrev-ref", "HEAD"}, root)
	name := strings.TrimSpace(res.stdout)
	if !res.ok || name == "" || name == "HEAD" {
		return "main"
	}
	return name
}

// isDoltPushNoBranchError reports whether bd says the git origin has no branch
// yet, so the first git push must create one.
func isDoltPushNoBranchError(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "no branches") || strings.Contains(lower, "initialize the repository")
}

// doltPushNoBranchActions is the soft warning for a push blocked by an empty origin.
func doltPushNoBranchActions(branch string) []string {
	return []string{
		"beads: dolt push waiting — GitHub origin has no branch yet",
		"next: git push -u origin " + branch,
		"then: bd dolt push -y",
	}
}

func initBeads(root string, harnessList []string, interactive bool) ([]string, error) {
	var actions []string
	if pathExists(filepath.Join(root, ".beads", "metadata.json")) {
		actions = append(actions, "beads: .beads/ already initialized")
	} else {
		stop := spin("Initializing beads…")
		before := runGit([]string{"rev-parse", "--verify", "-q", "HEAD"}, root).stdout
		res := runBd([]string{"init", "--non-interactive", "--init-if-missing", "--skip-agents", "--skip-hooks", "--prefix", beadsPrefix(root)}, root)
		stop()
		if !res.ok {
			if strings.Contains(res.stderr, "executable file not found") || strings.Contains(res.stderr, "not found") {
				return nil, htsErr("`bd` (beads) is not installed or not on PATH", "install beads: curl -fsSL https://raw.githubusercontent.com/steveyegge/beads/main/scripts/install.sh | bash", 1)
			}
			return nil, bdFailure("bd init failed", res)
		}
		after := runGit([]string{"rev-parse", "--verify", "-q", "HEAD"}, root).stdout
		subject := runGit([]string{"log", "-1", "--format=%s"}, root).stdout
		if after != "" && after != before && strings.HasPrefix(subject, "bd init") {
			if before != "" {
				runGit([]string{"reset", "-q", "--soft", before}, root)
			} else {
				runGit([]string{"update-ref", "-d", "HEAD"}, root)
			}
			actions = append(actions, "beads: initialized (files are staged, not committed; review and commit when ready)")
		} else {
			actions = append(actions, "beads: initialized")
		}
		actions = append(actions, "beads: issue prefix "+beadsPrefix(root)+"-*; git hooks skipped (opt in with `bd hooks install`)")
	}
	seen := map[string]bool{}
	for _, h := range harnessList {
		r := recipe[h]
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		stop := spin("Setting up beads for " + r + "…")
		res := runBd([]string{"setup", r}, root)
		stop()
		if res.ok {
			actions = append(actions, "beads: agent guidance for "+r)
		} else {
			first := strings.Split(res.stderr, "\n")[0]
			actions = append(actions, "beads: bd setup "+r+" failed — "+first)
		}
	}
	stopRemote := spin("Checking the beads remote…")
	remoteActions := ensureBeadsDoltRemote(root)
	stopRemote()
	actions = append(actions, remoteActions...)
	actions = append(actions, ensureBeadsDoltPublish(root, interactive)...)
	return actions, nil
}

var linearStateDefaults = map[string]string{
	"state_map.backlog":              "open",
	"state_map.unstarted":            "open",
	"state_map.started":              "in_progress",
	"state_map.completed":            "closed",
	"state_map.canceled":             "closed",
	"outbound_state_map.in_progress": "In Progress",
}

func applyLinearConfig(root string) ([]string, error) {
	stop := spin("Configuring Linear sync…")
	defer stop()
	fields := loadLinearFields(root)
	var actions []string
	for _, f := range linearFields {
		if fields[f.Key] == "" {
			continue
		}
		key := "linear." + f.Key
		res := runBd([]string{"config", "set", key, fields[f.Key]}, root)
		if !res.ok {
			return nil, bdFailure("bd config set "+key+" failed", res)
		}
		actions = append(actions, "linear: "+key+" = "+fields[f.Key])
	}
	for suffix, value := range linearStateDefaults {
		key := "linear." + suffix
		current := runBd([]string{"config", "get", "--json", key}, root)
		if current.ok {
			var parsed struct {
				Value string `json:"value"`
			}
			_ = json.Unmarshal([]byte(current.stdout), &parsed)
			if parsed.Value != "" {
				continue
			}
		}
		runBd([]string{"config", "set", key, value}, root)
	}
	actions = append(actions, "linear: state mapping defaults set where unset (customize with bd config set linear.state_map.*)")
	return actions, nil
}

func inBeadsEnv(raw, name string) bool {
	return regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(name) + `\s*=\s*\S`).MatchString(raw)
}

func checkSdlc(root string) []Check {
	var checks []Check
	bdOk := hasBd()
	beadsOk := pathExists(filepath.Join(root, ".beads", "metadata.json"))
	if !bdOk {
		checks = append(checks, makeCheck("lifecycle:beads", "fail", "`bd` (beads) is not on PATH", "install beads: https://github.com/steveyegge/beads"))
	} else if !beadsOk {
		checks = append(checks, makeCheck("lifecycle:beads", "fail", "beads is not initialized in this repo", "run `hts enable lifecycle`"))
	} else {
		checks = append(checks, makeCheck("lifecycle:beads", "ok", "beads initialized", ""))
	}

	fields := loadLinearFields(root)
	localSecs, _ := parseSections(readTextIfExists(beadsLocalPath(root)))
	local := localSecs["linear"]
	if local == nil {
		local = map[string]string{}
	}
	beadsEnv := readTextIfExists(filepath.Join(root, ".beads", ".env"))
	teamOk := fields["team_id"] != "" || local["team_id"] != "" || envHas("LINEAR_TEAM_ID") || inBeadsEnv(beadsEnv, "LINEAR_TEAM_ID")
	if teamOk {
		checks = append(checks, makeCheck("lifecycle:linear", "ok", "Linear team configured", ""))
	} else {
		checks = append(checks, makeCheck("lifecycle:linear", "fail", "Linear team ID missing", "Sign up at https://linear.app/signup if needed. Then run `hts config set linear.team_id <uuid>`."))
	}
	tokenOk := local[linearToken.Key] != ""
	if !tokenOk {
		for _, e := range linearToken.Env {
			if envHas(e) || inBeadsEnv(beadsEnv, e) {
				tokenOk = true
				break
			}
		}
	}
	if tokenOk {
		checks = append(checks, makeCheck("secret:linear", "ok", "Linear API key present (value not shown)", ""))
	} else {
		checks = append(checks, makeCheck("secret:linear", "fail", "no Linear API key", "Create a Linear personal API key (Settings → API), then run `hts config set linear.api_key` (it prompts, so the key stays out of shell history)"))
	}

	if bdOk && beadsOk {
		remotes := beadsDoltRemotes(root)
		if len(remotes) > 0 {
			checks = append(checks, makeCheck("lifecycle:dolt-remote", "ok", "dolt remotes: "+strings.Join(remotes, ", "), ""))
		} else if detectForgeRemote(root) != nil {
			checks = append(checks, makeCheck("lifecycle:dolt-remote", "warn", "no dolt remote — cloud agents cannot share beads yet", "run `hts enable lifecycle` (wires GitHub origin) or `bd dolt remote add origin git+ssh://git@github.com/ORG/REPO.git` then `bd dolt push`"))
		} else {
			checks = append(checks, makeCheck("lifecycle:dolt-remote", "warn", "no git origin / dolt remote", "add `git remote add origin git@github.com:ORG/REPO.git`, then `hts enable lifecycle` and `bd dolt push`"))
		}
	}
	return checks
}
