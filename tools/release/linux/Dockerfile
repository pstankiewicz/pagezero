# Build environment for the PageZero Linux packages (tools/release).
#
# The Go version must match go.mod. The tag below is the pin; to pin an
# immutable digest as well, resolve it with
#   docker buildx imagetools inspect golang:1.27.4-bookworm
# and pass --build-arg GO_IMAGE=golang:1.27.4-bookworm@sha256:<digest>.
# Debian 12 (glibc 2.36) is the oldest system the binaries and the .deb run on.
ARG GO_IMAGE=golang:1.27.4-bookworm
FROM ${GO_IMAGE}

ENV DEBIAN_FRONTEND=noninteractive \
    GOTOOLCHAIN=local \
    GOFLAGS=-buildvcs=false \
    CGO_ENABLED=1

# The package list of .github/workflows/ci.yml, plus g++ (reSIDfp is C++),
# libxfixes-dev (an
# X11 dependency of Gio 0.10.3), dpkg-dev (dpkg-deb, dpkg-shlibdeps), xauth
# (needed by xvfb-run) and file (needed by appimagetool).
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      gcc g++ pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
      libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev \
      libffi-dev libxcursor-dev libxfixes-dev libvulkan-dev libasound2-dev \
      xvfb xauth libgl1-mesa-dri dpkg-dev file ca-certificates \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /build
