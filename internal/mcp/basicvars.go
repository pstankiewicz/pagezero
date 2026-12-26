package mcp

import (
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/basiccost"
	"pagezero/internal/c64emu"
)

// The variable lookups of a BASIC profile (the built-in emulator counts them
// exactly): BASIC V2 finds a simple variable by walking the variable table
// from its first entry, so a variable created late costs more at every use.
// varsReport turns the counts into per-variable rows and a suggested order of
// creation (the most looked-up variable first).

const (
	// varScanCycles is what the search loop spends on an entry that does not
	// match (about 30 cycles: compare the end, the first name byte, step 7).
	varScanCycles = 30
	// varOrderMax bounds the names of the suggested order.
	varOrderMax = 1000
)

// varName spells the name and type of a variable from its two name bytes.
func varName(b0, b1 byte) string {
	name, kind := basicName(b0, b1)
	if kind == "function" {
		return "FN" + name
	}
	return name
}

type varRow struct {
	Name       string  `json:"name"`
	Source     string  `json:"source_name,omitempty"`
	Lookups    uint64  `json:"lookups"`
	Cycles     uint64  `json:"cycles"`
	Percent    float64 `json:"percent"`
	Position   int     `json:"position"`
	Entries    float64 `json:"entries_per_lookup"`
	Suggested  int     `json:"suggested_position"`
	SavedCycle int64   `json:"saved_cycles"`
	// Note says the variable has no place in the table: it was only read
	// (TI, ST, TI$, or a name never assigned), so it is left out of the order.
	Note string `json:"note,omitempty"`
}

// varsReport builds the "variables" and "suggested_order" parts of a profile
// result: total is the cycles of the BASIC program (the percent base), top
// the rows listed, st the static data for the source names (may be nil).
func varsReport(stats []c64emu.VarStat, cut uint64, total uint64, top int, st *basiccost.Static) (rows []varRow, order map[string]any) {
	if len(stats) == 0 {
		return nil, nil
	}
	// Names only read while they did not exist (TI, ST, TI$ cannot be made at
	// all) have no place in the table: they get rows but no part in the order.
	var made, unmade []c64emu.VarStat
	for _, v := range stats {
		if v.Created {
			made = append(made, v)
		} else {
			unmade = append(unmade, v)
		}
	}
	// the old order: by table position (dense), the new one by lookups
	old := made
	sort.SliceStable(old, func(i, j int) bool { return old[i].Pos < old[j].Pos })
	idx := make(map[uint16]int, len(old))
	for i, v := range old {
		idx[uint16(v.Name0)<<8|uint16(v.Name1)] = i
	}
	byUse := append([]c64emu.VarStat(nil), old...)
	sort.SliceStable(byUse, func(i, j int) bool {
		if byUse[i].Lookups != byUse[j].Lookups {
			return byUse[i].Lookups > byUse[j].Lookups
		}
		return false // equal use keeps the table order
	})
	var all []varRow
	var sumCycles uint64
	var saved int64
	for newPos, v := range byUse {
		oldPos := idx[uint16(v.Name0)<<8|uint16(v.Name1)]
		name := varName(v.Name0, v.Name1)
		row := varRow{Name: name, Lookups: v.Lookups, Cycles: v.Cycles, Position: oldPos, Suggested: newPos,
			SavedCycle: int64(v.Lookups) * int64(oldPos-newPos) * varScanCycles}
		if v.Lookups > 0 {
			row.Entries = round2(float64(v.Scanned) / float64(v.Lookups))
		}
		if total > 0 {
			row.Percent = round2(100 * float64(v.Cycles) / float64(total))
		}
		if st != nil && st.SourceName != nil {
			if src, ok := st.SourceName(strings.TrimPrefix(name, "FN")); ok && !strings.EqualFold(src, name) {
				row.Source = src
			}
		}
		saved += row.SavedCycle
		sumCycles += v.Cycles
		all = append(all, row)
	}
	for _, v := range unmade {
		name := varName(v.Name0, v.Name1)
		row := varRow{Name: name, Lookups: v.Lookups, Cycles: v.Cycles, Position: -1, Suggested: -1,
			Note: "read only, not in the variable table (TI, ST, TI$ or never assigned): every read searches the whole table, so read it less often"}
		if v.Lookups > 0 {
			row.Entries = round2(float64(v.Scanned) / float64(v.Lookups))
		}
		if total > 0 {
			row.Percent = round2(100 * float64(v.Cycles) / float64(total))
		}
		sumCycles += v.Cycles
		rows = append(rows, row)
	}
	// the listed rows: the most expensive first
	rows = append(rows, all...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Cycles > rows[j].Cycles })
	if len(rows) > top {
		rows = rows[:top]
	}
	names := make([]string, 0, min(len(all), varOrderMax))
	var init []string
	for _, r := range all {
		if len(names) >= varOrderMax {
			break
		}
		n := r.Name
		if r.Source != "" {
			n = r.Source
		}
		names = append(names, n)
		if !strings.HasPrefix(r.Name, "FN") {
			if strings.HasSuffix(r.Name, "$") {
				init = append(init, n+` = ""`)
			} else {
				init = append(init, n+" = 0")
			}
		}
	}
	order = map[string]any{
		"order":                names,
		"saved_cycles":         saved,
		"search_cycles":        sumCycles,
		"estimate":             fmt.Sprintf("about %d cycles per table entry passed; an estimate for the same run, the order is a guess to try, not a promise", varScanCycles),
		"variables_total":      len(all),
		"init_statements":      init,
		"how_to_apply":         "Create the variables in this order before anything else uses them: put the statements of init_statements at the very start of the program (a numbered BASIC program: line 10; structured BASIC: the top of the main file, before the first sub call). BASIC creates a variable the first time it is used, so the first use decides its place. A DEF FN function has a place in the table (it is made when its DEF FN statement runs, not by an assignment), so it is in order but not in init_statements: run its DEF FN early. Arrays are not in this table. TI, TI$, ST and names that were only read are never made, so they are listed in variables but not in order. Then profile again.",
		"already_best_order":   saved == 0,
		"variables_not_listed": 0,
	}
	if cut > 0 {
		order["lookups_not_counted"] = cut
	}
	if len(all) > len(names) {
		order["variables_not_listed"] = len(all) - len(names)
	}
	return rows, order
}
