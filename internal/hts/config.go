package hts

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// Every setting `hts config` can read or write. The registry is the single list: `list`, `get`,
// `set`, the help text, and the validation all come from here. Each key says which file holds it,
// so a person can always find the value by hand too.

var (
	uuidFormat       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	secretNameFormat = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	folderFormat     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*(/[A-Za-z0-9_][A-Za-z0-9_-]*)*$`)
)

// configKey is one setting `hts config` can read and write.
type configKey struct {
	Name     string
	Summary  string
	Where    string   // file that holds the value, relative to the checkout
	Secret   bool     // never printed, and never accepted as a command-line argument
	Required bool     // always has a value, so it cannot be unset
	List     bool     // comma-separated list; every item must be in Choices
	Choices  []string // allowed values, when the set is fixed
	Format   *regexp.Regexp
	Hint     string // what a valid value looks like, shown when validation fails
	Next     string // follow-up that applies the change
	get      func(root string) string
	set      func(root, value string) error // "" removes the value
}

// sectionFile is a file of `section:` blocks with indented `key: "value"` lines. hts refuses to
// rewrite one that holds anything it cannot parse, so no hand-written content is lost.
type sectionFile struct {
	file   string
	header string
	secret bool // gitignored and holds credentials: written 0600
}

func (f sectionFile) read(root, section, field string) string {
	sections, _ := parseSections(readTextIfExists(filepath.Join(root, f.file)))
	return sections[section][field]
}

func (f sectionFile) write(root, section, field, value string) error {
	p := filepath.Join(root, f.file)
	raw := readTextIfExists(p)
	sections, understood := parseSections(raw)
	if !understood {
		return htsErr(f.file+" has structure hts can't safely rewrite", "make the change by hand under `"+section+":`", 1)
	}
	if sections[section] == nil {
		sections[section] = map[string]string{}
	}
	if value == "" {
		delete(sections[section], field)
	} else {
		sections[section][field] = value
	}
	body := serializeSections(f.header, sections, false)
	if f.secret {
		writeSecret(p, body)
	} else {
		writeText(p, body)
	}
	return nil
}

func prefKey(name, summary string, pick func(TenantPreference) string, put func(*TenantPreference, string)) configKey {
	return configKey{
		Name: name, Summary: summary, Where: ".hts/config.yaml",
		get: func(root string) string { return pick(defaultPreference(loadPreference(root))) },
		set: func(root, value string) error {
			p := defaultPreference(loadPreference(root))
			put(&p, value)
			savePreference(root, p, true)
			return nil
		},
	}
}

// replaceTopLevelYAML sets `key: rendered` on its own line, keeping any trailing `# comment`
// the file already had, so a template's annotations survive an edit.
func replaceTopLevelYAML(raw, key, rendered string) string {
	lines := strings.Split(raw, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, key+":") {
			comment := ""
			if idx := strings.Index(l, "  #"); idx >= 0 {
				comment = l[idx:]
			}
			lines[i] = key + ": " + rendered + comment
			return strings.Join(lines, "\n")
		}
	}
	if raw != "" && !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	return raw + key + ": " + rendered + "\n"
}

// dataKey is a field of .hts/data.yaml. bare means the YAML value is written without quotes.
func dataKey(name, yamlKey, summary string, pick func(DataConfig) string, bare bool) configKey {
	return configKey{
		Name: name, Summary: summary, Where: ".hts/data.yaml", Next: "hts discover  # refresh the warehouse catalog",
		get: func(root string) string {
			c := loadDataConfig(root)
			if c == nil {
				d := defaultDataConfig()
				c = &d
			}
			return pick(*c)
		},
		set: func(root, value string) error {
			if strings.ContainsAny(value, "\"\\\n") {
				return usageError("data values can't contain quotes, backslashes, or new lines", "")
			}
			p := dataConfigPath(root)
			if !pathExists(p) {
				ensureDataScaffold(root)
			}
			rendered := strconv.Quote(value)
			if bare {
				rendered = value
			}
			writeText(p, replaceTopLevelYAML(readText(p), yamlKey, rendered))
			return nil
		},
	}
}

func secretKey(env string) configKey {
	return configKey{
		Name: "secret." + env, Summary: "secret, stored in .hts/secrets.env", Where: ".hts/secrets.env",
		Secret: true, Next: "hts doctor",
		get: func(root string) string { return readSecretFile(root, env) },
		set: func(root, value string) error {
			if value == "" {
				removeSecretEnv(root, env)
				return nil
			}
			saveSecretEnv(root, env, value)
			return nil
		},
	}
}

// readSecretFile returns a key's value from .hts/secrets.env. The environment is not consulted.
func readSecretFile(root, key string) string {
	re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `\s*=(.*)$`)
	m := re.FindStringSubmatch(readTextIfExists(secretsPath(root)))
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func removeSecretEnv(root, key string) {
	p := secretsPath(root)
	raw := readTextIfExists(p)
	if raw == "" {
		return
	}
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	var keep []string
	for _, l := range strings.Split(raw, "\n") {
		if !re.MatchString(l) {
			keep = append(keep, l)
		}
	}
	writeSecret(p, strings.Join(keep, "\n"))
}

func configKeys() []configKey {
	lifecycle := sectionFile{file: ".hts/lifecycle.yaml", header: "# Lifecycle. Linear board ids. No secrets. API key goes in .beads/config.local.yaml."}
	beadsLocal := sectionFile{file: ".beads/config.local.yaml", header: "# Local beads overrides — gitignored. Holds personal tokens; never commit.", secret: true}

	engine := dataKey("data.engine", "engine", "warehouse engine", func(c DataConfig) string { return c.Engine }, true)
	engine.Choices, engine.Required = dataEngines, true

	teamID := configKey{
		Name: "linear.team_id", Summary: "Linear team the backlog syncs with", Where: ".hts/lifecycle.yaml",
		Format: uuidFormat, Hint: "a Linear team UUID", Next: "hts enable lifecycle  # push it into beads",
		get: func(root string) string { return loadLinearFields(root)["team_id"] },
		set: func(root, v string) error { return lifecycle.write(root, "linear", "team_id", v) },
	}
	projectID := configKey{
		Name: "linear.project_id", Summary: "Linear project (optional)", Where: ".hts/lifecycle.yaml",
		Format: uuidFormat, Hint: "a Linear project UUID", Next: "hts enable lifecycle  # push it into beads",
		get: func(root string) string { return loadLinearFields(root)["project_id"] },
		set: func(root, v string) error { return lifecycle.write(root, "linear", "project_id", v) },
	}
	apiKey := configKey{
		Name: "linear.api_key", Summary: "Linear API key, for beads sync", Where: ".beads/config.local.yaml",
		Secret: true, Next: "hts doctor",
		get: func(root string) string { return beadsLocal.read(root, "linear", "api_key") },
		set: func(root, v string) error { return beadsLocal.write(root, "linear", "api_key", v) },
	}

	harnessList := prefKey("preference.harnesses", "agent harnesses (comma-separated)",
		func(p TenantPreference) string { return strings.Join(p.Harnesses, ", ") },
		func(p *TenantPreference, v string) { p.Harnesses = csvList(v) })
	harnessList.List, harnessList.Choices, harnessList.Hint = true, harnesses, "one or more of: "+strings.Join(harnesses, ", ")
	harnessList.Next = "hts setup <harness>  # install that harness's adapter"

	runner := prefKey("preference.runner", "where agents run",
		func(p TenantPreference) string { return p.Runner },
		func(p *TenantPreference, v string) { p.Runner = v })
	runner.Choices, runner.Required = runners, true

	forge := prefKey("preference.forge", "code host",
		func(p TenantPreference) string { return p.Forge },
		func(p *TenantPreference, v string) { p.Forge = v })
	forge.Choices, forge.Required = forges, true

	treeKey := configKey{
		Name: "knowledge.tree", Summary: "folder for agent-facing knowledge", Where: ".hts/knowledge.yaml",
		Format: folderFormat, Hint: "a relative folder such as knowledge or docs/kb", Next: "hts discover",
		get: func(root string) string {
			if kb := loadKb(root); kb != nil {
				return kb.Tree
			}
			return knowledgeTree
		},
		set: func(root, v string) error {
			kb := loadKb(root)
			if kb == nil {
				kb = &KbConfig{Tree: knowledgeTree}
			}
			kb.Tree = v
			saveKb(root, kb)
			return nil
		},
	}
	existingKey := configKey{
		Name: "knowledge.existing", Summary: "existing docs to link (comma-separated)", Where: ".hts/knowledge.yaml",
		List: true, Hint: "comma-separated folders or repos", Next: "hts discover",
		get: func(root string) string {
			if kb := loadKb(root); kb != nil {
				return strings.Join(kb.Existing.Repo, ", ")
			}
			return ""
		},
		set: func(root, v string) error {
			kb := loadKb(root)
			if kb == nil {
				kb = &KbConfig{Tree: knowledgeTree}
			}
			kb.Existing.Repo = csvList(v)
			saveKb(root, kb)
			return nil
		},
	}

	return []configKey{
		harnessList,
		runner,
		prefKey("preference.model", "model name (usually left to the harness)",
			func(p TenantPreference) string { return p.Model },
			func(p *TenantPreference, v string) { p.Model = v }),
		forge,
		prefKey("preference.forgeNote", "note about the code host",
			func(p TenantPreference) string { return p.ForgeNote },
			func(p *TenantPreference, v string) { p.ForgeNote = v }),
		teamID,
		projectID,
		apiKey,
		engine,
		dataKey("data.account", "account", "account locator or host", func(c DataConfig) string { return c.Account }, false),
		dataKey("data.host", "host", "postgres host", func(c DataConfig) string { return c.Host }, false),
		dataKey("data.database", "database", "database name", func(c DataConfig) string { return c.Database }, false),
		dataKey("data.schema_source", "schema_source", "schema holding raw source data", func(c DataConfig) string { return c.SchemaSource }, false),
		dataKey("data.schema_enrich", "schema_enrich", "schema for enrichment layers", func(c DataConfig) string { return c.SchemaEnrich }, false),
		dataKey("data.warehouse", "warehouse", "warehouse name (optional)", func(c DataConfig) string { return c.Warehouse }, false),
		dataKey("data.role", "role", "least-privilege role for agents", func(c DataConfig) string { return c.Role }, false),
		dataKey("data.notes", "notes", "free-text note about the warehouse", func(c DataConfig) string { return c.Notes }, false),
		treeKey,
		existingKey,
	}
}

// configKeyHelp lists every key for `hts config --help`.
func configKeyHelp() []string {
	var lines []string
	for _, k := range configKeys() {
		lines = append(lines, fmt.Sprintf("  %-22s %s", k.Name, k.Summary))
	}
	return append(lines, fmt.Sprintf("  %-22s %s", "secret.NAME", "any other secret, e.g. secret.NOTION_API_KEY"))
}

func findConfigKey(name string) (configKey, error) {
	if env, ok := strings.CutPrefix(name, "secret."); ok {
		if !secretNameFormat.MatchString(env) {
			return configKey{}, usageError("'"+name+"' is not a valid secret name", "secret names are upper case, like secret.NOTION_API_KEY")
		}
		return secretKey(env), nil
	}
	var names []string
	for _, k := range configKeys() {
		if k.Name == name {
			return k, nil
		}
		names = append(names, k.Name)
	}
	hint := "run `hts config list` to see every setting"
	if guess := closest(name, names); guess != "" {
		hint = "did you mean `" + guess + "`? " + hint
	}
	return configKey{}, usageError("unknown setting '"+name+"'", hint)
}

func checkConfigValue(k configKey, value string) error {
	items := []string{value}
	if k.List {
		items = csvList(value)
		if len(items) == 0 {
			return usageError("no values given for "+k.Name, k.Hint)
		}
	}
	for _, item := range items {
		if k.Choices != nil && !inList(k.Choices, item) {
			hint := "choose from: " + strings.Join(k.Choices, ", ")
			if g := closest(item, k.Choices); g != "" {
				hint = "did you mean `" + g + "`? " + hint
			}
			return usageError("'"+item+"' is not a valid value for "+k.Name, hint)
		}
	}
	if k.Format != nil && !k.Format.MatchString(value) {
		return usageError(k.Name+" must be "+k.Hint, "")
	}
	return nil
}

// readSecretValue takes a secret from a prompt (in a terminal) or from stdin (when piped), never
// from the command line.
func readSecretValue(flags GlobalFlags, name string) (string, error) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		if !canPrompt(flags) {
			return "", usageError("no value given for "+name, "pipe the value in on stdin, or run this in a terminal to be prompted")
		}
		v, err := askSecret(name)
		if err != nil {
			return "", err
		}
		if v == "" {
			return "", htsErr("nothing entered for "+name, "type a value, or remove it with `hts config unset "+name+"`", 1)
		}
		return v, nil
	}
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", htsErr("could not read "+name+" from stdin: "+err.Error(), "", 1)
	}
	v := strings.TrimRight(string(b), "\r\n")
	if v == "" {
		return "", usageError("no value on stdin for "+name, "pipe it in, e.g. hts config set "+name+" < key.txt")
	}
	if strings.Contains(v, "\n") {
		return "", usageError("the value for "+name+" must be a single line", "")
	}
	return v, nil
}

func cmdConfig(flags GlobalFlags, args []string) (Result, error) {
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	if len(args) == 0 {
		return configList(root), nil
	}
	switch args[0] {
	case "list":
		if len(args) > 1 {
			return Result{}, usageError("unexpected argument '"+args[1]+"'", "usage: hts config list")
		}
		return configList(root), nil
	case "get":
		if len(args) != 2 {
			return Result{}, usageError("usage: hts config get <key>", "run `hts config list` to see every key")
		}
		return configGet(root, args[1])
	case "set":
		if len(args) < 2 || len(args) > 3 {
			return Result{}, usageError("usage: hts config set <key> [value]", "run `hts config list` to see every key")
		}
		return configSet(flags, root, args[1], optionalArg(args, 2), len(args) == 3)
	case "unset":
		if len(args) != 2 {
			return Result{}, usageError("usage: hts config unset <key>", "run `hts config list` to see every key")
		}
		return configUnset(root, args[1])
	}
	// `hts config <key>` reads; `hts config <key> <value>` sets.
	switch len(args) {
	case 1:
		return configGet(root, args[0])
	case 2:
		return configSet(flags, root, args[0], args[1], true)
	}
	return Result{}, usageError("unexpected arguments", "usage: hts config [list | get <key> | set <key> [value] | unset <key>]")
}

func optionalArg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func configList(root string) Result {
	var lines []string
	var rows []map[string]any
	for _, k := range configKeys() {
		v := k.get(root)
		lines = append(lines, configLine(k.Name, v, k.Secret, k.Where))
		rows = append(rows, configRow(k.Name, v, k.Secret, k.Where))
	}
	env := parseEnvKeys(readTextIfExists(secretsPath(root)))
	var names []string
	for name := range env {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		key := "secret." + name
		lines = append(lines, configLine(key, "set", true, ".hts/secrets.env"))
		rows = append(rows, configRow(key, "set", true, ".hts/secrets.env"))
	}
	return Result{
		OK: true, Command: "config",
		Message: strings.Join(lines, "\n"),
		Data:    map[string]any{"settings": rows},
		Next:    []string{"hts config set <key> <value>", "hts config set secret.NAME  # prompts for a secret"},
	}
}

func configLine(name, value string, secret bool, where string) string {
	shown := value
	if secret && value != "" {
		shown = "set (hidden)"
	}
	label := out.Cyan(padRunes(name, 26))
	if shown == "" {
		return "  " + label + out.Dim(padRunes("(not set)", 28)) + out.Dim(where)
	}
	if r := []rune(shown); len(r) > 26 {
		shown = string(r[:25]) + "…"
	}
	return "  " + label + padRunes(shown, 28) + out.Dim(where)
}

// padRunes pads to n characters (not bytes), so non-ASCII text lines up in columns.
func padRunes(s string, n int) string {
	if k := len([]rune(s)); k < n {
		return s + strings.Repeat(" ", n-k)
	}
	return s
}

func configRow(name, value string, secret bool, where string) map[string]any {
	row := map[string]any{"key": name, "file": where, "secret": secret, "set": value != ""}
	if !secret {
		row["value"] = value
	}
	return row
}

func configGet(root, name string) (Result, error) {
	k, err := findConfigKey(name)
	if err != nil {
		return Result{}, err
	}
	v := k.get(root)
	if v == "" {
		return Result{}, htsErr(k.Name+" is not set", "set it with `hts config set "+k.Name+" <value>`", 1)
	}
	if k.Secret {
		return Result{OK: true, Command: "config", Message: "set (value hidden)", Data: configRow(k.Name, v, true, k.Where)}, nil
	}
	return Result{OK: true, Command: "config", Message: v, Data: configRow(k.Name, v, false, k.Where)}, nil
}

func configSet(flags GlobalFlags, root, name, value string, hasValue bool) (Result, error) {
	k, err := findConfigKey(name)
	if err != nil {
		return Result{}, err
	}
	if k.Secret {
		if hasValue {
			return Result{}, usageError(k.Name+" can't be given on the command line", "a value in argv lands in shell history and `ps`. Leave it off to be prompted, or pipe it in: hts config set "+k.Name+" < file")
		}
		if value, err = readSecretValue(flags, k.Name); err != nil {
			return Result{}, err
		}
	} else if !hasValue {
		return Result{}, usageError("missing value for "+k.Name, "usage: hts config set "+k.Name+" <value>")
	}
	if value == "" {
		return Result{}, usageError("empty value for "+k.Name, "to clear it, use `hts config unset "+k.Name+"`")
	}
	if err := checkConfigValue(k, value); err != nil {
		return Result{}, err
	}
	return writeConfig(root, k, value)
}

func configUnset(root, name string) (Result, error) {
	k, err := findConfigKey(name)
	if err != nil {
		return Result{}, err
	}
	if k.Required {
		return Result{}, usageError(k.Name+" always has a value", "change it with `hts config set "+k.Name+" <value>`")
	}
	return writeConfig(root, k, "")
}

// writeConfig stores a validated value (or removes it, when value is "") and reports what changed.
func writeConfig(root string, k configKey, value string) (Result, error) {
	if loadManifest(root) == nil {
		return Result{}, htsErr("this folder is not an HT Stack checkout yet", "run `hts init` first", 1)
	}
	if err := k.set(root, value); err != nil {
		return Result{}, err
	}
	var msg string
	switch {
	case k.Secret && value == "":
		msg = out.Green("✓") + " Removed " + k.Name + " from " + k.Where
	case k.Secret:
		msg = out.Green("✓") + " Saved " + k.Name + " in " + k.Where + " " + out.Dim("(value hidden)")
	case value == "":
		msg = out.Green("✓") + " Unset " + k.Name + " in " + k.Where
	default:
		msg = out.Green("✓") + " Set " + k.Name + " = " + value + " in " + k.Where
	}
	res := Result{OK: true, Command: "config", Quietable: true, Message: msg, Data: configRow(k.Name, value, k.Secret, k.Where)}
	if k.Next != "" {
		res.Next = []string{k.Next}
	}
	return res, nil
}
