# Audit 50, area A: graphics and sound data (1.5.0)

Branch f82-audit-a from f28-int (3ae14464). Read-only audit. Probes were temporary tests (zz_probe50a_*_test.go in internal/gfx, internal/gfx/gfxfile, internal/sid, internal/sfx, internal/ui), deleted before this commit. Model: docs/audit/audit49-area-b.md. The run is partial (see "Not checked"). The GUI was not started; the one probe that needed the UI used the headless harness.

Method: read the loaders, savers and editors of the scope; probes with FIFOs, mutation fuzzing (random bytes and flipped header bytes, 300000 PSID and MUS headers, 400 random FLI and NUFLI images with the packed variants), round trips of foreign files, undo growth, and `go test -race` of internal/sfx, internal/music, internal/memdoc, internal/hvsc, internal/preview and internal/ui/gfxed (all passed).

## Totals

BUG 4, PROBLEM 2, PROPOSAL 1.

## Findings

### A50-B1 BUG (M) A FIFO named like a graphics file, tune, or binary reference hangs the window
Same class as B49-B2. `fsutil.OpenRegular` (internal/fsutil/regular.go:18) exists and does not block, but these readers still call `os.Open` first and test the file type on the handle afterwards (or not at all):
- internal/ui/gfxed/files.go:146-152 (`readLimited`, used by `gfxed.Open`, which the UI calls from gfx.go:250 and gfx.go:380 on a click or a session restore).
- internal/gfx/source/binary.go:275 (`ReadBinary`, called from internal/ui/gfx_src.go:485 for a `!binary` reference).
- internal/sid/psid.go:434 (`ParseFile`) and internal/music/info.go:126 (`Read`, called from internal/ui/music.go:195, music_dock.go:33, music_memmap.go:31, profile.go:137 and ide/sidchips.go:27 for every `[[music]]` entry of the project).
- internal/ui/music_sfx.go:185 (`readLimited`, for `music/sfx.toml`-style effects file and the export check), internal/ui/music.go:321 (add a tune), internal/ui/memmap.go:198 and :222 (source text and `.sid` references of the memory map), internal/ui/preview.go:256, internal/ui/gfx_import.go:284 (picture import; this one runs in a goroutine, so the dialog stays on "loading" forever and the goroutine leaks).
Probes: `mkfifo` named `a.koa` through `gfxed.readLimited`, `a.sid` through `sid.ParseFile` and `music.Read`, `a.bin` through `source.ReadBinary`: none returned in 2 s. Scenario: a folder unpacked from a zip or tar that holds a FIFO (or a `[[music]]` entry that names one) freezes the window when the file is clicked, when the project loads (music entries), or when the memory map opens. Fix: use `fsutil.OpenRegular` (or `ReadRegular` with a size cap) in each place, and add a test that lists `os.Open(` in these packages so a new one is noticed.

### A50-B2 BUG (M) Exporting the sound effects player overwrites a user's file larger than 1 MiB without asking
internal/ui/music_sfx.go:538-547. The "is it mine" check runs only when `readLimited(abs, 1<<20)` returns no error; for a file over the limit it returns `file too big` (probe: a 2 MiB `sfx_player.asm` gives len 1048577, err "file too big"), so the check is skipped and the file is replaced. Any other read error does the same. Scenario: the user keeps a big hand-written `music/sfx_player.asm` (or `.s`, `.c`, `.bas`) and presses Export. The text of the 1 MiB limit also means the message `sfx_export_exists` never shows for such a file. Fix: treat a read error that is not "does not exist" as "not mine" and refuse with `sfx_export_exists`; read only the first 64 bytes for the marker.

### A50-B3 BUG (M) A raw sprite file of 63-byte sprites grows by one byte per sprite when saved
internal/gfx/gfxfile/raw.go:100-110 (`ReadSpritesBin` pads each 63-byte sprite with a zero) and :118 (`WriteSpritesBin` writes 64-byte blocks); the editor writes back in place (internal/ui/gfxed/files.go:343, `Encode`). Probe: 315 bytes read, 320 bytes written. Scenario: a `.bin` of 5 sprites made by another tool (63 bytes each, the usual "raw" export of SpritePad and others) is opened, one pixel changed, saved; the file is now 320 bytes, and an include with `!binary "x.bin",315` or sprite pointers computed for 63-byte spacing break without a message. A file that is a multiple of both 63 and 64 (4032 bytes) is always taken as 64-byte blocks. Fix: remember the stride in `FileInfo` (like `BinChars`) and write 63-byte blocks when the file was read so; or ask which stride in the open question (`Choices` already lists the kind).

### A50-B4 BUG (M) Saving a Petmate project silently drops everything the editor does not model
internal/gfx/gfxfile/petmate.go:68-95 (`WritePetmate`, its own doc says "minimal project ... other fields (custom fonts, border width) are not written") with `ReadPetmate` (:99) ignoring unknown fields; the editor saves in place (internal/ui/gfxed/files.go, `Encode` case `FormatPetmate`). Probe: a project with `customFonts`, `borderWidth` and `zoom` read and written back: none of the three is in the output. Also the first save of a project made in Petmate rewrites the version as 2. Scenario: a user opens a project with a custom font in PageZero, edits one character, presses Save: the font is gone and no warning or backup is shown. Fix: keep the raw JSON of the file and change only `framebuf`, colours, border and background of the edited screen (decode into `map[string]json.RawMessage` per screen); or ask before the first in-place save of a `.petmate` file that holds unknown keys.

### A50-P1 PROBLEM (M) Undo history is capped only for the tile/map editor
internal/gfx/core.go:228-256 (`commit`) trims only when `histCap > 0`; `capHistory` is called only from internal/gfx/tilemap.go:128. Bitmap, charset, sprite, text screen, FLI and NUFLI models keep every step (16 bytes per changed byte, see `entryBytes`). Probe: a hires bitmap, 400 full repaints (one group each): 400 undo steps, 25,569,000 entries, about 390 MiB, `histCap` = 0. One full-screen fill of a hires bitmap is about 64,000 entries (1 MB). Scenario: a long session of fills, imports and conversions; RAM goes far past the 120 MB budget until the tab closes (an import or convert calls `ClearHistory`, plain edits do not). Fix: call `capHistory(HistoryCap)` in `init` of every model (the mechanism and `StepID` already handle trimming; `Modified()` uses `StepID`, so unsaved tracking stays right).

### A50-P2 PROBLEM (S) Errors of the graphics readers show English text in the Polish interface, with an internal prefix
internal/ui/errtext.go:58 returns `err.Error()` for an error that is not a path error; `gfxfile.FormatError` (raw.go:25) and the `fmt.Errorf` of internal/ui/gfxed/files.go:132-137, 183, 192, 276 are such errors. Probe (through `osErrText` after `gfxed.Open`): `"gfxfile: CharPad: the file ends before its data (needs 1 more bytes at 11)"` and `"odd.bin: 77 bytes are not a charset, screen, sprites or bitmap"`. The sid and music readers have translated messages (`musicErr`, `sid_panel`); the graphics ones do not. Against docs/ux-principles.md rule 2.5 and 2.6 (own language around the tool's text, no raw Go errors, no internal package prefix). Fix: give `FormatError` a `Format` and key (the format name is already a field) and translate in `finishOpen` with one template, e.g. "{{Name}} is not a valid {{Format}} file: {{Detail}}"; translate the `.bin` size refusal and the "not a graphics file" refusal with keys.

### A50-R1 PROPOSAL (S) One safe-read helper for files named by a project or the user
The 12 sites of A50-B1 each repeat "open, stat, limit, ReadAll" and three of them (gfxed, music_sfx, sid_add) have private `readLimited` or `readCapped` copies with different error texts. A single `fsutil.ReadCapped(path, max)` (OpenRegular, size check, `io.LimitReader`, a typed `ErrTooBig`) would remove the copies, fix A50-B1 in one place, and let the callers (A50-B2) tell "too big" from "missing".

## Checked and found sound

- File readers (CTM, FLI family, NUFLI incl. the packed forms, Koala, Art Studio, OCP, SPD, Petmate, raw bin, 64C, PSID/RSID, MUS, music.Analyze, sfx.Parse): no panic and no slow input in the mutation probes (worst call 5.5 ms for the FLI family, 191 µs for PSID/MUS); header counts are checked against the file size before allocation (ctm.go `fits`); the existing fuzzers cover CTM, SPD, Petmate, charset, screen, bitmap, STIL and songlengths.
- sfx file: size cap 256 KiB, 64 effects, wave steps 32, arpeggio 8, every field range-checked, unknown keys refused, CRLF kept on save (`sfxCRLF`), write through the write guard; undo is capped (200 snapshots).
- Picture import: size, width, height and pixels are checked from the header before decoding (convert/decode.go); a GIF frame cannot exceed its screen (Go's decoder checks it).
- Saves of graphics go through `fsutil.WriteAtomic` (temp file, rename, link and permission aware); Save As to a name with an unknown extension is refused with a message; unsaved state uses `StepID`, which survives undo and redo and a cap trim.
- The tile/map project is capped (32 MiB of history, `MaxMapCells`).
- Translation files: no key used by the scope's UI files is missing in en.toml, and en and pl have the same key set.
- Included `!binary`-style lines are only written for paths that pass `music.SafeRel` (no quote, backslash, control character).

## Not checked

- The GUI and real audio (not started by rule); the SID player's emulation under a hostile tune beyond header parsing; the 6502 and chip code under hostile play routines (time and memory per frame).
- `internal/preview` providers and the external compiler calls, `internal/memdoc` rendering, `internal/hvsc` index and cache beyond the existing tests and the race run (no probe written).
- The tile/map editor key handling and the sprite, charset and map editors' keyboard paths against the UX rules; narrow layouts; screen reader names.
- Windows paths in the export dialogs (no Windows host); case-insensitive collisions in `copyTune`.
- PNG decode peak memory at the 4096x4096 limit (a 16-bit PNG is about 130 MB before conversion); not measured.
- Whether `ReadPetmate` accepts real Petmate projects whose first screen is not 40x25 (the editor refuses the whole file by `ToTextScreen`); no real Petmate file was available.
