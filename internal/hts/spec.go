package hts

// Where people go for docs and for help. Shown in root help and in crash reports.
const (
	docsURL   = "https://github.com/Harris-Technology-Consulting/ht-stack#readme"
	issuesURL = "https://github.com/Harris-Technology-Consulting/ht-stack/issues"
)

// rootDescription is the one-line description shown at the top of root help.
const rootDescription = "Spin up AI-process tooling in a local checkout: Knowledge, Data, and Lifecycle."

// FlagSpec describes one flag. Value is the placeholder for a flag that takes a value; "" means boolean.
type FlagSpec struct {
	Name  string // long name, without dashes
	Short string // optional single-letter alias, without the dash
	Value string // placeholder shown in help, e.g. "<path>"; "" for booleans
	Help  string
	// DeprecatedShort is a single-letter alias that still works but warns and is not shown in help.
	DeprecatedShort string
}

// ArgSpec bounds the positional arguments a command accepts. Max < 0 means no limit.
type ArgSpec struct {
	Min int
	Max int
}

// CommandSpec is the single source for a command's parsing, usage text, and help.
type CommandSpec struct {
	Name        string
	Summary     string // one line, shown in root help
	Usage       string // shown in command help, e.g. "hts enable <modules...> [flags]"
	Args        ArgSpec
	ArgChoices  []string   // when set, positional arguments must be one of these
	Flags       []FlagSpec // command-specific flags; global flags apply to every command
	Details     []string   // extra lines shown in command help
	Examples    []string
	Passthrough bool // everything after the command name goes to the command unparsed (bd)
}

// globalFlags apply to every command.
var globalFlags = []FlagSpec{
	{Name: "json", Help: "Machine-readable output"},
	{Name: "quiet", Short: "q", Help: "Print less: skip success messages and next steps (errors still show)"},
	{Name: "no-color", Help: "Turn color off (also NO_COLOR, HTS_NO_COLOR, TERM=dumb)"},
	{Name: "no-input", Help: "Never prompt; use flags and defaults instead (same as --headless)"},
	{Name: "headless", Help: "Non-interactive (tests/CI; prefer a local folder)"},
	{Name: "cwd", Short: "C", Value: "<path>", Help: "Working directory"},
	{Name: "profile", Value: "<file>", DeprecatedShort: "f", Help: "Profile path for non-interactive init; '-' reads it from stdin"},
	{Name: "help", Short: "h", Help: "Show help"},
}

var rootExamples = []string{
	"hts init                    # set up HT Stack in this checkout",
	"hts doctor                  # check that it is wired up",
	"hts prime                   # copy agent context to your clipboard",
}

// exitCodes documents the exit codes hts returns. Keep in sync with the code that returns them.
var exitCodes = []struct{ Code, Meaning string }{
	{"0", "success"},
	{"1", "failed; the error says what to try next"},
	{"2", "usage error: unknown command, bad flag, or wrong arguments"},
	{"130", "cancelled with Ctrl-C"},
	{"N", "hts bd exits with whatever bd exits with"},
}

var commandSpecs = []CommandSpec{
	{
		Name:     "init",
		Summary:  "First-time setup in a local checkout (path, harness, modules)",
		Usage:    "hts init [flags]",
		Args:     ArgSpec{Min: 0, Max: 0},
		Details:  []string{"Asks for the path, ownership, harness, and modules, then enables them and runs setup. Run it once per checkout."},
		Examples: []string{"hts init", "hts init --no-input --profile profile.yaml", "cat profile.yaml | hts init --no-input --profile -"},
	},
	{
		Name:    "enable",
		Summary: "Turn modules on",
		Usage:   "hts enable <modules...> [flags]",
		Args:    ArgSpec{Min: 1, Max: -1},
		Details: []string{
			"Modules:",
			"  knowledge   knowledge/ slivers; links to existing docs",
			"  data        tenant warehouse pointers",
			"  lifecycle   beads (agents) + Linear (humans)",
			"Enabling a module that is already on is safe.",
		},
		Examples: []string{"hts enable knowledge data lifecycle"},
	},
	{
		Name:    "discover",
		Summary: "Link existing docs; scan warehouse catalog into knowledge/",
		Usage:   "hts discover [flags]",
		Args:    ArgSpec{Min: 0, Max: 0},
		Details: []string{"Links existing docs and seeds knowledge/. Scans the warehouse catalog into knowledge/warehouse.md when the data module is enabled. Re-runnable."},
	},
	{
		Name:    "doctor",
		Summary: "Healthcheck",
		Usage:   "hts doctor [flags]",
		Args:    ArgSpec{Min: 0, Max: 0},
		Details: []string{"Checks the current checkout. Reports presence of config and secrets; never prints secret values. Exits 1 if any check fails."},
	},
	{
		Name:    "prime",
		Summary: "Copy factory context for agents to the clipboard",
		Usage:   "hts prime [flags]",
		Args:    ArgSpec{Min: 0, Max: 0},
		Flags: []FlagSpec{
			{Name: "print", Help: "Print the context to stdout instead of copying it"},
		},
		Details: []string{
			"In a terminal, copies the context to the clipboard. When stdout is piped or redirected, prints it instead, so `hts prime | pbcopy` and agent harnesses get the text.",
			"--json returns the context in the JSON and does not touch the clipboard.",
		},
		Examples: []string{"hts prime", "hts prime --print", "hts prime | pbcopy"},
	},
	{
		Name:     "setup",
		Summary:  "Install agent adapters for a harness, after init (cursor claude codex t3)",
		Usage:    "hts setup <harnesses...> [flags]",
		Args:     ArgSpec{Min: 1, Max: -1},
		Details:  []string{"Harnesses: cursor, claude, codex, t3"},
		Examples: []string{"hts setup cursor claude"},
	},
	{
		Name:        "bd",
		Summary:     "Run bd in this checkout with the same arguments",
		Usage:       "hts bd <args...>",
		Args:        ArgSpec{Min: 0, Max: -1},
		Passthrough: true,
		Details: []string{
			"Runs bd with the same arguments, directory, terminal, and exit code. Flags after bd go to bd unchanged.",
			"Refuses backlog transfers while the checkout is halted or before init.",
		},
		Examples: []string{"hts bd sync", "hts bd show htc-stack-u00zks", "hts bd linear sync"},
	},
	{
		Name:       "halt",
		Summary:    "Show a halted checkout; 'hts halt clear' once a human has settled it",
		Usage:      "hts halt [clear]",
		Args:       ArgSpec{Min: 0, Max: 1},
		ArgChoices: []string{"clear"},
		Details:    []string{"'hts halt clear' works once conflicts are settled and no merge is open."},
		Examples:   []string{"hts halt", "hts halt clear"},
	},
	{
		Name:    "config",
		Summary: "Read and change settings (list, get, set, unset)",
		Usage:   "hts config [list | get <key> | set <key> [value] | unset <key>]",
		Args:    ArgSpec{Min: 0, Max: 3},
		Details: []string{
			"Writes the file each setting lives in, after checking the value. Run `hts config list` to see where every key is stored.",
			"Secrets (secret.NAME and linear.api_key) are never taken as arguments: leave the value off to be prompted, or pipe it in on stdin.",
			"`hts config <key>` reads a value. `hts config <key> <value>` sets it.",
			"",
			"Settings:",
		},
		Examples: []string{
			"hts config list",
			"hts config set linear.team_id 6f1c2e3a-0000-4000-8000-000000000000",
			"hts config set secret.NOTION_API_KEY < notion.key",
			"hts config get preference.runner",
			"hts config unset linear.project_id",
		},
	},
	{
		Name:    "uninstall",
		Summary: "Remove what hts created in this checkout (--self: also hts itself)",
		Usage:   "hts uninstall [--dry-run] [--yes] [--keep-secrets] [--self]",
		Args:    ArgSpec{Min: 0, Max: 0},
		Flags: []FlagSpec{
			{Name: "dry-run", Short: "n", Help: "Show what would be removed; remove nothing"},
			{Name: "yes", Help: "Remove without asking (required when there is no terminal to ask in)"},
			{Name: "keep-secrets", Help: "Keep .hts/secrets.env when removing the checkout"},
			{Name: "self", Help: "Also remove hts from this machine: the binary, crash logs, and the source kept by the installer"},
		},
		Details: []string{
			"Removes only what hts generated: the manifest, .hts/, the agent skills and rules, the HT Stack pointer in AGENTS.md/CLAUDE.md, its .gitignore lines, and generated knowledge files.",
			"Shared files (AGENTS.md, .gitignore, knowledge/index.md, docs/data-enrichment.md) are edited, not deleted, unless they are still exactly what hts wrote. .hts/ goes as a whole, so edits you made there are removed too. The backlog in .beads/ and the git repository are never touched.",
			"Refuses while the checkout is halted. Lists everything first; nothing is removed until you confirm or pass --yes.",
		},
		Examples: []string{
			"hts uninstall --dry-run",
			"hts uninstall",
			"hts uninstall --yes --keep-secrets",
			"hts uninstall --self --yes",
		},
	},
	{
		Name:    "version",
		Summary: "Print version",
		Usage:   "hts version",
		Args:    ArgSpec{Min: 0, Max: 0},
	},
	{
		Name:    "help",
		Summary: "Show help for all commands, or for one command",
		Usage:   "hts help [command]",
		Args:    ArgSpec{Min: 0, Max: 1},
	},
}

// commandAliases are alternate spellings that select a command. Only long, unambiguous ones:
// -v is deliberately absent because it often means "verbose".
var commandAliases = map[string]string{
	"--version": "version",
}

// removedCommands are commands that no longer exist, with what to run instead.
var removedCommands = map[string]string{
	"sync": "`hts sync` was removed. Use `hts bd sync`",
}

// findCommand returns the command a token selects, by name or alias, or nil.
func findCommand(token string) *CommandSpec {
	if target, ok := commandAliases[token]; ok {
		token = target
	}
	for i := range commandSpecs {
		if commandSpecs[i].Name == token {
			return &commandSpecs[i]
		}
	}
	return nil
}

func commandNames() []string {
	names := make([]string, 0, len(commandSpecs))
	for _, c := range commandSpecs {
		names = append(names, c.Name)
	}
	return names
}
