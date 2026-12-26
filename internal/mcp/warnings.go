package mcp

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf8"

	"pagezero/internal/cli"
)

// The warnings of a build can be hundreds of lines that repeat on every call,
// so build and run list them as a count by kind unless asked for more.

// Limits of the summary.
const (
	maxKinds    = 30
	maxKindText = 120
)

// warnProps are the schema properties build and run share.
func warnProps() map[string]any {
	return map[string]any{
		"warnings": enumProp("How the warnings and infos come back. \"summary\" (default): counted by kind in warning_summary, "+
			"each kind with its count and the first place; \"all\": every one in problems; \"none\": only the counts. Errors are always listed.",
			"summary", "all", "none"),
		"severity": enumProp("With warnings \"all\": the lowest severity listed, \"info\" (default, everything), \"warning\" (no infos) or \"error\".",
			"info", "warning", "error"),
	}
}

type warnOpts struct {
	Warnings string `json:"warnings"`
	Severity string `json:"severity"`
}

// check refuses values the schema does not allow.
func (o warnOpts) check() *toolResult {
	switch o.Warnings {
	case "", "summary", "all", "none":
	default:
		return errResult("warnings is summary, all or none.")
	}
	switch o.Severity {
	case "", "info", "warning", "error":
	default:
		return errResult("severity is info, warning or error.")
	}
	return nil
}

func severityRank(s string) int {
	switch s {
	case "error":
		return 2
	case "warning":
		return 1
	}
	return 0
}

// kindOf is the kind of a message: the text before the first colon, with
// numbers written N, so "DIM X after its use in line 120: ..." and "... line
// 340: ..." are one kind.
func kindOf(msg string) string {
	if i := strings.IndexByte(msg, ':'); i > 0 {
		msg = msg[:i]
	}
	var b strings.Builder
	digits := false
	hex := false // inside a $xxxx token: kept whole
	for _, r := range msg {
		if r == '$' {
			hex = true
		} else if hex && !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			hex = false
		}
		if hex {
			digits = false
			b.WriteRune(r)
			continue
		}
		if r >= '0' && r <= '9' {
			if !digits {
				b.WriteByte('N')
			}
			digits = true
			continue
		}
		digits = false
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if len(out) > maxKindText {
		out = out[:maxKindText]
		for !utf8.ValidString(out) {
			out = out[:len(out)-1] // not in the middle of a character
		}
	}
	return out
}

// shapeProblems splits problems into the list to return (every error, plus
// the warnings and infos asked for) and a summary of the others.
func shapeProblems(all []cli.Problem, o warnOpts) (list []cli.Problem, summary []map[string]any, counts map[string]int) {
	list = []cli.Problem{}
	counts = map[string]int{}
	type kindKey struct{ sev, kind string }
	kinds := map[kindKey]*struct {
		n     int
		first cli.Problem
	}{}
	var order []kindKey
	min := severityRank(o.Severity)
	for _, p := range all {
		counts[p.Severity]++
		if p.Severity == "error" {
			list = append(list, p)
			continue
		}
		switch o.Warnings {
		case "all":
			if severityRank(p.Severity) >= min {
				list = append(list, p)
			}
		case "none":
		default:
			k := kindKey{p.Severity, kindOf(p.Message)}
			e := kinds[k]
			if e == nil {
				e = &struct {
					n     int
					first cli.Problem
				}{first: p}
				kinds[k] = e
				order = append(order, k)
			}
			e.n++
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return kinds[order[i]].n > kinds[order[j]].n })
	for i, k := range order {
		if i == maxKinds {
			break
		}
		e := kinds[k]
		row := map[string]any{"severity": k.sev, "kind": k.kind, "count": e.n, "first": e.first}
		summary = append(summary, row)
	}
	return list, summary, counts
}

// applyWarnings rewrites the "problems" of a result map as the options ask and
// adds warning_summary and a note on how to get the rest.
func applyWarnings(out map[string]any, all []cli.Problem, o warnOpts) {
	list, summary, counts := shapeProblems(all, o)
	out["problems"] = cli.CapProblems(list)
	if o.Warnings == "all" {
		return
	}
	hidden := counts["warning"] + counts["info"]
	if hidden == 0 {
		return
	}
	out["warning_counts"] = map[string]int{"warning": counts["warning"], "info": counts["info"]}
	if o.Warnings != "none" {
		out["warning_summary"] = summary
		if len(summary) >= maxKinds {
			out["warning_summary_truncated"] = true
		}
	}
	out["warnings_hint"] = "Warnings are not listed. Call again with warnings \"all\" (and severity) to list them."
}

// docMap turns a result document into a map so its fields can be changed.
func docMap(doc any) (map[string]any, error) {
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	err = json.Unmarshal(b, &m)
	return m, err
}
