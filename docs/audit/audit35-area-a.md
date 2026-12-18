# Audit 35, area A (files, editing, build/run/debug)

Tree: f27-int (branch f51-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ide/zz_probe35{a,b,e}_test.go`, `internal/ui/zz_probe35{c,d}_test.go`), deleted afterwards. Real VICE x64sc (Homebrew, `-sounddev dummy`, `PAGEZERO_VICE_TESTS=1`) ran in the foreground. Every crash was a SIGKILL of the PID the test read from `vice.Active().PID()`; `ps` at the end shows no x64sc left.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 1, PROPOSAL 1. No data loss found.
- Re-check of audit 34 area A: 4 of 4 Fixed (Restart Program saves first, crash during restart keeps its status, late Stopped ignored, SYS wait ends at once when the emulator exits), 0 Not fixed, 0 Regressed. Checked against real VICE where it matters.
- PROBLEM 1 (XS): the "file deleted or renamed outside" message says "The tab keeps your text" for disk images and the effects bank too, where there is no text (and the effects bank has no tab).
- PROPOSAL 1 (XS): `:wq` after the answer "Reload (lose my edits)" ends with the status "Saved" although the user threw their edits away.
- Not-yet-checked items of audit 34 are now run: outside change for the effects bank and disk tabs, quit with a running emulator, local history Restore and Save As of a binary version, vim `:w :wq :x :wall :wqall`. All behave correctly.

## Re-check of audit 34 area A

Program for all real runs: `*=$c000 / inc $d020 / jmp $c000` (a machine code program without a SYS line, so the SYS wait is used).

- BUG 1, Restart Program ignores unsaved edits: Fixed. `restartProgram` (`internal/ui/vice.go:89`) now calls `saveAllThen(s.restartProgram)` first and returns when it reports false. Test `TestRestartProgramSavesOpenEditors` passes.
- PROBLEM 1, crash or exit during Restart is shown as "Cancelled": Fixed, real VICE. Debug, press Restart, SIGKILL the x64sc as soon as `SysWaiting` is set: the status ends in `KindCrashed`, `Err="signal: killed"`, `Busy=false` 13 ms later, `Debug.Active=false`. `rebuildDebug` now leaves the exit watcher's status when the session is gone and the ctx is alive.
- PROBLEM 2, late "Stopped" overwrites the next run: Fixed. `Stop` publishes `KindStopped` only when `stopGen` and `c.sess == nil` still hold. Real VICE, Stop then Run at once, plain and debug: new PID, old PID gone, after 800 ms `KindRunning`, `Busy=false`, `Debug.Active` true for debug only. The slow-stop fake test in `internal/ide/controller_test.go` passes.
- SYS wait ends when the emulator exits (the fix named in the brief), real VICE, SIGKILL at `SysWaiting`:
  - plain Run: `KindCrashed`, idle 13 ms after the kill.
  - Debug: `KindCrashed`, `Debug` cleared, idle 13 ms after the kill.
  - Debug then Restart: `KindCrashed`, idle 7 ms after the kill.
  Previously the wait ran up to its full budget.

## Not checked in audit 34, now checked

- Outside change, effects bank (headless, real code): clean bank follows the file (existing test); dirty bank with an outside change shows a sticky toast "effects.sfx changed outside the editor, and the tab has unsaved edits." and keeps the edits; Save then asks "File changed on disk" and "Overwrite" saves (history keeps the old file); deleted file shows the "deleted or renamed" toast, the next Save of a dirty bank asks "File is gone" and recreates it. No fault.
- Outside change, disk tabs: clean tab reloads with "changed outside the editor and was reloaded."; dirty tab keeps its edits and shows the toast with Reload/Keep; Save over the changed image asks "File changed on disk" (the text says the replaced version "will not be kept" when history is off or the file is binary: correct); Reload takes the disk version; image deleted outside with dirty edits: Save asks "File is gone", "Save as new file" recreates it; closing with a dirty disk tab asks "Unsaved changes". No fault apart from PROBLEM 1 wording.
- Quit with a running emulator, real VICE: no question is asked (by design, nothing to lose in the emulator); `ui.Exit` runs `vice.Shutdown`. Measured: plain run 30 ms, debug 22 ms, debug paused in the monitor 14 ms, the process is gone each time. History, settings and the session are flushed before (`DestroyEvent` in `internal/ui/ui.go`). Not run here: the signal path and `x16emu`/`xmega65`.
- Local history, binary version (a text file that was replaced by NUL data, then overwritten; run in a harness): the list marks the version `Binary`; Save As writes the exact bytes (`a\x00b\x01\x02`) and says "Version saved as copy.bin."; Restore asks, keeps the file as it is now first (the list gains a restore entry), writes the bytes, the tab turns read-only "not text" and shows the bytes after the focus check. Restore into a text tab is refused (existing test).
- Vim as headless probes (`vimCommand`, real `saveDoc` path):
  - `:w` dirty saves, tab stays. `:wq` dirty saves and closes the tab. `:x` clean does not touch the file (same mtime). `:x` dirty saves and closes.
  - `:wq` over a changed file asks (Reload, Overwrite, Cancel); Cancel keeps the tab dirty and the outside file; Overwrite writes mine; `:w` on a deleted file asks "File is gone".
  - `:wall` with a dirty file and an Untitled one writes the file, opens Save As for the Untitled one, and ends "Saved: inc.asm, u.asm" once named. `:wqall` saves first, then the close walk asks about the Untitled tab only.

## PROBLEM 1: "The tab keeps your text" for disk images and the effects bank (XS)

Repro: open a `.d64` (or the Effects tab of the Music panel with a loaded bank), delete or rename the file outside, return to the window.
Evidence: status and sticky toast read "game.d64 was deleted or renamed outside the editor. The tab keeps your text; Save asks before it writes the file again." (`ext_gone_toast`, shared by `binExtApply`). A disk image has directory entries, not text, and the effects bank is a panel, not a tab.
Fix: pass a kind (text, image, effects) to the template, or use neutral wording ("Your changes stay open; Save asks ..."), EN and PL. Size XS.

## PROPOSAL 1: `:wq` answered with "Reload (lose my edits)" ends with "Saved" (XS)

Repro: edit, change the file outside, `:wq`, answer "Reload (lose my edits)".
Evidence: disk stays the outside text, tab closed, status "Saved". Vim's `:wq` writes always, so the command goes on to `saveDoc` of the reloaded (clean) tab. Nothing the user typed was saved.
Fix: after Reload, stop the `:wq` (keep the tab, say the reload) or close without the "Saved" text. Size XS. Note: I did not check whether the clean file is rewritten (mtime).

## Fresh sweep, no fault

- Build, Run, Debug, Apply Changes, Compare Packers and now Restart go through `saveAllThen`; a save question stops the flow and the answer resumes it.
- Stop then Run at once, plain and debug, real VICE: no orphan process.
- Stop during Restart SYS wait, `Run` accepted at once (audit 34 re-check, test in `sysstart_test.go`).
- The effects bank shows a stale note ("Saved music/effects.sfx.") while a "File changed on disk" question about a new save is open. Cosmetic, the answer replaces it; not counted.

## Not checked

Windows and Linux; the bench; the signal exit path (SIGTERM/SIGHUP) with a real VICE; quit with an emulator other than VICE (x16emu, xmega65); a debug Restart where the program really never loads (real VICE, waits the full `sysLoadWait`); the local history Restore tab refresh in the GUI (checked on state, not on pixels); the mtime question of PROPOSAL 1.
