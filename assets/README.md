# PageZero artwork

The PageZero logo and icons ("256-byte grid") are project artwork, licensed
GPL-3.0-or-later like the rest of the repository. They contain no Commodore
or other trademarked marks and no font files.

## Layout

- `logo/pagezero.svg`: master icon (1024x1024), hand-written geometry.
- `logo/pagezero-mono.svg`: single-colour variant for menu bars and tray.
- `logo/pagezero-wordmark.svg`: icon plus "PageZero" drawn as pixel shapes.
- `icons/`: generated PNGs (16 to 1024), `pagezero.ico`, `pagezero.iconset`,
  `pagezero.icns` and the Linux `hicolor/<size>x<size>/apps/pagezero.png` tree.

## Regenerating the icons

From the repository root:

    go run ./tools/icons

The generator rasterises the design straight from its geometry (standard
library only). `pagezero.icns` is built with `iconutil -c icns` and is skipped
with a message on systems without it. The SVGs under `logo/` are edited by
hand; keep them in step with the constants in `tools/icons/design.go`.

At 16 and 24 px the generator draws a simplified variant (tile, solid "0" and
the yellow $00 marker, no unlit cells or grid gaps) so the icon stays legible.
