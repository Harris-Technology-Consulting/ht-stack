package hts

import (
	"os"
	"path/filepath"

	factory "github.com/Harris-Technology-Consulting/ht-stack"
)

func ensureDir(path string) {
	_ = os.MkdirAll(path, 0o755)
}

func writeFileIfAbsent(path, contents string) string {
	if pathExists(path) {
		return "exists"
	}
	ensureDir(filepath.Dir(path))
	_ = os.WriteFile(path, []byte(contents), 0o644)
	return "created"
}

func writeText(path, contents string) {
	ensureDir(filepath.Dir(path))
	_ = os.WriteFile(path, []byte(contents), 0o644)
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
