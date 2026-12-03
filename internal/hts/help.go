package hts

import (
	"fmt"
	"strings"
)

// flagLabel renders a flag as it appears in help, e.g. "-C, --cwd <path>".
func flagLabel(f FlagSpec) string {
	label := ""
	if f.Short != "" {
		label = "-" + f.Short + ", "
	}
	label += "--" + f.Name
	if f.Value != "" {
		label += " " + f.Value
	}
	return label
}

func flagLines(flags []FlagSpec) []string {
	lines := make([]string, 0, len(flags))
	for _, f := range flags {
		lines = append(lines, fmt.Sprintf("  %-26s%s", flagLabel(f), f.Help))
	}
	return lines
}

// rootHelpText is the help for the bare command (concise) and for `hts help` / `hts --help` (full).
// Concise help follows the "show a little, point to more" rule: description, usage, examples, commands.
func rootHelpText(full bool) string {
	lines := []string{"hts — HT Stack CLI v" + Version, rootDescription, "", "Usage:", "  hts <command> [args] [flags]", "", "Examples:"}
	for _, e := range rootExamples {
		lines = append(lines, "  "+e)
	}
	lines = append(lines, "", "Commands:")
	for _, c := range commandSpecs {
		lines = append(lines, fmt.Sprintf("  %-14s%s", c.Name, c.Summary))
	}
	if !full {
		lines = append(lines, "", "Run `hts --help` for all flags, exit codes, and links; `hts <command> --help` for one command.")
		return strings.Join(lines, "\n") + "\n"
	}
	lines = append(lines, "", "Flags:")
	lines = append(lines, flagLines(globalFlags)...)
	lines = append(lines, "", "Exit codes:")
	for _, c := range exitCodes {
		lines = append(lines, fmt.Sprintf("  %-6s%s", c.Code, c.Meaning))
	}
	lines = append(lines, "", "Learn more:",
		fmt.Sprintf("  %-8s%s", "Docs", docsURL),
		fmt.Sprintf("  %-8s%s", "Issues", issuesURL))
	return strings.Join(lines, "\n") + "\n"
}

// commandHelpText is the help shown by `hts <command> --help` and `hts help <command>`.
// Examples come first: people scan for something to copy.
func commandHelpText(c *CommandSpec) string {
	lines := []string{"Usage:", "  " + c.Usage, "", c.Summary}
	if len(c.Examples) > 0 {
		lines = append(lines, "", "Examples:")
		for _, e := range c.Examples {
			lines = append(lines, "  "+e)
		}
	}
	if len(c.Details) > 0 {
		lines = append(lines, "")
		lines = append(lines, c.Details...)
	}
	if c.Name == "config" {
		lines = append(lines, configKeyHelp()...)
	}
	if !c.Passthrough {
		lines = append(lines, "", "Flags:")
		lines = append(lines, flagLines(append(append([]FlagSpec{}, c.Flags...), globalFlags...))...)
	}
	return strings.Join(lines, "\n") + "\n"
}

// showHelp prints help text, or wraps it in a JSON result when --json is set.
func showHelp(flags GlobalFlags, text string, banner bool) int {
	if flags.JSON {
		return emit(flags, Result{OK: true, Command: "help", Message: text, Data: map[string]any{"version": Version}})
	}
	fmt.Print(colorHelp(text, banner))
	return 0
}

// isHelpHeader reports whether a help line starts a section ("Usage:", "Examples:", "Modules:", ...).
func isHelpHeader(line string) bool {
	return line != "" && !strings.HasPrefix(line, " ") && strings.HasSuffix(line, ":")
}

func colorHelp(text string, banner bool) string {
	var lines []string
	if banner && stdoutIsTTY() {
		lines = append(lines, strings.TrimRight(renderBanner(), "\n"), "")
	}

	section := ""
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "hts — "):
			lines = append(lines, out.Bold(out.Cyan("hts"))+strings.TrimPrefix(line, "hts"))
		case isHelpHeader(line):
			section = strings.TrimSuffix(line, ":")
			lines = append(lines, out.Bold(line))
		case line == "":
			section = ""
			lines = append(lines, "")
		case section == "Usage" && strings.HasPrefix(line, "  "):
			lines = append(lines, "  "+colorUsage(strings.TrimPrefix(line, "  ")))
		case section == "Examples" && strings.HasPrefix(line, "  "):
			lines = append(lines, colorExample(line))
		case section != "" && strings.HasPrefix(line, "  "):
			lines = append(lines, colorNameDesc(line))
		default:
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n") + "\n"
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
