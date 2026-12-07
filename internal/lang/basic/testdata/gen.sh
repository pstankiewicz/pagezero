#!/bin/sh
# Regenerates the golden files of this directory with petcat (VICE 3.10):
# NAME.prg is `petcat -w2` of NAME.bas, NAME.lst is `petcat -nh -2` of NAME.prg.
# The tests compare against these files, so they run without petcat.
set -e
cd "$(dirname "$0")"
for f in *.bas; do
	n=${f%.bas}
	petcat -w2 -o "$n.prg" -- "$f"
	petcat -nh -2 -- "$n.prg" >"$n.lst"
done
