package build

import (
	"os"
	"path/filepath"

	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// DebugResolver returns the debuginfo.Resolver for a project: file names in
// tool output are taken relative to dir (the folder the tool ran in), must lie
// inside the project, and must be regular files there (symbolic links
// resolved), which leaves out library modules named in a debug file.
func DebugResolver(p *project.Project, dir string) debuginfo.Resolver {
	real, _ := filepath.EvalSymlinks(p.Root)
	return debuginfo.Resolver{
		Root:     p.Root,
		RealRoot: real,
		Dir:      dir,
		FoldCase: project.FoldCase(),
		Exists: func(rel string) bool {
			abs, err := p.Resolve(rel)
			if err != nil {
				return false
			}
			st, err := os.Stat(abs)
			return err == nil && st.Mode().IsRegular()
		},
	}
}

// debugInfoFor reads the listing, label and debug files the assembler left
// next to the output into one debuginfo.Info. It returns nil for an
// assembler that writes none the loaders know. Files that are missing
// or unreadable become warnings in the Info.
func debugInfoFor(p *project.Project, kind toolchain.Kind, a toolchain.Artifacts, dir string) *debuginfo.Info {
	type load struct {
		format debuginfo.Format
		path   string
	}
	var loads []load
	switch kind {
	case toolchain.ZPAsm:
		loads = []load{{debuginfo.ZPAsmDebug, a.DebugInfo}, {debuginfo.VICELabels, a.Labels}}
	case toolchain.ACME:
		loads = []load{{debuginfo.ACMEReport, a.Listing}, {debuginfo.VICELabels, a.Labels}}
	case toolchain.Tass64:
		loads = []load{{debuginfo.Tass64Listing, a.Listing}, {debuginfo.VICELabels, a.Labels}}
	case toolchain.KickAss:
		loads = []load{{debuginfo.KickDebugDump, a.DebugInfo}, {debuginfo.VICELabels, a.Labels}}
	case toolchain.DASM:
		loads = []load{{debuginfo.DasmListing, a.Listing}, {debuginfo.DasmSymbols, a.Symbols}}
	case toolchain.CA65, toolchain.CC65:
		loads = []load{{debuginfo.Ld65DbgFile, a.DebugInfo}, {debuginfo.VICELabels, a.Labels}}
	case toolchain.Oscar64:
		// the JSON file has the labels too (its "memory" list); the VICE label
		// file is for builds without -g
		if a.DebugInfo != "" {
			loads = []load{{debuginfo.Oscar64Debug, a.DebugInfo}}
		} else {
			loads = []load{{debuginfo.VICELabels, a.Labels}}
		}
	case toolchain.LLVMMOS:
		loads = []load{{debuginfo.ELFDwarf, a.ELF}}
	default:
		return nil
	}
	res := DebugResolver(p, dir)
	// The assembly a C compiler generated is not source the user edits: its
	// lines (cc65 lists them next to the C lines) stay out of the map.
	if kind != toolchain.Oscar64 { // oscar64 writes one listing next to the PRG, no folder
		for _, f := range a.Asm {
			if rel, ok := p.Rel(filepath.Dir(f)); ok {
				res.Skip = append(res.Skip, rel)
			}
		}
	}
	b := debuginfo.NewBuilder(res)
	for _, l := range loads {
		if l.path == "" {
			continue // the profile did not ask for this file
		}
		if err := confine(p, l.path); err != nil {
			b.Warn(filepath.Base(l.path) + ": " + err.Error())
			continue
		}
		b.LoadFile(l.format, l.path) // a failure is a warning in the Info
	}
	return b.Info()
}
