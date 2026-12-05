# Build environment for the PageZero Windows binaries (tools/release).
#
# The binary contains C and C++ (reSIDfp, miniaudio), so Windows is built with
# cgo and a MinGW-w64 cross toolchain: llvm-mingw (clang, lld, libc++, UCRT,
# winpthreads), which targets both x86_64 and aarch64 from one install. The
# container runs on the host's native architecture (arm64 on Apple silicon,
# amd64 elsewhere), so nothing is emulated.
#
# The Go version must match go.mod. To pin the golang image by digest as well,
# see tools/release/linux/Dockerfile.
ARG GO_IMAGE=golang:1.27.4-bookworm
FROM ${GO_IMAGE}

# llvm-mingw 20261202, UCRT flavour, release assets of
# https://github.com/mstorsjo/llvm-mingw/releases/tag/20261202
ARG LLVM_MINGW_VERSION=20261202
ARG LLVM_MINGW_SHA256_X86_64=a6e2251b0e80035795726afe6b8f5be7c095826ff28434188ce18c4b82f0802b
ARG LLVM_MINGW_SHA256_AARCH64=b2cf20bc5e8ca2a1c9a15b4d060ab8de51cde47df4c98dd3eb4e7fab755bf4b7

ENV DEBIAN_FRONTEND=noninteractive \
    GOTOOLCHAIN=local \
    GOFLAGS=-buildvcs=false

RUN apt-get update \
 && apt-get install -y --no-install-recommends xz-utils ca-certificates curl \
 && rm -rf /var/lib/apt/lists/* \
 && case "$(dpkg --print-architecture)" in \
      amd64) host=x86_64; sha="$LLVM_MINGW_SHA256_X86_64" ;; \
      arm64) host=aarch64; sha="$LLVM_MINGW_SHA256_AARCH64" ;; \
      *) echo "unsupported architecture" >&2; exit 1 ;; \
    esac \
 && name="llvm-mingw-${LLVM_MINGW_VERSION}-ucrt-ubuntu-22.04-${host}" \
 && curl -fsSL -o /tmp/llvm-mingw.tar.xz \
      "https://github.com/mstorsjo/llvm-mingw/releases/download/${LLVM_MINGW_VERSION}/${name}.tar.xz" \
 && echo "${sha}  /tmp/llvm-mingw.tar.xz" | sha256sum -c - \
 && tar -C /opt -xJf /tmp/llvm-mingw.tar.xz \
 && ln -s "/opt/${name}" /opt/llvm-mingw \
 && rm /tmp/llvm-mingw.tar.xz

ENV PATH=/opt/llvm-mingw/bin:${PATH}

WORKDIR /build
