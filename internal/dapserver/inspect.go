package dapserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/project"
)

// MaxMemory bounds one readMemory or writeMemory request.
const MaxMemory = ide.MaxReadMemory

// maxInstructions bounds one disassemble request.
const maxInstructions = 512

// Variable references: the registers and the locals of the stop.
const (
	refRegisters = 1
	refLocals    = 2
)

func projectOf(root string) *project.Project { return &project.Project{Root: root} }

func checkRel(rel string) error { return project.CheckRelPath(rel) }

// info is the debug information of the running build, or nil.
func (s *Server) info() *debuginfo.Info {
	if d := s.debugOrNil(); d != nil {
		return d.Info()
	}
	return nil
}

// parseRef reads an address the client gave (a memory or instruction
// reference: $C000, 0xC000, a decimal number or a label) and adds offset.
func (s *Server) parseRef(d *ide.Debug, ref string, offset int) (uint16, error) {
	if len(ref) > 100 {
		return 0, errors.New("the reference is too long")
	}
	var in *debuginfo.Info
	if d != nil {
		in = d.Info()
	}
	a, err := ide.ParseAddr(in, ref)
	if err != nil {
		return 0, err
	}
	v := int(a) + offset
	if v < 0 || v > 0xFFFF {
		return 0, fmt.Errorf("the address %s%+d is outside memory", ref, offset)
	}
	return uint16(v), nil
}

// ---- call stack, scopes, variables ----

func (s *Server) sourceOf(ses *session, file string) map[string]any {
	return map[string]any{"name": filepath.Base(file), "path": absPath(ses.root, file)}
}

func (s *Server) stackTrace(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		StartFrame int `json:"startFrame"`
		Levels     int `json:"levels"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad stackTrace arguments")
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	ses := s.session()
	snap := d.Fetch(ctx, ide.Request{Want: ide.WantStack})
	frame := func(id int, pc uint16, label, file string, line int, has bool) map[string]any {
		name := label
		if name == "" {
			name = fmt.Sprintf("$%04X", pc)
		}
		f := map[string]any{"id": id, "name": name, "line": 0, "column": 0, "instructionPointerReference": fmt.Sprintf("0x%04X", pc)}
		if has {
			f["source"] = s.sourceOf(ses, file)
			f["line"] = line + s.lineBase - 1
			f["column"] = s.lineBase
		}
		return f
	}
	var frames []any
	for i, r := range snap.Stack {
		f := r.Frame
		frames = append(frames, frame(i+1, f.PC, r.Label, f.File, f.Line, f.HasLine))
	}
	if len(frames) == 0 { // no call stack (BASIC, or it could not be read): the stop itself
		sp := d.Status().Stop
		if sp == nil {
			return result{}, errors.New("the program has not stopped yet")
		}
		label := ""
		if in := d.Info(); in != nil {
			if fn, ok := in.FunctionAt(sp.PC); ok {
				label = fn.Name
			} else if l, ok := in.LabelAt(sp.PC); ok {
				label = l
			}
		}
		if sp.Reason == debugger.ReasonBasicLine || sp.Reason == debugger.ReasonBasicError {
			label = fmt.Sprintf("BASIC line %d", sp.BasicLine)
		}
		frames = append(frames, frame(1, sp.PC, label, sp.File, sp.Line, sp.HasLine))
	}
	total := len(frames)
	if a.StartFrame > 0 {
		frames = frames[min(a.StartFrame, len(frames)):]
	}
	if a.Levels > 0 && a.Levels < len(frames) {
		frames = frames[:a.Levels]
	}
	return result{body: map[string]any{"stackFrames": frames, "totalFrames": total}}, nil
}

func (s *Server) scopes(ctx context.Context, args json.RawMessage) (result, error) {
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	sc := []any{map[string]any{"name": "Registers", "variablesReference": refRegisters, "expensive": false, "presentationHint": "registers"}}
	if !d.Basic() && d.Info() != nil {
		sc = append(sc, map[string]any{"name": "Locals", "variablesReference": refLocals, "expensive": false, "presentationHint": "locals"})
	}
	return result{body: map[string]any{"scopes": sc}}, nil
}

// registers reads the registers of the stop, from the CPU when it answers.
func (s *Server) registers(d *ide.Debug) (debugger.Registers, error) {
	if r, err := d.Registers(); err == nil {
		return r, nil
	}
	if sp := d.Status().Stop; sp != nil {
		return sp.Registers, nil
	}
	return debugger.Registers{}, errors.New("the registers cannot be read")
}

func byteText(v uint8) string { return fmt.Sprintf("$%02X (%d)", v, v) }
func wordText(v uint16) string {
	return fmt.Sprintf("$%04X (%d)", v, v)
}

func regList(r debugger.Registers) []map[string]any {
	reg := func(name, val, typ string, mem string) map[string]any {
		m := map[string]any{"name": name, "value": val, "type": typ, "variablesReference": 0}
		if mem != "" {
			m["memoryReference"] = mem
		}
		return m
	}
	return []map[string]any{
		reg("A", byteText(r.A), "register", ""),
		reg("X", byteText(r.X), "register", ""),
		reg("Y", byteText(r.Y), "register", ""),
		reg("SP", byteText(r.SP), "register", fmt.Sprintf("0x%04X", 0x100+int(r.SP))),
		reg("PC", wordText(r.PC), "register", fmt.Sprintf("0x%04X", r.PC)),
		reg("P", byteText(r.P), "register", ""),
		reg("FLAGS", r.FlagString(), "flags", ""),
	}
}

func (s *Server) variables(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Ref    int `json:"variablesReference"`
		Start  int `json:"start"`
		Count  int `json:"count"`
		Filter string
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad variables arguments")
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	var list []map[string]any
	switch a.Ref {
	case refRegisters:
		r, err := s.registers(d)
		if err != nil {
			return result{}, err
		}
		list = regList(r)
	case refLocals:
		snap := d.Fetch(ctx, ide.Request{Want: ide.WantLocals})
		for _, v := range snap.Locals {
			list = append(list, localVar(v))
		}
		if len(list) == 0 {
			if msg := snap.Errs[ide.WantLocals]; msg != "" {
				return result{}, errors.New("the locals cannot be read: " + msg)
			}
		}
	default:
		return result{}, errors.New("unknown variablesReference")
	}
	if a.Start > 0 {
		list = list[min(a.Start, len(list)):]
	}
	if a.Count > 0 && a.Count < len(list) {
		list = list[:a.Count]
	}
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return result{body: map[string]any{"variables": out}}, nil
}

// localVar shows a C local or parameter.
func localVar(v ide.CVarRow) map[string]any {
	m := map[string]any{"name": v.Name, "variablesReference": 0, "type": "C"}
	switch {
	case v.Unavailable:
		m["value"] = "<not available here>"
		if v.Gone {
			m["value"] = "<optimized out>"
		}
	default:
		m["value"] = dataText(v.Data)
		if v.Reg == "" {
			m["memoryReference"] = fmt.Sprintf("0x%04X", v.Addr)
		}
	}
	return m
}

// dataText shows bytes as a number when they are a byte or a word (little
// endian), as hex bytes otherwise.
func dataText(b []byte) string {
	switch len(b) {
	case 0:
		return "<empty>"
	case 1:
		return byteText(b[0])
	case 2:
		return wordText(uint16(b[0]) | uint16(b[1])<<8)
	}
	var sb strings.Builder
	for i, c := range b {
		if i == 16 {
			sb.WriteString(" ...")
			break
		}
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", c)
	}
	return sb.String()
}

func (s *Server) setVariable(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Ref   int    `json:"variablesReference"`
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad setVariable arguments")
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	if a.Ref != refRegisters {
		return result{}, errors.New("only registers can be changed; write memory to change a variable")
	}
	name := strings.ToUpper(a.Name)
	switch name {
	case "A", "X", "Y", "SP", "PC", "P":
	default:
		return result{}, errors.New("the register " + quoteShort(a.Name) + " cannot be changed")
	}
	v, err := ide.ParseAddr(d.Info(), a.Value)
	if err != nil {
		return result{}, err
	}
	if name != "PC" && v > 0xFF {
		return result{}, fmt.Errorf("%s holds one byte: %s is too big", name, a.Value)
	}
	d.SetRegister(name, v)
	// The change is made in the background: wait for it to show.
	s.wait(ctx, 1500*time.Millisecond, func() bool {
		r, err := d.Registers()
		return err == nil && regValue(r, name) == v
	})
	text := byteText(uint8(v))
	if name == "PC" {
		text = wordText(v)
	}
	return result{body: map[string]any{"value": text, "variablesReference": 0}}, nil
}

func regValue(r debugger.Registers, name string) uint16 {
	switch name {
	case "A":
		return uint16(r.A)
	case "X":
		return uint16(r.X)
	case "Y":
		return uint16(r.Y)
	case "SP":
		return uint16(r.SP)
	case "PC":
		return r.PC
	case "P":
		return uint16(r.P)
	}
	return 0
}

// ---- evaluate ----

func (s *Server) evaluate(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Expression string `json:"expression"`
		Context    string `json:"context"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad evaluate arguments")
	}
	expr := strings.TrimSpace(a.Expression)
	if expr == "" || len(expr) > 200 {
		return result{}, errors.New("the expression is empty or too long")
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	expr = strings.TrimPrefix(expr, ".")
	word := false
	if i := strings.LastIndexByte(expr, ','); i > 0 && strings.EqualFold(strings.TrimSpace(expr[i+1:]), "w") {
		word, expr = true, strings.TrimSpace(expr[:i])
	}
	up := strings.ToUpper(expr)
	switch up {
	case "A", "X", "Y", "SP", "PC", "P", "FLAGS":
		r, err := s.registers(d)
		if err != nil {
			return result{}, err
		}
		if up == "FLAGS" {
			return result{body: map[string]any{"result": r.FlagString(), "variablesReference": 0}}, nil
		}
		text := byteText(uint8(regValue(r, up)))
		if up == "PC" {
			text = wordText(r.PC)
		}
		return result{body: map[string]any{"result": text, "type": "register", "variablesReference": 0}}, nil
	}
	if d.Info() != nil && !d.Basic() { // a local of the stop's function
		snap := d.Fetch(ctx, ide.Request{Want: ide.WantLocals})
		for _, v := range snap.Locals {
			if v.Name == expr {
				m := localVar(v)
				return result{body: map[string]any{"result": m["value"], "type": "C", "variablesReference": 0}}, nil
			}
		}
	}
	if a.Context == "hover" && !looksLikeAddress(d.Info(), expr) {
		return result{}, errors.New("not a value")
	}
	addr, err := ide.ParseAddr(d.Info(), expr)
	if err != nil {
		return result{}, err
	}
	n := 1
	if word {
		n = 2
	}
	if int(addr)+n > 0x10000 {
		return result{}, errors.New("the address is at the end of memory")
	}
	data, err := d.ReadMemory(addr, n)
	if err != nil {
		return result{}, errors.New("cannot read memory: " + cli.OneLine(err.Error(), 200))
	}
	return result{body: map[string]any{
		"result": dataText(data), "type": "memory", "variablesReference": 0,
		"memoryReference": fmt.Sprintf("0x%04X", addr),
	}}, nil
}

// looksLikeAddress tells a hover over a word of the source that is a number
// or a known label from one that is not (a bare "dec" would read as hex).
func looksLikeAddress(in *debuginfo.Info, expr string) bool {
	if strings.HasPrefix(expr, "$") || strings.HasPrefix(expr, "0x") || strings.HasPrefix(expr, "%") {
		return true
	}
	if expr != "" && expr[0] >= '0' && expr[0] <= '9' {
		return true
	}
	if in != nil {
		_, ok := in.Lookup(expr)
		return ok
	}
	return false
}

// ---- memory ----

func (s *Server) readMemory(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Ref    string `json:"memoryReference"`
		Offset int    `json:"offset"`
		Count  int    `json:"count"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad readMemory arguments")
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	addr, err := s.parseRef(d, a.Ref, a.Offset)
	if err != nil {
		return result{}, err
	}
	if a.Count < 0 {
		return result{}, errors.New("count must not be negative")
	}
	n := min(a.Count, MaxMemory, 0x10000-int(addr))
	body := map[string]any{"address": fmt.Sprintf("0x%04X", addr)}
	if n > 0 {
		data, err := d.ReadMemory(addr, n)
		if err != nil {
			return result{}, errors.New("cannot read memory: " + cli.OneLine(err.Error(), 200))
		}
		body["data"] = base64.StdEncoding.EncodeToString(data)
	}
	if over := int(addr) + min(a.Count, MaxMemory) - 0x10000; over > 0 {
		body["unreadableBytes"] = over
	}
	return result{body: body}, nil
}

func (s *Server) writeMemory(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Ref    string `json:"memoryReference"`
		Offset int    `json:"offset"`
		Data   string `json:"data"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad writeMemory arguments")
	}
	if len(a.Data) > base64.StdEncoding.EncodedLen(MaxMemory) {
		return result{}, fmt.Errorf("at most %d bytes can be written at once", MaxMemory)
	}
	data, err := base64.StdEncoding.DecodeString(a.Data)
	if err != nil {
		return result{}, errors.New("data is not base64")
	}
	if len(data) == 0 || len(data) > MaxMemory {
		return result{}, fmt.Errorf("write 1 to %d bytes", MaxMemory)
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	addr, err := s.parseRef(d, a.Ref, a.Offset)
	if err != nil {
		return result{}, err
	}
	if int(addr)+len(data) > 0x10000 {
		return result{}, errors.New("the write would pass the end of memory")
	}
	gen := d.Status().Gen
	d.WriteMemory(addr, data)
	s.wait(ctx, 3*time.Second, func() bool { st := d.Status(); return st.Gen != gen || st.Err != "" })
	if st := d.Status(); st.Err != "" {
		return result{}, errors.New(cli.OneLine(st.Err, 200))
	}
	return result{body: map[string]any{"bytesWritten": len(data)}}, nil
}

// ---- disassemble ----

func (s *Server) disassemble(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Ref    string `json:"memoryReference"`
		Offset int    `json:"offset"`
		IOff   int    `json:"instructionOffset"`
		Count  int    `json:"instructionCount"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad disassemble arguments")
	}
	if a.Count < 1 || a.Count > maxInstructions || a.IOff < -maxInstructions || a.IOff > maxInstructions {
		return result{}, fmt.Errorf("instructionCount is 1 to %d and instructionOffset within %d of it", maxInstructions, maxInstructions)
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	ses := s.session()
	addr, err := s.parseRef(d, a.Ref, a.Offset)
	if err != nil {
		return result{}, err
	}
	in := d.Info()
	var labels func(uint16) (string, bool)
	if in != nil {
		labels = in.LabelAt
	}
	read := func(from uint16, n int) ([]byte, error) {
		n = min(n, MaxMemory, 0x10000-int(from))
		if n < 1 {
			return nil, nil
		}
		return d.ReadMemory(from, n)
	}
	before := max(0, -a.IOff)
	skip := max(0, a.IOff)
	var ins []m6502.Instr
	if before > 0 && addr > 0 {
		start0 := max(0, int(addr)-3*before)
		mem, err := read(uint16(start0), int(addr)-start0)
		if err != nil {
			return result{}, errors.New("cannot read memory: " + cli.OneLine(err.Error(), 200))
		}
		var best []m6502.Instr
		for st := start0; st < int(addr); st++ {
			got := m6502.DisassembleWith(mem[st-start0:], uint16(st), int(addr)-st, labels, nil)
			for i, x := range got {
				if int(x.Addr)+x.Size == int(addr) { // this one ends where the address starts
					if i+1 > len(best) {
						best = got[:i+1]
					}
					break
				}
			}
			if len(best) >= before {
				break
			}
		}
		if len(best) > before {
			best = best[len(best)-before:]
		}
		ins = best
	}
	var out []any
	for i := len(ins); i < before; i++ { // not enough before: padding
		out = append(out, map[string]any{"address": "0x0000", "instruction": "??", "instructionBytes": ""})
	}
	row := func(x m6502.Instr) map[string]any {
		var hex []string
		for _, b := range x.Bytes[:x.Size] {
			hex = append(hex, fmt.Sprintf("%02X", b))
		}
		m := map[string]any{"address": fmt.Sprintf("0x%04X", x.Addr), "instructionBytes": strings.Join(hex, " "), "instruction": x.Text}
		if x.Label != "" {
			m["symbol"] = x.Label
		}
		if in != nil {
			if loc, ok := in.LineAt(x.Addr); ok {
				m["location"] = s.sourceOf(ses, loc.File)
				m["line"] = loc.Line + s.lineBase - 1
			}
		}
		return m
	}
	for _, x := range ins {
		out = append(out, row(x))
	}
	need := a.Count - before
	if need > 0 {
		mem, err := read(addr, 3*(need+skip)+3)
		if err != nil {
			return result{}, errors.New("cannot read memory: " + cli.OneLine(err.Error(), 200))
		}
		fwd := m6502.DisassembleWith(mem, addr, need+skip, labels, nil)
		if skip < len(fwd) {
			fwd = fwd[skip:]
		} else {
			fwd = nil
		}
		for _, x := range fwd[:min(len(fwd), need)] {
			out = append(out, row(x))
		}
	}
	return result{body: map[string]any{"instructions": out}}, nil
}
