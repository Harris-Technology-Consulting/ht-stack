package hts

import (
	"os"
	"path/filepath"
	"strings"
)

// Invocation is a parsed command line.
type Invocation struct {
	Flags    GlobalFlags
	Opts     map[string]bool // boolean flags declared by the command, by name (e.g. "print")
	Command  string          // the command token as typed; "" when none was given
	Spec     *CommandSpec    // nil when there is no command or it is unknown
	Args     []string        // positional arguments; for passthrough commands, everything after the name
	Warnings []string        // deprecation notices to show on stderr before running
}

func isFlagToken(a string) bool { return len(a) > 1 && strings.HasPrefix(a, "-") }

// flagMatch is a flag token resolved against a spec.
type flagMatch struct {
	Spec       FlagSpec
	Value      string // value attached with "=", if any
	HasValue   bool
	Deprecated string // set when the token used a deprecated spelling
}

// flagFor resolves a flag token against the command's flags, then the global flags.
func flagFor(spec *CommandSpec, token string) (flagMatch, bool) {
	long := strings.HasPrefix(token, "--")
	name, value, hasValue := token[1:], "", false
	if long {
		name, value, hasValue = strings.Cut(token[2:], "=")
	}
	candidates := globalFlags
	if spec != nil {
		candidates = append(append([]FlagSpec{}, spec.Flags...), globalFlags...)
	}
	for _, f := range candidates {
		switch {
		case long && f.Name == name:
			return flagMatch{Spec: f, Value: value, HasValue: hasValue}, true
		case !long && f.Short != "" && f.Short == name:
			return flagMatch{Spec: f}, true
		case !long && f.DeprecatedShort != "" && f.DeprecatedShort == name:
			return flagMatch{Spec: f, Deprecated: "-" + name + " is deprecated and will be removed (-f usually means --force); use --" + f.Name}, true
		}
	}
	return flagMatch{}, false
}

func flagHint(spec *CommandSpec) string {
	if spec == nil {
		return "run `hts --help` for the list of flags"
	}
	return "run `hts " + spec.Name + " --help` for its flags"
}

// flagNames lists every long flag valid for the command, for "did you mean" suggestions.
func flagNames(spec *CommandSpec) []string {
	var names []string
	if spec != nil {
		for _, f := range spec.Flags {
			names = append(names, "--"+f.Name)
		}
	}
	for _, f := range globalFlags {
		names = append(names, "--"+f.Name)
	}
	return names
}

func unknownFlagError(spec *CommandSpec, token string) error {
	name, _, _ := strings.Cut(token, "=")
	if guess := closest(name, flagNames(spec)); guess != "" && strings.HasPrefix(name, "--") {
		return usageError("unknown flag '"+name+"'", "did you mean `"+guess+"`? "+flagHint(spec))
	}
	return usageError("unknown flag '"+name+"'", flagHint(spec))
}

// parseInvocation splits argv into global flags, command-specific flags, the command, and its arguments.
//
// -h/--help anywhere (before a passthrough command's own arguments) wins over every other error,
// so `hts enable --bogus --help` shows help instead of complaining.
func parseInvocation(argv []string) (Invocation, error) {
	inv := Invocation{Opts: map[string]bool{}}
	inv.Flags.Cwd, _ = os.Getwd()

	// Pass 1: locate the command. Value-taking global flags consume the next token.
	cmdIdx := -1
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if !isFlagToken(a) || findCommand(a) != nil {
			cmdIdx = i
			break
		}
		if m, ok := flagFor(nil, a); ok && m.Spec.Value != "" && !m.HasValue {
			i++
		}
	}

	prefix, suffix := argv, []string(nil)
	if cmdIdx >= 0 {
		inv.Command = argv[cmdIdx]
		inv.Spec = findCommand(inv.Command)
		prefix, suffix = argv[:cmdIdx], argv[cmdIdx+1:]
	}
	toParse := append(append([]string{}, prefix...), suffix...)
	if inv.Spec != nil && inv.Spec.Passthrough {
		toParse = append([]string{}, prefix...)
		inv.Args = append([]string{}, suffix...)
	}

	helpRequested := contains(toParse, "-h") || contains(toParse, "--help")
	err := parseTokens(&inv, toParse)
	if helpRequested {
		inv.Flags.Help = true
		return inv, nil
	}
	return inv, err
}

func parseTokens(inv *Invocation, toParse []string) error {
	var positional []string
	rawProfile := ""
	for i := 0; i < len(toParse); i++ {
		a := toParse[i]
		if !isFlagToken(a) {
			positional = append(positional, a)
			continue
		}
		m, ok := flagFor(inv.Spec, a)
		if !ok {
			return unknownFlagError(inv.Spec, a)
		}
		f := m.Spec
		if f.Value == "" && m.HasValue {
			return usageError("flag '--"+f.Name+"' does not take a value", flagHint(inv.Spec))
		}
		value := m.Value
		if f.Value != "" && !m.HasValue {
			if i+1 >= len(toParse) {
				return usageError(a+" requires a value", flagHint(inv.Spec))
			}
			i++
			value = toParse[i]
		}
		if m.Deprecated != "" && !contains(inv.Warnings, m.Deprecated) {
			inv.Warnings = append(inv.Warnings, m.Deprecated)
		}
		if f.Name == "profile" {
			rawProfile = value
		}
		if err := applyFlag(inv, f, value); err != nil {
			return err
		}
	}

	// Resolve the profile after the loop so `--profile p -C dir` and `-C dir --profile p` agree.
	if rawProfile != "" {
		inv.Flags.Profile = rawProfile
		if rawProfile != "-" && !filepath.IsAbs(rawProfile) {
			inv.Flags.Profile = filepath.Join(inv.Flags.Cwd, rawProfile)
		}
	}

	if inv.Spec != nil && inv.Spec.Passthrough {
		return nil
	}
	inv.Args = positional
	if inv.Spec == nil {
		return nil
	}
	return validateArgs(inv.Spec, positional)
}

func applyFlag(inv *Invocation, f FlagSpec, value string) error {
	switch f.Name {
	case "json":
		inv.Flags.JSON = true
	case "quiet":
		inv.Flags.Quiet = true
	case "no-color":
		inv.Flags.NoColor = true
	case "headless", "no-input":
		inv.Flags.Headless = true
	case "help":
		inv.Flags.Help = true
	case "cwd":
		abs, _ := filepath.Abs(value)
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return usageError("--cwd: '"+value+"' is not a directory", "pass an existing directory, e.g. `-C .`")
		}
		inv.Flags.Cwd = abs
	case "profile":
		// resolved after all flags are read; see parseTokens
	default:
		// Command-specific flags are boolean for now.
		if f.Value == "" {
			inv.Opts[f.Name] = true
		}
	}
	return nil
}

func validateArgs(spec *CommandSpec, args []string) error {
	hint := "usage: " + spec.Usage
	if len(args) < spec.Args.Min {
		return usageError("missing argument for `hts "+spec.Name+"`", hint)
	}
	if spec.Args.Max >= 0 && len(args) > spec.Args.Max {
		return usageError("unexpected argument '"+args[spec.Args.Max]+"'", hint)
	}
	if len(spec.ArgChoices) > 0 {
		for _, a := range args {
			if contains(spec.ArgChoices, a) {
				continue
			}
			if guess := closest(a, spec.ArgChoices); guess != "" {
				return usageError("unknown argument '"+a+"' for `hts "+spec.Name+"`", "did you mean `hts "+spec.Name+" "+guess+"`? "+hint)
			}
			return usageError("unknown argument '"+a+"' for `hts "+spec.Name+"`", hint)
		}
	}
	return nil
}
