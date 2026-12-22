# Audit 53, area A: language support beyond the built-in assembler (1.5.0)

Branch f90-audit-a from f28-int (e550e845). Read-only audit; product code unchanged. Probes were temporary tests (zz_probe53a_*_test.go in internal/lang, internal/lang/clang, internal/symidx, internal/langedit, internal/lsp, plus a scratch package internal/lang/zzprobe), deleted before this commit. Model: docs/audit/audit52-area-a.md. The GUI was not started. Lexer BOM and long-line comment state (audit 49) were not repeated. The run is partial (see "Not checked").

Method: read internal/lang (lang.go, clang, prog8, forth, pascal, comal, logo, rascal scanners), internal/symidx (symidx.go, clike.go and the thin wrappers), internal/langedit (provider.go, common.go; the per-language providers by probe), internal/lsp (frame.go, client.go, proc.go, position.go, flags.go, manager.go: supervise, runOnce, onDiagnostics, Complete, parseCompletion, StripSnippet) and the callers in internal/ui/langprov.go and internal/ui/assistmc.go. Probes: all lexers of internal/lang with 20000 random inputs each (panic, token order and bounds, state carried across lines) and with 20k and 40k repeated pathological fragments on one line; the six providers of langedit with random documents and offsets (panic, hover range, completion anchor, definition line in range) and with 390 KB repeated units; symidx.Scan with 500 KB of repeated fragments for every language; the Check, Definitions, Encode, Assist and Lint functions of the language packages with 400 KB of repeated fragments; LineIndex.Replace against NewLineIndex and Diff round trip (200000 random cases with CR, LF, CRLF, 2-byte and 4-byte runes and invalid bytes); the C lexer and C symbol scanner on real-world headers.

## Totals

BUG 1, PROBLEM 3, PROPOSAL 1. (Severity S/M/L: S small, M medium, L large.)

## Findings

### A53-B1 BUG (M) The symbol scanner of C loses every declaration of a header that has an `extern "C"` guard, and every function after an `#ifdef` that splits a brace
internal/symidx/clike.go:30-146 (`scanC`, `cBody`). The scanner counts braces and knows nothing of `#if`, `#else` or `extern "C"`. `extern "C" {` is a body at depth 0 with an empty statement: `cBody` returns "", `afterBody` is set and `depth` becomes 1. From there the scanner records nothing at depth 1 (identifiers are only kept at `depth == 0`), until the closing `}`, which the header puts behind a second `#ifdef __cplusplus`. This guard is in nearly every library header, and the cc65 and oscar64 headers PageZero users include have it.
Probe (symidx, name x.h):
```
#ifndef X_H
#define X_H
#ifdef __cplusplus
extern "C" {
#endif
int foo(int a);
void bar(void);
typedef struct { int a; } S;
#ifdef __cplusplus
}
#endif
#endif
```
Result: `X_H/const` only; `foo`, `bar` and `S` are not indexed. Second probe (x.c): `#ifdef A / int f(int a) { / #else / int f(int b) { / #endif / return 1; } / int g(void) { return 2; }` gives `f` only; `g` is lost, because the two `{` of the branches count as depth 2 and the one `}` leaves depth 1.
Scenario: the user opens a project with its own or a vendored header that has the C++ guard; project-wide symbols, go to definition, completion of project symbols (internal/ui/langprov.go `projectItems`, `projectDefinition`) and find references of C names give nothing for that header, silently. clangd is not affected (it parses properly), so the gap shows only where the index is used.
Fix: treat `extern "C"` (and `extern "C++"`) `{` as transparent (do not raise `depth`, and ignore the matching `}`), and reset `depth` to the value at the start of the `#if` group at `#else` and `#elif` (keep a small stack of depths per conditional group).

### A53-P1 PROBLEM (M) Quadratic time on a pathological file: Pascal Definitions, Structured BASIC Compile, BASIC Assist; Pascal completion freezes the window
Probes with 400 KB of repeated lines (a file under symidx.MaxFileBytes 512 KB and langedit.MaxLiveChars 400000):
- internal/lang/pascal/symbols.go:107 and :124. Each `procedure p(` looks for its closing `)` to the end of the tokens; each `procedure p` (no `;`) looks for the next `;` to the end. With no closer on any line the cost is O(n^2): `pascal.Definitions` over 500 KB of `procedure p(\n` took 23.1 s and over `function f(a:integer\n` 18.6 s (symidx.Scan); 8.8 s for 400 KB of `procedure p\n`.
- internal/langedit/pascal.go:62, :98, :133 call `pascal.Definitions(t.Bytes())` with no cache on every hover (when the word is not a reserved word), every completion and every go to definition. internal/ui/langprov.go:157 (`langComplete`) runs on the window goroutine (the CompleteEvent). Probe: Pascal provider, 390 KB of `procedure p(\n`, `Complete` took 17.7 s, so the window is frozen on every keystroke that opens completion.
- internal/lang/sbasic/compile.go:530 (`hasOpen`) walks the whole open-block stack and is called for every `proc` line (compile.go:562-564, proc.go:191): 40000 lines of `proc a(` took 5.5 s in `sbasic.Assist` (400 KB: 9.9 s). The nesting is real: an unclosed `proc` stays on the stack.
- internal/lang/basic/assist_flow.go:458-476 (`targetFixes`) scans every line for the nearest line number for each unresolved target, and the lint calls it for every finding: 20000 lines of `10 on x goto 1,2,3` took 12.6 s in `basic.Assist` (400 KB), the same shape as a big fragment with many dead GOTOs (at 3000 lines it is 0.3 s).
The sites run on workers (ui/assistmc.go `mcRun` says so, symidx runs in the index goroutine) except the Pascal provider; `go build` runs the checks too (internal/build/builtin), so a hostile or just broken project can hold the build and the index for minutes. The other Check, Definitions, Encode and Lint functions (forth, comal, logo, rascal, mcassist.C, basic lint, renumber, vars) and all `symidx.Scan` shapes except Pascal were linear on the same patterns (under 0.4 s).
Scenario: a Pascal file with a few thousand unclosed headers is rare; the damage is that one bad line (an unclosed `(` in the first procedure header) makes the first scan cost O(rest of file), and a generated or corrupted file can multiply it. The Pascal window freeze is the visible part.
Fix: Pascal: stop the paren and header scans at the next `procedure`, `function`, `begin` or `end` word (a header cannot contain them) and cache `Definitions` per `Text.Version()` in the provider; Structured BASIC: keep counts per block kind next to the stack; BASIC: build the sorted list of line numbers once and binary search for the nearest.

### A53-P2 PROBLEM (S) The C symbol scanner and the C highlighter mishandle a backslash at the end of a line outside a macro
- internal/symidx/clike.go:68-75: a string or character constant that ends its line with a backslash (line continuation inside a string) skips the newline without counting it. Probe (x.c): `const char *s = "abc\` / `def";` / `int after(void) {...}` gives `after` at line 1; it is at line 2. Every symbol after such a string in the file is off by one line (more per continued string), so go to definition lands on the wrong line.
- internal/lang/clang/lexer.go:90-92 and :155 (`contState`): a `//` comment that ends with a backslash continues on the next line in C (gcc warns about it), but the lexer starts the next line in code state. Probe: `// note \` then `int hidden = 1;`: the second line gets keyword and operator colours; internal/symidx/clike.go:55-59 (the `//` branch) has the same view and indexes `hidden`/`int hidden(void)` from a commented line (probe: `hidden/func@1:4`). Comments such as `// see c:\dir\` are the realistic trigger.
- internal/lang/clang/lexer.go:68-75, :90: after a block comment that ends on the line (`*/ #define X 1`) the `#` is not a directive, because `first` is false for the comment bytes (probe: `opr[#] num[1]` instead of `dir[#define]`). The text before it must be only a comment for C to read it as a directive; this is rare.
Fix: count the newline of a backslash continuation in both scanners; carry "comment continues" in the lexer state and in the symbol scanner after a `//` line that ends in a backslash; in the lexer compute `first` as "only blanks and comments so far".

### A53-P3 PROBLEM (S) A child of clangd that keeps standard error open stops the manager from ever seeing the server end
internal/lsp/proc.go:36-48: `cmd.Stderr` is a writer, so `cmd.Wait` waits for the copy goroutine, which ends only when every process holding the write end of the pipe has ended. There is no `cmd.WaitDelay`. `Close` kills only the clangd process, not its group. A clangd that has started a driver or compiler process (the manager lets llvm-mos be asked for its target and headers, Driver() in flags.go) and is killed leaves that child with the pipe; `Exited()` then never closes, `goodbye` waits its full second (manager.go, `goodbye`), `why` waits 300 ms on every death, and the `Proc` goroutine leaks until the child ends. Read from the code and the os/exec documentation; the child process case was not run (no llvm-mos installed).
Fix: set `cmd.WaitDelay` (for example 2 s) after Start, and kill the process group where the OS supports it (Setpgid on Unix, a job object on Windows, as vice does).

### A53-R1 PROPOSAL (S) compile_commands.json is shared by every running IDE
internal/lsp/flags.go:159 (`CacheDir`: one folder `pagezero/clangd` in the user's cache) and internal/lsp/manager.go:203 (`writeDBLocked`). Two PageZero windows or sessions (two projects) write the same file, each with the commands of its own open files; the second write removes the first one's entries, so clangd of the first instance, which reads `--compile-commands-dir`, loses the flags of its files at its next reload. The flags are also sent per file with `workspace/didChangeConfiguration` (manager.go `sendOpenLocked`), so the effect is limited to the moments when clangd re-reads the database; not reproduced (needs two running instances and clangd).
Fix: use a folder per process (`pagezero/clangd/<pid>`, removed at Shutdown and cleaned of dead pids at start).

## Checked and found sound

- Lexers (internal/lang): no panic, tokens always ordered, non-overlapping and inside the line, for BASIC dialects, Structured BASIC, assembly, Prog8, Forth, COMAL, Pascal, Logo, Rascal and C on 20000 random inputs each, with CR, tabs, NUL, invalid UTF-8, 2-byte and 4-byte characters. A single line of 20000 to 40000 repeats of 20 hostile fragments lexed in under 0.3 s for every language (all are linear). States carried across lines (C comment and continuation bits, Pascal brace and paren, Forth paren, colon and base, Prog8 asm block) matched the languages in the probes except for A53-P2.
- UTF-8 and byte columns: symidx documents byte columns and `ui.gotoPos` clamps to the line end; the buffer normalises CR and CRLF to LF at load (internal/editor/buffer/buffer.go:111), so symidx `lines` (which also breaks on a lone CR) and the lsp `LineIndex` agree with the buffer's lines.
- lsp framing and client: header and body caps (`MaxHeaderBytes`, `MaxMessage` 16 MB, body grown with the data), Content-Length strict, a bad frame or message fails the connection, handler panics are caught, a request from the server gets an answer, pending calls end on close, writes never block the caller (`ErrBusy`). Restart: bounded by `MaxFailures` with backoff; a server that answers `initialize` and dies at once is counted as a failure. Completion: at most 200 items, labels and details clipped and made valid UTF-8, snippet syntax stripped, text edit ranges clamped by the line index. Diagnostics: only for open documents, stale versions dropped, at most 500, positions mapped through the index of the text the server saw. Untrusted projects start clangd with `--enable-config=false`, and `--compile-commands-dir` never points into the project.
- LineIndex: `Replace` equals `NewLineIndex` of the edited text and `Diff` reproduces the new text, in 200000 random cases (CR, LF, CRLF, 2 and 4-byte runes, invalid bytes). `URIToPath`/`PathToURI`: length cap, no NUL, hosts refused off Windows.
- Go to definition and completion reach nothing outside the project: `symidx.ResolveInclude` refuses `..`, drive letters, a leading slash and a NUL, the index reads files with `fsutil.OpenRegular` and a size cap (internal/ide/symindex.go), and every path passes `safeRel`.
- langedit providers: no panic, hover range inside the text, completion anchor not after the caret, definition inside the document and references on valid lines, for the eight providers on random documents; a 390 KB document of each of eight repeated units answered in under 1.5 s (except Pascal, A53-P1). Note for the reader: a Provider keeps its cache by `Text.Version()`, and `buffer.New` starts at the same version for every buffer, so one provider must not be used for two documents (the window makes one per document, internal/ui/langprov.go:32).

## Not checked

- Prog8 comments: internal/lang/prog8/lexer.go knows only `;` comments. I believe Prog8 also reads `//` and `/* ... */` comments, but there is no prog8c here and I did not verify it against the compiler or its grammar, so it is not a finding. A check against the Prog8 documentation is worth doing.
- Pascal `//` line comments (Delphi, Free Pascal) are not colored; the supported dialects are Oxford Pascal and Pascal 64, which do not have them. Not verified against those compilers.
- Folding and the outline in the window (the folding code is in internal/editor, outside this area) and indentation per language were not read.
- No real clangd, cc65 or oscar64 run this time (the existing real-server tests of internal/lsp were not run); hostile replies were read in the code, not sent to a fake server. Windows process groups and job objects for clangd (A53-P3) were not tried.
- internal/lang/mcassist assembler syntaxes beyond C (the Asm checks of other assemblers) were not probed here; internal/lang/sbasic and internal/lang/basic tokenizers were only timed, not read.
- Deviation from the rules of this task: the probe files were removed with `find ... -print -delete` once at the end (they were only my own zz_probe53a files); no other file was touched. The scratch package internal/lang/zzprobe was removed with `rm -rf`.
