package hts

import (
	"strconv"
	"strings"
)

func cmdDiscover(flags GlobalFlags) (Result, error) {
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	cfg, idx, existing := seedKnowledge(root, nil)
	linked := "Linked: none yet. Fill knowledge/ as you go."
	if len(existing) > 0 {
		linked = "Linked: " + strings.Join(existing, ", ")
	}

	var warehouseLine string
	var warnings []string
	if moduleEnabled(loadManifest(root), "data") {
		p, n, err := discoverWarehouse(root)
		if err != nil {
			warnings = append(warnings, err.Error())
			if e, ok := err.(*HtsError); ok && e.Hint != "" {
				warnings = append(warnings, e.Hint)
			}
			warehouseLine = "Warehouse scan skipped."
		} else if p != "" {
			warehouseLine = "Warehouse catalog: " + p + " (" + strconv.Itoa(n) + " tables)"
		}
	}

	headline := "Found existing docs and linked them from knowledge/."
	if len(existing) == 0 {
		headline = "No existing docs found. knowledge/ is ready to fill."
	}
	parts := []string{
		headline,
		"",
		"Config: " + cfg,
		"Index:  " + idx,
		linked,
	}
	if warehouseLine != "" {
		parts = append(parts, warehouseLine)
	}
	parts = append(parts, "", "Re-run after more docs show up, or when the warehouse schema changes.")
	res := Result{
		OK: true, Command: "discover", Quietable: true, Message: strings.Join(parts, "\n"),
		Data: map[string]any{
			"root": root, "configPath": cfg, "indexPath": idx, "existing": existing,
			"headless": flags.Headless, "profile": nilIfEmpty(flags.Profile),
		},
		Next:     []string{"hts prime", "hts doctor"},
		Warnings: warnings,
	}
	return res, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
