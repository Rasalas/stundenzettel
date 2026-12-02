package main

import (
	"strings"
	"testing"
)

func TestPlan(t *testing.T) {
	v110 := Version{1, 1, 0}
	cases := []struct {
		name    string
		commits []Commit
		want    string
		ok      bool
	}{
		{"nur Pflege", []Commit{{Subject: "chore: deps"}, {Subject: "docs: README"}}, "v1.1.0", false},
		{"fix", []Commit{{Subject: "fix: Summe"}, {Subject: "chore: x"}}, "v1.1.1", true},
		{"feat schlägt fix", []Commit{{Subject: "fix: a"}, {Subject: "feat(pdf): b"}}, "v1.2.0", true},
		{"Ausrufezeichen", []Commit{{Subject: "feat!: neues Format"}}, "v2.0.0", true},
		{"BREAKING im Text", []Commit{{Subject: "refactor: Speicher", Body: "BREAKING CHANGE: alte Dateien nicht mehr lesbar"}}, "v2.0.0", true},
		{"perf", []Commit{{Subject: "perf: schneller"}}, "v1.1.1", true},
		{"BREAKING nur erwähnt", []Commit{{Subject: "ci: Release", Body: "Major bei ! oder BREAKING CHANGE im Fuß"}}, "v1.1.0", false},
		{"nicht konventionell", []Commit{{Subject: "Irgendwas geändert"}}, "v1.1.0", false},
	}
	for _, c := range cases {
		next, _, _, ok := Plan(v110, c.commits)
		if next.String() != c.want || ok != c.ok {
			t.Errorf("%s: got %s ok=%v, want %s ok=%v", c.name, next, ok, c.want, c.ok)
		}
	}
}

func TestPlanNotes(t *testing.T) {
	_, notes, ignored, _ := Plan(Version{1, 0, 0}, []Commit{
		{Hash: "aaaaaaaaaa", Subject: "feat(excel): Zellen zuordnen"},
		{Hash: "bbbbbbbbbb", Subject: "fix: Zeile 32"},
		{Hash: "cccccccccc", Subject: "Aufräumen"},
	})
	for _, want := range []string{"## Neu", "- **excel:** Zellen zuordnen (aaaaaaa)", "## Behoben", "- Zeile 32 (bbbbbbb)"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes missing %q:\n%s", want, notes)
		}
	}
	if len(ignored) != 1 || ignored[0] != "Aufräumen" {
		t.Errorf("ignored = %v", ignored)
	}
}

func TestParseVersion(t *testing.T) {
	if v, err := ParseVersion("v1.10.3"); err != nil || v != (Version{1, 10, 3}) {
		t.Fatal(v, err)
	}
	if _, err := ParseVersion("v1.2"); err == nil {
		t.Fatal("expected error")
	}
}
