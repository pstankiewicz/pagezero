# More real hardware: TeensyROM, SD cards, OpenCBM

Roadmap 1.5 item 19. None of this was tried on real hardware: it is tested
with fakes only and listed in the manual under "What was and was not
verified". All sources were read on 2026-12-16.

## TeensyROM (USB serial)

Packages: `internal/teensyrom`. Settings: `[hardware] teensyrom_port`,
`teensyrom_storage` ("sd" or "usb").

Sources:

- `docs/ControlComms.md` of <https://github.com/SensoriumEmbedded/TeensyROM>
  (MIT): "TeensyROM USB/Ethernet Remote Command Protocol".
- `Source/Teensy/FileTransfer.ino` (PostFileCommand, DeleteFileCommand,
  GetFileStream) and `Source/Teensy/SerUSBIO.ino` (LaunchFile, command
  dispatch, MaxNamePathLength) of the same repository.
- `Source/Teensy/MinimalBoot/Common/Common_Defs.h`: MaxNamePathLength is
  MaxPathLength 256 + MaxItemNameLength 100 + 2 = 358 bytes.

What the documents say, and what PageZero does:

- USB serial needs no setup on the cartridge; "any speed" (the device uses
  true USB rates); tokens and fields are sent big-endian, replies come
  little-endian. PageZero opens the port raw, 8N1 (termios on macOS and
  Linux, DCB on Windows, both by hand with `golang.org/x/sys`, already in
  go.mod; no serial library).
- FWCheck `0x64E0` answers `0x64E2` (full) or `0x64E1` (minimal firmware,
  which refuses file commands with FailToken and "Busy!"). VersionInfo
  `0x6476` answers Ack `0x64CC` and a text with labelled lines ("FW:",
  "Boot: complete" or "in progress"); the document says to find a line by its
  label. Test connection uses these two. Before a send PageZero waits for
  "Boot: complete" (the document: commands during boot can be lost).
- PostFile `0x64BB`: Ack; then Length (4), Checksum (2, sum of bytes masked to
  16 bits), SD_nUSB (1; 0 is the USB drive, else SD), path with a zero;
  Ack or Fail; the file; Ack or Fail. The firmware refuses to overwrite
  ("File already exists."), so PageZero deletes (DeleteFile `0x64CF`: Ack,
  storage byte and path, Ack) the earlier file and posts again.
- LaunchFile `0x6444`: Ack; drive type (USB 0, SD 1, Teensy 2) and path with
  a zero; Ack or Fail.
- PageZero puts files in `/PageZero/<safe name>` (letters, digits, `-_.`).
  Only `.prg` is sent. Reading the text after a FailToken is capped and
  cleaned; stale bytes are drained before each command.
- Not implemented: `.crt`, `.d64`, SID, reset, the Ethernet transport, DMA
  memory access (TR+ only).

## Kung Fu Flash

Source: the README of <https://codeberg.org/KimJorgensen/KungFuFlash> (zlib
licence) and `3rd_party/ef3utils/readme.txt` there.

- The cartridge takes CRT, PRG, D64, D71, D81, T64 and more from a FAT
  microSD card, started from its launcher.
- It has a USB port that "allows programs or disk images to be transferred
  from/to a PC using the EasyFlash 3 USB protocol", active while the launcher
  runs. The only host side is a modified copy of the EasyFlash 3 USB
  utilities (`ef3usb`, a 65 KB C program); no protocol document exists.
  PageZero therefore does **not** implement a USB transfer ("never guess a
  protocol"). Use `ef3usb` yourself.
- PageZero offers **Copy to SD Card**: it writes the build output to a folder
  the user chooses (the card's root or a folder on it). The same works for
  an SD2IEC, a Pi1541 card or any cartridge that reads a card.

Rules (`internal/sdcopy`): safe name (letters, digits, `-`, `_`, at most 16
characters, lower case extension, Windows device names get a prefix), kinds
`.prg .crt .d64 .d71 .d81 .g64 .t64 .tap`, folder must be absolute without
`..` (Windows: `E:\...` or `\\server\share`; never a Unix root), an existing
file is replaced only after a question, the write goes through a temporary
file and is flushed before the name appears, a folder or a link in the way is
never replaced. The message says to eject the card before pulling it.

## OpenCBM (ZoomFloppy, XUM1541)

Sources: <https://github.com/OpenCBM/OpenCBM> (GPL-2.0-only): the man pages
`opencbm/d64copy/d64copy.1` and `opencbm/cbmctrl/cbmctrl.1`, and the sources
`opencbm/d64copy/main.c` and `opencbm/cbmctrl/cbmctrl.c` (the exact help,
progress and message formats). Homebrew has the formula `opencbm`
(formulae.brew.sh); Debian and Ubuntu have the package `opencbm`; Windows has
an installer only (locate).

- Write: `d64copy <image.d64> <drive>`, the drive being 8, 9, 10 or 11 (main.c
  `is_cbm`). PageZero passes the absolute image path; defaults for the
  transfer mode (auto), warp and the drive type (1541) are kept.
- Detect: `cbmctrl detect <first> <last>` prints `"%2d: %s %s\n"` per drive
  found and exits 0 when at least one was found (cbmctrl.c `do_detect`);
  Test uses `cbmctrl detect 8 8` (the chosen drive).
- Versions: `d64copy --version` ("d64copy 0.4.99.104"), `cbmctrl --version`.
- Progress: d64copy prints `\r%2d: <track map>%3d%%  %4d/%d` and, at the end,
  `\nN blocks copied.\n` (unless `-n`); messages go to stderr as
  `[Fatal] ...`, `[Warning] ...`. **The exit status is 0 even when the copy
  failed** (main.c sets `rv = 0` after the copy), so PageZero counts a write
  as done only with the "N blocks copied." line, no `[Fatal]` line and exit
  status 0. That is why `-n` is not used.
- Cancel: d64copy resets the IEC bus on SIGINT, so cancel sends SIGINT on
  macOS and Linux (and waits 5 s before a kill); Windows kills the process.
- Before writing, a question names the drive and says the disk is
  overwritten; nothing else runs without a click.
