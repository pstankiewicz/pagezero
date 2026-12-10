# zpasm: the built-in assembler

zpasm is a 6502 assembler written in Go, built into PageZero. It needs no
external tool. It reads two dialects: ACME and 64tass.

## Selecting it

In `pagezero.toml`, set `assembler` on a target to `zpasm` (dialect guessed
from the source), `zpasm-acme` or `zpasm-64tass`. When no external assembler
is configured and none is installed, `.asm` sources build with zpasm. An
installed ACME or 64tass is still preferred when the project does not name
an assembler.

## Output

- `.prg` (load address, then the bytes) and raw `.bin`.
- A VICE label file (`.vs`).
- A debug file (`.zdbg`) mapping address to source line, including macro,
  loop and repeat expansions. `internal/debuginfo` loads it.
- The Go API (`zpasm.Assemble`) takes in-memory buffers and returns, per
  line: address, bytes, cycles (with page-cross and branch notes) and the
  macro expansion chain.

## Supported

Both dialects: labels, local and anonymous labels, `*=`, `<` and `>`,
data directives, include and binary include, conditionals, loops, macros,
scopes, logical program counter, illegal opcodes (from the `m6502` table).
Includes resolve relative to the including file; backslashes are accepted;
paths may not leave the project root.

Symbol names: a mnemonic can be a constant name (`top = $10`), and a mnemonic
that always needs an operand (`top`, `lda`) alone on a line is a label.
Mnemonics without an operand (`rts`) in column 0 are instructions. The only
reserved names are 64tass's `pi`, `true` and `false`.

ACME: `!source`, `!binary`, `!byte/!word/!text/!fill/...`, `!if/!ifdef`,
`!for`, `!macro` with `+name`, `!zone` and `{ }` blocks, `!pseudopc`
with a block, `!initmem`, `@local` and `+`/`-` labels.

64tass: `.include`, `.binary`, `.byte/.word/.text/.fill/...`, `.if/.else`,
`.for`, `.rept`, `.macro` with `#name`, `.proc`, `.block`, `.logical`,
`_local` and `+`/`-` labels, `.encode`-free text (none and screen).

## Not supported (reported as errors with file, line and column)

ACME: `!cpu` other than 6502/6510, `!convtab`/`!ct`, `~` by-reference
macro parameters, `!do ... while`, 65816 directives, `!scrxor`, `!ignore`,
`!trace`, `!cbm`, `!pseudopc` without a block. `!to` and `!sl` are
accepted and ignored.

64tass: `.section`/`.dsection`, `.segment`, `.virtual`, `.cdef`/`.edef`/
`.tdef`, encodings other than none and screen, `.switch`, `.while`,
`.assert`, `.var`, `.ifdef`, 65816 directives.

Unknown directives are always an error, never silently skipped.

## Gutter

In assembler files the editor gutter shows, per line, the address, the
6502 cycles (`4`, `4+` when a page cross or a taken branch adds more) and the
number of bytes. It is computed from the unsaved buffers, about 150 ms after
the last key, in a worker goroutine (`internal/gutter`); the key path never
waits for it, and nothing runs while the editor is idle.

- Which entry source is assembled: the target of `pagezero.toml` whose
  source is the file; for an included file, the first assembler target whose
  assembly reads it (the one that included it last time goes first); else the
  file on its own. Unsaved buffers of included files replace the disk copy.
- Only targets zpasm would build: `assembler` is `auto`, `zpasm*`, `acme` or
  `64tass` (the last two are assembled by zpasm in that dialect).
  KickAssembler, ca65 and DASM targets get no columns.
- A line that ran several times (macro or loop body) shows its first run;
  a macro call line shows the total of the call. Lines with an error show
  nothing (the diagnostics are in the Problems panel after a build).
- Over 256 KB of source (entry and includes together) the columns stay
  empty: the assembler needs memory in proportion to the source.
- View menu command `view.asmInfo`, setting `[editor] asm_info` (default
  on).
