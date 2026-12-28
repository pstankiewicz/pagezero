package project

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/preload"
	"pagezero/internal/toolchain"
)

// PreloadItem is one entry of a target's `preload` key: the name of a target
// (a string) or bytes at an address (a table {address = 0xCF2D, bytes = "46
// 32"}). Exactly one of the two is set; Bad is not empty for an entry that
// is neither, and is reported when the project is checked.
type PreloadItem struct {
	Target  string
	Data    bool
	Address int
	Bytes   string
	Bad     bool
	// Wide is the address as written when it does not fit an int32, for the
	// message; Address is -1 then.
	Wide int64
}

// UnmarshalTOML reads a string or a table without failing, so that the check
// of the project can word the problem and name the entry.
func (it *PreloadItem) UnmarshalTOML(v any) error {
	*it = PreloadItem{}
	switch x := v.(type) {
	case string:
		it.Target = x
	case map[string]any:
		addr, okA := x["address"].(int64)
		text, okB := x["bytes"].(string)
		it.Data, it.Bad = true, !okA || !okB || len(x) != 2
		if okA {
			it.Address = -1
			if addr > -1<<31 && addr < 1<<31 {
				it.Address = int(addr)
			} else {
				it.Wide = addr
			}
		}
		it.Bytes = text
	default:
		it.Bad = true
	}
	return nil
}

// checkPreloadItem reports the problems of one entry of the `preload` key at
// field.
func checkPreloadItem(it PreloadItem, field string, add addFunc) {
	if it.Bad {
		add(field, "prj_preload_item", "", "a preload entry is a target name or a table with address and bytes only")
		return
	}
	if !it.Data {
		return
	}
	_, err := preload.FromData(it.Address, it.Bytes)
	var k *toolchain.Keyed
	if !errors.As(err, &k) {
		return
	}
	at := fmt.Sprintf("$%04X", it.Address)
	switch k.Key {
	case "preload_bad_address":
		shown := int64(it.Address)
		if it.Wide != 0 {
			shown = it.Wide
		}
		add(field+".address", "prj_preload_address", fmt.Sprint(shown), "%s", k.Msg)
	case "preload_past", "preload_io":
		add(field, "prj_preload_range", at, "%s", k.Msg)
	case "preload_reserved":
		add(field, "prj_preload_reserved", at, "%s", k.Msg)
	default:
		add(field+".bytes", "prj_preload_bytes", at, "%s", strings.TrimSpace(k.Msg))
	}
}
