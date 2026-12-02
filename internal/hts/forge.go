package hts

import (
	"path/filepath"
	"regexp"
	"strings"
)

type ForgeRemote struct {
	Forge string `json:"forge"`
	Host  string `json:"host"`
	Owner string `json:"owner"`
	Name  string `json:"name"`
	URL   string `json:"url"`
}

func forgeConfigPath(root string) string { return filepath.Join(root, ".hts", "forge.yaml") }

func parseRemoteURL(url string) ForgeRemote {
	trimmed := strings.TrimSpace(url)
	var host, path string
	if m := regexp.MustCompile(`^(?:ssh://)?git@([^:/]+)[:/](.+?)(?:\.git)?$`).FindStringSubmatch(trimmed); m != nil {
		host = strings.ToLower(m[1])
		path = m[2]
	} else if m := regexp.MustCompile(`^https?://([^/]+)/(.+?)(?:\.git)?$`).FindStringSubmatch(trimmed); m != nil {
		host = strings.ToLower(m[1])
		path = m[2]
	} else {
		return ForgeRemote{Forge: "unknown", URL: trimmed}
	}
	parts := []string{}
	for _, p := range strings.Split(strings.TrimLeft(path, "/"), "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	name := ""
	if len(parts) > 0 {
		name = regexp.MustCompile(`(?i)\.git$`).ReplaceAllString(parts[len(parts)-1], "")
		parts = parts[:len(parts)-1]
	}
	owner := strings.Join(parts, "/")
	return ForgeRemote{Forge: forgeFromHost(host), Host: host, Owner: owner, Name: name, URL: trimmed}
}

func forgeFromHost(host string) string {
	h := strings.ToLower(host)
	if h == "github.com" || strings.HasSuffix(h, ".github.com") {
		return "github"
	}
	if h == "gitlab.com" || strings.Contains(h, "gitlab") {
		return "gitlab"
	}
	if h == "bitbucket.org" || strings.Contains(h, "bitbucket") {
		return "bitbucket"
	}
	return "unknown"
}

func originURL(root string) string {
	res := runGit([]string{"remote", "get-url", "origin"}, root)
	if res.ok && res.stdout != "" {
		return res.stdout
	}
	list := runGit([]string{"remote", "-v"}, root)
	if !list.ok || list.stdout == "" {
		return ""
	}
	for _, line := range strings.Split(list.stdout, "\n") {
		if strings.Contains(line, "(fetch)") {
			if m := regexp.MustCompile(`^\S+\s+(\S+)`).FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

func detectForgeRemote(root string) *ForgeRemote {
	url := originURL(root)
	if url == "" {
		return nil
	}
	r := parseRemoteURL(url)
	return &r
}

func isForgeName(v string) bool { return inList(forges, v) }

func checkForgeAuth(root, forge string) []Check {
	switch forge {
	case "github":
		if hasCmd("gh") {
			return []Check{makeCheck("forge:auth", "ok", "GitHub: `gh` CLI available", "")}
		}
		if envOrFileHas(root, []string{"GITHUB_TOKEN", "GH_TOKEN"}) {
			return []Check{makeCheck("forge:auth", "ok", "GitHub: token present (value not shown)", "")}
		}
		return []Check{makeCheck("forge:auth", "warn", "GitHub: no `gh` CLI or GITHUB_TOKEN/GH_TOKEN", "install GitHub CLI (`gh auth login`) or set GITHUB_TOKEN in env / .hts/secrets.env")}
	case "gitlab":
		if hasCmd("glab") {
			return []Check{makeCheck("forge:auth", "ok", "GitLab: `glab` CLI available", "")}
		}
		if envOrFileHas(root, []string{"GITLAB_TOKEN", "GL_TOKEN", "GITLAB_ACCESS_TOKEN"}) {
			return []Check{makeCheck("forge:auth", "ok", "GitLab: token present (value not shown)", "")}
		}
		return []Check{makeCheck("forge:auth", "warn", "GitLab: no `glab` CLI or GITLAB_TOKEN", "install GitLab CLI (`glab auth login`) or set GITLAB_TOKEN in env / .hts/secrets.env")}
	case "bitbucket":
		if envOrFileHas(root, []string{"BITBUCKET_TOKEN", "BITBUCKET_ACCESS_TOKEN", "BITBUCKET_APP_PASSWORD"}) {
			return []Check{makeCheck("forge:auth", "ok", "Bitbucket: token/app password present (value not shown)", "")}
		}
		return []Check{makeCheck("forge:auth", "warn", "Bitbucket: no BITBUCKET_TOKEN / BITBUCKET_APP_PASSWORD", "set BITBUCKET_TOKEN or BITBUCKET_APP_PASSWORD (+ BITBUCKET_USERNAME) in env / .hts/secrets.env")}
	}
	return nil
}

func checkForge(root, forge string) []Check {
	var checks []Check
	detected := detectForgeRemote(root)
	if detected != nil && detected.Forge != "unknown" {
		label := detected.Forge + ":" + detected.Owner + "/" + detected.Name
		if detected.Forge == forge {
			checks = append(checks, makeCheck("forge:remote", "ok", "origin → "+label, ""))
		} else {
			checks = append(checks, makeCheck("forge:remote", "warn", "preference forge="+forge+" but origin looks like "+label, "rerun `hts init` or set forge to match origin in .hts/config.yaml"))
		}
	} else if detected != nil && detected.URL != "" {
		host := detected.Host
		if host == "" {
			host = detected.URL
		}
		checks = append(checks, makeCheck("forge:remote", "warn", "origin present but host not recognized as github/gitlab/bitbucket ("+host+")", "set forge manually in .hts/config.yaml; self-hosted hosts need forge preference set explicitly"))
	} else {
		checks = append(checks, makeCheck("forge:remote", "warn", "no git origin remote yet", "add `git remote add origin <url>` when this repo is on a forge"))
	}
	checks = append(checks, checkForgeAuth(root, forge)...)
	return checks
}

func saveForgeRemote(root string, remote ForgeRemote) string {
	ensureDir(filepath.Join(root, ".hts"))
	p := forgeConfigPath(root)
	sections, _ := parseSections(readTextIfExists(p))
	if sections["forge"] == nil {
		sections["forge"] = map[string]string{}
	}
	name := remote.Forge
	if name == "unknown" {
		name = ""
	}
	sections["forge"]["name"] = name
	sections["forge"]["host"] = remote.Host
	sections["forge"]["owner"] = remote.Owner
	sections["forge"]["repo"] = remote.Name
	sections["forge"]["url"] = remote.URL
	writeText(p, serializeSections("# Detected git forge remote (no secrets). Preference forge lives in .hts/config.yaml.", sections, false))
	return p
}

// doltRemoteURL turns a git origin into the URL form bd dolt remote expects.
// SSH origins become git+ssh://…; HTTPS become git+https://….
func doltRemoteURL(r ForgeRemote) string {
	if r.Owner == "" || r.Name == "" || r.Host == "" {
		return ""
	}
	path := r.Owner + "/" + r.Name + ".git"
	u := strings.TrimSpace(r.URL)
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "git+https://") {
		scheme := "https"
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "git+http://") {
			scheme = "http"
		}
		return "git+" + scheme + "://" + r.Host + "/" + path
	}
	// ssh / scp-style / already git+ssh
	return "git+ssh://git@" + r.Host + "/" + path
}
