package foreignproj

import (
	"encoding/binary"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The C64 Studio file format (Georg Rottensteiner, MIT licence), from
// C64Studio/Project/Solution.cs, Project.cs and Common/Common/FileChunk.cs:
// a file is a sequence of chunks, each u16 type, u32 size, data (little
// endian). A string is u32 length and UTF-8 bytes. A solution (.s64) holds
// SOLUTION_INFO and one SOLUTION_PROJECT chunk (a relative path) per project;
// a project (.c64) holds PROJECT, PROJECT_ELEMENT (one per file or folder)
// and PROJECT_CONFIG chunks.

const (
	chSolution        = 0x0400
	chSolutionProject = 0x0402
	chProject         = 0x1000
	chElement         = 0x1001
	chElementData     = 0x1002
	chElementPerCfg   = 0x1004
	chConfig          = 0x1100

	maxChunks   = 200000
	maxElements = MaxFiles
	maxConfigs  = 64
)

// C64 Studio element types (ProjectElement.ElementType).
const (
	etASM = 1 + iota
	etSprite
	etCharset
	etBASIC
	etGraphicScreen
	etCharScreen
	etMap
	etFolder
	etSolution
	etProject
	etDisasm
	etBinary
	etMedia
	etValueTable
	etText
	etPath
)

// C64 Studio assembler types (Types.AssemblerType).
const (
	asmAuto = iota
	asmC64Studio
	asmPDS
	asmDASM
	asmC64ASM
	asmCBMPrg
	asmTASM
	asmKick
	asmACME
	asmTMP
)

type reader struct {
	b   []byte
	pos int
	bad bool
}

func (r *reader) u32() uint32 {
	if r.pos+4 > len(r.b) {
		r.bad = true
		r.pos = len(r.b)
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.pos:])
	r.pos += 4
	return v
}

func (r *reader) i32() int { return int(int32(r.u32())) }

func (r *reader) u16() uint16 {
	if r.pos+2 > len(r.b) {
		r.bad = true
		r.pos = len(r.b)
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.pos:])
	r.pos += 2
	return v
}

func (r *reader) str() string {
	n := r.u32()
	if uint64(n) > uint64(len(r.b)-r.pos) || n > 1<<16 {
		r.bad = true
		r.pos = len(r.b)
		return ""
	}
	s := string(r.b[r.pos : r.pos+int(n)])
	r.pos += int(n)
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "?")
	}
	return s
}

// count reads a repeat count that must fit in what is left of the data.
func (r *reader) count(minBytes int) int {
	n := r.i32()
	if n < 0 || n > (len(r.b)-r.pos)/minBytes+1 {
		r.bad = true
		return 0
	}
	return n
}

// chunk reads the next chunk (like FileChunk.ReadFromStream).
func (r *reader) chunk() (uint16, []byte, bool) {
	if r.pos+6 >= len(r.b) {
		return 0, nil, false
	}
	t := r.u16()
	n := r.u32()
	if uint64(n) > uint64(len(r.b)-r.pos) {
		return 0, nil, false
	}
	d := r.b[r.pos : r.pos+int(n)]
	r.pos += int(n)
	return t, d, true
}

type c64sElement struct {
	typ        int
	name       string
	filename   string
	target     string
	targetType int
	start      string
	assembler  int
	dialect    string
}

type c64sProject struct {
	name     string
	home     string // the project's own file path, as it recorded it
	main     string
	current  string
	machine  int
	elements []c64sElement
	configs  []Profile
}

func parseC64SProject(data []byte) (*c64sProject, bool) {
	p := &c64sProject{}
	r := &reader{b: data}
	seen := false
	for n := 0; n < maxChunks; n++ {
		t, d, ok := r.chunk()
		if !ok {
			break
		}
		cr := &reader{b: d}
		switch t {
		case chProject:
			seen = true
			cr.u32() // version
			p.name = cr.str()
			p.home = cr.str()
			cr.u16() // debug port
			cr.u16() // obsolete debug start address
			cr.str() // build tool: never used
			cr.str() // run tool: never used
			p.main = cr.str()
			p.current = cr.str()
			cr.str() // active element
			cr.u32() // flags
			p.machine = int(cr.u32())
		case chElement:
			if len(p.elements) < maxElements {
				if e, ok := parseC64SElement(cr); ok {
					p.elements = append(p.elements, e)
				}
			}
		case chConfig:
			if len(p.configs) < maxConfigs {
				name := cr.str()
				defs := cr.str()
				p.configs = append(p.configs, Profile{Name: name})
				p.configsDefines(len(p.configs)-1, defs)
			}
		}
	}
	return p, seen
}

func (p *c64sProject) configsDefines(i int, defs string) {
	if p.configs[i].Defines == nil {
		p.configs[i].Defines = map[string]int64{}
	}
	for _, ln := range strings.Split(strings.ReplaceAll(defs, "\r", ""), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || len(ln) > 200 {
			continue
		}
		k, v, has := strings.Cut(ln, "=")
		k = strings.TrimSpace(k)
		if !validIdent(k) {
			continue
		}
		if !has {
			p.configs[i].Defines[k] = 1
			continue
		}
		if n, ok := parseNumber(strings.TrimSpace(v)); ok {
			p.configs[i].Defines[k] = n
		} else {
			p.configs[i].Defines["\x00"+k] = 0 // marks a define that is not a number
		}
	}
}

func validIdent(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func parseNumber(s string) (int64, bool) {
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		s, base = s[1:], 16
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		s, base = s[2:], 16
	case strings.HasPrefix(s, "%"):
		s, base = s[1:], 2
	}
	n, err := strconv.ParseInt(s, base, 64)
	return n, err == nil
}

func parseC64SElement(r *reader) (c64sElement, bool) {
	var e c64sElement
	r.u32() // version
	e.typ = int(r.u32())
	e.name = r.str()
	e.filename = r.str()
	if _, _, ok := r.chunk(); !ok { // PROJECT_ELEMENT_DATA: the editor's own data
		return e, false
	}
	e.target = r.str()
	e.targetType = int(r.u32())
	deps := r.count(4)
	for i := 0; i < deps; i++ {
		r.str()
	}
	e.start = r.str()
	r.str()
	r.str()
	cfgs := r.count(6)
	for i := 0; i < cfgs && !r.bad; i++ {
		r.chunk() // per configuration settings: build events, never imported
	}
	r.u32() // flags
	e.assembler = int(r.u32())
	hier := r.count(4)
	for i := 0; i < hier; i++ {
		r.str()
	}
	deps2 := r.count(4)
	for i := 0; i < deps2; i++ {
		r.u32()
	}
	fold := r.count(4)
	r.pos += min(fold*4, len(r.b)-r.pos)
	ext := r.count(4)
	for i := 0; i < ext; i++ {
		r.str()
	}
	r.u32() // obsolete BASIC version
	deps3 := r.count(4)
	for i := 0; i < deps3; i++ {
		r.str()
	}
	e.dialect = r.str()
	if r.bad && e.filename == "" && e.typ != etFolder {
		return e, false
	}
	return e, true
}

func c64sMachine(m int) (string, bool) {
	switch m {
	case 0, 1:
		return "c64", true
	case 2:
		return "vic20", true
	case 3:
		return "c128", true
	case 4:
		return "plus4", true
	case 8:
		return "mega65", true
	case 10:
		return "x16", true
	}
	return "c64", false
}

func c64sAssembler(a int) (string, Msg) {
	switch a {
	case asmACME:
		return "acme", Msg{}
	case asmAuto, asmC64Studio:
		return "acme", msg("import_n_asm_close", "the C64 Studio assembler is close to ACME but not the same: check the build")
	case asmDASM:
		return "dasm", Msg{}
	case asmKick:
		return "kickass", Msg{}
	case asmTASM:
		return "64tass", Msg{}
	}
	return "auto", msg("import_n_asm_none", "the assembler dialect of the source has no equivalent in PageZero: the source needs porting")
}

var c64sTargetExt = map[int]string{1: ".bin", 2: ".prg", 3: ".t64", 8: ".d64", 11: ".tap"}

func convertC64Studio(file string, solution bool) (*Result, error) {
	data, err := readCapped(file, MaxProjectFile)
	if err != nil {
		return nil, err
	}
	base := filepath.Dir(file)
	res := &Result{Format: "C64 Studio", Name: strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))}
	var projects []string // absolute paths of project files
	if solution {
		r := &reader{b: data}
		seen := false
		for n := 0; n < maxChunks; n++ {
			t, d, ok := r.chunk()
			if !ok {
				break
			}
			if t != chSolution {
				return nil, ErrFormat
			}
			seen = true
			sr := &reader{b: d}
			for sn := 0; sn < maxChunks; sn++ {
				st, sd, ok := sr.chunk()
				if !ok {
					break
				}
				if st == chSolutionProject {
					pr := &reader{b: sd}
					rel, err := SafeRel(pr.str())
					if err != nil || len(projects) >= MaxProjects {
						res.warn(msg("import_n_proj_refused", "a project path of the solution was refused (absolute, outside the solution folder, or too many projects)"))
						continue
					}
					abs, err := resolve(base, rel)
					if err != nil {
						res.warn(msg("import_n_proj_missing", "%s: project file not found", rel))
						continue
					}
					projects = append(projects, abs)
				}
			}
		}
		if !seen {
			return nil, ErrFormat
		}
		res.mapped(msg("import_n_solution", "solution %s: %s", res.Name, count("import_projects", len(projects), "project", "projects")))
	} else {
		projects = []string{file}
	}
	if len(projects) == 0 {
		return nil, ErrNoSources
	}
	multi := len(projects) > 1
	for i, pf := range projects {
		pd, err := readCapped(pf, MaxProjectFile)
		if err != nil {
			res.warn(msg("import_n_not_read", "%s: not read (%v)", filepath.Base(pf), err))
			continue
		}
		p, ok := parseC64SProject(pd)
		if !ok {
			if !solution {
				return nil, ErrFormat
			}
			res.warn(msg("import_n_not_c64s", "%s: not a C64 Studio project", filepath.Base(pf)))
			continue
		}
		if p.name == "" {
			p.name = strings.TrimSuffix(filepath.Base(pf), filepath.Ext(pf))
		}
		if !solution {
			res.Name = p.name
		}
		prefix := ""
		if multi {
			prefix = sanitizeName(p.name) + "/"
		}
		res.addC64SProject(p, filepath.Dir(pf), prefix, i == 0 || !multi)
	}
	if len(res.Targets) == 0 {
		return nil, ErrNoSources
	}
	return res, nil
}

func (res *Result) addC64SProject(p *c64sProject, root, prefix string, first bool) {
	if m, ok := c64sMachine(p.machine); !ok {
		res.warn(msg("import_n_machine_type", "%s: machine type %d is not supported by PageZero, c64 assumed", p.name, p.machine))
		if first {
			res.Machine = m
		}
	} else if first {
		res.Machine = m
	} else if res.Machine != m {
		res.warn(msg("import_n_machine_differs", "%s: machine %s differs from %s; PageZero has one machine per project", p.name, m, res.Machine))
	}
	home := ""
	if p.home != "" {
		home = strings.ReplaceAll(p.home, "\\", "/")
		if i := strings.LastIndexByte(home, '/'); i >= 0 {
			home = home[:i]
		} else {
			home = ""
		}
	}
	var sources []string
	var mainDst, assembler string
	var asmNote Msg
	isBasicMain := false
	for _, e := range p.elements {
		switch e.typ {
		case etFolder, etSolution, etProject:
			continue
		case etMedia, etDisasm:
			res.skip(msg("import_n_skip_media", "%s: media manager and disassembler documents are IDE state, not project files", e.filename))
			continue
		}
		dst, ok := res.addFile(root, home, prefix, e.filename, true)
		if !ok {
			continue
		}
		last := &res.Files[len(res.Files)-1]
		if last.Dst == dst && last.Kind == "editor" {
			last.Note = res.say(c64sEditorNote(e.typ))
		}
		if last.Dst == dst && last.Data == nil {
			res.convertEditorFile(len(res.Files)-1, e.typ)
		}
		switch e.typ {
		case etASM:
			sources = append(sources, dst)
			if strings.EqualFold(strings.ReplaceAll(e.filename, "\\", "/"), strings.ReplaceAll(p.main, "\\", "/")) || (mainDst == "" && p.main == "") {
				mainDst = dst
				assembler, asmNote = c64sAssembler(e.assembler)
			}
		case etBASIC:
			if p.main != "" && strings.EqualFold(strings.ReplaceAll(e.filename, "\\", "/"), strings.ReplaceAll(p.main, "\\", "/")) {
				mainDst, isBasicMain = dst, true
			}
		}
	}
	if mainDst == "" {
		res.warn(msg("import_n_no_main", "%s: no main source found: add a target by hand", p.name))
		return
	}
	var tgt Target
	tgt.Name = sanitizeName(p.name)
	tgt.Sources = []string{mainDst}
	tgt.Language = "asm"
	if isBasicMain {
		tgt.Language = "basic"
	} else {
		tgt.Assembler = assembler
		if asmNote.Key != "" {
			res.warn(msg("import_pair", "%s: %s", p.name, asmNote))
		}
	}
	// the target type and start address of the main element
	for _, e := range p.elements {
		if e.target != "" || e.targetType != 0 {
			if mainDst != prefix+mustRel(e.filename, home) {
				continue
			}
			if out, err := SafeRel(e.target); err == nil {
				tgt.Output = "build/" + baseOf(out)
			}
			if ext, ok := c64sTargetExt[e.targetType]; ok && ext != ".prg" {
				res.warn(msg("import_n_target_type", "%s: the target type %s is not mapped: PageZero builds a PRG; add a disk, tape or cartridge target by hand", p.name, q(ext)))
			}
			if e.start != "" && e.start != "2049" {
				res.warn(msg("import_n_start_addr", "%s: start address %s is not mapped (set it with *= in the source)", p.name, e.start))
			}
			break
		}
	}
	if multi := len(res.Targets) > 0; multi && tgt.Output == "" {
		tgt.Output = "build/" + tgt.Name + ".prg"
	}
	res.Targets = append(res.Targets, tgt)
	res.mapped(msg("import_n_target", "%s: target %s from the main file %s (%s)", p.name, q(tgt.Name), mainDst, tgt.Language))
	if len(sources) > 1 {
		res.mapped(msg("import_n_more_sources", "%s: %d more source files copied; the assembler finds them through include", p.name, len(sources)-1))
	}
	for _, c := range p.configs {
		pr := Profile{Name: profileName(c.Name), Defines: map[string]int64{}}
		if !strings.EqualFold(pr.Name, c.Name) {
			res.warn(msg("import_n_cfg_merged", "%s: configuration %s is merged into profile %s (PageZero has the profiles debug and release)", p.name, q(c.Name), q(pr.Name)))
		}
		for k, v := range c.Defines {
			if strings.HasPrefix(k, "\x00") {
				res.warn(msg("import_n_define_nan", "%s: define %s in configuration %s is not a number: skipped", p.name, q(k[1:]), q(c.Name)))
				continue
			}
			pr.Defines[k] = v
		}
		res.mergeProfile(pr)
		res.mapped(msg("import_n_cfg_profile", "%s: configuration %s became profile %s (%d defines)", p.name, q(c.Name), q(pr.Name), len(pr.Defines)))
	}
	if first && p.current != "" {
		res.DefaultProfile = profileName(p.current)
	}
	if res.DefaultProfile != "" && !res.hasProfile(res.DefaultProfile) {
		res.DefaultProfile = ""
	}
}

func (res *Result) hasTarget(n string) bool {
	for _, t := range res.Targets {
		if t.Name == n {
			return true
		}
	}
	return false
}

func (res *Result) hasProfile(n string) bool {
	for _, p := range res.Profiles {
		if p.Name == n {
			return true
		}
	}
	return false
}

func (res *Result) mergeProfile(pr Profile) {
	for i := range res.Profiles {
		if res.Profiles[i].Name == pr.Name {
			for k, v := range pr.Defines {
				res.Profiles[i].Defines[k] = v
			}
			return
		}
	}
	res.Profiles = append(res.Profiles, pr)
}

func mustRel(name, home string) string {
	r, err := relUnder(name, home)
	if err != nil {
		return ""
	}
	return r
}

func baseOf(rel string) string {
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		return rel[i+1:]
	}
	return rel
}

func c64sEditorNote(t int) Msg {
	switch t {
	case etSprite:
		return msg("import_n_c64s_sprite", "C64 Studio sprite project: PageZero cannot read it, export a sprite file from C64 Studio")
	case etCharset:
		return msg("import_n_c64s_charset", "C64 Studio charset project: PageZero cannot read it, export the charset from C64 Studio")
	case etMap:
		return msg("import_n_c64s_map", "C64 Studio map project: not converted, export it from C64 Studio")
	case etGraphicScreen, etCharScreen:
		return msg("import_n_c64s_screen", "C64 Studio screen project: not converted, export it from C64 Studio")
	}
	return msg("import_n_c64s_doc", "C64 Studio document, kept for reference")
}

// profileName maps a configuration name to a PageZero profile.
func profileName(n string) string {
	if strings.Contains(strings.ToLower(n), "debug") {
		return "debug"
	}
	return "release"
}
