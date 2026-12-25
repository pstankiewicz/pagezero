#!/bin/sh
# Runs inside the container made from windows/Dockerfile (see tools/release).
# Usage: build.sh amd64|arm64 [vet]
# Environment: VERSION (embedded in the binary).
# Mounts: /src (repository, read-only; it holds the .syso with the icon and
# the version resource), /stage (shared with the host, pagezero.exe goes to
# /stage/windows-<arch>/).
set -eu

arch=$1
mode=${2:-build}
case "$arch" in
  amd64) triple=x86_64-w64-mingw32 ;;
  arm64) triple=aarch64-w64-mingw32 ;;
  *) echo "unsupported architecture $arch" >&2; exit 1 ;;
esac

# Work on a copy so the read-only mount stays untouched.
tar -C /src --exclude=./dist --exclude=./.git -cf - . | tar -C /build -xf -
cd /build

export GOOS=windows GOARCH=$arch CGO_ENABLED=1
export CC=$triple-clang CXX=$triple-clang++

if [ "$mode" = vet ]; then
  go vet ./...
  exit 0
fi

out=/stage/windows-$arch
mkdir -p "$out"
vcs_flags=
if [ -n "${COMMIT:-}" ]; then
  # Same build line on every OS; /src is read-only, so git is not asked here.
  vcs_flags="-X pagezero/internal/buildinfo.commit=$COMMIT -X pagezero/internal/buildinfo.date=$COMMIT_DATE -X pagezero/internal/buildinfo.dirty=${DIRTY:-false}"
fi
go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui -X main.version=$VERSION $vcs_flags" -o "$out/pagezero.exe" ./cmd/pagezero
file "$out/pagezero.exe" 2>/dev/null || true
echo "done (windows $arch)"
