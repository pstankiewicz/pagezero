# MOSpeed (BASIC V2 to 6502)

MOSpeed is the BASIC V2 cross compiler of Egon Olsen's BasicV2 project
(https://github.com/EgonOlsen71/basicv2, Java, release 1.0.7.3 when this was
written). PageZero does not compile BASIC itself here: it is an adapter that
runs the jar the user set up, reads what it prints and writes, and shows the
generated assembly in the 6502 panel.

**Status: verified against MOSpeed 1.0.7.3** (the `basicv2.jar` of that
release, run with Eclipse Temurin 21 on macOS). The formats below were checked
on real output of small programs; the fixtures are in
`internal/toolchain/testdata/mospeed/`. The Windows and Linux behaviour of the
adapter is untested, and other MOSpeed versions may print differently.

## Set up

- `tools.mospeed_jar` in the user settings: the absolute path of `basicv2.jar`
  (from `dist/` of the BasicV2 repository). A project file cannot name it.
- `tools.java`: the same setting the KickAssembler and Prog8 builds use; when
  empty, `JAVA_HOME/bin/java` and then `java` in `PATH` are tried. A Java that
  does not answer `java -version` (the macOS stub) is refused. MOSpeed needs
  Java 11 or newer. No other language needs Java.

A missing jar or Java is reported with its own words in English and Polish
(`mospeed_no_jar`, `mospeed_bad_jar`, `mospeed_no_java`, `mospeed_bad_java`),
in the problems panel and in the 6502 panel.

## Project target

```toml
[[targets]]
name = "fast"
language = "basic"             # or "auto" with a .bas source
compiler = "mospeed"
mospeed_options = ["nlangopt=true", "compactlevel=4"]
sources = ["src/main.bas"]     # exactly one file
```

`compiler = "mospeed"` is accepted only for BASIC targets. The options are a
whitelist (`toolchain.MoSpeedOption`), written `name=value`:

- booleans: `constfolding`, `constprop`, `constopt`, `ilangopt`, `nlangopt`,
  `smartlinker`, `deadstoreopt`, `deadstoreoptstr`, `deadcodeopt`, `loopopt`,
  `floatopt`, `xfloatopt`, `intopt`, `alloff`, `inlineasm`, `printopt`,
  `arrayopt`, `assignmentopt`, `varopt`, `tolower`, `flipcase`, `nondecimals`,
  `boost`, `bigram`;
- addresses (decimal or `$hex`, 0-65535): `progstart`, `varstart`, `varend`,
  `runtimestart`, `sysbuffer`;
- `compactlevel` (0 to 99), `forcedints` (variable names, `ALL!`, `AUTO!`),
  `memhole` (`start-end,...`, at most 8 ranges).

Known MOSpeed quirk: `10 next` alone compiles without an error (exit 0).

Never allowed: `target`, `specops` and `symboltable` (file names), `vice` (it
starts a program), `deploy` (network), `platform`, `addressheader`,
`multipart`, `compression` and `generatesrc` (they change what is written).
The same check runs in the project loader, in the build and in the preview.

## Build

`java -Xmx768m -Djava.awt.headless=true -cp <jar>
com.sixtyfour.cbmnative.shell.MoSpeedCL <options> -target=<name>.prg
<source>`, run in the folder of the output (`build/` by default), so MOSpeed
gets a plain file name (its option parser splits at `=`). Timeout 60 s, the
output kept up to 1 MB, cancellation kills the process.

Exit codes seen in the source: 0 success, 10 BASIC error, 15 compile or
assembler error, 6 unreadable source, others for bad options and write
failures. A non-zero exit with no readable message becomes "mospeed exited
with status N". A zero exit that wrote no usable `.prg` is an error too.

### Errors

MOSpeed prints (to stdout) lines like:

```
!!! Error compiling BASIC program: Error in line 30: Syntax error: 30 for i=1
Caused by: ...
!!! Error compiling: <text>
Error at: 20 goto 10
!!! Error running assembler: <text>
WARNING: Compiled program's length exceeds memory limit: ...
```

(MOSpeed also prints the same error once more in capitals, `ERROR IN LINE 20:
...`; that line is ignored. A Java exception of the compiler comes out as the
message, for example `Cannot invoke "...Atom.isConstant()" because "left" is
null` for `20 poke 1,`. An assembler error carries the position of the
generated assembly in front, `Line 793\t.dc7\tMissing line number in BASIC
program: 99`; it is dropped.) `toolchain.MoSpeedParse` reads them with a linear scanner (line length and
count capped, at most 200 diagnostics, control characters replaced). The BASIC
line number is turned into a source line by `toolchain.BasicLines` (a line
that starts with its number; the first one wins). A program written with
labels instead of numbers (the first non-blank line does not start with a
digit) is renumbered by MOSpeed from 100 in steps of 10 over the lines that
are not empty and do not start with `!`; `BasicLines` applies the same rule,
so these errors and the debug map reach the right line too. A jump to a line
that does not exist is an assembler error ("Missing line number in BASIC
program: 99", exit code 15) that names only the target; the diagnostic goes to
every source line that jumps there (`BasicLines.Jumps`: the numbers after
GOTO, GOSUB, ON ... GOTO/GOSUB lists, THEN, RUN and LIST, outside strings, REM
and DATA; at most 20 lines; `GO TO` written with a blank is not recognised). A number that is not in the
source puts "BASIC line N:" in front of the text. "Error at:" gives a line to
an error that had none; "Caused by:" is appended to the message.

Does MOSpeed run code from the project? No: it only reads the source and
writes the program. Inline assembly (`inlineasm`) is compiled into the
output; it does not run on the host. So the build is not gated on a trusted
folder (like ACME, 64tass and the C compilers). The only options that start a
program or reach the network are not in the whitelist.

### Debug information

A debug-profile build also passes `-generatesrc=true` and reads the `.dbg`
file (next to the output, as `<output>.dbg`; the `.il`, `.nl` and `.asc` files
land there too). Every `LINE_<n>:` label starts the code of BASIC line n up to
the next label (`toolchain.MoSpeedBlocks`; the last block ends by the same
end-of-program rule as the preview; see below). Line n is found in the
source by its number, so each source line gets its address range
(`Result.Debug`, `Loc.Basic` = n) and breakpoints on BASIC lines work. A
source whose lines MOSpeed does not number as expected gets a warning and no
map. A release build asks for nothing extra and has no debug info. A real run
checks it: with `PAGEZERO_VICE_TESTS=1` the test
`TestMoSpeedRealBreakpointOnBasicLine` puts a breakpoint at the address of
BASIC line 40, loads the program into VICE through the monitor and checks the
stop and `LineAt`. (The test loads the program through the monitor, as the debugger does; a
program given to `vice.Launch` with `-autostart` loads as well. A memory read
of a running VICE can be stale, so the test pauses before it reads.)

## 6502 preview

The provider `mospeed` (`internal/preview/mospeed.go`) is chosen instead of
the built-in BASIC listing when the target of the shown `.bas` file says
`compiler = "mospeed"`; every other BASIC file keeps the built-in listing. It
is an external provider, so it follows the same trust rules as C and Prog8:
on demand with the Refresh button, and live (on edits and on save) only in a
trusted folder (File > Trust Project Folder).

It compiles a copy of the open buffer in a private temporary folder with
`-generatesrc=true` and reads:

- `<target>.dbg`: one line per assembled line, `<n>\t.$<hex address>\t<text>`;
- the program itself, for the bytes, the sizes and the cycles.

Rows:

- a header row for each `LINE_<n>:` label MOSpeed writes before the code of
  BASIC line n, with the BASIC text; it and the rows after it map to the source
  line of that number (two-way sync works as for the other providers);
- instruction rows with the assembly text (labels and constants as MOSpeed
  names them), address, bytes and base cycles (taken from the opcode at that
  address, and only when it is the mnemonic the text names); a `.byte` and
  similar line is data with its bytes;
- a `JSR` or `JMP` into the BASIC or KERNAL ROM carries the note `ROM
  <name>` (`memmap.Describe`, for example `ROM CHROUT`), or `ROM $xxxx` for
  an address with no name.

What is not listed: the runtime library MOSpeed links after the program. In
the real output the program part ends with `JSR END` and `RTS` after the last
`LINE_<n>:` label, and the runtime starts with labels written without a colon
in front of an instruction (`END   LDX SP_SAVE`). The rule: the part ends after
the first `RTS` (or a `JSR END` / `JMP END` with no `RTS` after it) after the
last label, at the first line whose first word is not a mnemonic, a directive
or a label with a colon (`MoSpeedRuntimeStart`), or after 4000 lines. Labels
inside the program have a colon (`FORLOOP0:`, `RBEQ_0:`, `dcloop405_1:`) and
stay in. `LINE_0:` (the artificial line 0) is a header row with no source line;
a BASIC line with no code (a label line, which MOSpeed turns into a `rem`) has
no rows. The `.nl` file (assembly with comments) and the `.il` file are written
to the temporary folder but not read. `.dbg` addresses are those of the
program in the PRG (checked with the debugger run above).

MOSpeed's ROM names are in the assembly itself: the generated `.nl` starts
with constants such as `CHROUT = $FFD2` and `REALFAC = $BBA2`
(`toolchain.ParseMoSpeedConstants`), and the code calls them by name. The
note of a `JSR` or `JMP` into ROM is decided from the bytes: the KERNAL
routines by `memmap` (`ROM CHROUT`), the BASIC ROM ones by MOSpeed's own name
for the address (`ROM REALFAC`), else the address (`ROM $BBA2`). The program
part of a listing rarely calls ROM directly (it calls MOSpeed's runtime); the
tests check the real runtime rows.

Not done: the MOSpeed named-address table (`rom-c64.txt`, `memloc-c64.map`,
`runtime.map` in the jar's resources) is not used; a ROM routine is named only
where `internal/c64/memmap` knows it. The compiler comparison and the
optimisation menu are for C only.

## Tests

- Fakes (always): `internal/toolchain/mospeed_test.go` (options, command line,
  parser, caps), `internal/build/mospeed_test.go` (a shell script as `java`:
  arguments, working directory, errors mapped to lines, exit without message,
  no program written, timeout, cancellation, 3 MB of output, refusals, tool
  detection; skipped on Windows), `internal/preview/mospeed_test.go` (the test
  binary as `java` with `testdata/mospeed/main.dbg`), and
  `internal/ui/mospeed_opts_test.go`.
- Fixtures from real output (always): `internal/toolchain/mospeed_real_test.go`
  (errors of three failing programs, the blocks of a numbered and of a label
  program, the label numbering against MOSpeed's own `.asc`) and
  `internal/preview/mospeed_real_test.go` (rows with bytes, cycles and source
  lines from the real `.prg` and `.dbg`).
- Real MOSpeed (opt-in): `PAGEZERO_MOSPEED_TESTS=1
  PAGEZERO_MOSPEED_JAR=/abs/path/basicv2.jar` and a Java on `PATH` or in
  `JAVA_HOME`, then `go test -p 1 ./internal/build ./internal/preview -run
  'MoSpeedReal|RealBreakpoint' -v`. The build test compiles a program, checks
  the load address, the debug map, a syntax error, a jump to a missing line, an
  error in a label source and a debug build of a label source. With
  `PAGEZERO_VICE_TESTS=1` and `x64sc` on `PATH` it also runs the program in
  VICE (`-sounddev dummy`) and waits for the border colour, and the
  breakpoint test runs. The preview test lists rows of a numbered, a label and
  a broken source. All of it passed with MOSpeed 1.0.7.3, Temurin 21.0.13 and
  VICE (x64sc) on macOS.
