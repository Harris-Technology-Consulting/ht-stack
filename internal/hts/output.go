package hts

import (
	"encoding/json"
	"fmt"
	"os"
)

func warn(message string) {
	fmt.Fprintf(os.Stderr, "%s %s\n", errc.Yellow(errc.Bold("warning:")), message)
}

func printError(message, hint string) {
	fmt.Fprintf(os.Stderr, "%s %s\n", errc.Red(errc.Bold("error:")), message)
	if hint != "" {
		fmt.Fprintf(os.Stderr, "  %s %s\n", errc.Dim("hint:"), hint)
	}
}

func emitJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func emit(flags GlobalFlags, result Result) int {
	code := 0
	if !result.OK {
		code = 1
	}
	if flags.JSON {
		emitJSON(result)
		return code
	}
	for _, w := range result.Warnings {
		warn(w)
	}
	fmt.Println(result.Message)
	if len(result.Next) > 0 {
		fmt.Println()
		fmt.Println(out.Bold("Next:"))
		for _, step := range result.Next {
			fmt.Println("  " + out.Cyan(step))
		}
	}
	return code
}

func fail(flags GlobalFlags, command string, err error) int {
	msg, hint, code := errHint(err)
	if flags.JSON {
		payload := map[string]any{"ok": false, "command": command, "message": msg}
		if hint != "" {
			payload["hint"] = hint
		}
		emitJSON(payload)
		return code
	}
	printError(msg, hint)
	return code
}
