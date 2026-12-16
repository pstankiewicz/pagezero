package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// Config is what a server needs from the outside world. Tests replace parts
// of it.
type Config struct {
	// Dir is the project folder (or its pagezero.toml): absolute or
	// relative to the current folder.
	Dir     string
	Version string
	// Stderr gets the log; nil discards it.
	Stderr io.Writer
	// Env is the environment of the build and test code (see package cli).
	// Its Stdout and Stderr are not used.
	Env cli.Env
}

func (c Config) withDefaults() Config {
	if c.Stderr == nil {
		c.Stderr = io.Discard
	}
	if c.Version == "" {
		c.Version = "dev"
	}
	if c.Env.LoadSettings == nil {
		c.Env.LoadSettings = func() (settings.Settings, error) {
			s, _, err := settings.LoadDefault()
			return s, err
		}
	}
	c.Env.Stdout, c.Env.Stderr = io.Discard, io.Discard
	return c
}

// Root returns the absolute project folder named by dir: the folder itself,
// or the folder of a pagezero.toml given as the path.
func Root(dir string) (string, error) {
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = wd
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err == nil && !st.IsDir() && strings.EqualFold(filepath.Base(abs), project.FileName) {
		abs = filepath.Dir(abs)
	}
	return abs, nil
}

// toolResult is what a tool gives back.
type toolResult struct {
	text       string
	structured any
	isError    bool
}

// errResult is a failed tool call; the text names the next step. The model
// reads it and may try again, so it is a result, not a protocol error.
func errResult(text string) *toolResult { return &toolResult{text: text, isError: true} }

// okResult is a successful call with a structured result; the text is the
// same data as JSON (clients that ignore structuredContent read it).
func okResult(v any) *toolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return errResult("Internal error: the result cannot be encoded.")
	}
	return &toolResult{text: string(b), structured: v}
}

// textResult is a successful call whose answer is text, with the same data
// structured.
func textResult(text string, v any) *toolResult {
	return &toolResult{text: text, structured: v}
}

// maxResultText bounds the text of one result.
const maxResultText = 512 << 10

func (r *toolResult) wire() map[string]any {
	text := r.text
	if len(text) > maxResultText {
		text = text[:maxResultText]
		for len(text) > 0 && text[len(text)-1] >= 0x80 && text[len(text)-1] < 0xC0 {
			text = text[:len(text)-1]
		}
		text += "\n[cut]"
	}
	m := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": r.isError}
	if r.structured != nil && !r.isError {
		m["structuredContent"] = r.structured
	}
	return m
}

// tool is one tool of the server.
type tool struct {
	name, title, description string
	schema                   map[string]any
	// readOnly and destructive are the hints of the specification.
	readOnly, destructive bool
	// open says the tool works without a trusted folder (project_info).
	open bool
	run  func(s *Server, ctx context.Context, args json.RawMessage) *toolResult
}

func toolList() []map[string]any {
	out := make([]map[string]any, 0, len(allTools))
	for _, t := range allTools {
		out = append(out, map[string]any{
			"name": t.name, "title": t.title, "description": t.description,
			"inputSchema": t.schema,
			"annotations": map[string]any{
				"title": t.title, "readOnlyHint": t.readOnly, "destructiveHint": t.destructive && !t.readOnly,
				"idempotentHint": t.readOnly, "openWorldHint": false,
			},
		})
	}
	return out
}

func findTool(name string) *tool {
	for _, t := range allTools {
		if t.name == name {
			return t
		}
	}
	return nil
}

// decode reads the arguments of a tool into v, refusing unknown fields.
func decode(args json.RawMessage, v any) *toolResult {
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errResult("Bad arguments: " + cli.OneLine(err.Error(), 300) + ". See the inputSchema of the tool.")
	}
	if dec.More() {
		return errResult("Bad arguments: more than one JSON value.")
	}
	return nil
}

// Schema helpers.

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func strProp(desc string, max int) map[string]any {
	return map[string]any{"type": "string", "description": desc, "maxLength": max}
}

func intProp(desc string, min, max int) map[string]any {
	return map[string]any{"type": "integer", "description": desc, "minimum": min, "maximum": max}
}

func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func enumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

// addrProp is an address: a number or a string in any C64 notation.
func addrProp(desc string) map[string]any {
	return map[string]any{
		"description": desc + " A number, or a string: $D020, 0xD020, %1010 or decimal.",
		"oneOf": []map[string]any{
			{"type": "integer", "minimum": 0, "maximum": 65535},
			{"type": "string", "maxLength": 20},
		},
	}
}

// trust checks the trusted-folder rule and returns the refusal, or nil.
func (s *Server) trust() *toolResult {
	root, err := Root(s.cfg.Dir)
	if err != nil {
		return errResult("Cannot tell the project folder: " + cli.OneLine(err.Error(), 300))
	}
	set, err := s.cfg.Env.LoadSettings()
	if err != nil {
		return errResult("PageZero's settings file cannot be read: " + cli.OneLine(err.Error(), 300) + ". Open PageZero and check File > Settings.")
	}
	if !set.Trusts(root) {
		return errResult(trustText(root))
	}
	return nil
}

// trustText is what an untrusted folder is told: the next step.
func trustText(root string) string {
	return "The project folder " + quoteShort(root) + " is not trusted, so this tool is not allowed. " +
		"Open the folder in PageZero and choose File > Trust Project Folder, then call the tool again. " +
		"Only project_info works without trust."
}

// open loads the project for a tool: it checks the trust rule first. target
// "" is the first target.
func (s *Server) open(target string) (*cli.Workspace, *toolResult) {
	return s.openWith(context.Background(), target)
}

// controller returns the controller that owns the emulator of this server.
func (s *Server) controller() *ide.Controller {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	if s.ctl == nil {
		wake := func() {
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
		if s.cfg.Env.NewController != nil {
			s.ctl = s.cfg.Env.NewController(wake)
		} else {
			s.ctl = ide.NewController(ide.DefaultDeps(), wake)
		}
	}
	return s.ctl
}

var allTools []*tool

func init() {
	allTools = []*tool{
		toolProjectInfo, toolListFiles, toolReadFile, toolWriteFile,
		toolBuild, toolTest, toolMemoryDoc, toolAsmInfo,
		toolRun, toolStop, toolPause, toolResume, toolRegisters, toolReadMemory,
		toolSetBreakpoint, toolClearBreakpoint, toolStep, toolWaitStop,
	}
}
