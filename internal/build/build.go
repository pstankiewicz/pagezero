// Package build builds one target of a project: it picks the language and the
// assembler, runs the external tool (or a built-in compiler plugged in through
// the Compiler interface), collects diagnostics and returns the output.
//
// Programs come from the user's settings only. Every path from the project
// file is confined to the project folder again here (symbolic links can change
// after the project was loaded) before anything is run or written.
package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"pagezero/internal/fsutil"
	"pagezero/internal/guest"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"pagezero/internal/debuginfo"
	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Errors returned by Build. They mean the build could not be attempted; a
// build that ran and failed is a Result with OK == false.
var (
	ErrNoCompiler  = errors.New("no compiler is available for this language")
	ErrToolMissing = errors.New("assembler is not available")
	ErrNoAssembler = errors.New("cannot tell which assembler to use")
	// ErrNeedsTrust means the build was not started: KickAssembler runs the
	// Java plugins a source names, so it builds only in a folder the user
	// trusts (Options.Trusted).
	ErrNeedsTrust = errors.New("KickAssembler can run code from the project and this folder is not trusted")
	// ErrCompilerMissing means the chosen C compiler is not installed (or not
	// set in the settings).
	ErrCompilerMissing = errors.New("C compiler is not available")
)

// Compiler is a built-in compiler for a language (BASIC V2, structured BASIC).
// Implementations live outside this package and are registered in
// Options.Compilers.
type Compiler interface {
	Compile(ctx context.Context, req CompileRequest) (CompileResult, error)
}

// CompileRequest is what a Compiler gets.
type CompileRequest struct {
	Project  *project.Project
	Target   project.Target
	Machine  machine.Profile
	Profile  string
	Language project.Language
	Sources  []string // absolute, confined to the project folder
	Output   string   // absolute .prg path, confined to the project folder
	Defines  map[string]int64
	// Overrides are the defines of this build alone (Options.Defines).
	// A compiler that takes them must report one it cannot use.
	Overrides map[string]int64
	Debug     bool
}

// CompileResult is what a Compiler returns. Diagnostics use project-relative
// slash paths. The compiler writes the PRG to CompileRequest.Output.
type CompileResult struct {
	Diagnostics []toolchain.Diagnostic
	Artifacts   toolchain.Artifacts
	// Debug is the debug information of the compiler's output (BASIC lines to
	// source lines); nil when the compiler has none.
	Debug *debuginfo.Info
	// Dialect is the ID of the BASIC dialect the source was built in, "" for
	// BASIC V2 and every other language.
	Dialect string
	// Listing is the numbered BASIC listing of a structured BASIC build.
	Listing string
	// BasicMemory is the memory estimate of a BASIC V2 build for the C64; nil
	// for every other build.
	BasicMemory *BasicMemory
}

// BasicMemory is the build-time estimate of the memory of a BASIC program, in
// bytes (see basic.EstimateMemory). Strings are not counted.
type BasicMemory struct {
	Program   int `json:"program"`
	Variables int `json:"variables"`
	Arrays    int `json:"arrays"`
	// Free is the room left; negative when the program does not fit.
	Free int `json:"free"`
	// Limit is the room: the top of BASIC minus the load address (38911 by
	// default).
	Limit int `json:"limit"`
	// Unknown names the arrays whose DIM sizes are not constants; their
	// elements are not counted.
	Unknown []string `json:"unknown"`
	// TopAssumed is true when the program changes the top of BASIC in a way
	// the build cannot read, so Limit assumes the default.
	TopAssumed bool `json:"top_assumed,omitempty"`
	// TopMoved is true when the program moves the top of BASIC (POKE 55,56
	// with constants); Limit uses the new top.
	TopMoved bool `json:"top_moved,omitempty"`
	// StringsCounted is always false: string data is not in the estimate.
	StringsCounted bool `json:"strings_counted"`
}

// Options controls a build.
type Options struct {
	Settings settings.Settings
	// vars is what the variables pre-step made (set by Build).
	vars *VarsResult
	// needsDone holds the needed targets already built by this build, so a
	// target several others need is built once (see buildNeeds).
	needsDone map[string]bool
	// cartActive holds the cartridge targets being built, to refuse a
	// cartridge whose file inputs lead back to itself (see buildCart).
	cartActive map[string]bool
	// Profile is "debug" or "release"; empty uses the project's default.
	Profile string
	// Defines are numeric symbols for this build alone, on top of the
	// profile's: they replace the const of the same name of a structured
	// BASIC program (which must have it) and are -D symbols of an assembler
	// or C target. Only the target asked for gets them, not the targets it
	// needs. See checkDefines for the limits.
	Defines map[string]int64
	// Timeout bounds the external tools (default toolchain.DefaultTimeout).
	Timeout time.Duration
	// Compilers are the built-in compilers by language.
	Compilers map[project.Language]Compiler
	// Trusted says that the user trusts the project folder (see
	// settings.Trust). Without it a build that can run code from the project,
	// KickAssembler's, is refused with ErrNeedsTrust. The other assemblers
	// and compilers do not run the project's code and are not gated.
	Trusted bool
	// Programs overrides the programs resolved from Settings (for tests).
	Programs *toolchain.Programs
	// Prog8Tools overrides the programs of a Prog8 build (for tests).
	Prog8Tools *toolchain.Prog8Tools
	// TrseTools overrides the program of a TRSE build (for tests).
	TrseTools *toolchain.TrseTools
	// MoSpeedTools overrides the programs of a MOSpeed build (for tests).
	MoSpeedTools *toolchain.MoSpeedTools
	// Incremental skips a target whose inputs did not change since its last
	// successful build (Result.Skipped); see incr.go. Off by default, so a
	// plain Build always runs the tools.
	Incremental bool
	// Rebuild builds even when the inputs did not change (the cache is
	// refreshed afterwards). It only matters with Incremental.
	Rebuild bool
}

// Result describes a finished build.
type Result struct {
	Target  string
	Profile string
	// Defines are the overrides this build used (Options.Defines); nil
	// when it had none.
	Defines map[string]int64
	// Language is the language the target was built as: basic, sbasic or
	// asm (never auto).
	Language project.Language
	// Dialect is the ID of the BASIC dialect of a "basic" build when it is
	// not BASIC V2 ("simons", "tsb", "tsbneo"): the program needs that
	// extension to run.
	Dialect     string
	Output      string // absolute path of the PRG; set when OK
	LoadAddress uint16
	Size        int // bytes of the PRG file (of the image for a disk target)
	// PackTool is the packer that packed the PRG ("" when none ran);
	// PackedFrom and PackedTo are the sizes of the PRG before and after
	// (Size equals PackedTo).
	PackTool   string
	PackedFrom int
	PackedTo   int
	// Skipped says the target was up to date: nothing was run and the files
	// of the earlier build were reused (see Options.Incremental).
	Skipped bool
	// Files and BlocksFree describe a disk target's image.
	Files int
	// Loader is the IRQ loader that wrote a disk target ("spindle"); the run
	// then needs true drive emulation.
	Loader     string
	BlocksFree int
	// Banks and Cart describe a cartridge target's image.
	Banks int
	Cart  *CartResult
	// Guest is set by a build of a language that runs inside the emulator
	// (durexForth): what the IDE does after the build to run the disk.
	Guest       *guest.Run
	OK          bool
	Tool        string // assembler or compiler used
	Diagnostics []toolchain.Diagnostic
	Artifacts   toolchain.Artifacts
	// Debug is the address-to-source information of a successful build,
	// read from what the tool wrote (listing, labels, debug file) or from the
	// built-in compiler's line table; nil when the build failed or the tool
	// gives none (DASM). Problems reading the tool's files are in
	// Debug.Warnings.
	Debug *debuginfo.Info
	// Listing is the numbered BASIC listing a structured BASIC build made
	// ("" for other builds, or when it is over 1 MiB): run time errors name
	// its lines.
	Listing string
	// BasicMemory is the memory estimate of a BASIC V2 build for the C64 (nil
	// otherwise).
	BasicMemory *BasicMemory
	ToolOutput  string // raw output of the tools, bounded
	Duration    time.Duration
}

// HasErrors reports whether any diagnostic is an error.
func (r *Result) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == toolchain.Error {
			return true
		}
	}
	return false
}

// ResolvePrograms finds the external programs named in the user's settings
// (or in PATH by plain name). Programs that cannot be found stay empty.
func ResolvePrograms(s settings.Settings) toolchain.Programs {
	t := s.Tools
	find := func(explicit, name string) string {
		p, err := settings.Resolve(explicit, name)
		if err != nil {
			return ""
		}
		return p
	}
	p := toolchain.Programs{
		Acme:    find(t.Acme, "acme"),
		Tass64:  find(t.Tass64, "64tass"),
		Java:    find(t.Java, "java"),
		Ca65:    find(t.Ca65, "ca65"),
		Ld65:    find(t.Ld65, "ld65"),
		Dasm:    find(t.Dasm, "dasm"),
		CC65:    find(t.CC65, "cc65"),
		Oscar64: find(t.Oscar64, "oscar64"),
		LLVMMOS: find(t.LLVMMOS, "mos-c64-clang"),
	}
	if t.KickAssJar != "" && filepath.IsAbs(t.KickAssJar) {
		if st, err := os.Stat(t.KickAssJar); err == nil && !st.IsDir() {
			p.KickAssJar = t.KickAssJar
		}
	}
	p.CC65Home = toolchain.FindCC65Home(t.CC65Home, p.Ca65)
	return p
}

// Build builds the named target. A project with a vars.toml first allocates
// its variables and writes the include files (see vars.go); mistakes in the
// file stop the build, its warnings join the result.
func Build(ctx context.Context, p *project.Project, targetName string, opts Options) (*Result, error) {
	stop, vd, vars := varsStep(p, opts.Settings)
	if stop {
		return &Result{Target: targetName, Diagnostics: vd}, nil
	}
	opts.vars = vars
	if res, err := buildNeeds(ctx, p, targetName, &opts); res != nil || err != nil {
		if res != nil && len(vd) > 0 {
			res.Diagnostics = append(vd, res.Diagnostics...)
		}
		return res, err
	}
	res, err := buildTarget(ctx, p, targetName, opts)
	if res != nil && len(vd) > 0 {
		res.Diagnostics = append(vd, res.Diagnostics...)
	}
	return res, err
}

func buildTarget(ctx context.Context, p *project.Project, targetName string, opts Options) (*Result, error) {
	start := time.Now()
	t, ok := p.Target(targetName)
	if !ok {
		return nil, toolchain.NewKeyed("bld_no_target", fmt.Sprintf("%q", targetName), "build: no target %q", targetName)
	}
	prof := opts.Profile
	if prof == "" {
		prof = p.DefaultProfile
	}
	profile, ok := p.Profiles[prof]
	if !ok {
		return nil, toolchain.NewKeyed("bld_profile", fmt.Sprintf("%q", prof), "build: unknown profile %q", prof)
	}
	mach, ok := p.MachineProfile()
	if !ok {
		return nil, toolchain.NewKeyed("bld_machine", fmt.Sprintf("%q", p.Machine), "build: unknown machine %q", p.Machine)
	}

	// The files the project exports from its CharPad files come first: the
	// sources include them, and the incremental key hashes them.
	if diags := RegenerateTiles(p); len(diags) > 0 {
		return &Result{Target: t.Name, Profile: prof, Diagnostics: diags, Duration: time.Since(start)}, nil
	}

	sources := make([]string, len(t.Sources))
	for i, s := range t.Sources {
		abs, err := p.Resolve(s)
		if err != nil {
			return nil, fmt.Errorf("build: source %q: %w", s, err)
		}
		if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() {
			return nil, toolchain.NewKeyed("bld_source_file", fmt.Sprintf("%q", s), "build: source %q is not a file", s)
		}
		sources[i] = abs
	}
	output, err := p.Resolve(t.Output)
	if err != nil {
		return nil, fmt.Errorf("build: output %q: %w", t.Output, err)
	}

	res := &Result{Target: t.Name, Profile: prof}
	lang := t.Language
	if lang == project.LangAuto {
		lang = languageOf(sources[0])
	}
	res.Language = lang
	if err := rejectMoSpeed(t, lang); err != nil {
		return nil, err
	}
	if err := checkDefines(opts.Defines, lang); err != nil {
		return nil, err
	}
	if len(opts.Defines) > 0 {
		res.Defines = opts.Defines
		// The profile as this build sees it: the incremental key and the
		// assembler and C builds take the merged defines.
		merged := make(map[string]int64, len(profile.Defines)+len(opts.Defines))
		for k, v := range profile.Defines {
			merged[k] = v
		}
		for k, v := range opts.Defines {
			merged[k] = v
		}
		profile = project.Profile{Defines: merged}
	}
	// C builds for the X16 too, with cc65's cx16 target (see buildC).
	cOK := lang == project.LangC && mach.ID == "x16"
	if !mach.IsC64() && !cOK && (lang == project.LangC || lang == project.LangProg8 || lang == project.LangCart || lang == project.LangForth || lang == project.LangLogo || lang == project.LangComal || lang == project.LangPascal) {
		return nil, toolchain.NewKeyed("bld_c64_only", string(lang), "build: language %q builds for the C64 only, not for the %s", lang, mach.Name)
	}
	debug := prof == project.ProfileDebug
	if lang == project.LangDisk {
		if err := buildDisk(ctx, p, t, output, opts, res); err != nil {
			return nil, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}

	if lang == project.LangLogo {
		if err := buildLogo(ctx, p, t, sources, output, res); err != nil {
			return nil, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}

	if lang == project.LangForth {
		if err := buildForth(ctx, p, t, sources, output, res); err != nil {
			return nil, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}

	if lang == project.LangPascal {
		if err := buildPascal(ctx, p, t, sources, output, res); err != nil {
			return nil, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}

	if lang == project.LangComal {
		if err := buildComal(ctx, p, t, sources, output, res); err != nil {
			return nil, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}

	if lang == project.LangCart {
		if err := buildCart(ctx, p, t, output, opts, res); err != nil {
			return nil, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}

	var inc *incr
	if opts.Incremental && cacheable(lang) {
		if in := newIncr(p, t, lang, prof, profile, sources, output, debug, opts); in.ok {
			inc = in
			if in.restore(opts, res, output) {
				attachDebug(p, lang, sources, output, debug, res)
				stampSources(p, res.Debug)
				res.Duration = time.Since(start)
				return res, nil
			}
			// restore may have filled parts of res before it gave up.
			*res = Result{Target: t.Name, Profile: prof, Language: lang, Defines: res.Defines}
		}
	}

	// Remove a stale output so that its presence proves this build wrote it.
	if err := os.Remove(output); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, replaceErr(t.Output, err)
	}

	switch lang {
	case project.LangBASIC, project.LangSBASIC:
		if lang == project.LangBASIC && t.Compiler == project.CompilerMoSpeed {
			if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
				return nil, fmt.Errorf("build: %w", err)
			}
			if err := buildMoSpeed(ctx, p, t, sources, output, debug, opts, res); err != nil {
				return nil, err
			}
			break
		}
		c := opts.Compilers[lang]
		if c == nil {
			return nil, &toolchain.Keyed{Key: "bld_no_compiler", Arg: string(lang), Msg: fmt.Sprintf("%v: %s", ErrNoCompiler, lang), Cause: ErrNoCompiler}
		}
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			return nil, fmt.Errorf("build: %w", err)
		}
		cr, err := c.Compile(ctx, CompileRequest{
			Project: p, Target: *t, Machine: mach, Profile: prof, Language: lang,
			Sources: sources, Output: output, Defines: profile.Defines, Overrides: opts.Defines, Debug: debug,
		})
		if err != nil {
			return nil, fmt.Errorf("build: %s compiler: %w", lang, err)
		}
		res.Tool = string(lang)
		res.Diagnostics = cr.Diagnostics
		res.Artifacts = cr.Artifacts
		res.Debug = cr.Debug
		res.Dialect = cr.Dialect
		res.Listing = cr.Listing
		res.BasicMemory = cr.BasicMemory
	case project.LangC:
		if err := buildC(ctx, p, t, sources, output, profile.Defines, debug, opts, res); err != nil {
			return nil, err
		}
	case project.LangProg8:
		if err := buildProg8(ctx, p, t, sources, output, opts, res); err != nil {
			return nil, err
		}
	case project.LangTrse:
		if err := buildTrse(ctx, p, t, sources, output, opts, res); err != nil {
			return nil, err
		}
	default:
		if err := buildAsm(ctx, p, t, sources, output, profile.Defines, debug, opts, res); err != nil {
			return nil, err
		}
	}

	finishOutput(res, output)
	if res.OK && t.Pack != "" {
		if err := packStep(ctx, p, t, lang, output, opts, res); err != nil {
			return nil, err
		}
	}
	attachDebug(p, lang, sources, output, debug, res)
	if !res.OK {
		res.Debug = nil
	}
	if (lang == project.LangASM || lang == project.LangC) && res.OK && ctx.Err() == nil {
		res.Diagnostics = append(res.Diagnostics, machineDiagnostics(p, t, lang, sources)...)
	}
	if inc != nil {
		inc.store(res, opts, output)
	}
	stampSources(p, res.Debug)
	res.Duration = time.Since(start)
	return res, nil
}

// attachDebug reads the debug information a successful build left in files.
func attachDebug(p *project.Project, lang project.Language, sources []string, output string, debug bool, res *Result) {
	if res.OK && lang == project.LangProg8 {
		res.Debug = prog8DebugInfo(p, res.Artifacts, filepath.Dir(sources[0]))
	} else if res.OK && lang == project.LangTrse {
		res.Debug = trseDebugInfo(p, res.Artifacts, filepath.Dir(sources[0]))
	} else if res.OK && res.Debug == nil && lang != project.LangBASIC && lang != project.LangSBASIC {
		dir := filepath.Dir(sources[0])
		if toolchain.Kind(res.Tool) == toolchain.ZPAsm {
			dir = p.Root // zpasm writes project-relative paths
		}
		res.Debug = debugInfoFor(p, toolchain.Kind(res.Tool), res.Artifacts, dir)
		if lang == project.LangC && res.Debug != nil && res.Tool == string(toolchain.LLVMMOS) && debug && res.Artifacts.ELF == "" {
			res.Debug.Warnings = append(res.Debug.Warnings, "llvm-mos did not leave an ELF file next to "+filepath.Base(output)+": no source lines")
		}
	}
}

func languageOf(path string) project.Language {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bas", ".sbs", ".tsb":
		return project.LangBASIC
	case ".sbas":
		return project.LangSBASIC
	case ".c", ".cc", ".cpp", ".cxx":
		return project.LangC
	case ".p8":
		return project.LangProg8
	case ".fs", ".fth", ".4th":
		return project.LangForth
	case ".lgo", ".logo":
		return project.LangLogo
	case ".cml":
		return project.LangComal
	case ".pas":
		return project.LangPascal
	case ".ras":
		return project.LangTrse
	}
	return project.LangASM
}

// maxPRG is the largest PRG file: a 2-byte load address and 64 KB.
const maxPRG = 2 + 0x10000

// finishOutput decides success: no error diagnostics and a sane PRG written.
func finishOutput(res *Result, output string) {
	res.OK = !res.HasErrors()
	st, err := os.Stat(output)
	switch {
	case err != nil || !st.Mode().IsRegular():
		if res.OK {
			res.addKeyed("bld_no_output", filepath.Base(output), "the build did not write "+filepath.Base(output))
		}
		res.OK = false
		return
	case st.Size() < 2 || st.Size() > maxPRG:
		res.addKeyed("bld_output_size", fmt.Sprint(st.Size()), fmt.Sprintf("the output is %d bytes, not a PRG file (2 to %d bytes)", st.Size(), maxPRG))
		res.OK = false
		return
	}
	res.Size = int(st.Size())
	if !res.OK {
		return
	}
	f, err := fsutil.OpenRegular(output)
	if err == nil {
		var hdr [2]byte
		if _, err = io.ReadFull(f, hdr[:]); err == nil {
			res.LoadAddress = uint16(hdr[0]) | uint16(hdr[1])<<8
		}
		f.Close()
	}
	res.Output = output
}

func (r *Result) addError(msg string) {
	r.Diagnostics = append(r.Diagnostics, toolchain.Diagnostic{Severity: toolchain.Error, Message: msg, Tool: r.Tool})
}

func buildAsm(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string,
	defines map[string]int64, debug bool, opts Options, res *Result) error {

	programs := opts.Programs
	if programs == nil {
		pr := ResolvePrograms(opts.Settings)
		programs = &pr
	}
	kind, err := chooseAssembler(t, sources[0], opts.Settings, *programs)
	if err != nil {
		return err
	}
	if kind == toolchain.KickAss && !opts.Trusted {
		return ErrNeedsTrust
	}
	// ca65 links with cc65's C64 or X16 layout ($0801); no MEGA65 layout
	// was checked, so a MEGA65 target is refused rather than built at the
	// wrong address.
	if kind == toolchain.CA65 && MachineCPU(p) == toolchain.CPU45GS02 {
		return toolchain.NewKeyed("bld_c64_only", "ca65", "build: ca65 is not set up for the MEGA65 (its layouts load at $0801)")
	}
	if kind.IsBuiltin() {
		return buildZPAsm(ctx, p, kind, t, sources, output, defines, res)
	}
	adapter, _ := toolchain.ByKind(kind)
	if len(sources) > 1 && kind != toolchain.CA65 {
		return oneSourceErr(adapter.Name(), t.Name, len(sources))
	}
	req := toolchain.Request{
		Root: p.Root, Sources: sources, Output: output, Defines: defines,
		DebugInfo: debug, FoldCase: project.FoldCase(), CPU: MachineCPU(p),
	}
	plan, err := adapter.Plan(req, *programs)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrToolMissing, err)
	}
	// Everything the tool will write or create must stay inside the project.
	for _, f := range append(artifactPaths(plan.Artifacts), plan.Dirs...) {
		if err := confine(p, f); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	res.Tool = string(kind)
	res.Artifacts = plan.Artifacts

	run, err := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout})
	res.ToolOutput = run.Output()
	m := toolchain.NewMapper(p.Root, filepath.Dir(sources[0]), project.FoldCase())
	res.Diagnostics = toolchain.Diagnostics(adapter, run, m)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if !run.OK && !res.HasErrors() {
		res.addError(failureText(run))
	}
	return nil
}

// chooseAssembler decides which assembler builds a target. An assembler
// named in the project wins. Otherwise the source says which one it is
// written for: ACME and 64tass sources use the installed tool, and the
// built-in zpasm (in the dialect the source is written in) when the tool is
// not available. A source that gives no hint uses the default assembler of
// the settings, and zpasm when there is none.
func chooseAssembler(t *project.Target, entry string, s settings.Settings, p toolchain.Programs) (toolchain.Kind, error) {
	if t.Assembler != "auto" {
		k, ok := toolchain.ParseKind(t.Assembler)
		if !ok {
			return "", toolchain.NewKeyed("bld_assembler", fmt.Sprintf("%q", t.Assembler), "build: unknown assembler %q", t.Assembler)
		}
		return k, nil
	}
	var head []byte
	if f, err := fsutil.OpenRegular(entry); err == nil {
		head, _ = io.ReadAll(io.LimitReader(f, 32*1024))
		f.Close()
	}
	k := toolchain.Detect(string(head), strings.ToLower(filepath.Ext(entry)))
	switch k {
	case toolchain.ACME, toolchain.Tass64:
		for _, a := range toolchain.Available(p) {
			if a == k {
				return k, nil
			}
		}
		if k == toolchain.ACME {
			return toolchain.ZPAsmACME, nil
		}
		return toolchain.ZPAsm64tass, nil
	case "":
	default:
		return k, nil
	}
	if d := s.Tools.DefaultAssembler; d != "" && d != "auto" {
		if k, ok := toolchain.ParseKind(d); ok {
			return k, nil
		}
	}
	return toolchain.ZPAsm, nil
}

func artifactPaths(a toolchain.Artifacts) []string {
	var out []string
	for _, f := range []string{a.PRG, a.Labels, a.Listing, a.Symbols, a.DebugInfo, a.Map, a.ELF} {
		if f != "" {
			out = append(out, f)
		}
	}
	return append(out, a.Asm...)
}

// confine checks that an absolute path lies inside the project folder with
// symbolic links resolved.
func confine(p *project.Project, abs string) error {
	rel, ok := p.Rel(abs)
	if !ok {
		return toolchain.NewKeyed("bld_outside", abs, "%q is outside the project folder", abs)
	}
	// Side files are named after the output; only their location matters, so
	// check the directory part with the project's own rules.
	if _, err := p.Resolve(rel); err != nil {
		return err
	}
	return nil
}

// cleanToolLine makes a line a tool printed fit a message: invalid UTF-8
// and control characters (escape sequences too) are dropped, and the text is
// cut after max bytes on a character boundary.
func cleanToolLine(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' || r == 0x7f || r >= 0x80 && r < 0xa0 {
			return -1
		}
		return r
	}, s)
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func failureText(r toolchain.Result) string {
	for _, st := range r.Steps {
		if st.Skipped || st.ExitCode == 0 {
			continue
		}
		line := ""
		for _, l := range strings.Split(strings.ReplaceAll(st.Output, "\r", ""), "\n") {
			if strings.TrimSpace(l) != "" {
				line = strings.TrimSpace(l)
			}
		}
		line = cleanToolLine(line, 300)
		return fmt.Sprintf("%s exited with status %d: %s", st.Command.Tool, st.ExitCode, line)
	}
	return "the build failed"
}
