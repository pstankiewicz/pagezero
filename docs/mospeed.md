# MOSpeed (BASIC V2 to 6502)

MOSpeed is the BASIC V2 cross compiler of Egon Olsen's BasicV2 project
(https://github.com/EgonOlsen71/basicv2, Java, release 1.0.7.3 when this was
written). PageZero does not compile BASIC itself here: it is an adapter that
runs the jar the user set up, reads what it prints and writes, and shows the
generated assembly in the 6502 panel.

**Status: not verified against a real MOSpeed.** No Java was installed where
this was written. The command line, the option names, the output files and the
message formats come from the MoSpeedCL source and the "MOSPEED native
compiler" document of the release. The tests use a fake `java`. The opt-in
real tests (below) are written but were never run.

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

`toolchain.MoSpeedParse` reads them with a linear scanner (line length and
count capped, at most 200 diagnostics, control characters replaced). The BASIC
line number is turned into a source line by `toolchain.BasicLines` (a line
that starts with its number; the first one wins). A program written with
labels instead of numbers is renumbered by MOSpeed, so its errors cannot be
mapped: the text then starts with "BASIC line N:". "Error at:" gives a line to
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
end-of-program rule as the preview, an assumption). Line n is found in the
source by its number, so each source line gets its address range
(`Result.Debug`, `Loc.Basic` = n) and breakpoints on BASIC lines work. A
source with labels instead of numbers gets a warning and no map. A release
build asks for nothing extra and has no debug info. The addresses are what
the `.dbg` says; the real file was never seen.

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

What is not listed: the runtime library MOSpeed links after the program. The
program part ends after the first `RTS` (or `JSR END` / `JMP END` with no `RTS`
after it) following the last `LINE_<n>:` label, at the first label that is not
a `FORLOOP...` one, or after 4000 lines. This end rule and the exact layout of
the `.dbg` and `.nl` files (what `LINE_0` and the stub before it look like,
whether the end code is `JSR END`) are assumptions; check them against a real
run with the opt-in test and correct `mospeedRows` if they differ. The `.nl`
file (the assembly text with comments) and the `.il` file are written to the
temporary folder but not read.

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
- Real MOSpeed (opt-in): `PAGEZERO_MOSPEED_TESTS=1
  PAGEZERO_MOSPEED_JAR=/abs/path/basicv2.jar go test ./internal/build
  ./internal/preview -run 'MoSpeedReal' -v`. The build test compiles a small
  program, checks the load address and a mapped syntax error, and with
  `PAGEZERO_VICE_TESTS=1` and `x64sc` on `PATH` also runs the program in VICE
  (`-sounddev dummy`) and waits for the border colour at `$D020`. The preview
  test logs the first rows to compare by eye.
