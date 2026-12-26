package mcp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/project"
)

// targetIsBasic reports whether a target is interpreted BASIC or structured
// BASIC: by its language, or for "auto" by the extension of its source. A
// target compiled with MOSpeed is machine code and does not count.
func targetIsBasic(t *project.Target) bool {
	if t.Compiler == project.CompilerMoSpeed {
		return false
	}
	switch t.Language {
	case project.LangBASIC, project.LangSBASIC:
		return true
	case project.LangAuto, "":
		if len(t.Sources) == 0 {
			return false
		}
		switch strings.ToLower(filepath.Ext(t.Sources[0])) {
		case ".bas", ".sbs", ".tsb", ".sbas":
			return true
		}
	}
	return false
}

// basicTargetNames lists the BASIC targets of the project in file order.
func basicTargetNames(p *project.Project) []string {
	var names []string
	for i := range p.Targets {
		if targetIsBasic(&p.Targets[i]) {
			names = append(names, p.Targets[i].Name)
		}
	}
	return names
}

// targetList words every target with its language: main (sbasic), game (asm).
func targetList(p *project.Project) string {
	parts := make([]string, 0, len(p.Targets))
	for i, t := range p.Targets {
		if i == 12 {
			parts = append(parts, "...")
			break
		}
		lang := string(t.Language)
		if t.Language == project.LangAuto || t.Language == "" {
			lang = "auto"
			if len(t.Sources) > 0 {
				if ext := strings.ToLower(filepath.Ext(t.Sources[0])); ext != "" {
					lang = "auto, " + ext
				}
			}
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", cli.OneLine(t.Name, 40), cli.OneLine(lang, 30)))
	}
	return strings.Join(parts, ", ")
}

// openBasic is openWith for a call that needs a BASIC or structured BASIC
// target. With no target it takes the first BASIC target, not the first
// target; the errors name the targets and the kind that is needed.
func (s *Server) openBasic(ctx context.Context, target string) (*cli.Workspace, *toolResult) {
	ws, r := s.openWith(ctx, target)
	if r != nil {
		return nil, r
	}
	p := ws.Project()
	if t, ok := p.Target(ws.Target()); ok && targetIsBasic(t) {
		return ws, nil
	}
	names := basicTargetNames(p)
	{
		for i := range p.Targets {
			if t := &p.Targets[i]; t.Compiler == project.CompilerMoSpeed && (target == "" && len(names) == 0 || t.Name == target) {
				return nil, errResult("Target " + cli.OneLine(t.Name, 40) + " compiles BASIC to machine code with MOSpeed; this call needs interpreted BASIC or structured BASIC.")
			}
		}
	}
	switch {
	case len(names) == 0:
		return nil, errResult("This call needs a BASIC or structured BASIC target; the project has none. Targets: " + targetList(p) + ".")
	case target != "":
		return nil, errResult(fmt.Sprintf("Target %q is not BASIC, and this call needs a BASIC or structured BASIC target. BASIC targets: %s; pass target %q.",
			cli.OneLine(target, 40), strings.Join(names, ", "), names[0]))
	}
	return s.openWith(ctx, names[0])
}

// openBasicIf is openBasic when need is set. Otherwise the BASIC lines are
// only a wish: with no target it still takes the first BASIC target when the
// project has one, and any other case is openWith.
func (s *Server) openBasicIf(ctx context.Context, target string, need, wish bool) (*cli.Workspace, *toolResult) {
	if need {
		return s.openBasic(ctx, target)
	}
	if wish && target == "" {
		if ws, r := s.openBasic(ctx, ""); r == nil {
			return ws, nil
		}
	}
	return s.openWith(ctx, target)
}
