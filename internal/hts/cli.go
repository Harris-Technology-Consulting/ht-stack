package hts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var helpText = `Usage:
  hts <command> [args] [flags]

Commands:
  init                 Interactive setup in a local checkout (path, harness, modules)
  enable <modules...>  Turn modules on
  discover             Link existing docs; scan warehouse catalog into knowledge/
  doctor               Healthcheck
  prime                Print factory context for agents
  setup <harness...>   Install agent adapters (cursor claude codex t3)
  bd                   Run bd in this checkout with the same arguments (hts bd sync, hts bd show ...). Refuses backlog transfers while halted or before init
  halt                 Show a halted checkout; 'hts halt clear' once a human has settled it
  version              Print version
  help                 Show help

Flags:
  --json               Machine-readable output
  -C, --cwd <path>     Working directory
  -f, --profile <file>  Profile path for non-interactive init
  --headless           Non-interactive (tests/CI; prefer a local folder)
  -h, --help           Show help

Examples:
  hts init                    # run inside this checkout
  hts doctor --json
`

var commands = []string{"init", "enable", "discover", "doctor", "prime", "setup", "bd", "halt", "version", "help"}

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
	lines = append(lines, strings.TrimRight(renderBanner(), "\n"))
	lines = append(lines, "")
	lines = append(lines, out.Bold(out.Cyan("hts"))+" — HT Stack CLI v"+Version)
	lines = append(lines, "")

	section := ""
	for _, line := range strings.Split(text, "\n") {
		switch {
		case line == "Usage:" || line == "Commands:" || line == "Flags:" || line == "Examples:":
			section = strings.TrimSuffix(line, ":")
			lines = append(lines, out.Bold(line))
		case line == "":
			lines = append(lines, "")
		case section == "Usage" && strings.HasPrefix(line, "  "):
			lines = append(lines, "  "+colorUsage(strings.TrimPrefix(line, "  ")))
		case (section == "Commands" || section == "Flags") && strings.HasPrefix(line, "  "):
			lines = append(lines, colorNameDesc(line))
		case section == "Examples" && strings.HasPrefix(line, "  "):
			lines = append(lines, colorExample(line))
		default:
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func colorUsage(rest string) string {
	// hts <command> [args] [flags]
	parts := strings.Fields(rest)
	if len(parts) == 0 {
		return rest
	}
	outParts := make([]string, 0, len(parts))
	for i, p := range parts {
		if i == 0 {
			outParts = append(outParts, out.Cyan(p))
			continue
		}
		outParts = append(outParts, out.Gray(p))
	}
	return strings.Join(outParts, " ")
}

func colorNameDesc(line string) string {
	rest := strings.TrimPrefix(line, "  ")
	i := strings.Index(rest, "  ")
	if i < 0 {
		return "  " + out.Cyan(rest)
	}
	name := rest[:i]
	gap := rest[i:]
	desc := strings.TrimLeft(gap, " ")
	pad := gap[:len(gap)-len(desc)]
	return "  " + out.Cyan(name) + pad + out.Gray(desc)
}

func colorExample(line string) string {
	rest := strings.TrimPrefix(line, "  ")
	idx := strings.Index(rest, "#")
	if idx < 0 {
		return "  " + out.Cyan(strings.TrimRight(rest, " "))
	}
	cmd := strings.TrimRight(rest[:idx], " ")
	pad := rest[len(cmd):idx]
	if pad == "" {
		pad = "  "
	}
	return "  " + out.Cyan(cmd) + pad + out.Gray(rest[idx:])
}

func parseGlobal(argv []string) (flags GlobalFlags, command string, args []string, err error) {
	flags.Cwd, _ = os.Getwd()
	var positional []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case len(positional) > 0 && positional[0] == "bd":
			// Everything after `bd` belongs to bd, flags included.
			positional = append(positional, a)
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

	if command == "bd" {
		return runBdPassthrough(flags, args)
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
	case "halt":
		result, err = cmdHalt(flags, args)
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
