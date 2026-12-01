package hts

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func gitignoresSecrets(root string) bool {
	gi := readTextIfExists(filepath.Join(root, ".gitignore"))
	return strings.Contains(gi, ".hts/secrets.env") || strings.Contains(gi, ".hts/")
}

func cmdDoctor(flags GlobalFlags) (Result, error) {
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	manifest := loadManifest(root)
	preference := loadPreference(root)
	var checks []Check

	gitRoot := findGitRoot(flags.Cwd)
	if gitRoot != "" {
		checks = append(checks, makeCheck("git", "ok", "git root "+root, ""))
	} else {
		checks = append(checks, makeCheck("git", "fail", "not a git repo: "+flags.Cwd, "run `hts init` here, or `hts -C <repo> doctor`"))
	}
	if manifest != nil {
		checks = append(checks, makeCheck("manifest", "ok", manifestName+" present", ""))
	} else {
		checks = append(checks, makeCheck("manifest", "fail", manifestName+" missing", "run `hts init`"))
	}
	if preference != nil {
		checks = append(checks, makeCheck("preference", "ok",
			"ownership="+preference.Ownership+" harnesses="+strings.Join(preference.Harnesses, ",")+" runner="+preference.Runner+" forge="+preference.Forge, ""))
	} else {
		checks = append(checks, makeCheck("preference", "fail", tenantConfigPath(root)+" missing", "run `hts init`"))
	}

	enabled := enabledModuleNames(manifest)
	if sdlcEnabled(manifest) {
		checks = append(checks, checkSdlc(root)...)
	}
	if moduleEnabled(manifest, "knowledge") {
		checks = append(checks, checkKb(root)...)
	}
	if len(enabled) > 0 {
		checks = append(checks, makeCheck("modules", "ok", "enabled: "+strings.Join(enabled, ", "), ""))
	} else {
		checks = append(checks, makeCheck("modules", "warn", "no modules enabled yet", "run `hts enable knowledge data lifecycle`"))
	}

	dataEnabled := manifest != nil && manifest.Modules["data"] != nil && manifest.Modules["data"].Enabled
	secretChecks := checkSecrets(root)
	for _, s := range secretChecks {
		if !s.Required && !s.Present {
			continue
		}
		if s.Present {
			checks = append(checks, makeCheck("secret:"+s.ID, "ok", s.Detail, ""))
		} else {
			checks = append(checks, makeCheck("secret:"+s.ID, "fail", s.Detail, "add it to "+s.Source))
		}
	}

	if dataEnabled {
		data := loadDataConfig(root)
		if data == nil {
			checks = append(checks, makeCheck("data", "fail", dataConfigPath(root)+" missing", "run `hts enable data`"))
		} else {
			enrich := data.SchemaEnrich
			if enrich == "" {
				enrich = "HT_ENRICHED"
			}
			checks = append(checks, makeCheck("data", "ok", "engine="+data.Engine+" enrich="+enrich+" (your warehouse)", ""))
			pointed := data.Account != "" || data.Host != "" || data.Database != ""
			if pointed {
				checks = append(checks, makeCheck("data:pointers", "ok", "connection pointers set", ""))
			} else {
				checks = append(checks, makeCheck("data:pointers", "warn", "connection pointers empty", "fill account/host/database in .hts/data.yaml"))
			}
			keys := dataSecretEnvKeys(data.Engine)
			if data.Engine == "duckdb" {
				if duckdbOnPath() {
					checks = append(checks, makeCheck("data:cli", "ok", "duckdb CLI on PATH", ""))
				} else {
					checks = append(checks, makeCheck("data:cli", "warn", "duckdb CLI not on PATH", "brew install duckdb"))
				}
				db := duckdbFilePath(root, *data)
				if pathExists(db) {
					checks = append(checks, makeCheck("data:local", "ok", "duckdb file "+db, ""))
				} else if seedSQLPath(root) != "" {
					checks = append(checks, makeCheck("data:local", "warn", "duckdb file not created yet", "run `hts discover` to seed from warehouse/seed.sql"))
				} else {
					checks = append(checks, makeCheck("data:local", "warn", "no duckdb file or warehouse/seed.sql", "set database: in .hts/data.yaml and add warehouse/seed.sql"))
				}
			} else if len(keys) == 0 {
				checks = append(checks, makeCheck("secret:data", "ok", "no credentials needed for "+data.Engine, ""))
			} else if envOrFileHas(root, keys) {
				checks = append(checks, makeCheck("secret:data", "ok", data.Engine+" credentials present (values not shown)", ""))
			} else {
				checks = append(checks, makeCheck("secret:data", "warn", "no "+data.Engine+" credentials yet", "set one of "+strings.Join(keys, ", ")+" in .hts/secrets.env or env"))
			}
		}
	}

	secretsFile := secretsPath(root)
	if pathExists(secretsFile) {
		if gitignoresSecrets(root) {
			checks = append(checks, makeCheck("secrets:gitignore", "ok", ".hts/secrets.env is gitignored", ""))
		} else {
			checks = append(checks, makeCheck("secrets:gitignore", "fail", ".hts/secrets.env is NOT gitignored — secrets could be committed", "add `.hts/secrets.env` to .gitignore"))
		}
	}

	if preference != nil && preference.Forge != "" {
		checks = append(checks, checkForge(root, preference.Forge)...)
	}

	var failed, warned int
	for _, c := range checks {
		switch c.Level {
		case "fail":
			failed++
		case "warn":
			warned++
		}
	}
	ok := failed == 0
	width := 0
	for _, c := range checks {
		if len(c.ID) > width {
			width = len(c.ID)
		}
	}
	icon := map[string]string{"ok": out.Green("✓"), "warn": out.Yellow("!"), "fail": out.Red("✗")}
	var lines []string
	for _, c := range checks {
		detail := c.Detail
		if c.Level == "fail" {
			detail = out.Red(detail)
		} else if c.Level == "warn" {
			detail = out.Yellow(detail)
		}
		row := icon[c.Level] + " " + out.Bold(padEnd(c.ID, width)) + "  " + detail
		lines = append(lines, row)
		if c.Hint != "" {
			lines = append(lines, "  "+strings.Repeat(" ", width)+"  "+out.Dim("→ "+c.Hint))
		}
	}
	var parts []string
	if failed > 0 {
		parts = append(parts, out.Red(strconv.Itoa(failed)+" failed"))
	}
	if warned > 0 {
		w := " warnings"
		if warned == 1 {
			w = " warning"
		}
		parts = append(parts, out.Yellow(strconv.Itoa(warned)+w))
	}
	parts = append(parts, out.Green(strconv.Itoa(len(checks)-failed-warned)+" ok"))
	summary := strings.Join(parts, ", ")
	lines = append(lines, "")
	if ok {
		lines = append(lines, out.Green("✓")+" "+summary)
	} else {
		lines = append(lines, out.Red("✗")+" "+summary)
	}

	secOut := make([]map[string]any, 0, len(secretChecks))
	for _, s := range secretChecks {
		secOut = append(secOut, map[string]any{"id": s.ID, "required": s.Required, "present": s.Present, "source": s.Source})
	}
	res := Result{
		OK: ok, Command: "doctor", Message: strings.Join(lines, "\n"),
		Data: map[string]any{
			"root": root, "checks": checks, "enabledModules": enabled,
			"preference": preference, "secrets": secOut,
		},
	}
	if ok {
		res.Next = []string{"hts prime"}
	}
	_ = os.Stdout
	return res, nil
}

func padEnd(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}
