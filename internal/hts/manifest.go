package hts

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const manifestName = "hts.stack.yaml"

type ModuleState struct {
	Enabled bool   `json:"enabled"`
	Notes   string `json:"notes,omitempty"`
}

type StackManifest struct {
	Version   int                     `json:"version"`
	Product   string                  `json:"product"`
	Modules   map[string]*ModuleState `json:"modules"`
	CreatedAt string                  `json:"createdAt"`
	UpdatedAt string                  `json:"updatedAt"`
}

func manifestPath(root string) string { return filepath.Join(root, manifestName) }

func emptyManifest() *StackManifest {
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	return &StackManifest{Version: 1, Product: "ht-stack", Modules: map[string]*ModuleState{}, CreatedAt: now, UpdatedAt: now}
}

func serializeManifest(m *StackManifest) string {
	var b strings.Builder
	b.WriteString("# HT Stack project footprint — do not vendor the factory repo here\n")
	b.WriteString("version: " + strconv.Itoa(m.Version) + "\n")
	b.WriteString("product: " + m.Product + "\n")
	b.WriteString("createdAt: " + strconv.Quote(m.CreatedAt) + "\n")
	b.WriteString("updatedAt: " + strconv.Quote(m.UpdatedAt) + "\n")
	b.WriteString("modules:\n")
	names := make([]string, 0, len(m.Modules))
	for n := range m.Modules {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		b.WriteString("  {}\n")
	} else {
		for _, name := range names {
			mod := m.Modules[name]
			b.WriteString("  " + name + ":\n")
			if mod.Enabled {
				b.WriteString("    enabled: true\n")
			} else {
				b.WriteString("    enabled: false\n")
			}
			if mod.Notes != "" {
				b.WriteString("    notes: " + strconv.Quote(mod.Notes) + "\n")
			}
		}
	}
	b.WriteByte('\n')
	return b.String()
}

func parseManifest(raw string) *StackManifest {
	base := emptyManifest()
	if m := regexp.MustCompile(`(?:^|\n)version:\s*(\d+)`).FindStringSubmatch(raw); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			base.Version = n
		}
	}
	if m := regexp.MustCompile(`(?:^|\n)product:\s*([^\n#]+)`).FindStringSubmatch(raw); m != nil {
		base.Product = strings.TrimSpace(m[1])
	}
	if m := regexp.MustCompile(`(?:^|\n)createdAt:\s*"([^"]+)"`).FindStringSubmatch(raw); m != nil {
		base.CreatedAt = m[1]
	}
	if m := regexp.MustCompile(`(?:^|\n)updatedAt:\s*"([^"]+)"`).FindStringSubmatch(raw); m != nil {
		base.UpdatedAt = m[1]
	}
	for _, name := range knownModules {
		block := regexp.MustCompile(`(?:^|\n)\s{2}` + regexp.QuoteMeta(name) + `:\n((?:\s{4}.+\n)*)`).FindStringSubmatch(raw)
		if block == nil {
			continue
		}
		mod := &ModuleState{}
		if m := regexp.MustCompile(`enabled:\s*(true|false)`).FindStringSubmatch(block[1]); m != nil {
			mod.Enabled = m[1] == "true"
		}
		if m := regexp.MustCompile(`notes:\s*"([^"]*)"`).FindStringSubmatch(block[1]); m != nil {
			mod.Notes = m[1]
		}
		base.Modules[name] = mod
	}
	return base
}

func loadManifest(root string) *StackManifest {
	p := manifestPath(root)
	if !pathExists(p) {
		return nil
	}
	return parseManifest(readText(p))
}

func saveManifest(root string, m *StackManifest) string {
	next := *m
	next.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	if next.Modules == nil {
		next.Modules = map[string]*ModuleState{}
	}
	p := manifestPath(root)
	writeText(p, serializeManifest(&next))
	return p
}

func enableModules(manifest *StackManifest, modules []string, notes string) *StackManifest {
	next := *manifest
	mods := map[string]*ModuleState{}
	for k, v := range manifest.Modules {
		cp := *v
		mods[k] = &cp
	}
	next.Modules = mods
	for _, name := range modules {
		st := &ModuleState{Enabled: true}
		if notes != "" {
			st.Notes = notes
		} else if prev := mods[name]; prev != nil && prev.Notes != "" {
			st.Notes = prev.Notes
		}
		next.Modules[name] = st
	}
	return &next
}

func enabledModuleNames(m *StackManifest) []string {
	if m == nil {
		return nil
	}
	var names []string
	for k, v := range m.Modules {
		if v != nil && v.Enabled {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	return names
}
