package hts

import (
	"fmt"
	"strings"
)

func cmdPrime(flags GlobalFlags) (Result, error) {
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	manifest := loadManifest(root)
	preference := loadPreference(root)
	data := loadDataConfig(root)
	master := readFactory("prompts/master.md")
	if master == "" {
		master = "HT Stack master prompt missing from factory install."
	}
	enabled := enabledModuleNames(manifest)
	detected := detectForgeRemote(root)

	var prefBlock string
	if preference != nil {
		origin := "- origin: (none / unrecognized)"
		if detected != nil && detected.Forge != "unknown" {
			origin = "- origin: " + detected.Forge + ":" + detected.Owner + "/" + detected.Name
		}
		prefBlock = strings.Join([]string{
			"## Preference (tenant-owned — do not silently override)",
			"- ownership: " + preference.Ownership,
			"- harnesses: " + strings.Join(preference.Harnesses, ", "),
			"- runner: " + preference.Runner,
			"- forge: " + preference.Forge,
			origin,
			"- model: leave to the harness (not an hts preference)",
		}, "\n")
	} else {
		prefBlock = "## Preference\n- missing — run `hts init`"
	}

	var dataBlock string
	if contains(enabled, "data") {
		if data != nil {
			db, src, enrich := data.Database, data.SchemaSource, data.SchemaEnrich
			if db == "" {
				db = "(fill .hts/data.yaml)"
			}
			if src == "" {
				src = "(client raw)"
			}
			if enrich == "" {
				enrich = "HT_ENRICHED"
			}
			dataBlock = strings.Join([]string{
				"## Data (client-owned warehouse)",
				"- engine: " + data.Engine,
				"- database: " + db,
				"- schema_source: " + src,
				"- schema_enrich: " + enrich,
				"- `hts discover` scans INFORMATION_SCHEMA into knowledge/warehouse.md (schema only, no rows).",
				"- Do not copy tenant data into an HT Stack-owned warehouse.",
			}, "\n")
		} else {
			dataBlock = "## Data (client-owned — enrich-in-place)\n- data module enabled but .hts/data.yaml missing — run `hts enable data`"
		}
	} else {
		dataBlock = "## Data\n- module not enabled"
	}

	var kbBlock string
	if moduleEnabled(manifest, "knowledge") {
		if kb := loadKb(root); kb != nil {
			lines := []string{
				"## Knowledge",
				"Read knowledge/index.md (agent-facing slivers). Link to Existing docs; do not copy them in.",
				"- tree: " + kb.Tree + "/",
			}
			for _, r := range kb.Existing.Repo {
				lines = append(lines, "- existing: "+r+"/")
			}
			if kb.Existing.Other != "" {
				lines = append(lines, "- existing: "+kb.Existing.Other)
			}
			if len(kb.Existing.Repo) == 0 && kb.Existing.Other == "" {
				lines = append(lines, "- existing: (none linked)")
			}
			kbBlock = strings.Join(lines, "\n")
		} else {
			kbBlock = "## Knowledge\n- module not enabled"
		}
	} else {
		kbBlock = "## Knowledge\n- module not enabled"
	}

	enabledStr := "(none)"
	if len(enabled) > 0 {
		enabledStr = strings.Join(enabled, ", ")
	}
	man := "missing — run hts init"
	if manifest != nil {
		man = manifestName
	}
	headless := "false"
	if flags.Headless {
		headless = "true"
	}
	context := strings.Join([]string{
		"# HT Stack agent context (hts prime)",
		"",
		"Target root: " + root,
		"Manifest: " + man,
		"Enabled modules: " + enabledStr,
		"Headless: " + headless,
		"",
		prefBlock,
		"",
		dataBlock,
		"",
		kbBlock,
		"",
		"## Opinionated (HT Stack)",
		"- Clients own data; we add enrichment/apps in their environment",
		"- Use `hts` and `bd` CLIs; do not invent parallel trackers",
		"- Secrets: Linear → `.beads/config.local.yaml`; data/Notion → `.hts/secrets.env` or cloud env",
		"- Never commit secrets or workspace IDs",
		"- PRs via tenant git forge auth (gh / glab / Bitbucket token)",
		"",
		"## Master prompt",
		strings.TrimSpace(master),
		"",
	}, "\n")

	if flags.JSON {
		return Result{OK: true, Command: "prime", Message: "HT Stack context ready", Data: map[string]any{
			"root": root, "enabledModules": enabled, "preference": preference, "data": data, "context": context,
		}}, nil
	}

	// Copy only for a person at a terminal. Piped or redirected stdout means a script or agent
	// wants the text, so print it instead (`hts prime | pbcopy` works, and stdout stays data).
	if flags.Print || !stdoutIsTTY() {
		fmt.Print(context)
		if !strings.HasSuffix(context, "\n") {
			fmt.Println()
		}
		return Result{OK: true, Command: "prime", Printed: true, Message: "(printed)", Data: map[string]any{
			"root": root, "enabledModules": enabled, "preference": preference, "data": data, "chars": len(context),
		}}, nil
	}

	if err := copyToClipboard(context); err != nil {
		return Result{}, err
	}
	msg := fmt.Sprintf("HT Stack context copied to clipboard (%d chars). Paste it into your agent chat, or run `hts prime --print` to see it here.", len(context))
	return Result{OK: true, Command: "prime", Message: msg, Data: map[string]any{
		"root": root, "enabledModules": enabled, "preference": preference, "data": data, "chars": len(context), "copied": true,
	}}, nil
}
