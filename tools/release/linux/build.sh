#!/bin/sh
# Runs inside the container made from linux/Dockerfile (see tools/release).
# Inputs (environment):
#   VERSION       full version, e.g. 0.3.0-dev+abc1234
#   DEB_VERSION   the same as a Debian version, e.g. 0.3.0~dev+abc1234
#   RUN_TESTS     "1" to run go test ./... first
#   SOURCE_DATE_EPOCH  timestamp for the archives
# Mounts: /src (repository, read-only), /stage (shared with the host:
# LICENSES-THIRD-PARTY.txt in, linux-<arch>/ out).
set -eu

arch=$(dpkg --print-architecture)       # amd64 or arm64
case "$arch" in
  amd64) appimage_arch=x86_64 ;;
  arm64) appimage_arch=aarch64 ;;
  *) echo "unsupported architecture $arch" >&2; exit 1 ;;
esac
out=/stage/linux-$arch
top=pagezero-$VERSION-linux-$arch
work=/tmp/pkg
rm -rf "$out" "$work"
mkdir -p "$out" "$work"

# Work on a copy so the read-only mount stays untouched.
tar -C /src --exclude=./dist --exclude=./.git -cf - . | tar -C /build -xf -
cd /build

if [ "${RUN_TESTS:-0}" = 1 ]; then
  echo "== go test ./... ($arch) =="
  # The Docker VM is small (about 2.8 GiB): the internal/ui test binary peaks
  # near that with garbage included, so the GC is told to keep the heap lower.
  GOMEMLIMIT=1500MiB xvfb-run -a go test ./... 2>&1 | tee "$out/go-test.log"
  # tee hides the exit status of go test: look at the log.
  if grep -q '^FAIL' "$out/go-test.log"; then
    echo "go test failed" >&2
    exit 1
  fi
fi

echo "== build ($arch) =="
vcs_flags=
if [ -n "${COMMIT:-}" ]; then
  # Same build line on every OS; /src is read-only, so git is not asked here.
  vcs_flags="-X pagezero/internal/buildinfo.commit=$COMMIT -X pagezero/internal/buildinfo.date=$COMMIT_DATE -X pagezero/internal/buildinfo.dirty=${DIRTY:-false}"
fi
go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$VERSION $vcs_flags" -o "$work/pagezero" ./cmd/pagezero
"$work/pagezero" -version

licenses=/stage/LICENSES-THIRD-PARTY.txt
tools=/build/tools/release/linux

# install_tree DEST: the files shared by the .deb and the AppDir.
install_tree() {
  dest=$1
  install -Dm755 "$work/pagezero" "$dest/usr/bin/pagezero"
  install -Dm644 "$tools/pagezero.desktop" "$dest/usr/share/applications/pagezero.desktop"
  for size in 16 24 32 48 64 128 256 512; do
    install -Dm644 "/build/assets/icons/hicolor/${size}x${size}/apps/pagezero.png" \
      "$dest/usr/share/icons/hicolor/${size}x${size}/apps/pagezero.png"
  done
}

# --- .tar.gz ---
t=$work/$top
mkdir -p "$t"
install -m755 "$work/pagezero" "$t/pagezero"
install -m644 "$tools/pagezero.desktop" "$t/pagezero.desktop"
cp -r /build/assets/icons/hicolor "$t/icons"
install -m644 /build/LICENSE /build/THIRD_PARTY_NOTICES.md "$licenses" "$t/"
install -m644 /build/docs/manual.md "$t/MANUAL.md"
cat > "$t/README.txt" <<README
PageZero for Linux
==================

Run ./pagezero. To add it to the application menu, copy pagezero to a folder
on your PATH, pagezero.desktop to ~/.local/share/applications and the
contents of the icons folder to ~/.local/share/icons/hicolor.

Other ways to install: the .deb ("sudo apt install ./pagezero_*.deb") and
the AppImage ("chmod +x pagezero-*.AppImage", then run it; with no FUSE use
--appimage-extract-and-run).

VICE: PageZero runs programs in the VICE emulator and ships no ROMs. Install
VICE 3.10 or later (Debian and Ubuntu: "sudo apt install vice"). x64sc is
found in PATH; otherwise set its full path in
~/.config/pagezero/settings.toml:

  [vice]
  c64 = "/usr/local/bin/x64sc"

The interface language follows LANG; to force it, run "./pagezero -lang pl".

The full user manual is MANUAL.md in this folder.

Needs X11 or Wayland, and OpenGL ES / EGL or Vulkan drivers. Sound (the SID
player) needs the ALSA or PulseAudio library of the system, which PageZero
loads when it opens an output (libasound2 or libpulse0 on Debian).

PageZero is licensed under the GPL-3.0-or-later; see LICENSE,
THIRD_PARTY_NOTICES.md and LICENSES-THIRD-PARTY.txt.
README
find "$t" -type d -exec chmod 755 {} +
find "$t" -type f -name '*.png' -exec chmod 644 {} +
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@${SOURCE_DATE_EPOCH:-0}" \
  -C "$work" -cf - "$top" | gzip -9n > "$out/$top.tar.gz"

# --- .deb ---
d=$work/deb
install_tree "$d"
mkdir -p "$d/DEBIAN" "$d/usr/share/doc/pagezero"
install -m644 /build/THIRD_PARTY_NOTICES.md "$licenses" "$d/usr/share/doc/pagezero/"
install -m644 /build/docs/manual.md "$d/usr/share/doc/pagezero/MANUAL.md"
cat > "$d/usr/share/doc/pagezero/copyright" <<COPYRIGHT
Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Upstream-Name: PageZero

Files: *
License: GPL-3+
 PageZero is free software under the GNU General Public License, version 3
 or (at your option) any later version. On Debian systems the full text is
 in /usr/share/common-licenses/GPL-3.
 .
 Third-party components and their licenses are listed in
 THIRD_PARTY_NOTICES.md and LICENSES-THIRD-PARTY.txt in this directory.
COPYRIGHT
find "$d" -type d -exec chmod 755 {} +

# Runtime libraries: what the binary links against, worked out by dpkg.
mkdir -p "$work/shl/debian"
: > "$work/shl/debian/control"
shl=$(cd "$work/shl" && dpkg-shlibdeps -O -e"$work/pagezero" 2>/dev/null) || shl=""
depends=${shl#shlibs:Depends=}
if [ -z "$depends" ]; then
  echo "dpkg-shlibdeps found nothing; using the fixed list" >&2
  depends="libc6, libwayland-client0, libwayland-cursor0, libwayland-egl1, libx11-6, libx11-xcb1, libxkbcommon0, libxkbcommon-x11-0, libxcursor1, libxfixes3, libegl1, libstdc++6"
fi
size=$(du -sk "$d/usr" | cut -f1)
cat > "$d/DEBIAN/control" <<CONTROL
Package: pagezero
Version: $DEB_VERSION
Section: devel
Priority: optional
Architecture: $arch
Maintainer: PageZero <piotr.stankiewicz@gmail.com>
Installed-Size: $size
Depends: $depends
Recommends: libvulkan1, libgl1-mesa-dri, libasound2 | libpulse0
Suggests: vice
Description: IDE for Commodore 64 development
 PageZero is a native IDE for the Commodore 64: editor, assemblers and
 structured BASIC, a debugger and graphics tools, with VICE as the emulator.
CONTROL
deb="$out/pagezero_${DEB_VERSION}_$arch.deb"
dpkg-deb --root-owner-group --build "$d" "$deb"
dpkg-deb --info "$deb"
dpkg-deb --contents "$deb"

# --- AppDir and AppImage (a missing tool fails the build) ---
appdir=$out/AppDir
install_tree "$appdir"
cp "$tools/pagezero.desktop" "$appdir/pagezero.desktop"
cp /build/assets/icons/pagezero-256.png "$appdir/pagezero.png"
# AppRun starts the binary from inside the mounted (or extracted) image.
cat > "$appdir/AppRun" <<'APPRUN'
#!/bin/sh
here=$(dirname "$(readlink -f "$0")")
exec "$here/usr/bin/pagezero" "$@"
APPRUN
chmod 755 "$appdir/AppRun"
mkdir -p "$appdir/usr/share/doc/pagezero"
install -m644 /build/LICENSE /build/THIRD_PARTY_NOTICES.md "$licenses" "$appdir/usr/share/doc/pagezero/"
install -m644 /build/docs/manual.md "$appdir/usr/share/doc/pagezero/MANUAL.md"
tool=$tools/appimagetool-$appimage_arch.AppImage
# The pinned appimagetool and type2-runtime checksums come from tools/release
# (appimage.go) in the environment; the files are fetched and verified there.
: "${APPIMAGETOOL_SHA256:?not set}" "${RUNTIME_SHA256:?not set}"
tool_sha=$APPIMAGETOOL_SHA256
runtime_sha=$RUNTIME_SHA256
runtime=$tools/runtime-$appimage_arch
{
  if [ ! -f "$tool" ]; then
    echo "$tool not found (appimagetool, see docs/release.md)" >&2
    exit 1
  fi
  if [ ! -f "$runtime" ]; then
    echo "$runtime not found (type2-runtime 20251108, see docs/release.md)" >&2
    exit 1
  fi
  got=$(sha256sum "$runtime" | cut -d' ' -f1)
  if [ "$got" != "$runtime_sha" ]; then
    echo "$runtime: sha256 $got, expected $runtime_sha" >&2
    exit 1
  fi
  got=$(sha256sum "$tool" | cut -d' ' -f1)
  if [ "$got" != "$tool_sha" ]; then
    echo "$tool: sha256 $got, expected $tool_sha" >&2
    exit 1
  fi
  # Work on a copy for this container's architecture (the original stays
  # untouched). There is no FUSE in Docker, so the tool extracts itself.
  tcopy=$work/appimagetool
  cp "$tool" "$tcopy"
  chmod +x "$tcopy"
  image="$out/pagezero-$VERSION-linux-$appimage_arch.AppImage"
  export ARCH=$appimage_arch APPIMAGE_EXTRACT_AND_RUN=1
  if ! "$tcopy" --runtime-file "$runtime" "$appdir" "$image"; then
    # Under an emulator the AppImage type-2 magic ("AI\002" at ELF offset
    # 8) can make exec fail with "Exec format error": zero those 3 bytes
    # in the copy and retry.
    echo "appimagetool failed; retrying with the type-2 magic zeroed in the copy" >&2
    cp "$tool" "$tcopy"
    dd if=/dev/zero of="$tcopy" bs=1 seek=8 count=3 conv=notrunc 2>/dev/null
    chmod +x "$tcopy"
    "$tcopy" --runtime-file "$runtime" "$appdir" "$image"
  fi
  file "$image"
  # Smoke test: extract the image like a user without FUSE would and run the
  # binary through AppRun; check the desktop entry and icon at the top.
  smoke=$work/smoke
  rm -rf "$smoke"
  mkdir -p "$smoke"
  probe=$smoke/probe.AppImage
  cp "$image" "$probe"
  chmod +x "$probe"
  if ! (cd "$smoke" && "$probe" --appimage-extract >/dev/null 2>&1); then
    # Same emulator quirk as above: the kernel refuses the type-2 magic.
    # Only this copy is changed; the shipped image keeps the magic.
    dd if=/dev/zero of="$probe" bs=1 seek=8 count=3 conv=notrunc 2>/dev/null
    (cd "$smoke" && "$probe" --appimage-extract >/dev/null)
  fi
  got=$("$smoke/squashfs-root/AppRun" -version)
  echo "AppImage smoke test: $got"
  case "$got" in
    "pagezero $VERSION"|"pagezero $VERSION ("*")") ;;
    *) echo "AppImage reports \"$got\", want version $VERSION" >&2; exit 1 ;;
  esac
  for f in pagezero.desktop pagezero.png .DirIcon; do
    [ -e "$smoke/squashfs-root/$f" ] || { echo "AppImage lacks $f" >&2; exit 1; }
  done
}
echo "done ($arch)"
