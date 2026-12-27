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
	Address *int   `json:"address"`
	Bytes   string `json:"bytes"`
}

// preloadProp is the schema of run's preload argument.
var preloadProp = map[string]any{
	"type": "array", "maxItems": preload.MaxBlocks,
	"description": "PRGs put into RAM at their load addresses after the machine's reset and before the program starts, " +
		"besides the targets of the run target's `preload` key in pagezero.toml. Each item is {target} (built first), " +
		"{file} (a project-relative .prg path) or {address, bytes} (data only: address 0 to 65535 and up to 4096 bytes " +
		"as two hex digits each, separated by spaces, such as {\"address\": 53037, \"bytes\": \"46 32\"}; it must not run past " +
		"$FFFF or touch $D000-$DFFF). For a BASIC program whose machine code another program loads: the " +
		"code is in memory when the program runs alone. An item that overlaps the program, touches $D000-$DFFF, or " +
		"is over 128 KiB in all is an error.",
	"items": obj(map[string]any{
		"target":  strProp("Target whose .prg output is loaded.", 100),
		"file":    strProp("Project-relative path of a .prg file.", maxPathArg),
		"address": intProp("Address of a data item (with bytes).", 0, 0xFFFF),
		"bytes":   strProp("Bytes of a data item (with address): two hex digits per byte, separated by spaces, at most 4096 bytes.", 4*preload.MaxDataBytes),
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
			out = append(out, ide.PreloadSpec{Data: true, Address: *it.Address, Bytes: it.Bytes})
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
