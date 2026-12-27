package build

import (
	"testing"

	"pagezero/internal/project"
)

func TestCheckDefines(t *testing.T) {
	cases := []struct {
		defs map[string]int64
		lang project.Language
		key  string
	}{
		{nil, project.LangBASIC, ""},
		{map[string]int64{"debug": 0}, project.LangSBASIC, ""},
		{map[string]int64{"DEBUG": -2147483648, "_a1": 2147483647}, project.LangASM, ""},
		{map[string]int64{"debug": 0}, project.LangC, ""},
		{map[string]int64{"debug": 0}, project.LangBASIC, "bld_define_lang"},
		{map[string]int64{"debug": 0}, project.LangDisk, "bld_define_lang"},
		{map[string]int64{"1debug": 0}, project.LangSBASIC, "bld_define_name"},
		{map[string]int64{"a-b": 0}, project.LangASM, "bld_define_name"},
		{map[string]int64{"": 0}, project.LangASM, "bld_define_name"},
		{map[string]int64{"a": 1 << 31}, project.LangASM, "bld_define_value"},
		{map[string]int64{"a": -1<<31 - 1}, project.LangASM, "bld_define_value"},
	}
	for i, c := range cases {
		err := checkDefines(c.defs, c.lang)
		if got := keyOf(err); got != c.key {
			t.Errorf("case %d: key %q, want %q (%v)", i, got, c.key, err)
		}
	}
	many := map[string]int64{}
	for i := 0; i <= MaxDefines; i++ {
		many["d"+string(rune('a'+i%26))+string(rune('a'+i/26))] = 1
	}
	if keyOf(checkDefines(many, project.LangASM)) != "bld_define_many" {
		t.Error("too many defines accepted")
	}
}
