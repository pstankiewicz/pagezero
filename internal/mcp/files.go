package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// Limits of the file tools.
const (
	maxPathArg     = 512
	maxListEntries = 2000
	maxListDepth   = 12
	defaultRead    = 128 << 10
	maxRead        = 256 << 10
	maxWrite       = 512 << 10
)

// projectPath checks a path from the client and returns it as a clean
// project-relative slash path and as the absolute path. It never leaves the
// project: ".." elements, absolute paths, drive letters and symbolic links
// that lead out are refused by the project's own rule (project.Resolve). A
// backslash is taken as a slash, since the client may be on Windows.
func projectPath(root, p string) (rel, abs string, err error) {
	if len(p) > maxPathArg {
		return "", "", errors.New("the path is too long")
	}
	rel = strings.ReplaceAll(p, `\`, "/")
	for strings.HasPrefix(rel, "./") {
		rel = rel[2:]
	}
	abs, err = (&project.Project{Root: root}).Resolve(rel)
	if err != nil {
		return "", "", fmt.Errorf("%q is not a path inside the project: %w", cli.OneLine(p, 100), err)
	}
	return rel, abs, nil
}

// skipDir is a folder the file tools do not list or write into.
func skipDir(name string) bool { return strings.EqualFold(name, ".git") }

// shortNames makes the write check refuse the Windows 8.3 short name of
// .git (GIT~1 and the like). It is a variable so a test can turn it on.
var shortNames = runtime.GOOS == "windows"

// isGitName reports whether a path element names the .git folder: any case,
// and on Windows also its short name GIT~<digits>.
func isGitName(name string) bool {
	if skipDir(name) {
		return true
	}
	if !shortNames || len(name) < 5 || !strings.EqualFold(name[:4], "git~") {
		return false
	}
	for i := 4; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return true
}

// blockedExt are files that PageZero or the system can run: an agent that
// writes them could get a program run, and a project must never name one.
var blockedExt = map[string]bool{
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".bat": true, ".cmd": true, ".com": true,
	".sh": true, ".ps1": true, ".vbs": true, ".msi": true, ".scr": true, ".jar": true, ".lua": true,
	".app": true, ".command": true,
	// run by the system on a double click, or by an interpreter
	".lnk": true, ".url": true, ".reg": true, ".hta": true, ".wsf": true, ".wsh": true, ".vbe": true,
	".js": true, ".jse": true, ".mjs": true, ".cjs": true, ".pif": true, ".scpt": true,
	".desktop": true, ".appimage": true, ".psm1": true, ".psd1": true, ".ps1xml": true, ".py": true,
	".pyw": true, ".pl": true, ".rb": true, ".php": true, ".bash": true, ".zsh": true, ".fish": true,
	".csh": true, ".ksh": true, ".applescript": true, ".workflow": true, ".action": true, ".gadget": true,
	".cpl": true, ".msc": true, ".msp": true, ".sys": true, ".mk": true, ".gradle": true,
}

// blockedName are build and auto-run files of other tools (lower case).
var blockedName = map[string]bool{
	"makefile": true, "gnumakefile": true, "justfile": true, "rakefile": true, "dockerfile": true,
	".envrc": true, ".gitattributes": true, ".gitmodules": true,
	"package.json": true, "build.gradle": true, "cmakelists.txt": true, "tasks.json": true,
	"launch.json": true, "autorun.inf": true, ".bashrc": true, ".zshrc": true, ".profile": true,
}

// blockedDir are folders of editor configs, CI and hooks; nothing below them
// is written.
var blockedDir = map[string]bool{
	".vscode": true, ".idea": true, ".github": true, ".githooks": true, ".husky": true,
	".devcontainer": true, ".gitlab": true, ".circleci": true,
}

// checkWritable says why a project path may not be written, or "".
func checkWritable(rel string) string {
	parts := strings.Split(rel, "/")
	for _, el := range parts {
		if isGitName(el) {
			return "The folder .git is not written through MCP."
		}
	}
	for _, el := range parts[:len(parts)-1] {
		if blockedDir[strings.ToLower(el)] {
			return "Files in the folder " + el + " are not written through MCP: they configure other tools that could run programs. Write them in PageZero."
		}
	}
	if blockedName[strings.ToLower(parts[len(parts)-1])] {
		return "The file " + parts[len(parts)-1] + " is not written through MCP: other tools run it. Write it in PageZero."
	}
	if ext := strings.ToLower(filepath.Ext(rel)); blockedExt[ext] {
		return "Files of type " + ext + " are not written through MCP: they are programs or scripts that could be run. Write them in PageZero."
	}
	return ""
}

// checkWritableReal runs checkWritable on the real place of abs, after
// symbolic links: a link in the project that leads into .git or to a program
// file must not open a way round the name check. A file that does not exist
// yet is judged by its nearest existing parent plus the missing names. A
// dangling link is refused. The result is "" when the write may go on.
func checkWritableReal(root, abs string) string {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "Cannot resolve the project folder."
	}
	if fi, err := os.Lstat(abs); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		if _, err := filepath.EvalSymlinks(abs); err != nil {
			return "The path is a symbolic link that leads nowhere; it is not written through MCP."
		}
	}
	real, rest := abs, ""
	for {
		r, err := filepath.EvalSymlinks(real)
		if err == nil {
			real = r
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "Cannot resolve the path."
		}
		parent := filepath.Dir(real)
		if parent == real {
			return "Cannot resolve the path."
		}
		rest = filepath.Join(filepath.Base(real), rest)
		real = parent
	}
	real = filepath.Join(real, rest)
	if !project.Inside(realRoot, real) {
		return "The path leads outside the project through a symbolic link."
	}
	rel, err := filepath.Rel(realRoot, real)
	if err != nil || rel == "." {
		return "Cannot resolve the path."
	}
	return checkWritable(filepath.ToSlash(rel))
}

var toolListFiles = &tool{
	name: "list_files", title: "List project files", readOnly: true,
	description: "List the files and folders of the project (or of a folder in it), recursively, at most 2000 entries. " +
		"Paths are relative to the project with forward slashes. The .git folder is skipped and symbolic links are not followed.",
	schema: obj(map[string]any{
		"dir": strProp("Folder to list, relative to the project. Default: the whole project.", maxPathArg),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Dir string `json:"dir"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if r := s.trust(); r != nil {
			return r
		}
		root, _ := Root(s.cfg.Dir)
		start, prefix := root, ""
		if a.Dir != "" && a.Dir != "." {
			rel, abs, err := projectPath(root, a.Dir)
			if err != nil {
				return errResult(err.Error())
			}
			start, prefix = abs, rel+"/"
		}
		type entry struct {
			Path string `json:"path"`
			Kind string `json:"kind"` // "file", "dir" or "symlink"
			Size int64  `json:"size,omitempty"`
		}
		var out []entry
		truncated := false
		err := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if p == start {
					return err
				}
				return nil
			}
			if p == start {
				return nil
			}
			rel, e := filepath.Rel(start, p)
			if e != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			if !d.IsDir() && fsutil.IsLeftoverName(d.Name()) {
				return nil
			}
			if strings.Count(rel, "/") >= maxListDepth {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if len(out) >= maxListEntries {
				truncated = true
				return filepath.SkipAll
			}
			e2 := entry{Path: prefix + rel, Kind: "file"}
			switch {
			case d.Type()&fs.ModeSymlink != 0:
				e2.Kind = "symlink"
			case d.IsDir():
				e2.Kind = "dir"
			default:
				if info, err := d.Info(); err == nil {
					e2.Size = info.Size()
				}
			}
			out = append(out, e2)
			return nil
		})
		if err != nil {
			if ctx.Err() != nil {
				return errResult("Cancelled.")
			}
			return errResult("Cannot list the folder: " + cli.OneLine(err.Error(), 300))
		}
		if out == nil {
			out = []entry{}
		}
		return okResult(map[string]any{"entries": out, "truncated": truncated})
	},
}

var toolReadFile = &tool{
	name: "read_file", title: "Read a project file", readOnly: true,
	description: "Read a text file of the project. The path is relative to the project; paths outside it are refused. " +
		"At most 256 KiB are returned (128 KiB by default); the result says when the file is longer. Binary files are refused.",
	schema: obj(map[string]any{
		"path":      strProp("File path relative to the project, with forward slashes.", maxPathArg),
		"offset":    intProp("First byte to read. Default 0.", 0, 1<<30),
		"max_bytes": intProp("Most bytes to return. Default 131072, at most 262144.", 1, maxRead),
	}, "path"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Path     string `json:"path"`
			Offset   int64  `json:"offset"`
			MaxBytes int    `json:"max_bytes"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if r := s.trust(); r != nil {
			return r
		}
		root, _ := Root(s.cfg.Dir)
		rel, abs, err := projectPath(root, a.Path)
		if err != nil {
			return errResult(err.Error())
		}
		if a.Offset < 0 || a.MaxBytes < 0 || a.MaxBytes > maxRead {
			return errResult("offset or max_bytes is out of range.")
		}
		if a.MaxBytes == 0 {
			a.MaxBytes = defaultRead
		}
		f, err := fsutil.OpenRegular(abs)
		if err != nil {
			if errors.Is(err, fsutil.ErrNotRegular) {
				return errResult(rel + " is not a regular file.")
			}
			return errResult(fileError("Cannot read", rel, err))
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			return errResult(rel + " is not a regular file.")
		}
		if _, err := f.Seek(a.Offset, io.SeekStart); err != nil {
			return errResult("Cannot read " + rel + ": bad offset.")
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(a.MaxBytes)))
		if err != nil {
			return errResult(fileError("Cannot read", rel, err))
		}
		truncated := a.Offset+int64(len(data)) < st.Size()
		// an offset or a limit may cut a character in two
		for n := 0; n < 3 && a.Offset > 0 && len(data) > 0 && !utf8.RuneStart(data[0]); n++ {
			data = data[1:]
		}
		for n := 0; n < 3 && truncated && len(data) > 0 && !utf8.Valid(data); n++ {
			data = data[:len(data)-1]
		}
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return errResult(rel + " is a binary file (" + fmt.Sprint(st.Size()) + " bytes) and is not returned. Use read_memory on a running program to look at bytes.")
		}
		return okResult(map[string]any{
			"path": rel, "size": st.Size(), "offset": a.Offset, "content": string(data), "truncated": truncated,
			"crlf": bytes.Contains(data, []byte("\r\n")),
		})
	},
}

// fileError words a file system error without the host's paths.
func fileError(what, rel string, err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return what + " " + rel + ": it does not exist."
	case errors.Is(err, fs.ErrPermission):
		return what + " " + rel + ": permission denied."
	}
	return what + " " + rel + ": " + cli.OneLine(err.Error(), 200)
}

var toolWriteFile = &tool{
	name: "write_file", title: "Write a project file", destructive: true,
	description: "Create or replace a text file of the project, atomically. The path is relative to the project; paths outside it " +
		"are refused. A file that used CRLF line breaks keeps them. pagezero.toml is checked first and refused when it is not valid " +
		"or names a program, a command or a script; files that can be run (.exe, .sh, .bat, .jar, .lua and the like) and the .git folder are refused. " +
		"Needs a trusted folder. The replaced content is not kept: read the file first when it matters.",
	schema: obj(map[string]any{
		"path":    strProp("File path relative to the project, with forward slashes.", maxPathArg),
		"content": strProp("The whole new content of the file (at most 512 KiB).", maxWrite),
	}, "path", "content"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if r := s.trust(); r != nil {
			return r
		}
		root, _ := Root(s.cfg.Dir)
		rel, abs, err := projectPath(root, a.Path)
		if err != nil {
			return errResult(err.Error())
		}
		if len(a.Content) > maxWrite {
			return errResult("The content is longer than 512 KiB.")
		}
		if strings.IndexByte(a.Content, 0) >= 0 {
			return errResult("The content has a NUL byte; only text files are written through MCP.")
		}
		if msg := checkWritable(rel); msg != "" {
			return errResult(msg)
		}
		if msg := checkWritableReal(root, abs); msg != "" {
			return errResult(msg)
		}
		if strings.EqualFold(path.Base(rel), project.FileName) {
			if msg := checkProjectFile(filepath.Dir(abs), a.Content); msg != "" {
				return errResult(msg)
			}
		}
		old, created, err := readOldHead(abs)
		if err != nil {
			if st, e := os.Stat(abs); e == nil && st.IsDir() {
				return errResult(rel + " is a folder.")
			}
			if errors.Is(err, fsutil.ErrNotRegular) {
				return errResult(rel + " is not a regular file.")
			}
			return errResult(fileError("Cannot write", rel, err))
		}
		content := a.Content
		crlf := usesCRLF(old)
		if crlf {
			content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\n", "\r\n")
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return errResult(fileError("Cannot write", rel, err))
		}
		// a folder made through a link must still be inside the project
		if _, _, err := projectPath(root, rel); err != nil {
			return errResult(err.Error())
		}
		if err := writeAtomic(abs, []byte(content)); err != nil {
			return errResult(fileError("Cannot write", rel, err))
		}
		return okResult(map[string]any{"path": rel, "bytes": len(content), "created": created, "crlf": crlf})
	},
}

// oldHeadMax is how much of the old file write_file reads to find its line
// break style.
const oldHeadMax = 64 << 10

// readOldHead reads at most oldHeadMax bytes of the file about to be replaced.
// created is true when the file does not exist. It never blocks on a FIFO.
func readOldHead(abs string) (head []byte, created bool, err error) {
	f, err := fsutil.OpenRegular(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	head, err = io.ReadAll(io.LimitReader(f, oldHeadMax))
	return head, false, err
}

// usesCRLF reports whether the first line break of the file is CRLF.
func usesCRLF(b []byte) bool {
	i := bytes.IndexByte(b, '\n')
	return i > 0 && b[i-1] == '\r'
}

// writeAtomic writes data through the shared safe writer: a reader sees the
// old or the new content, never half, and a hard link, the owner, the mode and
// a symbolic link (one that stays inside the project, see projectPath) are kept.
func writeAtomic(path string, data []byte) error {
	return fsutil.WriteAtomic(path, 0o644, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// checkProjectFile checks a new pagezero.toml before it is written: it must
// load (which refuses every key that names a program, a command line or a
// script) and it must not add a prog8c jar, the one setting that points at a
// file to run.
func checkProjectFile(root, content string) string {
	if len(content) > project.MaxFileSize {
		return "pagezero.toml is longer than the limit."
	}
	p, err := project.Parse([]byte(content), root)
	if err != nil {
		var ve *project.ValidationError
		if errors.As(err, &ve) {
			var b strings.Builder
			for i, is := range ve.Issues {
				if i == 10 {
					b.WriteString("... and more\n")
					break
				}
				b.WriteString("pagezero.toml")
				if is.Line > 0 {
					fmt.Fprintf(&b, ":%d", is.Line)
				}
				msg := is.Message
				if is.Field != "" {
					msg = is.Field + ": " + msg
				}
				b.WriteString(": " + cli.OneLine(msg, 300) + "\n")
			}
			return "pagezero.toml was not written, it is not valid. A project file cannot name programs or commands; those belong to the user's settings.\n" + strings.TrimSpace(b.String())
		}
		return "pagezero.toml was not written: " + cli.OneLine(err.Error(), 300)
	}
	had := map[string]bool{}
	if old, err := project.Load(root); err == nil {
		for _, t := range old.Targets {
			had[t.Prog8c] = true
		}
	}
	for _, t := range p.Targets {
		if t.Prog8c != "" && !had[t.Prog8c] {
			return "pagezero.toml was not written: prog8c names a program (a jar) to run. Set it in PageZero."
		}
	}
	return ""
}
