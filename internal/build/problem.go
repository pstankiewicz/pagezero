package build

import (
	"fmt"

	"pagezero/internal/disk"
	"pagezero/internal/toolchain"
)

// replaceErr is the problem of removing the stale output of a build.
func replaceErr(rel string, err error) error {
	return &toolchain.Keyed{
		Key: "bld_replace", Arg: fmt.Sprintf("%q: %v", rel, err),
		Msg: fmt.Sprintf("build: cannot replace %q: %v", rel, err), Cause: err,
	}
}

// oneSourceErr is the problem of a target with several entry sources for a
// tool that takes one.
func oneSourceErr(tool, target string, n int) error {
	arg := fmt.Sprintf("%s, target %q has %d", tool, target, n)
	if tool == "Prog8" {
		return toolchain.NewKeyed("bld_one_source", arg,
			"build: Prog8 takes one main file; list only it and %%import the rest (target %q has %d)", target, n)
	}
	return toolchain.NewKeyed("bld_one_source", arg,
		"build: %s takes one entry source; list only the main file and include the rest (target %q has %d)", tool, target, n)
}

// addDiskError adds a problem of the disk writer, about the target, file or
// output named what.
func (r *Result) addDiskError(what string, err error) {
	k := disk.Problem(err)
	arg := k.Arg
	if arg == "" {
		arg = what
	}
	r.addKeyed(k.Key, arg, fmt.Sprintf("%s: %v", what, err))
}
