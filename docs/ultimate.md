# Ultimate 64 / 1541 Ultimate II+ as a run target

Package `internal/ultimate`. It sends the output of a build to a real machine
over the REST API of the Ultimate firmware (3.x) on the local network. There
is no debugging: the device only runs what it is given.

## Settings

User settings only (`settings.toml`); a project file never names a host.

```toml
[ultimate]
host = "192.168.1.64"      # host or host:port, default port 80
password = ""              # optional, sent as the X-Password header
timeout_seconds = 10       # per request, 0 = 10, at most 120
```

**Where the password is kept.** On macOS it lives in the Keychain (generic
password, service `PageZero`, account `ultimate`) and on Windows in the
Credential Manager (generic credential `PageZero/ultimate`). Write the
password in `ultimate.password` of `settings.toml`; the next time an Ultimate
command runs, PageZero moves it into the store and removes the line from the
file (only that line is removed; every other byte of the file, including comments and line endings, stays). To
change the password, write the new one in the file again. To remove it, delete
the entry in Keychain Access or with `cmdkey /delete:PageZero/ultimate`.
**On Linux there is no keychain support** (the Secret Service needs a D-Bus
client that PageZero does not carry): the password stays in the settings file
as plain text, written with mode 0600 but readable by anyone who can read the
file. The status line says so once per session. If the store cannot be used (locked, refused),
the password in the file keeps working and the status line warns. The
password is never logged or put in an error text. Code: `internal/secret`
(backend behind the `Store` interface; tests use `secret.Fake`; the real-store
test runs only with `PAGEZERO_KEYCHAIN_TESTS=1` and touches only a test
service name that it deletes).

## Commands

- Build > Build and Run on Ultimate (`run.ultimate`): builds the target like
  Build and Run, then sends the output. No default key; bind one in
  `keymap.toml`.
- Build > Test Ultimate Connection (`ultimate.test`): calls `/v1/version`.
- Build > Check Ultimate (Reset and Run) (`ultimate.check`): calls
  `/v1/version`, clears one byte of RAM at $C000, resets the machine, waits
  for the READY prompt, sends a 20-byte PRG (`10 SYS 2061`, then
  `LDA #$5A / STA $C000 / RTS`) with `run_prg` and reads $C000 back until it
  holds $5A. It fails with a clear message when the machine does not come
  back or the program did not run. It uses the memory calls of the API, like
  the disk boot. Tested against a fake server only (`internal/ultimate/check_test.go`).
- All three are also in the command palette. Shift+F5 (Stop) cancels a send or a
  test in progress; it cannot stop a program that is already running on the
  device (reset the machine).

What is sent follows the build output: `.prg` is started with `run_prg`;
`.crt` with `run_crt`; a disk image (`.d64`, `.g64`, `.d71`, `.g71`, `.d81`;
the disk target of a project builds `.d64`) is mounted in drive A, the
machine is reset and `LOAD"*",8,1` and `RUN` are typed in (see "Disk images").

## Endpoints

Source: the official "REST API Calls" page,
<https://1541u-documentation.readthedocs.io/en/latest/api/api_calls.html>
(read on 2026-12-04; the page describes firmware 3.11 and later). Section
names below are the headings of that page.

| Call | Used for | What the page says |
| --- | --- | --- |
| `GET /v1/version` (About) | connection check | Returns `{"version": "0.1", "errors": []}`. |
| `POST /v1/runners:run_prg` (Runners) | run a PRG | "The machine resets, and loads the attached program into memory using DMA. Then it automatically runs the program." The program is "attached as a file to the request"; sent raw (see below). |
| `POST /v1/runners:run_crt` (Runners) | run a cartridge | "This command starts a supplied cartridge file. The 'crt' file is attached to the POST request." |
| `POST /v1/drives/a:mount?type=d64&mode=readonly` (Floppy Drives) | mount an image | Image "sent along as an attachment"; optional `type` (`d64`, `g64`, `d71`, `g71`, `d81`) and `mode` (`readwrite`, `readonly`, `unlinked`); without `type` the file name in the Content-Disposition is used. |
| `PUT /v1/machine:reset` (Machine) | reset after mounting | "Sends a reset to the machine. The current configuration is not changed." |
| `PUT /v1/machine:writemem?address=<hex>&data=<hex>` (Machine) | type into the keyboard buffer, set the marker | Writes through DMA; address and data in hexadecimal; "The maximum number of bytes written with this method is 128." |
| `GET /v1/machine:readmem?address=<hex>&length=<n>` (Machine) | read screen RAM and the key count | DMA read, "returns the result as a binary attachment"; `length` 1 to 65536, default 256, may not pass $FFFF. |

Other facts taken from the page and how the client follows them:

- Verbs: PUT takes a file that is already on the device, POST takes a file
  attached to the request. PageZero only uses POST for files, so nothing
  has to exist on the device.
- Answers are JSON with an `errors` list of strings (readmem is binary).
  The client treats a non-2xx status or a non-empty `errors` list as a
  failure and shows the first entries, cleaned.
- Password (firmware 3.12 and later): header `X-Password: <password>` on
  every request; a missing or wrong one gives `403 Forbidden`, which the
  client reports as a refused password. Sending the header to a device
  without a password is allowed, but PageZero sends it only when a password
  is set.
- Firmware: the API starts at 3.11, the password at 3.12. `GET /v1/info`
  (firmware version, product) exists but is not used.
- The page does not say how "attached" is encoded, so it was settled from the
  firmware source (GideonZ/1541ultimate, commit
  `20d9d2054b8ec0e51263a7fa6b5c4741d21732d3`, 2026-12-04):
  - `software/api/route_runners.cc` (`run_prg`, `run_crt`) and
    `software/api/route_drives.cc` (`drives:mount`) declare the POST body as
    either `multipart/form-data` or `application/octet-stream` ("sent raw"),
    and read it through `attachment_writer` (`software/api/routes.cc`,
    `software/api/attachment_writer.h`).
  - The body parser is `setup_multipart` in `c-version/lib/multipart.c` of
    the MicroHttpServer submodule `software/httpd` (commit
    `0164c1273aa5d106a7997e27259812c765e9c8f4`). A Content-Type that does not
    start with "multipart" goes straight to the binary state and is written
    to a temporary file as it is; a multipart body goes through a boundary
    state machine and takes the `filename` from the part's Content-Disposition
    (the form field name is ignored).
  - The client therefore sends the raw file with
    `Content-Type: application/octet-stream`, the direct path. The mount
    call always gets an explicit `type=` because a raw upload has no name to
    take the type from (`route_drives.cc` falls back to the extension of the
    uploaded name).
  - `run_prg` and `run_crt` read the temporary file by content, not by name.
- Parameter formats checked in `software/api/route_machine.cc`: `address` is
  hexadecimal, 0000 to FFFF; `data` is two hexadecimal characters per byte,
  1 to 128 bytes; `readmem` `length` is 1 to 65536 and the answer is the raw
  bytes; both calls refuse to pass $FFFF. All as the client sends them.
- `X-Password` (`software/api/routes.h`, `routes.cc`): the header is compared
  case-insensitively by name and the value must match exactly; when a
  password is configured and the header is missing or wrong the answer is
  `403 Forbidden` (JSON with `errors`) and nothing runs.

**Verified only against a fake server** (`httptest`, see
`internal/ultimate/ultimate_test.go` and `boot_test.go`): the calls follow the
documentation and the firmware source above, but none has been tried on a
real device. The opt-in test `TestRealDevice` (set
`PAGEZERO_ULTIMATE_HOST`, optionally `PAGEZERO_ULTIMATE_PASSWORD`) calls only
`/v1/version`.

## Disk images

The page documents no runner for disk images (the runners are `sidplay`,
`modplay`, `load_prg`, `run_prg` and `run_crt`). `POST /v1/machine:input`
types keys, but it is Ultimate 64 only and does not exist on the U2+. So the
client does what a user would do, with the documented memory calls only:

1. Mount the image in drive A (readonly).
2. Write one marker byte ($AA) to the first screen cell ($0400), then reset.
   The KERNAL clears the screen when it starts, so the marker going away
   shows that the reset happened and that a "READY." found afterwards is the
   new one.
3. Read screen RAM (1000 bytes at $0400) every 250 ms, for at most 20 s,
   until it shows "READY." (screen codes) and the marker is gone.
4. Type `LOAD"*",8,1` and RETURN into the KERNAL keyboard buffer: the
   characters at $0277, then the count at $00C6. The buffer holds 10
   characters, so the text goes in pieces (`LOAD"*",8,` then `1`+RETURN).
   After each piece the client reads $00C6 every 250 ms (at most 20 s)
   until it is 0.
5. Read the screen again until "READY." is on it twice (the LOAD finished or
   failed), then type `RUN` and RETURN the same way.

The buffer address, the count address and the size of the buffer are C64
KERNAL facts, not part of the API page. The waits sleep between reads and end
on cancel (Stop) or on the time limits; nothing polls outside a send. If the
prompt never shows up the disk stays mounted, nothing is typed and the status
says so (`ErrNoPrompt`). Limits: drive A must be device 8 (the default);
`LOAD"*"` takes the first file of the disk; a program that does not start
with `RUN` (for example one that needs `SYS`) has to be started by hand.

## Safety

- The address is `host`, `host:port`, `[v6]:port`, optionally behind
  `http://`. Other schemes, `user@`, paths, queries, fragments, spaces,
  control characters (including CR and LF) and non-ASCII are refused.
- Only the local network: an IP address that is not private, loopback or
  link-local is refused when the setting is read, and every address a host
  name resolves to is checked again when connecting.
- Plain HTTP only, no proxy, redirects are not followed (a 3xx is an error),
  no keep-alive.
- Time: one timeout per request, plus the two bounded waits of the disk start (20 s each); cancelling stops at once.
- Size: at most 4 MiB is sent; at most 64 KiB is read back; text from the
  device is reduced to printable ASCII and cut before it is shown.
- Nothing runs in the background: the IDE does not poll the device.
