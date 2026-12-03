package hts

import (
	"path/filepath"
	"strings"
)

const knowledgeMark = "ht-stack:knowledge"

var knowledgeBlock = "<!-- " + knowledgeMark + " -->\n" +
	"Read [`knowledge/index.md`](knowledge/index.md) first. That tree is HT Stack Knowledge: short slivers plus links to existing product docs. Do not copy those docs in.\n" +
	"<!-- /" + knowledgeMark + " -->\n"

func parseHarnesses(args []string) ([]string, error) {
	var names []string
	names = append(names, args...)
	if len(names) == 0 {
		return nil, usageError("missing harness", "usage: hts setup <"+strings.Join(harnesses, "|")+"> [more…]")
	}
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !inList(harnesses, n) {
			hint := "known harnesses: " + strings.Join(harnesses, ", ")
			if guess := closest(n, harnesses); guess != "" {
				hint = "did you mean `" + guess + "`? " + hint
			}
			return nil, usageError("unknown harness '"+n+"'", hint)
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}

func injectKnowledgePointer(file string, written *[]string) {
	cur := readTextIfExists(file)
	if strings.Contains(cur, knowledgeMark) {
		return
	}
	if strings.TrimSpace(cur) == "" {
		writeText(file, "# Agent instructions\n\n"+knowledgeBlock)
	} else {
		writeText(file, strings.TrimRight(cur, "\n")+"\n\n"+knowledgeBlock)
	}
	*written = append(*written, file)
}

func cmdSetup(flags GlobalFlags, args []string) (Result, error) {
	harnessList, err := parseHarnesses(args)
	if err != nil {
		return Result{}, err
	}
	root := findGitRoot(flags.Cwd)
	if root == "" {
		root = flags.Cwd
	}
	skillBody := readFactory("templates/agents/hts/SKILL.md")
	if skillBody == "" {
		return Result{}, htsErr("skill template missing at templates/agents/hts/SKILL.md", "reinstall hts — templates ship with the CLI", 1)
	}
	var written []string
	for _, harness := range harnessList {
		if harness == "cursor" || harness == "t3" {
			dest := filepath.Join(root, ".agents", "skills", "hts", "SKILL.md")
			writeText(dest, skillBody)
			written = append(written, dest)
			ruleDest := filepath.Join(root, ".cursor", "rules", "hts.mdc")
			writeText(ruleDest, strings.Join([]string{
				"---",
				"description: Prefer HT Stack (hts) CLI for AI-process setup in this repo",
				"globs:",
				"alwaysApply: true",
				"---",
				"",
				"# HT Stack",
				"",
				"Use `hts` for init/enable/doctor/prime/setup. Run `hts prime` for factory context.",
				"Do not commit secrets. Prefer `.beads/config.local.yaml` for local Linear keys.",
				"",
			}, "\n"))
			written = append(written, ruleDest)
			injectKnowledgePointer(filepath.Join(root, "AGENTS.md"), &written)
		}
		if harness == "claude" {
			dest := filepath.Join(root, ".claude", "skills", "hts", "SKILL.md")
			writeText(dest, skillBody)
			written = append(written, dest)
			injectKnowledgePointer(filepath.Join(root, "CLAUDE.md"), &written)
		}
		if harness == "codex" {
			injectKnowledgePointer(filepath.Join(root, "AGENTS.md"), &written)
			dest := filepath.Join(root, ".agents", "skills", "hts", "SKILL.md")
			writeText(dest, skillBody)
			written = append(written, dest)
			agents := filepath.Join(root, ".agents", "skills", "hts", "agents", "openai.yaml")
			writeText(agents, "interface:\n  display_name: HT Stack\n  short_description: hts CLI for AI-process setup\n")
			written = append(written, agents)
		}
	}
	uniq := unique(written)
	bold := make([]string, len(harnessList))
	for i, h := range harnessList {
		bold[i] = out.Bold(h)
	}
	plural := " adapter"
	if len(harnessList) > 1 {
		plural = " adapters"
	}
	lines := []string{out.Green("✓") + " Configured " + strings.Join(bold, ", ") + plural}
	for _, w := range uniq {
		lines = append(lines, "  "+out.Dim("·")+" "+w)
	}
	return Result{
		OK: true, Command: "setup", Quietable: true, Message: strings.Join(lines, "\n"),
		Data: map[string]any{"root": root, "harnesses": harnessList, "written": uniq},
		Next: []string{"hts prime", "hts doctor"},
	}, nil
}

func unique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
