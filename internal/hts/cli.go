package hts

// suggestCommand explains an unknown command: a removal notice, a close match, or the command list.
func suggestCommand(command string) string {
	if note, ok := removedCommands[command]; ok {
		return note + ". Run `hts --help` for all commands"
	}
	if guess := closest(command, commandNames()); guess != "" {
		return "did you mean `hts " + guess + "`? Run `hts --help` for all commands"
	}
	return "run `hts --help` for all commands"
}

func unknownCommandError(command string) error {
	return usageError("unknown command '"+command+"'", suggestCommand(command))
}

func containsArg(list []string, v string) bool { return contains(list, v) }

// Main runs the CLI and returns the process exit code. It never lets a panic print a raw stack trace.
func Main(argv []string) (code int) {
	command := ""
	if len(argv) > 0 {
		command = argv[0]
	}
	defer func() {
		if r := recover(); r != nil {
			code = reportCrash(r, command, containsArg(argv, "--json"))
		}
	}()
	return run(argv)
}

func run(argv []string) int {
	// Honor --no-color for errors raised while parsing, before flags are fully known.
	configureColor(containsArg(argv, "--no-color"))

	inv, err := parseInvocation(argv)
	if err != nil {
		return fail(GlobalFlags{JSON: containsArg(argv, "--json"), Cwd: inv.Flags.Cwd}, "args", err)
	}
	flags := inv.Flags
	flags.Print = inv.Opts["print"]
	configureColor(flags.NoColor)
	progressOn = stderrIsTTY() && !flags.JSON && !flags.Quiet
	for _, w := range inv.Warnings {
		warn(w)
	}

	if inv.Command == "" {
		if flags.Help {
			return showHelp(flags, rootHelpText(true), true)
		}
		return showHelp(flags, rootHelpText(false), true)
	}
	if inv.Spec == nil {
		return fail(flags, inv.Command, unknownCommandError(inv.Command))
	}
	if inv.Spec.Name == "help" {
		if len(inv.Args) > 0 {
			c := findCommand(inv.Args[0])
			if c == nil {
				return fail(flags, "help", unknownCommandError(inv.Args[0]))
			}
			return showHelp(flags, commandHelpText(c), false)
		}
		return showHelp(flags, rootHelpText(true), true)
	}
	if flags.Help {
		return showHelp(flags, commandHelpText(inv.Spec), false)
	}

	switch inv.Spec.Name {
	case "version":
		return emit(flags, Result{OK: true, Command: "version", Message: Version, Data: map[string]any{"version": Version}})
	case "bd":
		return runBdPassthrough(flags, inv.Args)
	}

	var result Result
	switch inv.Spec.Name {
	case "init":
		result, err = cmdInit(flags)
	case "enable":
		result, err = cmdEnable(flags, inv.Args)
	case "doctor":
		result, err = cmdDoctor(flags)
	case "prime":
		result, err = cmdPrime(flags)
	case "setup":
		result, err = cmdSetup(flags, inv.Args)
	case "halt":
		result, err = cmdHalt(flags, inv.Args)
	case "discover":
		result, err = cmdDiscover(flags)
	case "config":
		result, err = cmdConfig(flags, inv.Args)
	case "uninstall":
		result, err = cmdUninstall(flags, inv.Opts)
	}
	// A write that failed anywhere in the command must not end in a success message.
	if writeErr := takeWriteFailures(); err == nil {
		err = writeErr
	}
	if err != nil {
		return fail(flags, inv.Spec.Name, err)
	}
	return emit(flags, result)
}
