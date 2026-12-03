package hts

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type KbConfig struct {
	Tree     string
	Existing struct {
		Repo  []string
		Other string
	}
}

const knowledgeTree = "knowledge"

var candidateDirs = []string{"docs", "kb", "handbook", "wiki", "knowledge-base", "documentation"}
var htsGenerated = map[string]bool{"data-enrichment.md": true, "ht-stack.md": true}

func knowledgeConfigPath(root string) string { return filepath.Join(root, ".hts", "knowledge.yaml") }

func hasMarkdown(dir string, depth int) bool {
	if depth < 0 {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" {
			continue
		}
		p := filepath.Join(dir, name)
		if regexp.MustCompile(`(?i)\.mdx?$`).MatchString(name) && !htsGenerated[name] {
			return true
		}
		if e.IsDir() && hasMarkdown(p, depth-1) {
			return true
		}
	}
	return false
}

func detectRepoSources(root string) []string {
	var found []string
	mkdocs := readTextIfExists(filepath.Join(root, "mkdocs.yml"))
	if mkdocs == "" {
		mkdocs = readTextIfExists(filepath.Join(root, "mkdocs.yaml"))
	}
	if mkdocs != "" {
		docsDir := "docs"
		if m := regexp.MustCompile(`(?:^|\n)docs_dir:\s*["']?([^"'\n#]+)`).FindStringSubmatch(mkdocs); m != nil {
			docsDir = strings.TrimSpace(m[1])
		}
		found = append(found, docsDir)
	}
	found = append(found, candidateDirs...)
	seen := map[string]bool{}
	var out []string
	for _, d := range found {
		if d == knowledgeTree || seen[d] {
			continue
		}
		seen[d] = true
		if hasMarkdown(filepath.Join(root, d), 3) {
			out = append(out, d)
		}
	}
	return out
}

func csvList(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseKb(raw string) *KbConfig {
	sections, _ := parseSections(raw)
	if sections["tree"] == nil && sections["existing"] == nil && sections["sources"] == nil && sections["store"] == nil {
		return nil
	}
	c := &KbConfig{Tree: knowledgeTree}
	if t := sections["tree"]; t != nil && t["path"] != "" {
		c.Tree = t["path"]
	}
	fromExisting := csvList("")
	fromSources := csvList("")
	if e := sections["existing"]; e != nil {
		fromExisting = csvList(e["repo"])
		c.Existing.Other = e["other"]
	}
	if s := sections["sources"]; s != nil {
		fromSources = csvList(s["repo"])
		if c.Existing.Other == "" {
			c.Existing.Other = s["other"]
		}
	}
	if len(fromExisting) > 0 {
		c.Existing.Repo = fromExisting
	} else {
		c.Existing.Repo = fromSources
	}
	return c
}

func loadKb(root string) *KbConfig {
	if next := readTextIfExists(knowledgeConfigPath(root)); next != "" {
		return parseKb(next)
	}
	if old := readTextIfExists(filepath.Join(root, ".hts", "kb.yaml")); old != "" {
		return parseKb(old)
	}
	return nil
}

func saveKb(root string, c *KbConfig) string {
	p := knowledgeConfigPath(root)
	tree := c.Tree
	if tree == "" {
		tree = knowledgeTree
	}
	writeText(p, serializeSections(
		"# Knowledge: tree = agent-facing slivers. existing = product docs to link (read-only). Not tickets.",
		map[string]map[string]string{
			"tree":     {"path": tree},
			"existing": {"repo": strings.Join(c.Existing.Repo, ", "), "other": c.Existing.Other},
		},
		true,
	))
	return p
}

func defaultKb(root string) *KbConfig {
	c := &KbConfig{Tree: knowledgeTree}
	c.Existing.Repo = detectRepoSources(root)
	return c
}

func knowledgeIndexPath(root, tree string) string {
	if tree == "" {
		tree = knowledgeTree
	}
	return filepath.Join(root, tree, "index.md")
}

func indexBody(existing []string) string {
	links := "_None detected. Add links here when you find product docs._"
	if len(existing) > 0 {
		var b strings.Builder
		for i, d := range existing {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString("- [" + d + "](../" + d + "/)")
		}
		links = b.String()
	}
	return strings.Join([]string{
		"# Knowledge",
		"",
		"Short, agent-facing slivers for how this product works. Fill as you go.",
		"Leave existing product docs in place. Link out; don't copy them in.",
		"",
		"## Existing docs",
		"",
		links,
		"",
	}, "\n")
}

func seedKnowledge(root string, cfg *KbConfig) (configPath, indexPath string, existing []string) {
	kb := cfg
	if kb == nil {
		kb = loadKb(root)
	}
	if kb == nil {
		kb = defaultKb(root)
	}
	if len(kb.Existing.Repo) == 0 {
		kb.Existing.Repo = detectRepoSources(root)
	}
	if kb.Tree == "" {
		kb.Tree = knowledgeTree
	}
	ensureDir(filepath.Join(root, kb.Tree))
	indexPath = knowledgeIndexPath(root, kb.Tree)
	writeFileIfAbsent(indexPath, indexBody(kb.Existing.Repo))
	configPath = saveKb(root, kb)
	return configPath, indexPath, kb.Existing.Repo
}

func saveSecretEnv(root, key, value string) string {
	p := secretsPath(root)
	raw := readTextIfExists(p)
	if raw == "" {
		raw = "# HT Stack secrets — gitignored. Never commit.\n"
	}
	lines := strings.Split(raw, "\n")
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	found := false
	for i, l := range lines {
		if re.MatchString(l) {
			lines[i] = key + "=" + value
			found = true
			break
		}
	}
	if !found {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, key+"="+value, "")
	}
	writeSecret(p, strings.Join(lines, "\n"))
	return p
}

type Check struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

func makeCheck(id, level, detail, hint string) Check {
	c := Check{ID: id, OK: level != "fail", Level: level, Detail: detail}
	if hint != "" {
		c.Hint = hint
	}
	return c
}

func checkKb(root string) []Check {
	kb := loadKb(root)
	if kb == nil {
		return []Check{makeCheck("knowledge", "fail", ".hts/knowledge.yaml missing", "run `hts enable knowledge`")}
	}
	tree := kb.Tree
	if tree == "" {
		tree = knowledgeTree
	}
	index := knowledgeIndexPath(root, tree)
	var checks []Check
	if pathExists(index) {
		checks = append(checks, makeCheck("knowledge:tree", "ok", tree+"/ (agent-facing slivers)", ""))
	} else {
		checks = append(checks, makeCheck("knowledge:tree", "fail", tree+"/index.md missing", "run `hts enable knowledge` or `hts discover`"))
	}
	var missing []string
	for _, p := range kb.Existing.Repo {
		if !pathExists(filepath.Join(root, p)) {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		checks = append(checks, makeCheck("knowledge:existing", "warn", "linked Existing docs missing: "+strings.Join(missing, ", "), "fix `repo:` under `existing:` in .hts/knowledge.yaml"))
	} else if len(kb.Existing.Repo) > 0 {
		checks = append(checks, makeCheck("knowledge:existing", "ok", "links to "+strings.Join(kb.Existing.Repo, ", "), ""))
	} else {
		checks = append(checks, makeCheck("knowledge:existing", "ok", "no Existing docs linked (fine for greenfield)", ""))
	}
	return checks
}
