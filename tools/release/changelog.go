package main

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// Changelog sections of Keep a Changelog, plus "Internal" for commits that
// change nothing a user sees (tests, docs, formatting).
const (
	secAdded    = "Added"
	secChanged  = "Changed"
	secFixed    = "Fixed"
	secRemoved  = "Removed"
	secInternal = "Internal"
)

var sectionOrder = []string{secAdded, secChanged, secFixed, secRemoved, secInternal}

// conventionalTypes maps Conventional Commit types to sections.
var conventionalTypes = map[string]string{
	"feat": secAdded, "fix": secFixed, "perf": secChanged, "refactor": secChanged,
	"revert": secRemoved, "remove": secRemoved,
	"docs": secInternal, "test": secInternal, "tests": secInternal, "ci": secInternal,
	"chore": secInternal, "build": secInternal, "style": secInternal,
}

// verbSections maps the first word of an imperative subject ("Add the ...")
// to a section. Unknown verbs are "Changed".
var verbSections = map[string]string{
	"add": secAdded, "introduce": secAdded, "implement": secAdded, "support": secAdded, "allow": secAdded,
	"fix": secFixed, "correct": secFixed, "repair": secFixed, "resolve": secFixed, "reject": secFixed,
	"remove": secRemoved, "drop": secRemoved, "delete": secRemoved,
	"test": secInternal, "check": secInternal, "gofmt": secInternal, "format": secInternal,
	"docs": secInternal, "document": secInternal, "note": secInternal, "update": secInternal,
}

// logEntry is one classified commit subject.
type logEntry struct {
	section string
	scope   string // package path or Conventional Commit scope; may be empty
	text    string
}

// splitPrefix splits "scope: rest" at the first ": ". The prefix must be one
// short word without spaces, so "Add the thing: details" is not a prefix.
func splitPrefix(s string) (prefix, rest string, ok bool) {
	i := strings.Index(s, ": ")
	if i <= 0 || i > 40 || strings.ContainsAny(s[:i], " \t") {
		return "", s, false
	}
	return s[:i], strings.TrimSpace(s[i+2:]), true
}

// classify turns a commit subject into an entry. Merge commits report
// ok=false.
func classify(subject string) (e logEntry, ok bool) {
	subject = strings.TrimSpace(subject)
	if subject == "" || strings.HasPrefix(subject, "Merge ") {
		return e, false
	}
	prefix, rest, has := splitPrefix(subject)
	if !has {
		return logEntry{section: verbSection(subject), text: subject}, true
	}
	typ, scope := strings.TrimSuffix(prefix, "!"), ""
	if open := strings.IndexByte(typ, '('); open > 0 && strings.HasSuffix(typ, ")") {
		typ, scope = typ[:open], typ[open+1:len(typ)-1]
	}
	if sec, known := conventionalTypes[strings.ToLower(typ)]; known {
		return logEntry{section: sec, scope: scope, text: rest}, true
	}
	// Anything else is a package path or area: "tools/release: ...", "ui: ...".
	return logEntry{section: verbSection(rest), scope: prefix, text: rest}, true
}

func verbSection(text string) string {
	word := text
	if i := strings.IndexAny(word, " \t"); i >= 0 {
		word = word[:i]
	}
	if sec, ok := verbSections[strings.ToLower(word)]; ok {
		return sec
	}
	return secChanged
}

// formatDraft renders subjects as a Markdown draft for CHANGELOG.md. Merge
// commits are skipped; entries keep their log order inside a section, grouped
// by scope (scopeless first) so related commits sit together.
func formatDraft(subjects []string, since string) string {
	bySec := map[string][]logEntry{}
	for _, s := range subjects {
		if e, ok := classify(s); ok {
			bySec[e.section] = append(bySec[e.section], e)
		}
	}
	var b strings.Builder
	if since == "" {
		b.WriteString("<!-- commits since the first commit (no v* tag yet) -->\n")
	} else {
		fmt.Fprintf(&b, "<!-- commits since %s -->\n", since)
	}
	b.WriteString("## [Unreleased]\n")
	for _, sec := range sectionOrder {
		list := bySec[sec]
		if len(list) == 0 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].scope < list[j].scope })
		fmt.Fprintf(&b, "\n### %s\n\n", sec)
		for _, e := range list {
			text := upperFirst(e.text)
			if e.scope != "" {
				text = e.scope + ": " + text
			}
			fmt.Fprintf(&b, "- %s\n", text)
		}
	}
	return b.String()
}

func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

// lastTag returns the newest v* tag reachable from HEAD, or "".
func lastTag(root string) string {
	out, err := capture(root, "git", "describe", "--tags", "--abbrev=0", "--match", "v*")
	if err != nil {
		return ""
	}
	return out
}

// changelogDraft builds the draft for the commits since the last v* tag.
func changelogDraft(root string) (string, error) {
	tag := lastTag(root)
	args := []string{"log", "--no-merges", "--format=%s"}
	if tag != "" {
		args = append(args, tag+"..HEAD")
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git log: %v", err)
	}
	subjects := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	return formatDraft(subjects, tag), nil
}

// extractNotes returns the body of the "## [version]" section of a
// CHANGELOG.md text (CRLF tolerated). A -dev or +build version uses the
// "Unreleased" section. A missing or empty section is an error.
func extractNotes(changelog, version string) (string, error) {
	want := version
	if isDevVersion(version) {
		want = "Unreleased"
	}
	lines := strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if name, ok := sectionName(l); ok && strings.EqualFold(name, want) {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("CHANGELOG.md has no section %q", "## ["+want+"]")
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	body := lines[start:end]
	// Drop link reference definitions ("[0.3.0]: https://...") at the foot.
	for len(body) > 0 {
		l := strings.TrimSpace(body[len(body)-1])
		if l == "" || isLinkRef(l) {
			body = body[:len(body)-1]
			continue
		}
		break
	}
	content := false
	for _, l := range body {
		t := strings.TrimSpace(l)
		if t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "<!--") {
			content = true
			break
		}
	}
	if !content {
		return "", fmt.Errorf("CHANGELOG.md section [%s] is empty", want)
	}
	return strings.Trim(strings.Join(body, "\n"), "\n") + "\n", nil
}

// sectionName returns X for a line "## [X] ..." .
func sectionName(line string) (string, bool) {
	if !strings.HasPrefix(line, "## [") {
		return "", false
	}
	rest := line[len("## ["):]
	i := strings.IndexByte(rest, ']')
	if i < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[:i]), true
}

func isLinkRef(l string) bool {
	if !strings.HasPrefix(l, "[") {
		return false
	}
	i := strings.Index(l, "]:")
	return i > 1
}
