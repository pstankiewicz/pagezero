package build

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"pagezero/internal/cart"
	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// Keys of the problems of a cartridge build that do not come from package
// cart (those use cart.Code); the UI translates them.
const (
	KeyCartRead  = "crt_input_read"
	KeyCartShort = "crt_input_short"
	KeyCartRange = "crt_input_range"
)

// CartResult describes the image of a cartridge build.
type CartResult struct {
	Kind  cart.Kind
	Banks int // banks that hold an input
	// Placements are the CPU addresses every input took, per bank, for the
	// memory map.
	Placements []cart.Placement
}

// buildCart builds the programs a cartridge target names, places them and the
// data files in the banks and writes the .crt image with the built-in writer.
// A program that fails to build leaves its diagnostics in res and the previous
// image, if any, untouched. The image is written to a temporary file next to the output and
// renamed over it; an output that is a symbolic link is refused.
//
// The result carries the merged debug information of the programs (see
// debuginfo.Merge); the memory map shows the inputs, not that information.
func buildCart(ctx context.Context, p *project.Project, t *project.Target, output string, opts Options, res *Result) error {
	res.Tool = "cart"
	key := strings.ToLower(t.Name)
	if opts.cartActive == nil {
		opts.cartActive = map[string]bool{}
	}
	if opts.cartActive[key] {
		return toolchain.NewKeyed(project.KeyNeedsCycle, t.Name, "build: targets need each other in a cycle through cartridge inputs: %s", t.Name)
	}
	opts.cartActive[key] = true
	defer delete(opts.cartActive, key)
	if err := refuseLink(output, t.Output); err != nil {
		return err
	}
	// The old image stays until a new one is renamed over it: a failed build
	// must not delete the last good cartridge.
	kind, ok := cart.ParseKind(t.CartType)
	if !ok {
		return toolchain.NewKeyed("crt_cfg_type", t.CartType, "build: unknown cartridge type %q", t.CartType)
	}
	b, err := cart.NewBuilder(kind, t.CartName)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}

	if t.EAPI != "" {
		abs, err := p.Resolve(t.EAPI)
		if err != nil {
			return fmt.Errorf("build: eapi %q: %w", t.EAPI, err)
		}
		img, err := readLimited(abs)
		if err != nil {
			res.addKeyed(KeyCartRead, t.EAPI+": "+err.Error(), fmt.Sprintf("cannot read %s: %v", t.EAPI, err))
			return nil
		}
		if err := b.PlaceEAPI(img); err != nil {
			res.addCartError(t.EAPI, err)
			return nil
		}
	}

	// A file input that is the output of another target is built first, so
	// the cartridge never takes an old copy of it (the same as needs).
	if r, err := buildPathProducers(ctx, p, t, opts); r != nil || err != nil {
		if r != nil {
			res.Diagnostics = append(res.Diagnostics, r.Diagnostics...)
			res.ToolOutput += r.ToolOutput
		}
		return err
	}

	// Build every program once, even when several inputs use it.
	built := map[string][]byte{}
	infos := map[string]*debuginfo.Info{}
	var parts []debuginfo.Part
	failed := false
	for _, in := range t.Chips {
		if in.Target == "" {
			continue
		}
		if _, done := built[in.Target]; done {
			continue
		}
		sub, err := Build(ctx, p, in.Target, opts)
		if err != nil {
			return fmt.Errorf("build: program %q: %w", in.Target, err)
		}
		res.Diagnostics = append(res.Diagnostics, sub.Diagnostics...)
		res.ToolOutput += sub.ToolOutput
		if !sub.OK {
			failed = true
			built[in.Target] = nil
			continue
		}
		data, err := readLimited(sub.Output)
		if err != nil {
			return fmt.Errorf("build: program %q: %w", in.Target, err)
		}
		built[in.Target] = data
		infos[in.Target] = sub.Debug
	}
	if failed {
		return nil
	}

	for _, in := range t.Chips {
		name := in.Target
		var data []byte
		isPRG := true
		if in.Target != "" {
			data = built[in.Target]
		} else {
			name = in.Path
			abs, err := p.Resolve(in.Path)
			if err != nil {
				return fmt.Errorf("build: file %q: %w", in.Path, err)
			}
			if data, err = readLimited(abs); err != nil {
				res.addKeyed(KeyCartRead, in.Path+": "+err.Error(), fmt.Sprintf("cannot read %s: %v", in.Path, err))
				failed = true
				continue
			}
			isPRG = strings.EqualFold(filepath.Ext(in.Path), ".prg")
		}
		addr := in.Address
		if isPRG {
			if len(data) < 2 {
				res.addKeyed(KeyCartShort, name, fmt.Sprintf("%s is not a PRG file (shorter than 2 bytes)", name))
				failed = true
				continue
			}
			load := int(data[0]) | int(data[1])<<8
			if addr == 0 {
				addr = load
			}
			if info := infos[in.Target]; in.Target != "" && info != nil && !sliced(in) {
				// The program's debug information, moved to where it sits.
				parts = append(parts, debuginfo.Part{Info: info, Bank: in.Bank, Shift: addr - load})
			}
			data = data[2:]
		} else if addr == 0 && !in.Spread {
			chip := in.Chip
			if chip == "" {
				chip = cart.ChipROML
			}
			start, _, _ := cart.Window(kind, chip)
			addr = start
		}
		if in.Offset > len(data) || in.Length > len(data)-in.Offset {
			res.addKeyed(KeyCartRange, fmt.Sprintf("%s: offset %d, length %d, %d bytes", name, in.Offset, in.Length, len(data)),
				fmt.Sprintf("%s: offset %d and length %d reach past the end of its %d bytes", name, in.Offset, in.Length, len(data)))
			failed = true
			continue
		}
		data = data[in.Offset:]
		if in.Length > 0 {
			data = data[:in.Length]
		}
		var err error
		if in.Spread {
			err = b.PlaceSpread(in.Bank, in.Chip, data, name)
		} else {
			err = b.Place(in.Bank, in.Chip, addr, data, name)
		}
		if err != nil {
			res.addCartError(name, err)
			failed = true
		}
	}
	if failed {
		return nil
	}
	c, err := b.Cartridge()
	if err != nil {
		res.addCartError(t.Name, err)
		return nil
	}
	img, err := cart.Write(c)
	if err != nil {
		res.addCartError(t.Name, err)
		return nil
	}
	// Read the image back: what we report is what is in the file.
	if _, err := cart.Read(img); err != nil {
		return fmt.Errorf("build: internal error, the image does not read back: %w", err)
	}
	if err := writeAtomic(output, img); err != nil {
		return fmt.Errorf("build: %s: %w", t.Output, err)
	}
	banks := map[int]bool{}
	places := b.Placements()
	for _, pl := range places {
		banks[pl.Bank] = true
	}
	res.OK = true
	res.Output = output
	res.Size = len(img)
	res.Banks = len(banks)
	// The debug information of the programs, so that breakpoints work in
	// their sources. See docs/cartridges.md for what it cannot tell.
	res.Debug = debuginfo.Merge(parts)
	res.Cart = &CartResult{Kind: kind, Banks: len(banks), Placements: places}
	return nil
}

// addKeyed adds an error that the UI shows in the user's language: key is the
// ID of the message, arg its value and msg the English text.
func (r *Result) addKeyed(key, arg, msg string) {
	r.Diagnostics = append(r.Diagnostics, toolchain.Diagnostic{
		File: project.FileName, Severity: toolchain.Error, Message: msg, Tool: r.Tool, Key: key, Arg: arg,
	})
}

// addCartError adds a problem of package cart, naming the input it is about.
func (r *Result) addCartError(input string, err error) {
	var ce *cart.Error
	if errors.As(err, &ce) {
		arg := input
		if ce.Arg != "" {
			arg += ": " + ce.Arg
		}
		r.addKeyed(string(ce.Code), arg, input+": "+ce.Error())
		return
	}
	r.addError(input + ": " + err.Error())
}

// sliced reports whether an input is a piece of its file, not the whole.
func sliced(in project.CartInput) bool { return in.Offset > 0 || in.Length > 0 || in.Spread }

// buildPathProducers builds, once each and before the cartridge, the other
// targets whose output file is named by a path input of t. It returns a
// result only when one of them failed (its diagnostics and a note).
func buildPathProducers(ctx context.Context, p *project.Project, t *project.Target, opts Options) (*Result, error) {
	done := map[string]bool{}
	for _, in := range t.Chips {
		if in.Path == "" {
			continue
		}
		for i := range p.Targets {
			o := &p.Targets[i]
			if o == t || o.Name == t.Name || o.Output == "" || done[o.Name] || !sameProjectPath(o.Output, in.Path) {
				continue
			}
			done[o.Name] = true
			if opts.needsDone[strings.ToLower(o.Name)] {
				continue // built by this build already (needs)
			}
			nested := opts
			nested.Defines = nil
			sub, err := Build(ctx, p, o.Name, nested)
			if err != nil {
				return nil, fmt.Errorf("build: %q makes %s: %w", o.Name, in.Path, err)
			}
			if !sub.OK {
				r := &Result{Diagnostics: append([]toolchain.Diagnostic(nil), sub.Diagnostics...), ToolOutput: sub.ToolOutput}
				r.addKeyed("bld_needs_failed", fmt.Sprintf("%q", o.Name), fmt.Sprintf("needed target %q failed to build", o.Name))
				return r, nil
			}
			if opts.needsDone != nil {
				opts.needsDone[strings.ToLower(o.Name)] = true
			}
		}
	}
	return nil, nil
}

// sameProjectPath compares two project-relative paths after cleaning them, the
// way the file system compares names.
func sameProjectPath(a, b string) bool {
	a, b = path.Clean(a), path.Clean(b)
	if project.FoldCase() {
		return strings.EqualFold(a, b)
	}
	return a == b
}
