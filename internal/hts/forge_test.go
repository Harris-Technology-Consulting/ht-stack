package hts

import (
	"encoding/json"
	"testing"
)

func TestGhRepoRESTJSONMapping(t *testing.T) {
	const fixture = `[
		{
			"full_name": "acme/ledger-api",
			"ssh_url": "git@github.com:acme/ledger-api.git",
			"html_url": "https://github.com/acme/ledger-api",
			"name": "ledger-api",
			"private": true
		},
		{
			"full_name": "collaborator/shared",
			"ssh_url": "git@github.com:collaborator/shared.git",
			"html_url": "https://github.com/collaborator/shared"
		}
	]`
	var repos []ghRepo
	if err := json.Unmarshal([]byte(fixture), &repos); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("len=%d", len(repos))
	}
	if repos[0].NameWithOwner != "acme/ledger-api" ||
		repos[0].SSHURL != "git@github.com:acme/ledger-api.git" ||
		repos[0].URL != "https://github.com/acme/ledger-api" {
		t.Fatalf("repo0=%+v", repos[0])
	}
	if repos[1].NameWithOwner != "collaborator/shared" ||
		repos[1].SSHURL != "git@github.com:collaborator/shared.git" ||
		repos[1].URL != "https://github.com/collaborator/shared" {
		t.Fatalf("repo1=%+v", repos[1])
	}
}

func TestParseRemoteGitHub(t *testing.T) {
	r := parseRemoteURL("git@github.com:acme/app.git")
	if r.Forge != "github" || r.Host != "github.com" || r.Owner != "acme" || r.Name != "app" {
		t.Fatalf("%+v", r)
	}
	if parseRemoteURL("https://github.com/acme/app.git").Forge != "github" {
		t.Fatal("https github")
	}
}

func TestParseRemoteGitLabNested(t *testing.T) {
	r := parseRemoteURL("git@gitlab.com:acme/platform/app.git")
	if r.Forge != "gitlab" || r.Owner != "acme/platform" || r.Name != "app" {
		t.Fatalf("%+v", r)
	}
}

func TestParseRemoteBitbucket(t *testing.T) {
	r := parseRemoteURL("https://bitbucket.org/acme/app.git")
	if r.Forge != "bitbucket" || r.Owner != "acme" || r.Name != "app" {
		t.Fatalf("%+v", r)
	}
}

func TestForgeFromHostSelfHostedGitLab(t *testing.T) {
	if forgeFromHost("gitlab.example.com") != "gitlab" {
		t.Fatal()
	}
}

func TestDoltRemoteURL(t *testing.T) {
	ssh := parseRemoteURL("git@github.com:acme/app.git")
	if got := doltRemoteURL(ssh); got != "git+ssh://git@github.com/acme/app.git" {
		t.Fatal(got)
	}
	https := parseRemoteURL("https://github.com/acme/app.git")
	if got := doltRemoteURL(https); got != "git+https://github.com/acme/app.git" {
		t.Fatal(got)
	}
}

func TestNormalizeOriginInput(t *testing.T) {
	got, err := normalizeOriginInput("github", "acme/app")
	if err != nil || got != "git@github.com:acme/app.git" {
		t.Fatalf("%q %v", got, err)
	}
	got, err = normalizeOriginInput("github", "https://github.com/acme/app.git")
	if err != nil || got != "https://github.com/acme/app.git" {
		t.Fatalf("%q %v", got, err)
	}
}
