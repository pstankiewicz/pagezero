package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"pagezero/internal/cli"
)

var toolBuild = &tool{
	name: "build", title: "Build a target",
	description: "Build a target of the project the way Build > Build does (incremental: it says up_to_date when nothing changed). " +
		"Returns ok, the output file, its size and load address, and the errors with file, line and column. Warnings come as " +
		"counts by kind (warning_summary) unless warnings is \"all\".",
	schema: obj(withProps(map[string]any{
		"target":  strProp("Target name. Default: the first target.", 100),
		"rebuild": boolProp("Build again even when nothing changed."),
		"profile": profileProp,
		"defines": definesProp,
	}, warnProps())),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target  string           `json:"target"`
			Rebuild bool             `json:"rebuild"`
			Profile string           `json:"profile"`
			Defines map[string]int64 `json:"defines"`
			warnOpts
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if r := a.check(); r != nil {
			return r
		}
		ws, r := s.openWith(ctx, a.Target)
		if r != nil {
			return r
		}
		if r := setProfile(ws, a.Profile); r != nil {
			return r
		}
		ws.SetDefines(a.Defines)
		doc := ws.Build(a.Rebuild)
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		m, err := docMap(doc)
		if err != nil {
			return errResult("Cannot encode the result.")
		}
		applyWarnings(m, doc.Problems, a.warnOpts)
		res := okResult(m)
		if !doc.OK {
			res.isError = false // a failed build is a result the agent works on
		}
		return res
	},
}

var toolTest = &tool{
	name: "test", title: "Run the 6502 unit tests",
	description: "Run the 6502 unit tests (the \"; @test\" comment lines of the assembler sources) on the built-in 6502 core, " +
		"without VICE, as pagezero test does. In a test, mem[addr]=bytes reads and writes memory as the CPU sees it (through the $01 banking: " +
		"under a visible ROM or the I/O area it reads the ROM or I/O byte); ram[addr]=bytes always reads or writes the RAM underneath. Returns the passed, failed and needs_rom counts, one row per test and the problems.",
	schema: obj(map[string]any{
		"target":  strProp("Target name. Default: every target that has an assembler source.", 100),
		"pattern": strProp("Run only the tests whose name contains this text (any case).", 200),
		"profile": profileProp,
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target  string `json:"target"`
			Pattern string `json:"pattern"`
			Profile string `json:"profile"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		ws, r := s.openWith(ctx, a.Target)
		if r != nil {
			return r
		}
		if r := setProfile(ws, a.Profile); r != nil {
			return r
		}
		doc := ws.Test(a.Target == "", a.Pattern)
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		return okResult(doc)
	},
}

// openWith is open with the context of the call as the context of the build
// and test code, so a cancelled call stops them.
func (s *Server) openWith(ctx context.Context, target string) (*cli.Workspace, *toolResult) {
	if strings.TrimSpace(target) != target || len(target) > 100 {
		return nil, errResult("Bad target name.")
	}
	env := s.cfg.Env
	env.Ctx = ctx
	if r := s.trust(); r != nil {
		return nil, r
	}
	ws, probs := cli.Open(s.cfg.Dir, target, env)
	if ws == nil {
		return nil, errResult(problemText(probs))
	}
	return ws, nil
}

// profileProp is the profile argument of build, test, run and game_test.
var profileProp = strProp("Build profile: \"debug\" or \"release\" (the project's profiles, with their defines). "+
	"Default: the project's default_profile (a run under the debugger uses debug).", 20)

// definesProp is the defines argument of build, run, listing and export_listing.
var definesProp = map[string]any{
	"type": "object",
	"description": "Numeric defines for this call only, e.g. {\"debug\": 0} for a release build in one call, without editing the source. " +
		"In structured BASIC each name must be a numeric const of the program (const debug = 1) and gets the value; " +
		"in assembler and C they are symbols (-D). They come on top of the profile's defines. " +
		"Values are whole numbers from -2147483648 to 2147483647, at most 32 names. Other languages take none. " +
		"The answer lists them under defines. Only the target asked for gets them, not the targets it needs. " +
		"The output file is the target's usual one: the next build without defines writes it again.",
	"additionalProperties": map[string]any{"type": "integer", "minimum": -2147483648, "maximum": 2147483647},
}

// setProfile applies the profile argument to the workspace; an unknown name
// is an error that lists the project's profiles.
func setProfile(ws *cli.Workspace, name string) *toolResult {
	if err := ws.SetProfile(name); err != nil {
		return errResult(cli.OneLine(err.Error(), 300))
	}
	return nil
}

func problemText(probs []cli.Problem) string {
	var b strings.Builder
	b.WriteString("The project cannot be used:\n")
	for i, p := range probs {
		if i == 20 {
			b.WriteString("... and more\n")
			break
		}
		b.WriteString(p.String() + "\n")
	}
	return strings.TrimSpace(b.String())
}
