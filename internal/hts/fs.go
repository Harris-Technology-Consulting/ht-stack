package hts

import (
	"fmt"
	"os"
	"path/filepath"

	factory "github.com/Harris-Technology-Consulting/ht-stack"
)

// writeFailures collects file-system errors from the write helpers below. They have many callers
// that only need "best effort" ergonomics, so failures are recorded here and Main turns them into
// an error after the command returns. This keeps a failed write from ending in a green checkmark.
var writeFailures []error

func recordWriteFailure(err error) {
	if err != nil {
		writeFailures = append(writeFailures, err)
	}
}

// takeWriteFailures returns the recorded failures as one error (or nil) and clears them.
func takeWriteFailures() error {
	if len(writeFailures) == 0 {
		return nil
	}
	first, n := writeFailures[0], len(writeFailures)
	writeFailures = nil
	msg := "could not write files: " + first.Error()
	if n > 1 {
		msg += fmt.Sprintf(" (and %d more)", n-1)
	}
	return htsErr(msg, "check that you own the directory and it is writable (permissions, read-only disk, full disk)", 1)
}

func ensureDir(path string) {
	recordWriteFailure(os.MkdirAll(path, 0o755))
}

func writeFileIfAbsent(path, contents string) string {
	if pathExists(path) {
		return "exists"
	}
	ensureDir(filepath.Dir(path))
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		recordWriteFailure(err)
		return "failed"
	}
	return "created"
}

func writeText(path, contents string) {
	ensureDir(filepath.Dir(path))
	recordWriteFailure(os.WriteFile(path, []byte(contents), 0o644))
}

// writeSecret writes a file that holds credentials: readable and writable by the owner only,
// including when the file already existed with looser permissions.
func writeSecret(path, contents string) {
	ensureDir(filepath.Dir(path))
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		recordWriteFailure(err)
		return
	}
	recordWriteFailure(os.Chmod(path, 0o600))
}

func readText(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func readTextIfExists(path string) string {
	if !pathExists(path) {
		return ""
	}
	return readText(path)
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readFactory(name string) string {
	b, err := factory.Content.ReadFile(name)
	if err != nil {
		return ""
	}
	return string(b)
}
