package hts

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// copyToClipboard writes text to the system clipboard using the platform's tool.
func copyToClipboard(text string) error {
	var candidates [][]string
	switch runtime.GOOS {
	case "darwin":
		candidates = [][]string{{"pbcopy"}}
	case "linux":
		candidates = [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
		}
	default:
		return htsErr("clipboard is not supported on "+runtime.GOOS, "run `hts prime --print` and copy the output yourself", 1)
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s failed: %v: %s", c[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return htsErr("no clipboard tool found", "install pbcopy (macOS), or wl-copy, xclip, or xsel (Linux), or run `hts prime --print`", 1)
}
