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

**The password is stored as plain text** in the settings file. The file is
written with mode 0600 where the OS supports it, but anyone who can read it
has the password. Use a password that you use nowhere else, or leave it empty
and run the device without one on a network you trust.

## Commands

- Build > Build and Run on Ultimate (`run.ultimate`): builds the target like
  Build and Run, then sends the output. No default key; bind one in
  `keymap.toml`.
- Build > Test Ultimate Connection (`ultimate.test`): calls `/v1/version`.
- Both are also in the command palette. Shift+F5 (Stop) cancels a send or a
  test in progress; it cannot stop a program that is already running on the
  device (reset the machine).

What is sent follows the build output: `.prg` is started with `run_prg`;
`.crt` with `run_crt`; a disk image (`.d64`, `.g64`, `.d71`, `.g71`, `.d81`;
the disk target of a project builds `.d64`) is mounted in drive A and the
machine is reset. Starting a program from the mounted disk is up to the user
(`LOAD"*",8,1`): the firmware has no call that types into the machine, and
PageZero does not guess boot timing.

## Endpoints

| Call | Used for | Source |
| --- | --- | --- |
| `GET /v1/version` | connection check | Ultimate REST API documentation (firmware 3.x), from memory |
| `POST /v1/runners:run_prg`, body = the file | run a PRG | same; the raw body (not multipart) is an assumption |
| `POST /v1/runners:run_crt`, body = the file | run a cartridge | same; raw body is an assumption |
| `POST /v1/drives/a:mount?type=d64&mode=readonly`, body = the image | mount an image | same; upload form is an assumption |
| `PUT /v1/machine:reset` | reset after mounting | same |

**Verified only against a fake server** (`httptest`, see
`internal/ultimate/ultimate_test.go`): method, path, query, body, headers and
the handling of errors. None of the endpoints, nor the exact form of the
upload (raw body versus multipart, query parameters of the mount call), has
been tried on a real device. The firmware documents these calls with a file
given either as an attachment or as a path on the device; if a device
rejects the raw body, the fix is in `Client.Run`. The opt-in test
`TestRealDevice` (set `PAGEZERO_ULTIMATE_HOST`, optionally
`PAGEZERO_ULTIMATE_PASSWORD`) calls only `/v1/version`.

An answer counts as a failure when the status is not 2xx or when its JSON
`errors` list is not empty. 401 and 403 are reported as a refused password.

## Safety

- The address is `host`, `host:port`, `[v6]:port`, optionally behind
  `http://`. Other schemes, `user@`, paths, queries, fragments, spaces,
  control characters (including CR and LF) and non-ASCII are refused.
- Only the local network: an IP address that is not private, loopback or
  link-local is refused when the setting is read, and every address a host
  name resolves to is checked again when connecting.
- Plain HTTP only, no proxy, redirects are not followed (a 3xx is an error),
  no keep-alive.
- Time: one timeout per request; cancelling stops the call at once.
- Size: at most 4 MiB is sent; at most 64 KiB is read back; text from the
  device is reduced to printable ASCII and cut before it is shown.
- Nothing runs in the background: the IDE does not poll the device.
