package hts

const Version = "0.1.0"

type GlobalFlags struct {
	JSON     bool
	Headless bool
	Help     bool
	Print    bool
	Quiet    bool
	NoColor  bool
	Cwd      string
	Profile  string
}

type Result struct {
	OK       bool     `json:"ok"`
	Command  string   `json:"command"`
	Message  string   `json:"message"`
	Data     any      `json:"data,omitempty"`
	Next     []string `json:"next,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Hint     string   `json:"hint,omitempty"`
	// Quietable marks a state-changing result whose success message --quiet may drop.
	Quietable bool `json:"-"`
	// Printed marks a result whose output the command already wrote to stdout.
	Printed bool `json:"-"`
}

var knownModules = []string{
	"knowledge", "data", "lifecycle",
	"kb", "sdlc", "beads", "linear", "docs", "notion",
	"agents", "build", "app",
}

var legacyModules = map[string]string{
	"kb": "knowledge", "docs": "knowledge", "notion": "knowledge",
	"sdlc": "lifecycle", "beads": "lifecycle", "linear": "lifecycle",
}

var removedModules = map[string]bool{"agents": true, "build": true, "app": true}

var harnesses = []string{"cursor", "claude", "codex", "t3"}
var engagementShapes = []string{"existing", "discovery", "greenfield"}
var ownershipBuckets = []string{"factory", "harris-product", "client"}
var runners = []string{"local", "cloud"}
var forges = []string{"github", "gitlab", "bitbucket"}
var dataEngines = []string{"snowflake", "postgres", "bigquery", "duckdb", "other"}

func isKnownModule(m string) bool {
	for _, x := range knownModules {
		if x == m {
			return true
		}
	}
	return false
}

func normalizeModules(mods []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range mods {
		if removedModules[m] {
			continue
		}
		if next, ok := legacyModules[m]; ok {
			m = next
		}
		if removedModules[m] {
			continue
		}
		if seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return out
}

func moduleEnabled(manifest *StackManifest, name string) bool {
	if manifest == nil {
		return false
	}
	for k, v := range manifest.Modules {
		if v == nil || !v.Enabled {
			continue
		}
		if next, ok := legacyModules[k]; ok {
			k = next
		}
		if k == name {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func inList(list []string, v string) bool { return contains(list, v) }
