package hts

import "testing"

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
