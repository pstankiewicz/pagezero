package build

import (
	"fmt"
	"sort"

	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// MaxDefines bounds Options.Defines.
const MaxDefines = 32

// checkDefines validates the per-build defines: few, with names that are
// plain identifiers, values that fit 32 bits, and only for the languages
// that take them (structured BASIC, assembler and C). The first problem is
// returned as a keyed error, so the UI can say it in the user's language.
func checkDefines(defs map[string]int64, lang project.Language) error {
	if len(defs) == 0 {
		return nil
	}
	if len(defs) > MaxDefines {
		return toolchain.NewKeyed("bld_define_many", fmt.Sprint(MaxDefines), "build: too many defines (limit %d)", MaxDefines)
	}
	switch lang {
	case project.LangSBASIC, project.LangC, project.LangASM:
	default:
		return toolchain.NewKeyed("bld_define_lang", string(lang), "build: language %q takes no defines", lang)
	}
	names := make([]string, 0, len(defs))
	for n := range defs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if !validDefineName(n) {
			return toolchain.NewKeyed("bld_define_name", fmt.Sprintf("%q", n), "build: invalid define name %q", n)
		}
		if v := defs[n]; v < -1<<31 || v > 1<<31-1 {
			return toolchain.NewKeyed("bld_define_value", fmt.Sprintf("%q", n), "build: the value of define %q is out of range", n)
		}
	}
	return nil
}

// validDefineName reports whether s is a letter or underscore followed by
// letters, digits and underscores, at most 64 bytes.
func validDefineName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}
