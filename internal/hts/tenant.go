package hts

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type TenantPreference struct {
	Version   int      `json:"version"`
	Ownership string   `json:"ownership"`
	Harnesses []string `json:"harnesses"`
	Runner    string   `json:"runner"`
	Model     string   `json:"model"`
	Forge     string   `json:"forge"`
	ForgeNote string   `json:"forgeNote,omitempty"`
}

type SecretCheck struct {
	ID       string `json:"id"`
	Required bool   `json:"required"`
	Present  bool   `json:"present"`
	Source   string `json:"source"`
	Detail   string `json:"detail"`
}

func defaultPreference(partial *TenantPreference) TenantPreference {
	p := TenantPreference{
		Version:   1,
		Ownership: "client",
		Harnesses: []string{"cursor"},
		Runner:    "local",
		Model:     "",
		Forge:     "github",
		ForgeNote: "github | gitlab | bitbucket — detect from git origin; auth via gh/glab/tokens",
	}
	if partial == nil {
		return p
	}
	if partial.Ownership != "" {
		p.Ownership = partial.Ownership
	}
	if len(partial.Harnesses) > 0 {
		p.Harnesses = partial.Harnesses
	}
	if partial.Runner != "" {
		p.Runner = partial.Runner
	}
	p.Model = partial.Model
	if partial.Forge != "" {
		p.Forge = partial.Forge
	}
	if partial.ForgeNote != "" {
		p.ForgeNote = partial.ForgeNote
	}
	if partial.Version != 0 {
		p.Version = partial.Version
	}
	return p
}

func htsDir(root string) string           { return filepath.Join(root, ".hts") }
func tenantConfigPath(root string) string { return filepath.Join(htsDir(root), "config.yaml") }
func secretsPath(root string) string      { return filepath.Join(htsDir(root), "secrets.env") }
func secretsExamplePath(root string) string {
	return filepath.Join(htsDir(root), "secrets.env.example")
}

func serializePreference(p TenantPreference) string {
	var b strings.Builder
	b.WriteString("# HT Stack preference for this checkout (not secrets)\n")
	b.WriteString("# Opinionated layout/prompts live elsewhere; do not put API keys here.\n")
	b.WriteString("version: 1\n")
	b.WriteString("ownership: " + p.Ownership + "  # always client for new inits\n")
	b.WriteString("harnesses: [" + strings.Join(p.Harnesses, ", ") + "]  # any of: " + strings.Join(harnesses, ", ") + "\n")
	b.WriteString("runner: " + p.Runner + "  # local | cloud (BYO cloud driver OK)\n")
	b.WriteString("model: \"\"  # harness-owned; hts does not set a model\n")
	b.WriteString("forge: " + p.Forge + "  # github | gitlab | bitbucket\n")
	if p.ForgeNote != "" {
		b.WriteString("forgeNote: " + strconvQuote(p.ForgeNote) + "\n")
	}
	b.WriteByte('\n')
	return b.String()
}

func strconvQuote(s string) string {
	b, _ := jsonQuote(s)
	return b
}

func jsonQuote(s string) (string, error) {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`, nil
}

func parsePreference(raw string) TenantPreference {
	base := defaultPreference(nil)
	if m := regexp.MustCompile(`(?:^|\n)ownership:\s*([a-z-]+)`).FindStringSubmatch(raw); m != nil && inList(ownershipBuckets, m[1]) {
		base.Ownership = m[1]
	}
	if h := parseHarnessList(raw); len(h) > 0 {
		base.Harnesses = h
	}
	if m := regexp.MustCompile(`(?:^|\n)runner:\s*([a-z]+)`).FindStringSubmatch(raw); m != nil && inList(runners, m[1]) {
		base.Runner = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)model:\s*"([^"]*)"`).FindStringSubmatch(raw); m != nil {
		base.Model = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)forge:\s*([a-z]+)`).FindStringSubmatch(raw); m != nil && inList(forges, m[1]) {
		base.Forge = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)forgeNote:\s*"([^"]*)"`).FindStringSubmatch(raw); m != nil {
		base.ForgeNote = m[1]
	}
	return base
}

func parseHarnessList(raw string) []string {
	known := func(v string) bool { return inList(harnesses, v) }
	if m := regexp.MustCompile(`(?:^|\n)harnesses:\s*\[([^\]]*)\]`).FindStringSubmatch(raw); m != nil {
		var out []string
		for _, s := range strings.Split(m[1], ",") {
			s = strings.Trim(strings.TrimSpace(s), `"'`)
			if known(s) {
				out = append(out, s)
			}
		}
		return out
	}
	if m := regexp.MustCompile(`(?:^|\n)harnesses:\s*\n((?:\s*-\s*.+\n?)*)`).FindStringSubmatch(raw); m != nil {
		var out []string
		for _, l := range strings.Split(m[1], "\n") {
			mm := regexp.MustCompile(`^\s*-\s*([a-z0-9-]+)`).FindStringSubmatch(l)
			if mm != nil && known(mm[1]) {
				out = append(out, mm[1])
			}
		}
		return out
	}
	if m := regexp.MustCompile(`(?:^|\n)harness:\s*([a-z0-9-]+)`).FindStringSubmatch(raw); m != nil && known(m[1]) {
		return []string{m[1]}
	}
	return nil
}

func loadPreference(root string) *TenantPreference {
	p := tenantConfigPath(root)
	if !pathExists(p) {
		return nil
	}
	pref := parsePreference(readTextIfExists(p))
	return &pref
}

func secretsExampleBody() string {
	return strings.Join([]string{
		"# HT Stack secrets — copy to secrets.env (gitignored). Never commit real values.",
		"# Cloud runners: set the same keys in the harness/Cloud env instead of (or in addition to) this file.",
		"",
		"# Notion (when notion module enabled)",
		"# NOTION_API_KEY=",
		"",
		"# Optional GitHub token if agent cannot use gh auth",
		"# GITHUB_TOKEN=",
		"",
		"# Linear for HT Stack helpers (bd still prefers .beads/config.local.yaml)",
		"# LINEAR_API_KEY=",
		"",
		"# Forge auth (optional if gh/glab CLI already logged in)",
		"# GITHUB_TOKEN=",
		"# GITLAB_TOKEN=",
		"# BITBUCKET_TOKEN=",
		"# BITBUCKET_USERNAME=",
		"",
	}, "\n")
}

func savePreference(root string, preference TenantPreference, force bool) string {
	ensureDir(htsDir(root))
	p := tenantConfigPath(root)
	existed := pathExists(p)
	if existed && !force {
		return "kept"
	}
	writeText(p, serializePreference(preference))
	if existed {
		return "updated"
	}
	return "created"
}

func ensureTenantScaffold(root string, partial *TenantPreference, forcePreference bool) (created []string, preference TenantPreference) {
	ensureDir(htsDir(root))
	existing := loadPreference(root)
	if forcePreference {
		merged := defaultPreference(existing)
		preference = defaultPreference(partial)
		// overlay: existing then partial, then always client
		if existing != nil {
			merged = defaultPreference(existing)
			preference = defaultPreference(&TenantPreference{
				Ownership: "client",
				Harnesses: firstNonEmptySlice(partial.Harnesses, merged.Harnesses),
				Runner:    firstNonEmpty(partial.Runner, merged.Runner),
				Forge:     firstNonEmpty(partial.Forge, merged.Forge),
				Model:     partial.Model,
				ForgeNote: firstNonEmpty(partial.ForgeNote, merged.ForgeNote),
			})
		}
		preference.Ownership = "client"
	} else if existing != nil {
		preference = *existing
	} else {
		preference = defaultPreference(partial)
	}

	st := savePreference(root, preference, forcePreference)
	if st == "created" {
		created = append(created, tenantConfigPath(root))
	}
	if st == "updated" {
		created = append(created, tenantConfigPath(root)+" (updated)")
	}
	if writeFileIfAbsent(secretsExamplePath(root), secretsExampleBody()) == "created" {
		created = append(created, secretsExamplePath(root))
	}
	return created, preference
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func firstNonEmptySlice(a, b []string) []string {
	if len(a) > 0 {
		return a
	}
	return b
}

func parseEnvKeys(raw string) map[string]bool {
	keys := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if m := regexp.MustCompile(`^([A-Z0-9_]+)=`).FindStringSubmatch(t); m != nil {
			keys[m[1]] = true
		}
	}
	return keys
}

func envHas(key string) bool {
	v, ok := os.LookupEnv(key)
	return ok && v != ""
}

func checkSecrets(root string) []SecretCheck {
	secretsFile := secretsPath(root)
	present := pathExists(secretsFile)
	detail := "secrets.env absent — OK if using env/cloud only; see secrets.env.example"
	if present {
		detail = "secrets.env present (values not shown)"
	}
	return []SecretCheck{{
		ID: "hts_secrets_file", Required: false, Present: present,
		Source: ".hts/secrets.env", Detail: detail,
	}}
}

func gitignoreSecretsSnippet() string {
	return strings.Join([]string{
		"# HT Stack / local secrets",
		".beads/config.local.yaml",
		".beads/.env",
		".hts/secrets.env",
		".hts/discovery/intake.md",
	}, "\n")
}

func envOrFileHas(root string, keys []string) bool {
	for _, k := range keys {
		if envHas(k) {
			return true
		}
	}
	raw := readTextIfExists(secretsPath(root))
	for _, k := range keys {
		if regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(k) + `=.`).MatchString(raw) {
			return true
		}
	}
	return false
}
