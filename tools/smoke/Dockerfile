# Smoke-test environment (tools/smoke): the release build image plus a window
# manager, input tools, a screenshot tool, a headless Wayland compositor and
# the distribution's VICE. Built on top of pagezero-release-<arch> (made by
# tools/release); nothing is installed on the host.
ARG BASE=pagezero-release-arm64:latest
FROM ${BASE}

# VICE is in Debian's non-free component.
RUN sed -i 's/^Components: main$/Components: main non-free contrib/' /etc/apt/sources.list.d/debian.sources \
 && apt-get update \
 && apt-get install -y --no-install-recommends \
      openbox xdotool wmctrl x11-utils imagemagick \
      weston wayland-utils grim wtype \
      vice \
 && rm -rf /var/lib/apt/lists/*
