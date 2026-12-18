# Audit 32, area A (files, editing, build/run; focus: the new SYS start)

Tree: f27-int (HEAD de8abdf8, branch f48-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ide/zz_probe32{a..e}_test.go`, `internal/localhist/zz_probe32a_test.go`), all deleted afterwards. Real VICE x64sc (Homebrew, `-sounddev dummy`, `PAGEZERO_VICE_TESTS=1`) ran in the foreground; no VICE was left running (checked with `pgrep -l x64sc`).

## Key findings (read first)

- Totals: BUG 0, PROBLEM 2, PROPOSAL 3. No data loss found. Re-check of audit 31 area A: 4 of 4 Fixed (one residual edge, see PROPOSAL 2), 0 Not fixed, 0 Regressed.
- SYS start works in real VICE, plain Run and Debug, with a fresh and a reused emulator, for a load address at $C000, $0334 and $0400 (screen), and for a program that ends in `jmp $a474` (restarts BASIC): it ran exactly once each time (marker byte at $C800 went 255 to 0, border changed). The fixed no-origin example (`*= $c000` from the quick fix) builds and Run starts it.
- PROBLEM 1 (S): a PRG that loads under ROM or I/O ($A000-$BFFF, $D000-$DFFF, $E000-$FFFF) is never started. Plain Run waits the full 15 s on "Starting VICE..." and then says "Loaded, but not started: type SYS 40960 in VICE", which cannot work (BASIC ROM is mapped there; at $D000 SYS jumps into the VIC). Before the wait the sentinel byte is written into the I/O chips at $D000-$DFFF (a VIC/SID/CIA register; $DC00 is the keyboard port, $DD00 the VIC bank and serial lines) and into the CPU port/zero page for load addresses below $0100.
- PROBLEM 2 (S): the same case under Debug (and Restart Program in a debug session) ends the debug session with "Cannot build: starting the program: context deadline exceeded". The build was fine; a raw Go error is shown. Cause: the SYS poll shares a context of `callTimeout` (15 s) with `sysLoadWait` (15 s), so the context expires together with the poll.
- Stop during the poll, a second Run during the poll, and emulator reuse are fine (details below).

## Re-check of audit 31 area A

- PROBLEM 1 (help example INC did not run): Fixed. The PRG at $C000 is started by typing `SYS 49152` once it is in memory (`internal/ide/sysstart.go`); the INC example now stores into $D020, so the effect is visible. Real VICE, plain and debug: ran once. Test `internal/ide/real_sysstart_test.go`. The new status text names the address (`status_started_sys`).
- PROBLEM 2 (binary safety copy dropped by the 1/5 share): Fixed for the share. `pruneAllLocked` raises the share to the size of the newest binary copy (`internal/localhist/localhist.go`, test `TestAddSafeCopyLargerThanShareSurvives`). Probed: `MaxMB: 5` keeps a 1.5 MB copy. Residual edge: PROPOSAL 2.
- PROPOSAL 1 (examples that run): Fixed (INC; stub-less examples now run through the SYS start).
- PROPOSAL 2 (bench RAM noise): Not checked (needs the app).

## PROBLEM 1: load address under ROM or in I/O is never started and the message is wrong (S)

Repro: `*=$a000` (or `$d000`, `$e000`) with `inc $c800 / lda #5 / sta $d020 / rts`, F5.
Evidence (real VICE, plain Run): status after 16.3 s `sysStarted=false noStart=true`; marker byte stayed 255 (program never ran), border unchanged. $A000 and $E000 are RAM under ROM: the sentinel write lands in RAM but the poll reads ROM, so the head never matches. At $D000 the sentinel write goes to I/O ($D000 is a VIC register) and the read gives I/O. Code: `sysStart` writes `^Head[0]` at `t.Addr` before the launch; `sysTargetOf` only rejects an address when `load + head > 0x10000`.
What the user sees: "Starting VICE..." for 15 s, then `status_not_started_sys` ("Loaded, but not started: type SYS 40960 in VICE, ...") which is wrong twice: "Loaded" is not known, and SYS at a ROM address runs the ROM.
Side effect: writing one byte into $DC00/$DD00/$D4xx/$D0xx is a real change to a running emulator (keyboard column select, VIC bank, a sprite position). In a reused emulator it hits whatever the old program had set up, just before the reset that the autostart does, so the practical harm is low; the sentinel at $0001 or in the stack would be worse (CPU port).
Fix: in `sysTargetOf` return `Hint` with a dedicated text (for example "The program loads under ROM or I/O ($A000). PageZero cannot start it with SYS: add a stub that banks the ROM out, or load it lower") when the load range `[load, load+len(head))` touches $A000-$BFFF, $D000-$DFFF, $E000-$FFFF or is below $0200. Then no sentinel, no 15 s wait. Test: `TestSysTargetOf` cases for $A000, $D000, $E000, $0001, $9FFC with a head crossing $A000. Size S (code, EN/PL string, test).

## PROBLEM 2: Debug (and debug restart) of a program that is not seen after loading ends with a raw error (S)

Repro: same source as PROBLEM 1, Debug (F6/Debug) instead of Run.
Evidence (real VICE): after 16.5 s `kind=KindError`, `Err = "starting the program: context deadline exceeded"`, debug session gone (`vice.Active() == nil`). Status line: "Cannot build: starting the program: context deadline exceeded". The plain run of the same program only says "Loaded, but not started".
Cause: `controller.go:1290` creates `actx` with `callTimeout` (15 s, `debug.go:102`) and passes it to `sysStart`, whose poll deadline `sysLoadWait` is also 15 s, so `ctx.Err()` fires at the same moment as the poll deadline and `sysStart` returns the context error. The same holds for `restartDebug` (`vicecomfort.go:218`) and means a slow but healthy load (a large PRG, a busy machine) in a debug session is also cut at 15 s with a wrong, raw error. UX principles 2.5 (no Go errors in the UI) and 4 (honest message) are broken.
Fix: give the poll its own budget (`context.WithTimeout(ctx, callTimeout+sysLoadWait)` around the autostart plus the poll, or poll with the job context and only the individual monitor calls with `callTimeout`). On timeout keep the debug session and set `NoStart` as the plain run does. `restartDebug` should publish the same status. With PROBLEM 1 fixed the usual trigger is gone, but a slow load still hits it. Test: fake debug session whose ReadMem never matches: expect `KindRunning`, `NoStart`, no error. Size S.

## PROPOSAL 1: say what the 15 s wait is, and do not hold the monitor lock for it (S)

During the poll the status stays "Starting VICE..." (`status_launching`) and the run is busy, so Build/Run answer "A build is already running." (correct, `ErrBusy`). A user whose program never appears waits 15 s with no hint. Suggest a status "Waiting for the program to load..." once VICE is up (a `Launching` sub-state) and, on timeout, the text "Not started: the program did not appear in memory. Type SYS <n> in VICE ..." instead of "Loaded, but not started". `startWithSys` also holds `c.mon` for the whole poll, so memory view/read, snapshot, hot reload calls queue behind it for up to 15 s; harmless in the normal 4 s case.

## PROPOSAL 2: a binary safety copy larger than the whole history limit is still dropped (XS)

Probed: `MaxMB: 1` (valid: validation only rejects n < 0 and n > max) with a 1.5 MB binary: `AddSafe` returns true, then `Versions` is empty because the global size loop drops the only version. `MaxMB: 2` and 3 keep it. Fix: in the global loop never drop the version just added, or refuse `MaxMB` below `MaxFileBytes` (2 MB) in validation. Same class as audit 31 PROBLEM 2, much rarer. Size XS.

## PROPOSAL 3: a test for the sentinel on I/O addresses (XS)

`sysstart_test.go` uses a fake that is plain 64 KiB RAM, so a write to $D000 or a head across $A000 looks harmless there. Add the cases of PROBLEM 1 to `TestSysTargetOf` and a fake whose ROM/IO ranges read back differently, so the guard cannot regress.

## Checked, no fault

SYS start (code and real VICE):
- Sentinel cannot damage the user's program: it is one byte at the program's own first address, the load overwrites it, and the program is not running yet. Same-program rerun is not mistaken for a new load (the sentinel differs from `Head[0]`).
- Other program in a reused emulator (`Reuse` is on by default): second Run of the same program and a switch of the source ran once each, `launches=1` (reused). Autostart resets the machine and VICE re-inits RAM (marker 255 again), so a stale old program is not left running with a flipped byte. When the launch fails the code calls `sess.Stop()`, so no half-corrupted emulator survives.
- $0801 with no SYS line: `Hint`, no poll, status `status_no_start` after 1.1 s; marker 255 (not run), the loaded bytes ran as BASIC (blank screen). Honest text.
- $0400: works (sentinel and program share the screen; one stray `e` remains on row 0, harmless). $0334 works.
- Program that restarts BASIC (`jmp $a474`): ran once, BASIC prompt, RUN found nothing.
- Second Run while the first polls: `ErrBusy` -> "A build is already running." Nothing queued, nothing corrupted.
- Stop during the poll: returned in 51 ms, `KindStopped`, emulator gone (also after 2 s), no orphan.
- The keyboard feed is PETSCII into VICE's buffer, so the host (Polish) layout is irrelevant; no case issue seen.
- 15 s timeout: plain Run reports `noStart` with the SYS text (see PROBLEM 1 for the wording).

Problems and quick fix:
- A source with no origin: build error `a.asm:1:2: error: No start address: add *= $c000 ...` (assembler, English); the assistant finding `mc-no-origin` (localised, one fix "Add *= $c000 at the top"); `problems.merge` lists one entry (the assistant's, promoted to error severity). Applying the fix text (`*= $c000\n` at offset 0) builds with zpasm and Run starts it (real VICE: marker 0, border 5, `sysStarted=true`).

Files and editing (code reading, unchanged since audit 31 except the merged fixes): Build/Run saves through `saveAllThen` over `unsavedItems` (documents, graphics, hex, disk and Effects tabs in one registry); `:qa!`, `:wq!`, `:x!` paths tested in `internal/ui/audit46a_test.go`; safety copies on every write over a binary file.

## Not checked
Windows and Linux; the bench; Restart Program during a debug session in real VICE (code only); binary Restore onto a file with a dirty open text tab; `:wqall` with dirty gfx/hex/disk tabs (the registry is shared, tests use text tabs); outside changes and read-only files in this pass (no change in those modules since audit 31).
