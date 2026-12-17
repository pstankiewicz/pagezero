package prgimport

import (
	"fmt"
	"pagezero/internal/plural"
	"strings"
)

// WarningText describes a warning in English, for the README of a project.
// The IDE has its own translated messages for the same IDs.
func WarningText(w Warning) string {
	switch w.ID {
	case "wrapped":
		return "The program did not fit below $FFFF; the bytes past it were cut off."
	case "overlap":
		return fmt.Sprintf("%s the middle of an instruction (first at $%04X). Those bytes are written as data; check them by hand.", plural.Word(w.N, "1 jump or branch leads into", fmt.Sprintf("%d jumps or branches lead into", w.N)), w.Addr)
	case "bad_opcode":
		return fmt.Sprintf("%s reached by the code %s not hold an instruction of the CPU (first at $%04X, an undocumented or invalid opcode). %s written as data.", plural.Count(w.N, "place", "places"), plural.Word(w.N, "does", "do"), w.Addr, plural.Word(w.N, "It is", "They are"))
	case "cut_off":
		return fmt.Sprintf("Code at $%04X runs into the end of the file.", w.Addr)
	case "unknown_jump":
		return fmt.Sprintf("%s (first at $%04X) %s a target that cannot be known from the file; code behind %s stays data unless a trace saw it run.", plural.Count(w.N, "indirect jump", "indirect jumps"), w.Addr, plural.Word(w.N, "has", "have"), plural.Word(w.N, "it", "them"))
	case "entry_outside":
		return fmt.Sprintf("The SYS target $%04X is not inside the program (or inside its BASIC lines).", w.Addr)
	case "entry_assumed":
		return "The file is no BASIC program; the code is assumed to start at the load address."
	case "no_entry":
		return "No entry point was found, so every byte is written as data."
	case "raw_code":
		return fmt.Sprintf("%s zero page through the absolute form ($00xx). An assembler would encode %s shorter, so %s written as bytes with the instruction in a comment.", plural.Word(w.N, "1 instruction addresses", fmt.Sprintf("%d instructions address", w.N)), plural.Word(w.N, "it", "them"), plural.Word(w.N, "it is", "they are"))
	case "basic_not_exact":
		return "Tokenizing the BASIC listing again does not give the original bytes (spacing, a program that was edited with a monitor, or an unknown token); the .bas file is a close reading of the program, not a copy."
	case "rebuild_differs":
		return fmt.Sprintf("Building the project did not give the original program (first difference at byte %d).", w.N)
	case "rebuild_failed":
		return "Building the project failed, so it was not compared with the original."
	case "rebuild_skipped":
		return "The assembler is not installed, so the project was not built and compared with the original."
	case "trace_failed":
		return "The trace in VICE failed; the project comes from the program file alone."
	case "trace_empty":
		return "The trace saw no instruction of the program run."
	}
	return w.ID
}

// readme is the README.md of an imported project.
func readme(p *Project, o Options) string {
	var b strings.Builder
	src := o.Source
	if src == "" {
		src = "a program file"
	}
	fmt.Fprintf(&b, "# %s\n\n", p.Name)
	fmt.Fprintf(&b, "This project was made by PageZero (File > Open .prg as Project) from `%s`: %d bytes, loads at $%04X, CRC-32 %08X.\n", src, p.Size, p.Load, p.CRC)
	b.WriteString("The program file itself is not part of the project.\n\n")
	b.WriteString("## What was imported\n\n")
	if p.Kind == KindBasic {
		fmt.Fprintf(&b, "- `%s`: the BASIC program as text, read as %s.\n", MainBasic, dialectLabel(p))
		fmt.Fprintf(&b, "- %s. Build it and the result should have the size and CRC-32 above", plural.Count(p.Stats.BasicLines, "line", "lines"))
		if p.Exact {
			b.WriteString(" (the listing was tokenized again and compared while importing).\n")
		} else {
			b.WriteString(" only if nothing was lost; see the notes below.\n")
		}
	} else {
		fmt.Fprintf(&b, "- `%s`: the program as %s source (%s syntax) for the %s.\n", MainAsm, assemblerLabel(p.Assembler), syntaxLabel(p.Assembler), p.Machine)
		if len(p.Files) > 0 && hasFile(p, EquatesAsm) {
			fmt.Fprintf(&b, "- `%s`: names of the system addresses the code uses (chip registers, KERNAL routines, vectors).\n", EquatesAsm)
		}
		if p.HasEntry {
			fmt.Fprintf(&b, "- Entry point: $%04X (label `start`).\n", p.Entry)
		}
		fmt.Fprintf(&b, "- %s, %s of code, %s of data (%d of them text), %s.\n",
			count(p.Stats.Instructions, "instruction", "instructions"), count(p.Stats.CodeBytes, "byte", "bytes"),
			count(p.Stats.DataBytes, "byte", "bytes"), p.Stats.TextBytes, count(p.Stats.Labels, "label", "labels"))
		if p.Traced {
			b.WriteString("- The program was run in VICE for a while and the instructions that ran were taken as code. Paths that depend on keys, the joystick or timing may not have been taken, so code behind them can still be written as data.\n")
		} else if o.Traced {
			b.WriteString("- A trace in VICE was made but gave no instructions.\n")
		}
	}
	b.WriteString("\n## How it was found\n\n")
	if p.Kind == KindAsm {
		b.WriteString("The code was found by following the program from its entry points (the SYS target of the BASIC line, the load address and the interrupt vectors the code sets) through JSR, JMP and branches. A path ends at RTS, RTI, BRK and JMP. Everything that was not reached is data: `!byte` rows, `!text` for runs of printable characters and `!fill` for runs of the same byte. Labels stand where a jump, a branch or an address pair (`#<label`, `#>label`) points.\n\n")
		b.WriteString("Limits: code that is only reached through a jump table, an indirect jump or a return address pushed by hand is not found without a trace and stays data (it still assembles to the same bytes). Data in the middle of code (a string after a JSR, for example) can make the code after it look wrong. Undocumented (illegal) opcodes are not taken as code, so they stay data. Self-modifying code is written as it is stored.\n\n")
	} else {
		b.WriteString("The BASIC lines were listed with the detokenizer (the same text `petcat` writes) and are tokenized again by the build.\n\n")
	}
	if len(p.Warnings) > 0 {
		b.WriteString("## Notes\n\n")
		for _, w := range p.Warnings {
			fmt.Fprintf(&b, "- %s\n", WarningText(w))
		}
		b.WriteString("\n")
	}
	b.WriteString("## Check the result\n\n")
	b.WriteString("Build the project (the `main` target). When the import is exact the PRG has the size and the CRC-32 given at the top. A different file means PageZero could not rebuild the program byte for byte; read the notes above.\n")
	return b.String()
}

func hasFile(p *Project, path string) bool {
	for _, f := range p.Files {
		if f.Path == path {
			return true
		}
	}
	return false
}

func assemblerLabel(a string) string {
	switch a {
	case ACME:
		return "ACME"
	case Tass64:
		return "64tass"
	}
	return "built-in assembler"
}

func syntaxLabel(a string) string {
	if a == Tass64 {
		return "64tass"
	}
	return "ACME"
}

func dialectLabel(p *Project) string {
	switch p.Dialect {
	case "simons":
		return "Simons' BASIC"
	case "tsb":
		return "TSB"
	case "tsbneo":
		return "TSBneo"
	}
	return "BASIC for the " + p.Machine
}

// count is "N thing" with the singular for 1.
func count(n int, one, other string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, other)
}
