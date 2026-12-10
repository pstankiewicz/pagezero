# MEGA65 debugging on Xemu's uartmon

PageZero debugs MEGA65 programs in Xemu's `xmega65` through its serial
monitor, `uartmon`, the only remote interface Xemu has. This page records
the protocol as measured on Xemu master `e2a668f` (built from source, macOS
arm64, December 2026), the design built on it, and its limits. The code is
in `internal/xmega65` (`monitor.go`, `parse.go`, `transport.go`,
`session.go`) and `internal/ide/mega65run.go`.

## Transport

`xmega65 -uartmon <name>` opens the monitor.

- **macOS and Linux:** a UNIX socket, always. PageZero makes a private
  folder (`pzm65-*`, mode 0700) in the temporary folder and passes
  `-uartmon <folder>/mon`; a path longer than 100 bytes falls back to
  `/tmp`. The folder is removed when Xemu exits. TCP is never used.
- **Windows:** Xemu has no UNIX sockets there and accepts only
  `-uartmon :<port>`, which binds the port on **every network interface**
  (INADDR_ANY). PageZero's own rule is that monitors listen on 127.0.0.1
  only, so this is an **owner-approved exception (2026-12-10)**, limited to
  Windows and to debugging:
  - every Debug start shows a warning ("the MEGA65 debugger port is
    reachable from your local network while debugging; Windows Firewall
    may ask") with Continue and Cancel (Cancel is the default); without
    Continue the run is refused;
  - the port is a random free one (49152-65535 preferred);
  - PageZero connects only to `127.0.0.1`;
  - Xemu is closed when debugging ends, which closes the port.
  A plain Run passes no `-uartmon`, so no port is opened.

The bind site carries a comment with the exception
(`internal/xmega65/transport.go`).

## Framing

- A command is one line ended by LF. Xemu echoes it followed by CRLF,
  prints its output and ends with a line holding a single `.`.
- A lone CR, or a CRLF split across two reads, is an empty command, and an
  empty command steps a paused CPU. PageZero sends LF only and never an
  empty line.
- One command at a time: bytes after the first line ending of a read are
  dropped by Xemu. PageZero waits for the `.` of each reply.
- Errors start with `?SYNTAX ERROR`.
- `M` replies end their lines with LF only; others with CRLF.
- Replies take 1-4 ms with a headless Xemu.
- When the connection drops while Xemu still has output to send, its
  monitor stops answering until Xemu restarts. PageZero therefore keeps one
  connection per run and stops Xemu at the end of a debug session.

Client caps: a line at most 512 bytes (longer is cut), at most 64 lines per
reply, a command at most 200 bytes, non-printable bytes shown as `?`, a
timeout per command (5 s; a timeout closes the connection).

## Commands used

- `r` registers. A header line
  `PC   A  X  Y  Z  B  SP   MAPH MAPL LAST-OP     P  P-FLAGS   RGP uS IO`,
  then the values; the parser checks the width of every field (PC 4, A X Y
  Z B 2 each, SP 4, MAPH MAPL 4, LAST-OP 2, P 2) and takes the last dump of
  a reply.
- `m<addr>` 16 bytes, one line `:<8 hex addr>:<32 hex>`; `M<addr>` 256
  bytes, 16 such lines. Addresses `0777xxxx` read the CPU's view (what the
  program sees, with the current mapping and I/O); other addresses are
  linear 28-bit addresses (at most `FFFFFFF`).
- `s<addr> <byte> ...` writes memory (same address forms).
- `g<addr>` sets PC. It is the only register the monitor can set.
- `t1` pauses the CPU (trace mode), `t0` lets it run, `t` steps one
  instruction while paused (outside trace mode it answers
  `?SYNTAX ERROR  trace can be used only in trace mode`).
- `b<addr>` sets the one breakpoint (16-bit CPU address). It cannot be
  cleared; PageZero parks it at `$FFFF`, where no program runs an
  instruction.

Not used: `w` (watchpoint), `!` and `~reset` (a reset loses the program),
`f` (fill). Xemu is built without `N` (step over), so PageZero steps over a
subroutine itself.

## Breakpoint hits

When PC reaches the breakpoint, Xemu sends an unsolicited register dump
(the state before the instruction, without a `.` line), runs the
instruction and only then pauses. An interrupt can also be taken at that
point, in which case the pause lands in the handler. The stop is therefore
one instruction late.

To stop before the instruction, the session puts a BRA (`$80`) on the
breakpoint's first byte while the program runs, together with Xemu's
breakpoint on the same address:

- The BRA goes in only when memory at the address holds the program's
  bytes (up to 8, compared with the PRG file). Code that is not in memory
  yet, or was overwritten, is never patched.
- A BRA changes no register and no memory. When it has run, PC is at its
  target; the session puts the original byte back and sets PC to the
  breakpoint (`g`), which is an exact stop.
- An interrupt taken at the breakpoint leaves the BRA in place, and the
  program goes on until it comes back.
- The original byte is put back at every stop and when the session ends.
  A running program's memory is shown with the program's byte in place of
  the BRA. A program that overwrites the byte itself keeps its own value.
- When the connection to the monitor ends while Xemu still runs (its
  monitor dropped it), the BRA cannot be taken out, so PageZero closes
  Xemu and says why in the status bar. Any end of a debug session closes
  Xemu anyway.
- A breakpoint outside the loaded program (ROM, code copied elsewhere) gets
  no BRA and stops one instruction late, at the real PC.
- A breakpoint set before the program is loaded first waits at the
  program's start address (its SYS), then is armed.

The session holds the CPU (`t1`) as soon as it connects, puts the
breakpoint in, and lets the CPU go when the IDE starts the program; Xemu
loads and starts it itself (`-prg`).

## What the session offers

- Registers PC, A, X, Y, Z, B, SP (16-bit, the high byte is SPH), P; the
  panel shows Z and B and the E flag.
- Memory of the CPU view and 28-bit linear memory (`ReadLinear`), read in
  pages kept until the program runs; reads while running.
- Writing memory; setting PC.
- One breakpoint, with an ignore count. A second one is refused with a
  message, and so are breakpoints on lines with code at more than one
  address, conditions and logpoints.
- Step Into (a prefixed 45GS02 instruction is one step), Step Over (a JSR
  or BSR with its subroutine, guarded by the one breakpoint; the user's
  breakpoint does not stop meanwhile), Continue, Pause, Run to Cursor,
  source line mapping, 45GS02 disassembly.
- If the screen still shows the MEGA65's onboarding utility a few seconds
  after the start (a fresh Xemu setup), the status bar asks the user to
  finish it once in Xemu's window.

Refused with a message: Step Out, line steps, reset, raster and frame
steps, BASIC line debugging, stopping on interrupts or BASIC errors, C
locals, setting registers other than PC, the screen view, reverse
debugging, VIC lines, drive debugging.

## Tests

- Goldens of real replies, framing quirks, caps and fuzzers of the parsers
  (`internal/xmega65/monitor_test.go`).
- A fake Xemu that reproduces the quirks above (late stop, interrupt at
  the breakpoint, CR as a step, dropped bytes) for the session
  (`fake_test.go`, `session_test.go`).
- The transport per OS, the Windows warning flow with a forced OS, the
  UNIX socket on macOS and Linux (`internal/ide/mega65debug_test.go`,
  `internal/ui/mega65_debug_test.go`).
- Real Xemu (`real_debug_test.go`), with `PAGEZERO_MEGA65_TESTS=1`,
  `PAGEZERO_XMEGA65` (or `xmega65` on PATH) and `PAGEZERO_MEGA65_ROM`. It
  runs headless in its own settings folder (`XEMU_PREF_DIR`) with an
  in-memory SD card (`-virtsd -sdimg <empty folder>`), so nothing of the
  user's Xemu is read or written.

### Why the real test does not use `-prg`

A fresh Xemu profile boots into the MEGA65's onboarding utility, which
waits for a key, so Xemu never reaches READY and never injects the `-prg`
program. The real test therefore writes its program through the monitor
(`s`) and starts it with `g`; this covers the protocol and the whole
session (BRA, exact stops, steps, Close) on real Xemu.

The full `-prg` path was tried with the Open-ROMs image:

- Setting bit 7 of byte `$0E` of the configuration sector (Hyppo's
  "skip onboarding" flag, `syspart.asm`) through the SD controller
  (`$D681` LBA, `$D680` read and write commands, buffer at `$FFD6E00`)
  persisted on the virtual card, but onboarding still ran.
- A virtual RETURN (`$D615`) gets past onboarding; Hyppo then needs
  `MEGA65.ROM` on the card. With the Open-ROMs image there, Hyppo prints
  "ROM CHECKSUM OK - BOOTING" and "COULD NOT LOAD 1541ROM.M65", and the
  CPU stays around `$5670` without reaching READY in 20 s, so `-prg` is
  never injected.

So with the Open-ROMs (2021 build) a `-prg` run does not start on current
Xemu in a fresh profile; with the real MEGA65 ROM and a profile whose
onboarding is done it does. A user whose Xemu is fresh gets the onboarding
hint.
