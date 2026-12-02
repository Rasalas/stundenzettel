package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Commit struct {
	Hash, Subject, Body string
}

type Version [3]int

func (v Version) String() string { return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]) }

func ParseVersion(s string) (Version, error) {
	var v Version
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("Version %q ist nicht vX.Y.Z", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, fmt.Errorf("Version %q ist nicht vX.Y.Z", s)
		}
		v[i] = n
	}
	return v, nil
}

var (
	conventional = regexp.MustCompile(`^(\w+)(?:\(([^)]*)\))?(!)?: (.+)$`)
	breakingNote = regexp.MustCompile(`(?m)^BREAKING[ -]CHANGE: `) // nur als Fußzeile, nicht im Fließtext
)

type change struct {
	kind, scope, text, hash string
	breaking                bool
}

func parse(c Commit) (change, bool) {
	m := conventional.FindStringSubmatch(strings.TrimSpace(c.Subject))
	if m == nil {
		return change{}, false
	}
	return change{
		kind: strings.ToLower(m[1]), scope: m[2], text: m[4], hash: c.Hash,
		breaking: m[3] == "!" || breakingNote.MatchString(c.Body),
	}, true
}

// Plan bestimmt die nächste Version nach Conventional Commits:
// Breaking → Major, feat → Minor, fix/perf → Patch. Andere Typen lösen kein Release aus.
// ok=false heißt: nichts Releasewürdiges seit der letzten Version.
func Plan(last Version, commits []Commit) (next Version, notes string, ignored []string, ok bool) {
	level := -1 // 0 Major, 1 Minor, 2 Patch
	var breaking, feats, fixes []change
	for _, c := range commits {
		ch, valid := parse(c)
		if !valid {
			ignored = append(ignored, c.Subject)
			continue
		}
		switch {
		case ch.breaking:
			breaking = append(breaking, ch)
			level = 0
		case ch.kind == "feat":
			feats = append(feats, ch)
			if level == -1 || level > 1 {
				level = 1
			}
		case ch.kind == "fix" || ch.kind == "perf":
			fixes = append(fixes, ch)
			if level == -1 {
				level = 2
			}
		}
	}
	if level == -1 {
		return last, "", ignored, false
	}
	next = last
	next[level]++
	for i := level + 1; i < 3; i++ {
		next[i] = 0
	}
	var b strings.Builder
	section := func(title string, list []change) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n", title)
		for _, ch := range list {
			scope := ""
			if ch.scope != "" {
				scope = "**" + ch.scope + ":** "
			}
			fmt.Fprintf(&b, "- %s%s (%s)\n", scope, ch.text, short(ch.hash))
		}
		b.WriteString("\n")
	}
	section("Achtung, geändertes Verhalten", breaking)
	section("Neu", feats)
	section("Behoben", fixes)
	return next, strings.TrimSpace(b.String()), ignored, true
}

func short(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}
