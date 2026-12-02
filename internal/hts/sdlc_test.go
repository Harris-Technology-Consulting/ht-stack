package hts

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseBeadsDoltRemoteList(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{
			name: "no remotes prose",
			in:   "No remotes configured.\n",
			want: nil,
		},
		{
			name: "single origin ssh",
			in:   "origin git+ssh://git@github.com/acme/app.git\n",
			want: []string{"origin"},
		},
		{
			name: "padded columns like bd output",
			in:   "origin               git+ssh://git@github.com/acme/app.git\n",
			want: []string{"origin"},
		},
		{
			name: "multiple remotes",
			in: "origin git+ssh://git@github.com/acme/app.git\n" +
				"backup git+https://github.com/acme/app-backup.git\n",
			want: []string{"origin", "backup"},
		},
		{
			name: "blank lines ignored",
			in: "\n\norigin git+ssh://git@github.com/acme/app.git\n\n" +
				"staging git@github.com:acme/staging.git\n\n",
			want: []string{"origin", "staging"},
		},
		{
			name: "prose and junk skipped",
			in: "No remotes configured.\n" +
				"hint: add one with bd dolt remote add\n" +
				"origin git+ssh://git@github.com/acme/app.git\n",
			want: []string{"origin"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseBeadsDoltRemoteList(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
}

func TestParseBeadsDoltRemoteListJSON(t *testing.T) {
	names, ok := parseBeadsDoltRemoteListJSON(`[]`)
	if !ok || len(names) != 0 {
		t.Fatalf("empty: names=%v ok=%v", names, ok)
	}
	names, ok = parseBeadsDoltRemoteListJSON(`[
  {"name":"origin","url":"git+ssh://git@github.com/acme/app.git","status":"ok"}
]`)
	if !ok || !reflect.DeepEqual(names, []string{"origin"}) {
		t.Fatalf("origin: names=%v ok=%v", names, ok)
	}
	if _, ok := parseBeadsDoltRemoteListJSON(`not-json`); ok {
		t.Fatal("expected json parse failure")
	}
}

func TestDoltPushNoBranchActions(t *testing.T) {
	if !isDoltPushNoBranchError("Error: git remote has no branches; initialize the repository first") {
		t.Fatal("expected no-branch error to match")
	}
	got := strings.Join(doltPushNoBranchActions("main"), "\n")
	for _, want := range []string{"git push -u origin main", "bd dolt push -y", "GitHub origin has no branch yet"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
