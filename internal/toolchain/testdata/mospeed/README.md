# MOSpeed fixtures

Written by the real MOSpeed 1.0.7.3 (`basicv2.jar` of release 1.0.7.3, run with
Eclipse Temurin 21 on macOS) from the small programs next to them, which were
written for this purpose. Nothing was edited by hand. MOSpeed is in the public
domain (Unlicense).

| Files | Command |
| --- | --- |
| `loop.bas`, `loop.prg`, `loop.prg.dbg` | `java -cp basicv2.jar com.sixtyfour.cbmnative.shell.MoSpeedCL -generatesrc=true -target=loop.prg loop.bas` |
| `labels.bas`, `labels.prg`, `labels.prg.asc`, `labels.prg.dbg` | the same for a source that uses labels (MOSpeed numbers it from 100 in steps of 10 and writes the text to `.asc`) |
| `err1.out`, `err2.out`, `err3.out` | the output (stdout and stderr together) of `-target=errN.prg errN.bas`; exit codes 10, 10 and 15 |
