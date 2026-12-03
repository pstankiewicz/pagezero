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
  xvfb-run -a go test ./... 2>&1 | tee "$out/go-test.log"
  # tee hides the exit status of go test: look at the log.
  if grep -q '^FAIL' "$out/go-test.log"; then
    echo "go test failed" >&2
    exit 1
  fi
fi

echo "== build ($arch) =="
go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$work/pagezero" ./cmd/pagezero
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
cat > "$t/README.txt" <<README
PageZero for Linux
==================

Run ./pagezero. To add it to the application menu, copy pagezero to a folder
on your PATH, pagezero.desktop to ~/.local/share/applications and the
contents of the icons folder to ~/.local/share/icons/hicolor.

Needs X11 or Wayland, and OpenGL ES / EGL or Vulkan drivers.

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
  depends="libc6, libwayland-client0, libwayland-cursor0, libwayland-egl1, libx11-6, libx11-xcb1, libxkbcommon0, libxkbcommon-x11-0, libxcursor1, libxfixes3, libegl1"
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
Recommends: libvulkan1, libgl1-mesa-dri
Suggests: vice
Description: IDE for Commodore 64 development
 PageZero is a native IDE for the Commodore 64: editor, assemblers and
 structured BASIC, a debugger and graphics tools, with VICE as the emulator.
CONTROL
deb="$out/pagezero_${DEB_VERSION}_$arch.deb"
dpkg-deb --root-owner-group --build "$d" "$deb"
dpkg-deb --info "$deb"
dpkg-deb --contents "$deb"

# --- AppDir and, when the tool is there, AppImage ---
appdir=$out/AppDir
install_tree "$appdir"
cp "$tools/pagezero.desktop" "$appdir/pagezero.desktop"
cp /build/assets/icons/pagezero-256.png "$appdir/pagezero.png"
ln -s usr/bin/pagezero "$appdir/AppRun"
mkdir -p "$appdir/usr/share/doc/pagezero"
install -m644 /build/LICENSE /build/THIRD_PARTY_NOTICES.md "$licenses" "$appdir/usr/share/doc/pagezero/"
tool=$tools/appimagetool-$appimage_arch.AppImage
if [ -f "$tool" ]; then
  chmod +x "$tool"
  ARCH=$appimage_arch "$tool" --appimage-extract-and-run "$appdir" "$out/PageZero-$VERSION-$appimage_arch.AppImage"
else
  echo "appimagetool-$appimage_arch.AppImage not found in tools/release/linux: AppDir prepared, no AppImage built" >&2
fi
echo "done ($arch)"
