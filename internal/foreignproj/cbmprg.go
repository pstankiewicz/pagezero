package foreignproj

import (
	"bytes"
	"encoding/xml"
	"io"
	"pagezero/internal/plural"
	"path/filepath"
	"strconv"
	"strings"
)

// The CBM prg Studio project file (.cbmprj, Arthur Jordison; closed source,
// the format is read from project files published by users, no installer
// was used): an XML file with a UTF-8 BOM and CRLF, comments carrying the
// application version and "Project Target : C64", and these elements:
// Target, Executable, StartAddress, BuildList/FileName (the order the files
// are assembled in) and SourceFiles/SourceFile (Name, FileType,
// IncludeInBuild). Seen file types: 2 assembler, 5 text, 6 character set,
// 7 sprites.

type cbmFile struct {
	Name    string `xml:"Name"`
	Type    int    `xml:"FileType"`
	Include string `xml:"IncludeInBuild"`
}

type cbmProject struct {
	XMLName    xml.Name  `xml:"Project"`
	Executable string    `xml:"Executable"`
	Start      string    `xml:"StartAddress"`
	Comments   string    `xml:"Comments"`
	Order      []string  `xml:"BuildList>FileName"`
	Files      []cbmFile `xml:"SourceFiles>SourceFile"`
}

func cbmMachine(target string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "c64", "":
		return "c64", true
	case "c128":
		return "c128", true
	case "vic20", "vic 20", "vic-20":
		return "vic20", true
	case "c16", "plus4", "plus/4", "plus 4":
		return "plus4", true
	case "mega65":
		return "mega65", true
	}
	return "c64", false
}

func convertCBMPrg(file string) (*Result, error) {
	data, err := readCapped(file, MaxProjectFile)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	machine := ""
	if i := bytes.Index(data, []byte("Project Target :")); i >= 0 {
		rest := data[i+len("Project Target :"):]
		if j := bytes.Index(rest, []byte("-->")); j >= 0 && j < 40 {
			machine = strings.TrimSpace(string(rest[:j]))
		}
	}
	dec := xml.NewDecoder(io.LimitReader(bytes.NewReader(data), MaxProjectFile))
	dec.Strict = true
	var p cbmProject
	if err := dec.Decode(&p); err != nil || p.XMLName.Local != "Project" {
		return nil, ErrFormat
	}
	res := &Result{Format: "CBM prg Studio", Name: strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))}
	m, ok := cbmMachine(machine)
	if !ok {
		res.warn("machine %q is not supported by PageZero, c64 assumed", machine)
	}
	res.Machine = m
	root := filepath.Dir(file)
	include := map[string]bool{}
	byName := map[string]cbmFile{}
	for _, f := range p.Files {
		if len(byName) >= MaxFiles {
			res.warn("too many files, the rest is skipped")
			break
		}
		byName[strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))] = f
	}
	var sources []string
	add := func(name string) {
		key := strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
		if include[key] {
			return
		}
		f, listed := byName[key]
		if listed && !strings.EqualFold(f.Include, "true") && kindOf(name) == "asm" {
			return
		}
		include[key] = true
		dst, ok := res.addFile(root, "", "", name, true)
		if !ok {
			return
		}
		if kindOf(name) == "asm" {
			sources = append(sources, dst)
		}
		if lf := &res.Files[len(res.Files)-1]; lf.Dst == dst && lf.Kind == "editor" {
			lf.Note = cbmEditorNote(name)
		}
	}
	for _, n := range p.Order {
		add(n)
	}
	for _, f := range p.Files {
		add(f.Name)
	}
	basicMain := ""
	for _, f := range res.Files {
		if f.Kind == "basic" && basicMain == "" {
			basicMain = f.Dst
		}
	}
	tgt := Target{Name: sanitizeName(res.Name)}
	switch {
	case len(sources) > 0:
		tgt.Language, tgt.Assembler, tgt.Sources = "asm", "auto", sources
		res.warn("the source is written for the CBM prg Studio assembler, whose syntax differs from ACME and the others: it needs porting before it builds with PageZero")
		res.mapped("%s as sources, in the build order of the project", plural.Count(len(sources), "assembler file", "assembler files"))
	case basicMain != "":
		tgt.Language, tgt.Sources = "basic", []string{basicMain}
		res.mapped("BASIC file %s as the target source", basicMain)
	default:
		return nil, ErrNoSources
	}
	if exe := strings.TrimSpace(p.Executable); exe != "" {
		if out, err := SafeRel(exe); err == nil {
			tgt.Output = "build/" + baseOf(out)
		}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(p.Start)); err == nil && n != 2049 {
		res.warn("start address %d is not mapped (set it with * = in the source)", n)
	}
	res.Targets = []Target{tgt}
	res.skip("build events, d64/cartridge/auto-launch settings and breakpoints of the project are not imported")
	return res, nil
}

func cbmEditorNote(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".cst":
		return "CBM prg Studio character set: PageZero cannot read it, export the characters from CBM prg Studio"
	case ".spt":
		return "CBM prg Studio sprites: PageZero cannot read it, export the sprites from CBM prg Studio"
	case ".scr":
		return "CBM prg Studio screen: not converted, export it from CBM prg Studio"
	}
	return "CBM prg Studio document, kept for reference"
}
