package hts

import (
	"io"
	"os"
	"regexp"
	"strings"
)

type InitProfile struct {
	Target       string
	Engagement   string
	Preference   TenantPreference
	Modules      []string
	Setup        bool
	RunDiscover  bool
	OriginURL    string // optional git remote to set as origin during init
	LinearFields map[string]string
	LinearLocal  map[string]string
	Kb           *KbConfig
	NotionToken  string
}

func defaultsForEngagement(shape string) (ownership string, modules []string, runDiscover bool) {
	switch shape {
	case "discovery":
		return "client", []string{"lifecycle", "knowledge"}, true
	case "greenfield":
		return "client", []string{"lifecycle", "knowledge", "data"}, false
	default:
		return "client", []string{"lifecycle", "knowledge", "data"}, false
	}
}

func parseProfile(raw string) InitProfile {
	pref := defaultPreference(nil)
	var modules []string
	setup := true
	var engagement string
	runDiscover := false
	var target string

	if m := regexp.MustCompile(`(?:^|\n)target:\s*(.+)`).FindStringSubmatch(raw); m != nil {
		target = strings.Trim(strings.TrimSpace(m[1]), `"'`)
	}
	if m := regexp.MustCompile(`(?:^|\n)engagement:\s*([a-z]+)`).FindStringSubmatch(raw); m != nil && inList(engagementShapes, m[1]) {
		engagement = m[1]
		o, _, d := defaultsForEngagement(engagement)
		pref.Ownership = o
		runDiscover = d
	}
	if m := regexp.MustCompile(`(?:^|\n)ownership:\s*([a-z-]+)`).FindStringSubmatch(raw); m != nil && inList(ownershipBuckets, m[1]) {
		pref.Ownership = m[1]
	}
	if h := parseHarnessList(raw); len(h) > 0 {
		pref.Harnesses = h
	}
	if m := regexp.MustCompile(`(?:^|\n)runner:\s*([a-z]+)`).FindStringSubmatch(raw); m != nil && inList(runners, m[1]) {
		pref.Runner = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)model:\s*"([^"]*)"`).FindStringSubmatch(raw); m != nil {
		pref.Model = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)forge:\s*([a-z]+)`).FindStringSubmatch(raw); m != nil && inList(forges, m[1]) {
		pref.Forge = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)setup:\s*(true|false)`).FindStringSubmatch(raw); m != nil {
		setup = m[1] == "true"
	}
	if m := regexp.MustCompile(`(?:^|\n)discover:\s*(true|false)`).FindStringSubmatch(raw); m != nil {
		runDiscover = m[1] == "true"
	}
	if m := regexp.MustCompile(`(?:^|\n)modules:\s*\n((?:\s*-\s*.+\n?)*)`).FindStringSubmatch(raw); m != nil {
		for _, line := range strings.Split(m[1], "\n") {
			mm := regexp.MustCompile(`^\s*-\s*([a-z]+)`).FindStringSubmatch(line)
			if mm != nil && isKnownModule(mm[1]) {
				modules = append(modules, mm[1])
			}
		}
	} else if engagement != "" {
		_, mods, _ := defaultsForEngagement(engagement)
		modules = append(modules, mods...)
	}

	sections, _ := parseSections(raw)
	linear := map[string]string{}
	if sections["linear"] != nil {
		for _, f := range linearFields {
			if sections["linear"][f.Key] != "" {
				linear[f.Key] = sections["linear"][f.Key]
			}
		}
	}

	return InitProfile{
		Target: target, Engagement: engagement, Preference: pref,
		Modules: normalizeModules(modules), Setup: setup, RunDiscover: runDiscover,
		LinearFields: linear, Kb: parseKb(raw),
	}
}

// loadProfileFile reads an init profile from a file, or from stdin when path is "-".
func loadProfileFile(path string) (InitProfile, error) {
	if path == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return InitProfile{}, htsErr("could not read the profile from stdin: "+err.Error(), "pipe the profile in, or pass --profile <file>", 1)
		}
		if strings.TrimSpace(string(b)) == "" {
			return InitProfile{}, htsErr("the profile on stdin is empty", "pipe a profile in, e.g. `cat profile.yaml | hts init --no-input --profile -`", 2)
		}
		return parseProfile(string(b)), nil
	}
	if !pathExists(path) {
		return InitProfile{}, htsErr("profile not found: "+path, "check the --profile path, or copy templates/hts/profile.yaml as a starting point", 2)
	}
	return parseProfile(readTextIfExists(path)), nil
}
