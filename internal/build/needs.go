package build

import (
	"context"
	"fmt"
	"strings"

	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// needBuilt, when set by a test, is called with each needed target that built.
var needBuilt func(name string)

// buildNeeds builds the targets that the named target needs (the needs key),
// transitively and in dependency order, each once per top-level build. It
// returns a result only when a needed target failed: the result is the failed
// result of the named target, with the diagnostics of the needed one and a
// diagnostic that names it. Both nil means the target itself can be built.
func buildNeeds(ctx context.Context, p *project.Project, name string, opts *Options) (*Result, error) {
	order, err := p.NeedsOrder(name)
	if err != nil {
		if np, ok := err.(*project.NeedsProblem); ok {
			return nil, toolchain.NewKeyed(np.Key, np.Arg, "build: %s", np.Msg)
		}
		return nil, err
	}
	if len(order) == 0 {
		return nil, nil
	}
	if opts.needsDone == nil {
		opts.needsDone = map[string]bool{}
	}
	for _, n := range order {
		key := strings.ToLower(n)
		if opts.needsDone[key] {
			continue
		}
		// The needs of n are earlier in order, so the nested Build skips them.
		nested := *opts
		nested.Defines = nil // the overrides are for the target asked for
		sub, err := Build(ctx, p, n, nested)
		if err != nil {
			return nil, fmt.Errorf("build: needed target %q: %w", n, err)
		}
		if !sub.OK {
			res := &Result{Target: name, Profile: sub.Profile, Language: sub.Language, Tool: sub.Tool,
				Diagnostics: append([]toolchain.Diagnostic(nil), sub.Diagnostics...), ToolOutput: sub.ToolOutput}
			res.addKeyed("bld_needs_failed", fmt.Sprintf("%q", n), fmt.Sprintf("needed target %q failed to build", n))
			return res, nil
		}
		opts.needsDone[key] = true
		if needBuilt != nil {
			needBuilt(n)
		}
	}
	return nil, nil
}
