package hts

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

func printWelcome() {
	banner := []string{
		`  _   _ _____   ____  _____   _    ____ _  __`,
		` | | | |_   _| / ___||_   _| / \  / ___| |/ /`,
		` | |_| | | |   \___ \  | |  / _ \| |   | ' / `,
		` |  _  | | |    ___) | | | / ___ \ |___| . \ `,
		` |_| |_| |_|   |____/  |_|/_/   \_\____|_|\_\`,
	}
	fmt.Println()
	for _, line := range banner {
		fmt.Println(out.Cyan(line))
	}
	fmt.Println()
	fmt.Println(out.Bold("Welcome to HT Stack!"))
	fmt.Println("Let's get you set up by answering a few simple questions.")
	fmt.Println()
}

func collectInteractive(flags GlobalFlags) (InitProfile, error) {
	printWelcome()

	target, err := askText("Where does your main repository live?", flags.Cwd)
	if err != nil {
		return InitProfile{}, err
	}
	engagement, err := askChoice("What best describes your project?", []Choice{
		{Value: "existing", Label: "Established project with existing processes and data"},
		{Value: "discovery", Label: "Early project with some processes in place"},
		{Value: "greenfield", Label: "New project"},
	}, "existing")
	if err != nil {
		return InitProfile{}, err
	}
	modules := []string{"knowledge", "lifecycle"}
	if engagement != "discovery" {
		ok, err := askYesNo("Enable Data? Points at your warehouse and adds an enrich-in-place schema.", true)
		if err != nil {
			return InitProfile{}, err
		}
		if ok {
			modules = append(modules, "data")
		}
	}
	runner, err := askChoice("Where do agents run?", []Choice{
		{Value: "local", Hint: "on this machine"},
		{Value: "cloud", Hint: "your cloud agent driver"},
	}, "local")
	if err != nil {
		return InitProfile{}, err
	}
	detected := detectForgeRemote(absPath(target))
	if detected != nil && detected.Forge != "" && detected.Forge != "unknown" {
		fmt.Println(out.Dim("  Detected origin → " + detected.Forge + ":" + detected.Owner + "/" + detected.Name))
	}
	defForge := "github"
	if detected != nil && isForgeName(detected.Forge) {
		defForge = detected.Forge
	}
	forge, err := askChoice("Where is git hosted?", []Choice{
		{Value: "github", Hint: "gh CLI or GITHUB_TOKEN"},
		{Value: "gitlab", Hint: "glab CLI or GITLAB_TOKEN"},
		{Value: "bitbucket", Hint: "BITBUCKET_TOKEN / app password"},
	}, defForge)
	if err != nil {
		return InitProfile{}, err
	}

	linearFields := map[string]string{}
	linearLocal := map[string]string{}
	if contains(modules, "lifecycle") {
		lf, ll, err := askLinear(absPath(target))
		if err != nil {
			return InitProfile{}, err
		}
		linearFields, linearLocal = lf, ll
	}
	var kb *KbConfig
	if contains(modules, "knowledge") {
		k, err := askKb(absPath(target))
		if err != nil {
			return InitProfile{}, err
		}
		kb = k
	}
	harnessList, err := askMulti("Which editors should get a Knowledge pointer? (skip if none)", []Choice{
		{Value: "cursor", Hint: "AGENTS.md + Cursor rules"},
		{Value: "claude", Hint: "CLAUDE.md"},
		{Value: "codex", Hint: "AGENTS.md"},
		{Value: "t3", Hint: "same files as Cursor"},
	}, nil, 0)
	if err != nil {
		return InitProfile{}, err
	}
	return InitProfile{
		Target: target, Engagement: engagement,
		Preference: TenantPreference{Ownership: "client", Harnesses: harnessList, Runner: runner, Forge: forge, Model: ""},
		Modules:    modules, Setup: len(harnessList) > 0, RunDiscover: true,
		LinearFields: linearFields, LinearLocal: linearLocal, Kb: kb,
	}, nil
}

func askKb(root string) (*KbConfig, error) {
	fmt.Println(out.Dim("  Knowledge lives in knowledge/. We link your existing docs; we don't copy them."))
	kb := loadKb(root)
	if kb == nil {
		kb = defaultKb(root)
	}
	seen := map[string]bool{}
	var detected []string
	for _, d := range append(kb.Existing.Repo, detectRepoSources(root)...) {
		if !seen[d] {
			seen[d] = true
			detected = append(detected, d)
		}
	}
	if len(detected) > 0 {
		choices := make([]Choice, len(detected))
		for i, d := range detected {
			choices[i] = Choice{Value: d}
		}
		picked, err := askMulti("Which existing docs should knowledge/ link to?", choices, detected, 0)
		if err != nil {
			return nil, err
		}
		kb.Existing.Repo = picked
	}
	other, err := askText("Any other docs URL? (Confluence, optional)", kb.Existing.Other)
	if err != nil {
		return nil, err
	}
	kb.Existing.Other = other
	return kb, nil
}

func askLinear(root string) (fields, local map[string]string, err error) {
	fmt.Println(out.Dim("  Lifecycle is beads for agents, Linear for you."))
	fmt.Println(out.Dim("  No Linear account? https://linear.app/signup"))
	fmt.Println(out.Dim("  Then Settings → API → personal key. Create a team if you don't have one."))
	existing := loadLinearFields(root)
	fields = map[string]string{}
	for _, f := range linearFields {
		def := existing[f.Key]
		v, e := askText(f.Label, def)
		if e != nil {
			return nil, nil, e
		}
		fields[f.Key] = v
	}
	local = map[string]string{}
	ok, e := askYesNo("Save your "+linearToken.Label+" now? (gitignored .beads/config.local.yaml)", true)
	if e != nil {
		return nil, nil, e
	}
	if ok {
		sec, e := askSecret(linearToken.Label)
		if e != nil {
			return nil, nil, e
		}
		local[linearToken.Key] = sec
	}
	return fields, local, nil
}

func collectHeadless(flags GlobalFlags) (InitProfile, error) {
	if flags.Profile != "" {
		return loadProfileFile(flags.Profile)
	}
	return InitProfile{
		Target:     flags.Cwd,
		Preference: TenantPreference{Ownership: "client", Harnesses: []string{"cursor"}, Runner: "local", Forge: "github", Model: ""},
		Modules:    nil, Setup: false, RunDiscover: false,
	}, nil
}

func someTrue(m map[string]string) bool {
	for _, v := range m {
		if v != "" {
			return true
		}
	}
	return false
}

func cmdInit(flags GlobalFlags) (Result, error) {
	interactive := canPrompt(flags)
	var plan InitProfile
	var err error
	if interactive {
		existingPref := loadPreference(flags.Cwd)
		if existingPref != nil {
			rerun, e := askYesNo(fmt.Sprintf("Found .hts/config.yaml (%s · %s). Run setup again?", existingPref.Ownership, strings.Join(existingPref.Harnesses, ", ")), false)
			if e != nil {
				return Result{}, e
			}
			if rerun {
				plan, err = collectInteractive(flags)
			} else {
				plan = InitProfile{Target: flags.Cwd, Preference: *existingPref}
			}
		} else {
			plan, err = collectInteractive(flags)
		}
	} else {
		plan, err = collectHeadless(flags)
	}
	if err != nil {
		return Result{}, err
	}

	targetRoot := absPath(firstNonEmpty(plan.Target, flags.Cwd))
	effective := flags
	effective.Cwd = targetRoot

	root, created, err := ensureGitRepo(targetRoot)
	if err != nil {
		return Result{}, err
	}
	existing := loadManifest(root)
	var createdFiles []string
	if existing == nil {
		createdFiles = append(createdFiles, saveManifest(root, emptyManifest()))
	}

	merged := defaultPreference(loadPreference(root))
	merged = defaultPreference(&TenantPreference{
		Ownership: "client",
		Harnesses: firstNonEmptySlice(plan.Preference.Harnesses, merged.Harnesses),
		Runner:    firstNonEmpty(plan.Preference.Runner, merged.Runner),
		Forge:     firstNonEmpty(plan.Preference.Forge, merged.Forge),
		Model:     plan.Preference.Model,
		ForgeNote: firstNonEmpty(plan.Preference.ForgeNote, merged.ForgeNote),
	})
	merged.Ownership = "client"
	forcePref := interactive || flags.Profile != ""
	createdTenant, preference := ensureTenantScaffold(root, &merged, forcePref)
	createdFiles = append(createdFiles, createdTenant...)

	if remote := detectForgeRemote(root); remote != nil && remote.Forge != "unknown" {
		createdFiles = append(createdFiles, saveForgeRemote(root, *remote))
	}

	gitignore := filepath.Join(root, ".gitignore")
	ignoreSnippet := gitignoreSecretsSnippet()
	if !pathExists(gitignore) {
		writeFileIfAbsent(gitignore, ignoreSnippet+"\n")
		createdFiles = append(createdFiles, gitignore)
	} else {
		cur := readTextIfExists(gitignore)
		next := cur
		if !strings.Contains(cur, ".beads/config.local.yaml") {
			if strings.HasSuffix(next, "\n") {
				next = next + "\n" + ignoreSnippet + "\n"
			} else {
				next = next + "\n\n" + ignoreSnippet + "\n"
			}
		} else if strings.Contains(cur, ".hts/") && !strings.Contains(cur, ".hts/secrets.env") {
			var lines []string
			for _, line := range strings.Split(next, "\n") {
				if strings.TrimSpace(line) == ".hts/" {
					lines = append(lines, ".hts/secrets.env")
				} else {
					lines = append(lines, line)
				}
			}
			next = strings.Join(lines, "\n")
			if !strings.Contains(next, ".hts/discovery/intake.md") {
				if strings.HasSuffix(next, "\n") {
					next += ".hts/discovery/intake.md\n"
				} else {
					next += "\n.hts/discovery/intake.md\n"
				}
			}
		} else if !strings.Contains(cur, ".hts/secrets.env") {
			if strings.HasSuffix(next, "\n") {
				next += "\n.hts/secrets.env\n.hts/discovery/intake.md\n"
			} else {
				next += "\n\n.hts/secrets.env\n.hts/discovery/intake.md\n"
			}
		}
		if next != cur {
			writeText(gitignore, next)
			createdFiles = append(createdFiles, gitignore+" (updated)")
		}
	}

	if master := readFactory("prompts/master.md"); master != "" {
		dest := filepath.Join(root, ".hts", "prompts", "master.md")
		if writeFileIfAbsent(dest, master) == "created" {
			createdFiles = append(createdFiles, dest)
		}
	}

	var warnings []string
	plan.Modules = normalizeModules(plan.Modules)
	if contains(plan.Modules, "lifecycle") && someTrue(plan.LinearFields) {
		createdFiles = append(createdFiles, saveLinearFields(root, plan.LinearFields))
	}
	if contains(plan.Modules, "knowledge") && plan.Kb != nil {
		createdFiles = append(createdFiles, saveKb(root, plan.Kb))
	}

	profileOut := filepath.Join(root, ".hts", "profile.yaml")
	var plines []string
	plines = append(plines, "# Generated by hts init — safe to commit if it has no secrets")
	plines = append(plines, "target: "+strconv.Quote(root))
	if plan.Engagement != "" {
		plines = append(plines, "engagement: "+plan.Engagement)
	}
	plines = append(plines,
		"ownership: "+preference.Ownership,
		"harnesses: ["+strings.Join(preference.Harnesses, ", ")+"]",
		"runner: "+preference.Runner,
		"model: "+strconv.Quote(preference.Model),
		"forge: "+preference.Forge,
		"setup: "+boolStr(plan.Setup),
		"discover: "+boolStr(plan.RunDiscover),
		"modules:",
	)
	for _, m := range plan.Modules {
		plines = append(plines, "  - "+m)
	}
	plines = append(plines, "")
	writeText(profileOut, strings.Join(plines, "\n"))
	createdFiles = append(createdFiles, profileOut)

	var followUps []string
	if len(plan.Modules) > 0 {
		en, e := cmdEnable(effective, plan.Modules)
		if e != nil {
			return Result{}, e
		}
		followUps = append(followUps, en.Message)
		warnings = append(warnings, en.Warnings...)
		createdFiles = append(createdFiles, "enable: "+strings.Join(plan.Modules, ","))
	}
	if contains(plan.Modules, "knowledge") && plan.NotionToken != "" {
		saveSecretEnv(root, "NOTION_API_KEY", plan.NotionToken)
	}
	if contains(plan.Modules, "lifecycle") && someTrue(plan.LinearLocal) {
		if _, e := saveBeadsLocal(root, plan.LinearLocal); e != nil {
			return Result{}, e
		}
		followUps = append(followUps, out.Green("✓")+" Saved "+linearToken.Label+" to .beads/config.local.yaml "+out.Dim("(gitignored)"))
	}
	if plan.Setup {
		st, e := cmdSetup(effective, preference.Harnesses)
		if e != nil {
			return Result{}, e
		}
		followUps = append(followUps, st.Message)
	}
	if plan.RunDiscover {
		d, e := cmdDiscover(effective)
		if e != nil {
			return Result{}, e
		}
		first := strings.Split(d.Message, "\n")[0]
		if first == "" {
			first = "discover scaffolded"
		}
		followUps = append(followUps, first)
	}

	hadManifest := existing != nil
	var lines []string
	if hadManifest {
		lines = append(lines, out.Green("✓")+" HT Stack ready in "+out.Bold(root)+" "+out.Dim("("+manifestName+" present)"))
	} else {
		extra := ""
		if created {
			extra = out.Dim(" (git init)")
		}
		lines = append(lines, out.Green("✓")+" Initialized HT Stack in "+out.Bold(root)+extra)
	}
	if plan.Engagement != "" {
		lines = append(lines, "engagement="+plan.Engagement)
	}
	lines = append(lines, "ownership="+preference.Ownership+" harnesses="+strings.Join(preference.Harnesses, ",")+" runner="+preference.Runner)
	lines = append(lines, "You own the data. Enrichment and apps run in your environment.")
	lines = append(lines, followUps...)
	lines = append(lines, "", out.Bold("Secrets checklist")+out.Dim(" (values never committed):"),
		"  - Linear API key → .beads/config.local.yaml  (https://linear.app/signup)",
		"  - Data (Snowflake/Postgres/…) → .hts/secrets.env")

	next := []string{}
	if contains(plan.Modules, "lifecycle") {
		next = append(next, "hts sync --dry-run")
	}
	next = append(next, "Fill .hts/data.yaml if Data is enabled", "Add secrets (see checklist)", "hts doctor", "hts prime")

	var engagement any
	if plan.Engagement != "" {
		engagement = plan.Engagement
	} else {
		engagement = nil
	}
	return Result{
		OK: true, Command: "init", Message: strings.Join(lines, "\n"), Warnings: warnings,
		Data: map[string]any{
			"root": root, "gitCreated": created, "manifestCreated": !hadManifest,
			"createdFiles": createdFiles, "preference": preference, "engagement": engagement,
			"modules": plan.Modules, "setup": plan.Setup, "runDiscover": plan.RunDiscover,
			"interactive": interactive, "headless": flags.Headless, "profile": nilIfEmpty(flags.Profile),
		},
		Next: next,
	}, nil
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
