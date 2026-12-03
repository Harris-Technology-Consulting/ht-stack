package hts

import "strings"

func parseModules(args []string) ([]string, error) {
	var mods []string
	for _, a := range args {
		if !isKnownModule(a) {
			hint := "known modules: knowledge, data, lifecycle"
			if guess := closest(a, []string{"knowledge", "data", "lifecycle"}); guess != "" {
				hint = "did you mean `" + guess + "`? " + hint
			}
			return nil, usageError("unknown module '"+a+"'", hint)
		}
		mods = append(mods, a)
	}
	if len(mods) == 0 {
		return nil, usageError("no modules given", "e.g. hts enable knowledge data lifecycle")
	}
	return mods, nil
}

func enableLifecycle(root string, warnings *[]string, interactive bool) ([]string, error) {
	pref := loadPreference(root)
	harnessList := []string{"cursor"}
	if pref != nil {
		harnessList = pref.Harnesses
	}
	actions, err := initBeads(root, harnessList, interactive)
	if err != nil {
		return nil, err
	}
	lin, err := applyLinearConfig(root)
	if err != nil {
		return nil, err
	}
	actions = append(actions, lin...)
	if loadLinearFields(root)["team_id"] == "" {
		*warnings = append(*warnings, "lifecycle: Linear team ID not set yet — https://linear.app/signup, then `hts config set linear.team_id <uuid>`")
	}
	return actions, nil
}

func enableKnowledge(root string) []string {
	cfg, idx, existing := seedKnowledge(root, nil)
	actions := []string{"knowledge: " + cfg, "knowledge: " + idx}
	if len(existing) > 0 {
		actions = append(actions, "knowledge: linked Existing docs in "+strings.Join(existing, ", "))
	} else {
		actions = append(actions, "knowledge: no Existing docs detected (fill knowledge/ as you go)")
	}
	return actions
}

func cmdEnable(flags GlobalFlags, args []string) (Result, error) {
	requested, err := parseModules(args)
	if err != nil {
		return Result{}, err
	}
	modules := normalizeModules(requested)
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	manifest := loadManifest(root)
	if manifest == nil {
		manifest = emptyManifest()
	}
	var actions, planned, warnings []string
	for _, m := range requested {
		if _, ok := legacyModules[m]; ok {
			warnings = append(warnings, m+": now part of `"+legacyModules[m]+"` — enabling that instead")
		}
		if removedModules[m] {
			if m == "agents" {
				warnings = append(warnings, "agents is not a layer — run `hts setup cursor|claude|codex|t3`")
			} else {
				warnings = append(warnings, m+" is not an HT Stack layer")
			}
		}
	}
	for _, mod := range modules {
		switch mod {
		case "lifecycle":
			a, err := enableLifecycle(root, &warnings, canPrompt(flags))
			if err != nil {
				return Result{}, err
			}
			actions = append(actions, a...)
		case "knowledge":
			actions = append(actions, enableKnowledge(root)...)
		case "data":
			created, cfg := ensureDataScaffold(root)
			for _, p := range created {
				actions = append(actions, "data: "+p)
			}
			if len(created) == 0 {
				actions = append(actions, "data: .hts/data.yaml already present")
			}
			actions = append(actions, "data: engine="+cfg.Engine+" enrich_schema="+cfg.SchemaEnrich+" (enrich-in-place)")
		}
		manifest = enableModules(manifest, []string{mod}, "")
	}
	path := saveManifest(root, manifest)
	label := out.Dim("(none)")
	if len(modules) > 0 {
		bold := make([]string, len(modules))
		for i, m := range modules {
			bold[i] = out.Bold(m)
		}
		label = strings.Join(bold, ", ")
	}
	lines := []string{out.Green("✓") + " Enabled " + label}
	for _, a := range actions {
		lines = append(lines, "  "+out.Dim("·")+" "+a)
	}
	return Result{
		OK: true, Command: "enable", Quietable: true, Message: strings.Join(lines, "\n"), Warnings: warnings,
		Data: map[string]any{
			"root": root, "modules": modules, "actions": actions,
			"planned": planned, "warnings": warnings, "manifest": path,
		},
		Next: []string{"hts doctor", "hts prime"},
	}, nil
}
