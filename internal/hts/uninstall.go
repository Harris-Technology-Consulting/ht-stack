package hts

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// uninstallStep is one change `hts uninstall` makes. Describe is shown in the plan before anything
// is removed. A nil Apply marks a step hts can't do itself; it is listed so the user can act on it.
type uninstallStep struct {
	Describe string
	Apply    func() error
}

// knowledgeBlockPattern matches the pointer `hts setup` adds to AGENTS.md / CLAUDE.md, with the
// newlines around it.
var knowledgeBlockPattern = regexp.MustCompile(`(?s)\n*<!-- ` + knowledgeMark + ` -->.*?<!-- /` + knowledgeMark + ` -->\n?`)

// stripKnowledgeBlock removes the HT Stack pointer from agent instructions. The result ends with a
// single newline, or is empty when nothing else was in the file.
func stripKnowledgeBlock(raw string) string {
	return normalizeText(knowledgeBlockPattern.ReplaceAllString(raw, "\n"))
}

// normalizeText trims trailing blank space and ends the text with one newline (or nothing at all).
func normalizeText(s string) string {
	t := strings.TrimRight(s, " \t\r\n")
	if t == "" {
		return ""
	}
	return t + "\n"
}

// planCheckout lists what hts created in one checkout. Everything here is either a file hts wrote
// with fixed contents, or a file whose hts-owned lines/blocks are removed while the rest is kept.
// Anything the user wrote stays.
func planCheckout(root string, keepSecrets bool) []uninstallStep {
	var steps []uninstallStep
	add := func(desc string, apply func() error) {
		steps = append(steps, uninstallStep{Describe: desc, Apply: apply})
	}
	remove := func(rel string) {
		p := filepath.Join(root, rel)
		if _, err := os.Lstat(p); err == nil {
			add("remove "+rel, func() error { return os.RemoveAll(p) })
		}
	}

	remove(manifestName)

	// .hts/ holds the settings, prompts, and secrets hts generated for this checkout.
	hts := filepath.Join(root, ".hts")
	if keepSecrets {
		entries, _ := os.ReadDir(hts)
		for _, e := range entries {
			if e.Name() != "secrets.env" {
				remove(filepath.Join(".hts", e.Name()))
			}
		}
	} else if pathExists(hts) {
		desc := "remove .hts/"
		if names := secretNames(hts); len(names) > 0 {
			desc += " (deletes these secrets: " + strings.Join(names, ", ") + ")"
		}
		add(desc, func() error { return os.RemoveAll(hts) })
	}

	// Skills and rules that `hts setup` wrote for each harness.
	remove(filepath.Join(".agents", "skills", "hts"))
	remove(filepath.Join(".claude", "skills", "hts"))
	remove(filepath.Join(".cursor", "rules", "hts.mdc"))

	// The knowledge pointer in agent instructions. Delete the file if the pointer was all it held.
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		p := filepath.Join(root, name)
		raw := readText(p)
		if !strings.Contains(raw, knowledgeMark) {
			continue
		}
		left := stripKnowledgeBlock(raw)
		if t := strings.TrimSpace(left); t == "" || t == "# Agent instructions" {
			add("remove "+name+" (it only held the HT Stack pointer)", func() error { return os.Remove(p) })
		} else {
			add("edit "+name+": remove the HT Stack pointer", func() error {
				return os.WriteFile(p, []byte(left), 0o644)
			})
		}
	}

	// .gitignore lines hts added for secrets.
	gi := filepath.Join(root, ".gitignore")
	if raw := readText(gi); raw != "" {
		owned := map[string]bool{"# HT Stack / local secrets": true}
		for _, l := range strings.Split(gitignoreSecretsSnippet(), "\n") {
			if l != "" {
				owned[l] = true
			}
		}
		var keep []string
		changed := false
		for _, l := range strings.Split(raw, "\n") {
			if owned[strings.TrimSpace(l)] {
				changed = true
				continue
			}
			keep = append(keep, l)
		}
		if changed {
			left := normalizeText(strings.Join(keep, "\n"))
			if left == "" {
				add("remove .gitignore (only HT Stack entries were in it)", func() error { return os.Remove(gi) })
			} else {
				add("edit .gitignore: remove HT Stack secret entries", func() error {
					return os.WriteFile(gi, []byte(left), 0o644)
				})
			}
		}
	}

	// Knowledge base. warehouse.md is generated; index.md is removed only if it is still what hts wrote.
	tree := knowledgeTree
	var repos []string
	if kb := loadKb(root); kb != nil {
		if kb.Tree != "" {
			tree = kb.Tree
		}
		repos = kb.Existing.Repo
	}
	treeDir := filepath.Join(root, tree)
	if pathExists(filepath.Join(treeDir, warehouseSliver)) {
		sliver := filepath.Join(treeDir, warehouseSliver)
		add("remove "+tree+"/"+warehouseSliver+" (generated from the warehouse catalog)", func() error {
			return os.Remove(sliver)
		})
	}
	index := knowledgeIndexPath(root, tree)
	if raw := readText(index); raw != "" {
		left := normalizeText(strings.Replace(raw, warehouseIndexBlock(), "", 1))
		switch {
		case left == normalizeText(indexBody(repos)):
			add("remove "+tree+"/index.md (unchanged since hts wrote it)", func() error { return os.Remove(index) })
		case left != normalizeText(raw):
			add("edit "+tree+"/index.md: remove the warehouse link", func() error {
				return os.WriteFile(index, []byte(left), 0o644)
			})
		}
	}

	// docs/data-enrichment.md, if it is still the copy hts wrote.
	enrich := filepath.Join(root, "docs", "data-enrichment.md")
	if readText(enrich) == dataEnrichmentBody() {
		add("remove docs/data-enrichment.md (unchanged since hts wrote it)", func() error { return os.Remove(enrich) })
	}

	// Beads state hts owns: the local config (which can hold the Linear key) and the halt state.
	// The backlog and bd's own files stay.
	if pathExists(filepath.Join(root, ".beads", "config.local.yaml")) {
		p := filepath.Join(root, ".beads", "config.local.yaml")
		add("remove .beads/config.local.yaml (holds your Linear API key, if you set one)", func() error {
			return os.Remove(p)
		})
	}
	if pathExists(replicaStateDir(root)) {
		p := replicaStateDir(root)
		add("remove .beads/hts-replica/ (hts sync state)", func() error { return os.RemoveAll(p) })
	}

	// Beads' own agent guidance, via bd so bd removes exactly what it installed.
	seen := map[string]bool{}
	if pref := loadPreference(root); pref != nil {
		for _, h := range pref.Harnesses {
			r := recipe[h]
			if r == "" || seen[r] {
				continue
			}
			seen[r] = true
			add("run `bd setup "+r+" --remove` (skipped if bd is not installed)", func() error {
				if !hasBd() {
					return nil
				}
				res := runBd([]string{"setup", r, "--remove"}, root)
				if !res.ok {
					detail := res.stderr
					if detail == "" {
						detail = "bd exited with an error"
					}
					return fmt.Errorf("bd setup %s --remove failed: %s", r, detail)
				}
				return nil
			})
		}
	}

	// Folders hts created may now be empty. Remove only the ones that are empty.
	var dirs []string
	for _, rel := range []string{
		filepath.Join(".agents", "skills"), ".agents",
		filepath.Join(".claude", "skills"), ".claude",
		filepath.Join(".cursor", "rules"), ".cursor",
		"docs", tree,
	} {
		dirs = append(dirs, filepath.Join(root, rel))
	}
	add("tidy up folders hts left empty", func() error {
		for _, d := range dirs {
			_ = os.Remove(d) // fails harmlessly when the folder still has files
		}
		return nil
	})

	return steps
}

// secretNames lists the names (never the values) of secrets in .hts/secrets.env.
func secretNames(htsDir string) []string {
	var names []string
	for name := range parseEnvKeys(readText(filepath.Join(htsDir, "secrets.env"))) {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// planMachine lists what hts installed outside any checkout. The binary goes last so the earlier
// steps can still run.
func planMachine() []uninstallStep {
	var steps []uninstallStep
	add := func(desc string, apply func() error) {
		steps = append(steps, uninstallStep{Describe: desc, Apply: apply})
	}

	if base, err := os.UserCacheDir(); err == nil {
		dir := filepath.Join(base, "hts")
		if pathExists(dir) {
			add("remove "+dir+" (crash logs)", func() error { return os.RemoveAll(dir) })
		}
	}

	home := os.Getenv("HTS_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".hts")
		}
	}
	if home != "" && pathExists(filepath.Join(home, "src")) {
		src := filepath.Join(home, "src")
		add("remove "+src+" (source the installer kept for source builds)", func() error {
			if err := os.RemoveAll(src); err != nil {
				return err
			}
			_ = os.Remove(home) // only if now empty
			return nil
		})
	}

	exe, err := os.Executable()
	if err != nil {
		return steps
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if strings.Contains(exe, string(filepath.Separator)+"node_modules"+string(filepath.Separator)) {
		steps = append(steps, uninstallStep{
			Describe: "npm installed this binary: run `npm uninstall -g @harris-technology-consulting/ht-stack`",
		})
		return steps
	}
	add("remove "+exe+" (this hts binary)", func() error { return os.Remove(exe) })
	return steps
}

// uninstallPlanText is the list shown before anything is removed, and in the dry run.
func uninstallPlanText(steps []uninstallStep, inCheckout bool) string {
	var b strings.Builder
	b.WriteString("This will:\n")
	for _, s := range steps {
		b.WriteString("  - " + s.Describe + "\n")
	}
	if inCheckout {
		b.WriteString("\nKept (yours, or not created by hts):\n")
		b.WriteString("  - .beads/ backlog and bd's own files\n")
		b.WriteString("  - .git and the origin remote\n")
		b.WriteString("  - knowledge/ and docs/ files you wrote, and warehouse/ data\n")
		b.WriteString("  - any agent instructions, .gitignore lines, and rules you wrote\n")
	}
	return b.String()
}

// cmdUninstall removes what hts created: the files in this checkout, and with --self, hts itself.
func cmdUninstall(flags GlobalFlags, opts map[string]bool) (Result, error) {
	self := opts["self"]
	keepSecrets := opts["keep-secrets"]

	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	inCheckout := loadManifest(root) != nil || pathExists(filepath.Join(root, ".hts"))
	if !inCheckout && !self {
		return Result{}, htsErr("no HT Stack checkout here, so there is nothing to remove",
			"run this in a checkout, or use `hts uninstall --self` to remove hts from this machine", 1)
	}

	var steps []uninstallStep
	if inCheckout {
		if _, halted := readHaltMarker(root); halted {
			return Result{}, htsErr("this checkout is halted, so nothing was removed",
				"settle the conflicts first (see `hts halt`), then run uninstall again", 1)
		}
		steps = append(steps, planCheckout(root, keepSecrets)...)
	}
	if self {
		steps = append(steps, planMachine()...)
	}
	if len(steps) == 0 {
		return Result{OK: true, Command: "uninstall", Message: "Nothing to remove: no HT Stack files here."}, nil
	}

	plan := uninstallPlanText(steps, inCheckout)
	if opts["dry-run"] {
		return Result{OK: true, Command: "uninstall", Message: "Dry run. Nothing was removed.\n\n" + plan}, nil
	}

	if !opts["yes"] {
		if !canPrompt(flags) {
			return Result{}, usageError("uninstall needs confirmation",
				"pass --yes to remove without the prompt, or --dry-run to preview the changes")
		}
		fmt.Print(plan + "\n")
		ok, err := askYesNo("Remove all of this?", false)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			return Result{OK: true, Command: "uninstall", Message: "Nothing removed."}, nil
		}
	}

	done := 0
	var failed []string
	for _, s := range steps {
		if s.Apply == nil {
			continue
		}
		if err := s.Apply(); err != nil {
			failed = append(failed, s.Describe+": "+err.Error())
			continue
		}
		done++
	}
	if len(failed) > 0 {
		return Result{}, htsErr(fmt.Sprintf("%d of %d steps failed; the rest completed", len(failed), len(steps)),
			strings.Join(failed, "; "), 1)
	}

	var next []string
	if inCheckout {
		next = append(next, "git status  # review the deletions, then commit or discard them")
	}
	msg := out.Green("✓") + fmt.Sprintf(" Removed %d item(s).", done)
	if self {
		msg += " hts is removed from this machine; reinstall with scripts/install.sh."
	}
	return Result{OK: true, Command: "uninstall", Message: msg, Next: next}, nil
}
