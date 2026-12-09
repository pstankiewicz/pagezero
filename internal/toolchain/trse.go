package toolchain

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Turbo Rascal support. TRSE (GPL-3.0, github.com/leuat/TRSE) compiles .ras
// programs from the command line:
//
//	trse -cli op=project project=<file.trse> input_file=<main.ras>
//
// read from TRSE's own source (source/misc/cli.cpp, sourcebuilder.cpp):
//   - the parameters are name=value words (no spaces around "="); "op" and
//     "input_file" are required, "project" is the project file (an INI file
//     with at least "system = C64"), "settings" optionally names a trse.ini;
//     without it TRSE reads trse.ini of its settings folder, which exists
//     once TRSE has been started as a window at least once;
//   - the working directory is the project folder: units (@use) and
//     included files are looked for there, and input_file is relative to it;
//   - the program is written next to the source with the extension changed
//     (main.ras gives main.prg), with main.asm, and main.sym (VICE labels,
//     "al  $0810 .name") when the project says output_debug_symbols = 1;
//   - nothing is printed on success but "Compiling ..."; on failure the exit
//     status is 1 and the text holds "Error during parsing" (or "... build
//     (codegen) :"), optionally " in file : <name>", then "Fatal error  on
//     line: N" and the message on the next line; warnings read
//     "Warning at line N in file 'name': text".

// TRSE is the identifier of the TRSE toolchain (the diagnostic tool is
// "trse").
const TRSE Kind = "trse"

// TrseTools holds the resolved program of a TRSE build.
type TrseTools struct {
	Trse string // absolute path of the trse program
}

// TrseRequest describes one TRSE build.
type TrseRequest struct {
	// Root is the absolute project folder; TRSE runs in it.
	Root string
	// Source is the absolute main .ras file, inside Root.
	Source string
	// Output is the absolute path the program is moved to.
	Output string
	// ProjectFile is the absolute path of the .trse project file.
	ProjectFile string
	// Settings is the absolute path of a trse.ini to use, or empty for the
	// one TRSE finds itself.
	Settings string
}

// TrseFiles names the files a TRSE build writes next to the source.
type TrseFiles struct {
	Prg string
	Asm string
	Sym string
}

// TrseNames returns the files TRSE writes for a source.
func TrseNames(source string) TrseFiles {
	base := strings.TrimSuffix(source, filepath.Ext(source))
	return TrseFiles{Prg: base + ".prg", Asm: base + ".asm", Sym: base + ".sym"}
}

// TrseProjectText is the project file PageZero writes when the project has
// none: the C64 defaults of TRSE's own "c64_general" template (zero pages for
// pointers and the compiler's temporaries) with debug symbols on.
func TrseProjectText() string {
	return strings.Join([]string{
		"zeropages = ,$02,  $04,  $08,  $16,  $0B, $0D,  $10,  $12,  $22, $24,  $68",
		"temp_zeropages = ,$54,  $56,  $58,  $5A",
		"zeropages_userdefined = ,$5e, $5f, $60, $61, $62, $63",
		"zeropage_screenmemory = $fe",
		"zeropage_decrunch1 = $47",
		"zeropage_decrunch2 = $48",
		"zeropage_decrunch3 = $4A",
		"zeropage_decrunch4 = $4B",
		"pascal_settings_use_local_variables = 0",
		"system = C64",
		"main_ras_file = none",
		"zeropage_internal1 = $4C",
		"zeropage_internal2 = $4E",
		"zeropage_internal3 = $50",
		"zeropage_internal4 = $52",
		"machine_state = $35",
		"exomize_toggle = 0",
		"override_target_settings = 0",
		"output_debug_symbols = 1",
		"",
	}, "\n")
}

// PlanTrse builds the single step: trse in the project folder.
func PlanTrse(r TrseRequest, t TrseTools) (Plan, TrseFiles, error) {
	var zero TrseFiles
	switch {
	case t.Trse == "":
		return Plan{}, zero, errors.New("trse is missing")
	case !filepath.IsAbs(r.Root) || !filepath.IsAbs(r.Source) || !filepath.IsAbs(r.Output) || !filepath.IsAbs(r.ProjectFile):
		return Plan{}, zero, errors.New("paths must be absolute")
	}
	rel := func(p string) (string, error) {
		x, err := filepath.Rel(r.Root, p)
		if err != nil || x == ".." || strings.HasPrefix(x, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("%q is outside the project", filepath.Base(p))
		}
		x = filepath.ToSlash(x)
		// "name=value" words: a space, "=" or a leading "-" would be read
		// as something else
		if strings.ContainsAny(x, " =\t") || strings.HasPrefix(x, "-") {
			return "", fmt.Errorf("TRSE cannot take the path %q (spaces and = are not allowed)", x)
		}
		return x, nil
	}
	src, err := rel(r.Source)
	if err != nil {
		return Plan{}, zero, err
	}
	prj, err := rel(r.ProjectFile)
	if err != nil {
		return Plan{}, zero, err
	}
	args := []string{"-cli", "op=project", "project=" + prj, "input_file=" + src}
	if r.Settings != "" {
		if !filepath.IsAbs(r.Settings) || strings.ContainsAny(r.Settings, " =\t") {
			return Plan{}, zero, errors.New("the TRSE settings path cannot be used")
		}
		args = append(args, "settings="+r.Settings)
	}
	f := TrseNames(r.Source)
	a := Artifacts{PRG: r.Output, Labels: f.Sym}
	cmd := Command{Path: t.Trse, Args: args, Dir: r.Root, Tool: "trse"}
	return Plan{Kind: TRSE, Steps: []Command{cmd}, Artifacts: a, Dirs: []string{filepath.Dir(r.Output)}}, f, nil
}

// FinishTrse moves the program TRSE wrote into the output path.
func FinishTrse(f TrseFiles, output string) error {
	st, err := os.Stat(f.Prg)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("trse did not write %s", filepath.Base(f.Prg))
	}
	if filepath.Clean(f.Prg) == filepath.Clean(output) {
		return nil
	}
	if err := os.Rename(f.Prg, output); err != nil {
		return fmt.Errorf("cannot move %s to %s: %w", filepath.Base(f.Prg), filepath.Base(output), err)
	}
	return nil
}

// TrseParse reads the output of TRSE into diagnostics. main is the
// project-relative name of the main source, used for a message that names no
// file.
func TrseParse(output string, m Mapper, main string) []Diagnostic {
	c := collector{m: m, tool: "trse"}
	file := ""
	lines := splitLines(strings.ReplaceAll(output, " ", " "))
	for i := 0; i < len(lines) && !c.full(); i++ {
		line := strings.TrimSpace(stripANSI(lines[i]))
		switch {
		case strings.HasPrefix(line, "Error during"):
			file = ""
			if _, f, ok := strings.Cut(line, " in file : "); ok {
				file = strings.TrimSpace(f)
			}
		case strings.HasPrefix(line, "in file :"):
			file = strings.TrimSpace(strings.TrimPrefix(line, "in file :"))
		case strings.HasPrefix(line, "Fatal error") && strings.Contains(line, "on line:"):
			_, n, _ := strings.Cut(line, "on line:")
			ln, _ := strconv.Atoi(strings.TrimSpace(n))
			msg := ""
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(stripANSI(lines[j]))
				if t == "" {
					if msg != "" {
						break
					}
					continue
				}
				if strings.HasPrefix(t, "Fatal error") || strings.HasPrefix(t, "Error during") {
					break
				}
				if msg != "" {
					msg += " "
				}
				msg += t
				i = j
				if len(msg) > 400 {
					break
				}
			}
			if msg == "" {
				msg = "compile error"
			}
			f := file
			if f == "" {
				f = main
			}
			c.add(f, ln, 0, Error, msg)
			file = ""
		case strings.HasPrefix(line, "Warning"):
			rest := strings.TrimPrefix(line, "Warning")
			ln, f := 0, ""
			if r, ok := strings.CutPrefix(rest, " at line "); ok {
				k := 0
				for k < len(r) && r[k] >= '0' && r[k] <= '9' {
					k++
				}
				ln, _ = strconv.Atoi(r[:k])
				rest = strings.TrimLeft(r[k:], " ")
				if r2, ok := strings.CutPrefix(rest, "in file '"); ok {
					name, after2, ok := strings.Cut(r2, "'")
					if ok {
						f = name
						rest = after2
					}
				}
			}
			rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), ":"))
			if f == "" && ln > 0 {
				f = main
			}
			c.add(f, ln, 0, Warning, rest)
		}
	}
	return c.out
}
