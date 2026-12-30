package mcp

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/preload"
	"pagezero/internal/project"
)

// preloadItem is one entry of run's preload argument.
type preloadItem struct {
	Target  string `json:"target"`
	File    string `json:"file"`
	Address *addr  `json:"address"`
	Bytes   string `json:"bytes"`
}

// preloadProp is the schema of run's preload argument.
var preloadProp = map[string]any{
	"type": "array", "maxItems": preload.MaxBlocks,
	"description": "PRGs put into RAM at their load addresses after the machine's reset and before the program starts, " +
		"besides the targets of the run target's `preload` key in pagezero.toml. Each item is {target} (built first), " +
		"{file} (a project-relative .prg path) or {address, bytes} (data only: an address as a number or a string " +
		"($CF2D, 0xCF2D, decimal) and up to 4096 bytes as hex, two digits per byte, groups separated by spaces, as in " +
		"write_memory: \"46 32\" or \"4632\"; it must not run past $FFFF, touch $D000-$DFFF or write $0000-$0001, " +
		"$2B-$2E, $C6 or $0277-$0280, which the system needs to start the program). For a BASIC program whose machine code another program loads: the " +
		"code is in memory when the program runs alone. An item that overlaps the program, touches $D000-$DFFF, or " +
		"is over 128 KiB in all is an error.",
	"items": obj(map[string]any{
		"target":  strProp("Target whose .prg output is loaded.", 100),
		"file":    strProp("Project-relative path of a .prg file.", maxPathArg),
		"address": addrProp("Address of a data item (with bytes)."),
		"bytes":   strProp("Bytes of a data item (with address): hex, two digits per byte, groups separated by spaces (\"46 32\" or \"4632\"), at most 4096 bytes.", 4*preload.MaxDataBytes),
	}),
}

// preloadSpecs checks the shape of the preload argument.
func preloadSpecs(items []preloadItem) ([]ide.PreloadSpec, error) {
	if len(items) > preload.MaxBlocks {
		return nil, fmt.Errorf("preload has %d items; the limit is %d", len(items), preload.MaxBlocks)
	}
	out := make([]ide.PreloadSpec, 0, len(items))
	for i, it := range items {
		data := it.Address != nil || it.Bytes != ""
		n := 0
		for _, set := range []bool{it.Target != "", it.File != "", data} {
			if set {
				n++
			}
		}
		if n != 1 {
			return nil, fmt.Errorf("preload[%d] needs exactly one of target, file and address with bytes", i)
		}
		if data {
			if it.Address == nil || it.Bytes == "" {
				return nil, fmt.Errorf("preload[%d]: address and bytes go together", i)
			}
			v, r := it.Address.parse(nil)
			if r != nil {
				return nil, fmt.Errorf("preload[%d]: %s", i, r.text)
			}
			out = append(out, ide.PreloadSpec{Data: true, Address: int(v), Bytes: it.Bytes})
			continue
		}
		out = append(out, ide.PreloadSpec{Target: it.Target, File: it.File})
	}
	return out, nil
}

// targetPreload builds what the target's `preload` key names and returns the
// blocks; output is the program that runs (checked for overlap).
func (s *Server) targetPreload(ctx context.Context, p *project.Project, target, output string) ([]preload.Block, *toolResult) {
	specs := ide.PreloadSpecs(p, target, nil)
	if len(specs) == 0 {
		return nil, nil
	}
	blocks, err := ide.ResolvePreload(ctx, p, target, specs, func(name string) (string, error) {
		w, r := s.openWith(ctx, name)
		if r != nil {
			return "", errors.New(r.text)
		}
		doc := w.Build(false)
		if !doc.OK {
			return "", fmt.Errorf("it does not build (%d problems)", len(doc.Problems))
		}
		return doc.Output, nil
	})
	if err == nil {
		if _, abs, perr := projectPath(p.Root, output); perr == nil {
			err = ide.CheckPreload(blocks, abs, target)
		}
	}
	if err != nil {
		return nil, errResult(cli.OneLine(err.Error(), 400))
	}
	return blocks, nil
}

// disk8Doc is the description of the disk8 argument of run and game_test.
const disk8Doc = "A disk image in drive 8 beside the program, for any kind of target (PRG, disk or cartridge): the name of a disk target " +
	"(built first) or a project-relative path to a .d64, .d71, .d81 or .g64 that exists (backslashes are fine; it must stay inside " +
	"the project). The program may write to it. Replaces the target's disk8 and drive8 keys in pagezero.toml, which apply when " +
	"this is left out. Refused when the program is itself a disk image in drive 8. VICE only. A reused VICE started with another " +
	"disk is replaced."
