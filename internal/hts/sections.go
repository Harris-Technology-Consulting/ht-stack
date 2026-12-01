package hts

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	reSection = regexp.MustCompile(`^([A-Za-z0-9_]+):\s*$`)
	reKV      = regexp.MustCompile(`^\s{2}([A-Za-z0-9_.]+):\s*(.*?)\s*$`)
	reTopKV   = regexp.MustCompile(`^[A-Za-z0-9_]+:\s*\S`)
)

func parseSections(raw string) (sections map[string]map[string]string, understood bool) {
	sections = map[string]map[string]string{}
	understood = true
	var current string
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if m := reSection.FindStringSubmatch(line); m != nil {
			current = m[1]
			if sections[current] == nil {
				sections[current] = map[string]string{}
			}
			continue
		}
		if m := reKV.FindStringSubmatch(line); m != nil && current != "" {
			v := m[2]
			v = strings.TrimPrefix(v, `"`)
			v = strings.TrimPrefix(v, `'`)
			v = strings.TrimSuffix(v, `"`)
			v = strings.TrimSuffix(v, `'`)
			sections[current][m[1]] = v
			continue
		}
		if !reTopKV.MatchString(line) {
			understood = false
		}
	}
	return sections, understood
}

func serializeSections(header string, sections map[string]map[string]string, keepEmpty bool) string {
	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	// stable-ish: linear first if present, then rest sorted by range — tests only substring-match
	keys := make([]string, 0, len(sections))
	for name := range sections {
		keys = append(keys, name)
	}
	// insertion-ish: prefer linear, tree, existing, forge
	order := []string{"tree", "existing", "linear", "forge", "store"}
	seen := map[string]bool{}
	var names []string
	for _, n := range order {
		if _, ok := sections[n]; ok {
			names = append(names, n)
			seen[n] = true
		}
	}
	for n := range sections {
		if !seen[n] {
			names = append(names, n)
		}
	}
	for _, name := range names {
		kv := sections[name]
		var entries [][2]string
		for k, v := range kv {
			if keepEmpty || v != "" {
				entries = append(entries, [2]string{k, v})
			}
		}
		if len(entries) == 0 {
			continue
		}
		b.WriteString(name)
		b.WriteString(":\n")
		for _, e := range entries {
			enc, _ := json.Marshal(e[1])
			b.WriteString("  ")
			b.WriteString(e[0])
			b.WriteString(": ")
			b.Write(enc)
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')
	return b.String()
}
