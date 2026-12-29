# Cartridges (.crt)

PageZero writes and reads C64 cartridge images itself (`internal/cart`); it
does not call `cartconv`. The format is the VICE CRT format 1.0: a 64-byte
header (signature, hardware type, EXROM and GAME lines, name) and CHIP packets
(type, bank, load address, size, bytes). The code is original; it follows the
VICE documentation and was compared with `cartconv` output.

## Types

`cart_type` in a target, and what the writer produces (identical to
`cartconv` for the same bytes):

| `cart_type` | Hardware | EXROM / GAME | Chips written |
| --- | --- | --- | --- |
| `8k` (default) | normal (0) | 0 / 1 | one 8K chip at `$8000` |
| `16k` | normal (0) | 0 / 0 | one 16K chip at `$8000` |
| `ultimax` | normal (0) | 1 / 0 | 8K at `$8000` (ROML) and 8K at `$E000` (ROMH), only those used |
| `magic-desk` | Magic Desk (19) | 0 / 1 | 8K banks at `$8000`, the bank count rounded up to a power of two (up to 64) |
| `ocean` | Ocean type 1 (5) | 0 / 0 (0 / 1 with 64 banks) | 16, 32 or 64 banks of 8K, rounded up from the highest bank; banks 16-31 of 32 sit at `$A000` |
| `dinamic` | Dinamic (17) | 0 / 1 | 16 banks of 8K at `$8000` (128K, always all 16) |
| `funplay` | Fun Play / Power Play (7) | 0 / 1 | 16 banks of 8K at `$8000` (128K, always all 16). You use the logical banks 0-15; the packets carry the value written to `$DE00` (0, 8, 16 ... 56, then 1, 9 ... 57), as `cartconv` writes them |
| `gmod2` | GMod2 (60) | 0 / 1 | 64 banks of 8K at `$8000` (512K, always all 64), flash chips |
| `easyflash` | EasyFlash (32) | 1 / 0 | per used bank: ROML 8K at `$8000` and ROMH 8K at `$A000`, flash chips (up to 64 banks) |

Everything an input does not cover is filled with `$FF`, as in erased flash.
The reader also takes the 4K ultimax chip at `$F000` and EasyFlash ROMH chips
at `$E000`, and validates sizes, banks, addresses, chip count (at most 128) and
the file size (about 1 MB); it never trusts a length field.

## Targets in pagezero.toml

```toml
[[targets]]
name = "cart"
language = "cart"              # or an output that ends in .crt
output = "build/game.crt"      # default: build/<name>.crt
cart_type = "easyflash"        # see the table; default "8k"
eapi = "lib/eapi.bin"          # easyflash only: your EAPI image, see below
cart_name = "my game"          # up to 32 printable ASCII characters
chips = [
  { target = "rom" },                                   # bank 0, at the PRG's load address
  { target = "boot" },                                  # load address $E000: the ROMH chip
  { bank = 1, path = "data/level1.bin" },               # a file, at the start of ROML
  { bank = 1, chip = "romh", path = "data/b1hi.bin" },  # at the start of ROMH
  { bank = 2, path = "data/x.bin", address = 0x8100 },
]
```

- An input is a `target` (its built PRG, placed at its load address, or at
  `address`) or a `path` (a file in the project; a `.prg` is placed like a
  target's PRG, anything else as raw bytes at `address`, default the start of
  the chip). Exactly one of the two.
- `bank` defaults to 0. `chip` is optional: `roml` or `romh`; without it the
  address decides. With it, the whole input must lie in that chip.
- `offset` and `length` take a piece of an input's data (after a PRG's 2-byte
  load address; length 0 is to the end). `spread = true` puts 8K pieces at the
  start of the chip (ROML unless `chip` says otherwise) of consecutive banks
  from `bank` on; no `address`, and an error past the last bank or onto another
  input. A piece carries no debug information. A `path` that is another
  target's `output` makes that target build first.
- Windows in the CPU's address space: `roml` `$8000-$9FFF`; `romh` `$A000-$BFFF`
  (`16k`, `easyflash`; in `easyflash` also its alias `$E000-$FFFF`) or
  `$E000-$FFFF` (`ultimax`). In `16k` and `easyflash` one input may run from
  ROML into ROMH. `magic-desk` and `ocean` have `roml` only (`ocean` also takes
  `$A000-$BFFF` for the same chip).
- Two inputs of one bank must not share a byte (`crt_overlap`). Different
  banks may use the same addresses.
- An EasyFlash cartridge starts in Ultimax mode from the ROMH chip of bank 0:
  something must be placed there (`crt_no_boot` otherwise). The templates show
  the boot code: copy a stub to RAM, write `$DE00` (bank) and `$DE02`
  (`$87`: LED on, 16K mode), then `jmp ($FFFC)`.
- The EasyFlash API (EAPI) is somebody else's code, so PageZero does not ship
  it. Put your own copy in the project and name it with `eapi = "path"` in the
  target (`easyflash` only). The file is checked: 768 bytes, or 770 with a
  PRG load address of `$C000` (or `$B800`), and the signature `eapi` in its
  first four bytes, in ASCII (`$65 $61 $70 $69`) or PETSCII (`$45 $41 $50 $49`, what
  `!pet "eapi"` writes). The check was not verified against a real EAPI file. It is placed in the ROMH chip of bank 0 at `$B800` (offset
  `$1800`; the CPU sees it at `$F800` in Ultimax mode), where programs and
  libraries look for it. It is a normal input for overlap checks: boot code
  must not use `$B800-$BAFF`. Without `eapi` nothing is added; placing the
  image by hand with `{ path = "eapi.bin", address = 0xB800 }` still works but
  is not checked. A project never names a program to run, and nothing is
  downloaded.
- Startup layout of an EasyFlash image: bank 0 ROML (`$8000`) is free (the
  normal 16K-mode program), bank 0 ROMH holds the Ultimax boot code with the
  vectors at `$FFFA-$FFFF` (offset `$1FFA`) and, with `eapi`, the EAPI at
  `$B800`. Chips of banks that hold no input are not written.
- All paths stay inside the project folder (the same checks as every other
  path); the output is written to a temporary file and renamed, and a symbolic
  link at the output is refused.

The programs a cartridge holds are built by
their own targets first; a failing one stops the cartridge build, with its
diagnostics.

## In the IDE

- Build and Run on a program that is an input of a cartridge target build and
  run the cartridge (`ide.PickBuildTarget`). VICE gets it as `-cartcrt FILE`,
  and the machine starts it by itself.
- Debug on a cartridge target starts VICE with the cartridge attached, sets
  the breakpoints, then does a hard reset so that the cartridge boots under
  the debugger (no PRG is autostarted). The debug information of every program
  placed in the cartridge is merged (`debuginfo.Merge`) at the addresses the
  programs were placed at (a program placed with `address` is moved by the
  difference). Breakpoints in the sources of those programs work.
  What it cannot resolve: a debugger cannot see which bank is switched in
  (the bank registers of EasyFlash and Magic Desk are write-only). Banks share
  addresses, so an address covered by programs of several banks shows the
  line of the lowest bank, and a breakpoint on a line of a higher bank stops
  whenever that address runs, whichever bank is mapped then (it can be hit by
  the code of another bank). Code copied to RAM (like the bank-switch stubs
  of the EasyFlash template) has no source line. A program of the cartridge
  that is not built by a target (a raw file) has none either.
- Memory map (View > Toggle Memory Map): the inputs of one bank at the
  addresses the CPU sees them. The chip "Cartridge bank N" steps through the
  banks that hold an input. Overlaps with other segments show as collisions.
- Problems are worded in the UI language (English, Polish): keys `crt_*` in the
  locales.

## Templates

File > New Project: "8K cartridge" (`cart-8k`) and "EasyFlash cartridge with
two banks" (`cart-easyflash`). Both build with the built-in assembler (zpasm)
and no other tool. Their tests check the bytes of the images, and with
`PAGEZERO_VICE_TESTS=1` they are started in VICE and the message is read from
screen memory.

## Tests

- `go test ./internal/cart`: round trips, strict rejects, a fuzz target.
- `PAGEZERO_VICE_TESTS=1 go test ./internal/cart -run Cartconv`: byte for byte
  against `cartconv`, every type (skipped when it is not installed).
- `PAGEZERO_VICE_TESTS=1 go test ./internal/vice -run 'Cartridge|CartTypes|EAPI'` (the new types and an EasyFlash image with a stand-in EAPI) and
  `./internal/templates -run RealVICE`: boot in a real VICE (`-sounddev dummy`,
  ROMs from the local VICE install only, none in the repository).
