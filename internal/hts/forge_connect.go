package hts

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func setGitOrigin(root, url string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil
	}
	if originURL(root) != "" {
		return nil
	}
	res := runGit([]string{"remote", "add", "origin", url}, root)
	if !res.ok {
		detail := res.stderr
		if detail == "" {
			detail = res.stdout
		}
		return htsErr("git remote add origin failed: "+detail, "check the URL and that this directory is a git repo", 1)
	}
	return nil
}

// normalizeOriginInput accepts a full git URL or owner/repo for the chosen forge.
func normalizeOriginInput(forge, input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", htsErr("empty repository URL", "paste an HTTPS/SSH URL or owner/repo", 1)
	}
	if strings.Contains(input, "://") || strings.HasPrefix(input, "git@") {
		r := parseRemoteURL(input)
		if r.Forge == "unknown" || r.Owner == "" || r.Name == "" {
			return "", htsErr("could not parse git remote URL", "example: git@github.com:org/repo.git", 1)
		}
		return input, nil
	}
	// owner/repo shorthand
	parts := strings.Split(strings.Trim(input, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[len(parts)-1] == "" {
		return "", htsErr("expected owner/repo", "example: acme/ledger-api", 1)
	}
	owner := strings.Join(parts[:len(parts)-1], "/")
	name := strings.TrimSuffix(parts[len(parts)-1], ".git")
	switch forge {
	case "github":
		return "git@github.com:" + owner + "/" + name + ".git", nil
	case "gitlab":
		return "git@gitlab.com:" + owner + "/" + name + ".git", nil
	case "bitbucket":
		return "git@bitbucket.org:" + owner + "/" + name + ".git", nil
	default:
		return "", htsErr("unsupported forge "+forge, "paste a full git URL instead", 1)
	}
}

type ghRepo struct {
	NameWithOwner string `json:"full_name"`
	SSHURL        string `json:"ssh_url"`
	URL           string `json:"html_url"`
}

func ghAuthed() bool {
	return hasCmd("gh") && runCmd("gh", []string{"auth", "status"}, "", nil).ok
}

// ensureGhLogin returns true when gh is authenticated. If not, offers interactive login.
func ensureGhLogin() (bool, error) {
	if ghAuthed() {
		return true, nil
	}
	ok, err := askYesNo("Sign in to GitHub with `gh auth login`?", true)
	if err != nil {
		return false, err
	}
	if !ok {
		fmt.Println(out.Dim("  Skipping gh login — paste a URL or skip origin for now."))
		return false, nil
	}
	fmt.Println(out.Dim("  Handing off to `gh auth login`…"))
	if err := runInteractive("gh", []string{"auth", "login"}, ""); err != nil {
		fmt.Println(out.Yellow("  gh auth login did not finish cleanly."))
		return false, nil
	}
	if ghAuthed() {
		fmt.Println(out.Green("✓") + " Signed in to GitHub via `gh`")
		return true, nil
	}
	fmt.Println(out.Yellow("  Still not authenticated with gh. Paste a URL or skip."))
	return false, nil
}

func listGitHubRepos(limit int) ([]ghRepo, error) {
	if !hasCmd("gh") {
		return nil, htsErr("`gh` is not on PATH", "install GitHub CLI and run `gh auth login`, or paste a URL instead", 1)
	}
	if limit <= 0 {
		limit = 100
	}
	stop := spin("Fetching your GitHub repos…")
	res := runCmdTimeout("gh", []string{
		"api", "user/repos",
		"--method", "GET",
		"-f", fmt.Sprintf("per_page=%d", limit),
		"-f", "sort=updated",
		"-f", "affiliation=owner,collaborator,organization_member",
	}, "", nil, networkTimeout(30*time.Second))
	stop()
	if !res.ok {
		detail := res.stderr
		if detail == "" {
			detail = res.stdout
		}
		return nil, htsErr("gh api user/repos failed: "+detail, "run `gh auth login` then retry, or paste a URL instead", 1)
	}
	var repos []ghRepo
	if err := json.Unmarshal([]byte(res.stdout), &repos); err != nil {
		return nil, htsErr("could not parse gh api user/repos", err.Error(), 1)
	}
	return repos, nil
}

func askOriginConnect(root, forge string) (string, error) {
	if originURL(root) != "" {
		return "", nil
	}
	choices := []Choice{
		{Value: "paste", Label: "Paste URL or owner/repo", Hint: "existing remote"},
		{Value: "skip", Label: "Skip for now", Hint: "add origin later"},
	}
	def := "paste"
	canPick := false
	if forge == "github" && hasCmd("gh") {
		var err error
		canPick, err = ensureGhLogin()
		if err != nil {
			return "", err
		}
	}
	if canPick {
		choices = []Choice{
			{Value: "pick", Label: "Pick from GitHub (`gh`)", Hint: "lists repos you can access"},
			{Value: "paste", Label: "Paste URL or owner/repo", Hint: "existing remote"},
			{Value: "skip", Label: "Skip for now", Hint: "add origin later"},
		}
		def = "pick"
	}

	method, err := askChoice("Connect to a code repository now?", choices, def)
	if err != nil {
		return "", err
	}
	if method == "skip" {
		return "", nil
	}
	if method == "pick" {
		repos, err := listGitHubRepos(100)
		if err != nil {
			fmt.Println(out.Yellow("  " + err.Error()))
			if he, ok := err.(*HtsError); ok && he.Hint != "" {
				fmt.Println(out.Dim("  → " + he.Hint))
			}
			// Auth may have expired mid-flow — offer one login retry.
			if !ghAuthed() {
				retried, e2 := ensureGhLogin()
				if e2 != nil {
					return "", e2
				}
				if retried {
					repos, err = listGitHubRepos(100)
					if err != nil {
						fmt.Println(out.Yellow("  " + err.Error()))
					}
				}
			}
		}
		if err != nil {
			method = "paste"
		} else if len(repos) == 0 {
			fmt.Println(out.Yellow("  No repos returned by gh. Paste a URL instead."))
			method = "paste"
		} else {
			opts := make([]Choice, len(repos))
			for i, r := range repos {
				url := r.SSHURL
				if url == "" {
					url = r.URL
				}
				opts[i] = Choice{Value: url, Label: r.NameWithOwner}
			}
			return askChoice("Which GitHub repo?", opts, opts[0].Value)
		}
	}
	raw, err := askText("Repo URL or owner/repo", "")
	if err != nil {
		return "", err
	}
	return normalizeOriginInput(forge, raw)
}
