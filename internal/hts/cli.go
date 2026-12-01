package hts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var helpText = `hts — HT Stack CLI v` + Version + `

Usage:
  hts <command> [args] [flags]

Commands:
  init                 Interactive setup in a local checkout (path, harness, modules)
  enable <modules...>  Turn modules on
  discover             Link existing docs; scan warehouse catalog into knowledge/
  doctor               Healthcheck
  prime                Print factory context for agents
  setup <harness...>   Install agent adapters (cursor claude codex t3)
  sync                 Sync beads with Linear (--pull | --push | --dry-run)
  version              Print version
  help                 Show help

Flags:
  --json               Machine-readable output
  -C, --cwd <path>     Working directory
  -f, --profile <file> Profile path for non-interactive init
  --headless           Non-interactive (tests/CI; prefer a local folder)
  -h, --help           Show help

Examples:
  hts init                    # run inside this checkout
  hts doctor --json
`

var commands = []string{"init", "enable", "discover", "doctor", "prime", "setup", "sync", "version", "help"}

func suggest(command string) string {
	for _, c := range commands {
		if strings.HasPrefix(c, command[:min(2, len(command))]) {
			return "did you mean `hts " + c + "`? Run `hts help` for all commands"
		}
	}
	return "run `hts help` for all commands"
}

func colorHelp(text string) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line == "Usage:" || line == "Commands:" || line == "Flags:" || line == "Examples:" {
			lines = append(lines, out.Bold(line))
			continue
		}
		if strings.HasPrefix(line, "hts —") {
			lines = append(lines, out.Bold(out.Cyan(line)))
			continue
		}
		if strings.HasPrefix(line, "  ") {
			rest := strings.TrimPrefix(line, "  ")
			i := strings.Index(rest, "  ")
			if i > 0 {
				cmd, desc := rest[:i], strings.TrimLeft(rest[i:], " ")
				lines = append(lines, "  "+out.Cyan(cmd)+rest[i:i+len(rest)-len(cmd)-len(desc)]+out.Dim(desc))
				// simpler:
				pad := rest[i : i+strings.Index(strings.TrimLeft(rest[i:], " ")+".", ".")+1]
				_ = pad
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func parseGlobal(argv []string) (flags GlobalFlags, command string, args []string, err error) {
	flags.Cwd, _ = os.Getwd()
	var positional []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--json":
			flags.JSON = true
		case a == "--headless":
			flags.Headless = true
		case a == "-h" || a == "--help":
			flags.Help = true
		case a == "-C" || a == "--cwd":
			i++
			if i >= len(argv) {
				return flags, "", nil, usageError(a+" requires a path", "e.g. hts "+a+" ../my-repo init")
			}
			flags.Cwd, _ = filepath.Abs(argv[i])
		case a == "-f" || a == "--profile":
			i++
			if i >= len(argv) {
				return flags, "", nil, usageError(a+" requires a file", "e.g. hts init --headless "+a+" profile.yaml")
			}
			p := argv[i]
			if !filepath.IsAbs(p) {
				p = filepath.Join(flags.Cwd, p)
			}
			flags.Profile = p
		case strings.HasPrefix(a, "-") && len(positional) > 0 && positional[0] == "sync":
			positional = append(positional, a)
		case strings.HasPrefix(a, "-"):
			return flags, "", nil, usageError("unknown flag '"+a+"'", "run `hts help` for the list of flags")
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) > 0 {
		command = positional[0]
		args = positional[1:]
	}
	return flags, command, args, nil
}

func Main(argv []string) int {
	flags, command, args, err := parseGlobal(argv)
	if err != nil {
		return fail(GlobalFlags{JSON: contains(argv, "--json"), Cwd: flags.Cwd}, "args", err)
	}
	if flags.Help || command == "" || command == "help" {
		if flags.JSON {
			return emit(flags, Result{OK: true, Command: "help", Message: helpText, Data: map[string]any{"version": Version}})
		}
		fmt.Print(colorHelp(helpText))
		if !strings.HasSuffix(helpText, "\n") {
			fmt.Println()
		}
		return 0
	}
	if command == "version" || command == "--version" || command == "-v" {
		return emit(flags, Result{OK: true, Command: "version", Message: Version, Data: map[string]any{"version": Version}})
	}

	var result Result
	switch command {
	case "init":
		result, err = cmdInit(flags)
	case "enable":
		result, err = cmdEnable(flags, args)
	case "doctor":
		result, err = cmdDoctor(flags)
	case "prime":
		result, err = cmdPrime(flags)
		if err == nil && !flags.JSON {
			return 0
		}
	case "setup":
		result, err = cmdSetup(flags, args)
	case "sync":
		result, err = cmdSync(flags, args)
	case "discover":
		result, err = cmdDiscover(flags)
	default:
		err = usageError("unknown command '"+command+"'", suggest(command))
	}
	if err != nil {
		return fail(flags, command, err)
	}
	return emit(flags, result)
}

func containsArg(list []string, v string) bool { return contains(list, v) }
