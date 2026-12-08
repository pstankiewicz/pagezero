#!/bin/sh
# Runs inside the smoke container (started by tools/smoke): builds PageZero and
# the helpers, then runs the checks. /src is the repository (read-only), /out
# the result folder. Environment: VICE_ROMS=1 when /vice-data holds the user's
# VICE data folder, WAYLAND=1 for the Wayland check.
set -eu

echo "== build =="
go build -trimpath -o /out/pagezero ./cmd/pagezero
go build -o /out/xdnd ./tools/smoke/xdnd
go build -o /out/check ./tools/smoke/check
/out/pagezero -version
uname -m

vice=false
if [ "${VICE_ROMS:-0}" = 1 ]; then
	# The ROMs are the user's own, copied for this run only (never into the repo).
	for d in C64 DRIVES; do
		cp /vice-data/$d/*.bin /usr/share/vice/$d/
	done
	vice=true
fi

rc=0
echo "== X11 (Xvfb + openbox) =="
/out/check -mode x11 -vice=$vice -out /out || rc=1
if [ "${WAYLAND:-0}" = 1 ]; then
	echo "== Wayland (weston headless) =="
	/out/check -mode wayland -vice=false -out /out || rc=1
fi
exit $rc
