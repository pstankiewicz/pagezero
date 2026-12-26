package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/basiccost"
	"pagezero/internal/c64emu"
)

func vstat(c0, c1 byte, lookups, cycles uint64, pos int) c64emu.VarStat {
	return c64emu.VarStat{Name0: c0, Name1: c1, Lookups: lookups, Cycles: cycles, Scanned: lookups * uint64(pos+1), Pos: pos}
}

// A hot variable at the end of the table moves to the front; the saving is
// lookups times the entries it no longer passes.
func TestVarsReportSuggestedOrder(t *testing.T) {
	stats := []c64emu.VarStat{
		vstat('A', 0, 1, 100, 0),
		vstat('B', 0x80, 5, 500, 1),           // B$
		vstat('I'|0x80, 0x80, 1000, 90000, 2), // I%
		vstat('C', 0, 10, 700, 3),
	}
	st := &basiccost.Static{SourceName: func(s string) (string, bool) {
		if s == "I%" {
			return "index%", true
		}
		return "", false
	}}
	rows, order := varsReport(stats, 0, 1000000, 3, st)
	if len(rows) != 3 || rows[0].Name != "I%" || rows[0].Source != "index%" || rows[0].Cycles != 90000 || rows[0].Percent != 9 {
		t.Fatalf("rows %+v", rows)
	}
	if rows[0].Suggested != 0 || rows[0].Position != 2 || rows[0].SavedCycle != 1000*2*varScanCycles {
		t.Errorf("row %+v", rows[0])
	}
	names := order["order"].([]string)
	if strings.Join(names, ",") != "index%,C,B$,A" {
		t.Errorf("order %v", names)
	}
	// I% 2 places forward (1000), C 3 -> 1 (10*2), B$ 1 -> 2 (-5), A 0 -> 3 (-3)
	if want := int64((1000*2 + 10*2 - 5 - 3) * varScanCycles); order["saved_cycles"] != want {
		t.Errorf("saved %v, want %d", order["saved_cycles"], want)
	}
	init := order["init_statements"].([]string)
	if strings.Join(init, ";") != `index% = 0;C = 0;B$ = "";A = 0` {
		t.Errorf("init %v", init)
	}
}

// Variables already in the best order save nothing; no counts give no rows.
func TestVarsReportBestOrderAndEmpty(t *testing.T) {
	stats := []c64emu.VarStat{vstat('A', 0, 9, 90, 0), vstat('B', 0, 3, 90, 1), vstat('C', 0, 3, 90, 2)}
	rows, order := varsReport(stats, 7, 1000, 10, nil)
	if len(rows) != 3 || order["saved_cycles"] != int64(0) || order["already_best_order"] != true || order["lookups_not_counted"] != uint64(7) {
		t.Errorf("rows %+v order %v", rows, order)
	}
	if r, o := varsReport(nil, 0, 1000, 10, nil); r != nil || o != nil {
		t.Errorf("%v %v", r, o)
	}
}

// DEF FN entries are named FN and left out of the init statements; the list
// of the order is capped.
func TestVarsReportFunctionAndCap(t *testing.T) {
	stats := []c64emu.VarStat{vstat('F'|0x80, 0, 4, 40, 0)}
	rows, order := varsReport(stats, 0, 0, 5, nil)
	if rows[0].Name != "FNF" || len(order["init_statements"].([]string)) != 0 {
		t.Errorf("rows %+v order %v", rows, order)
	}
	var many []c64emu.VarStat
	for i := 0; i < varOrderMax+50; i++ {
		many = append(many, vstat(byte('A'+i%26), byte('A'+i/26), 1, 10, i))
	}
	_, order = varsReport(many, 0, 100, 5, nil)
	if len(order["order"].([]string)) != varOrderMax || order["variables_not_listed"] != 50 {
		t.Errorf("cap: %d, not listed %v", len(order["order"].([]string)), order["variables_not_listed"])
	}
}
