#!/usr/bin/env bash
# build-engine.sh — builds the musickit-engine server binary with in-process DRM into OUT_DIR.
#
# The engine MUST be built with CGO and the widevine_backend tag: without it the
# DRM backend is a stub and playback silently falls back to AAC-only.
# It links libdrm_client.so and finds it at runtime next to itself via an $ORIGIN rpath,
# so it is copied into OUT_DIR too.
#
# BACKEND=hybris builds the app's hybris backend instead (adamplay_backend tag, drm-hybris/):
# sign-in and lossless go through Apple's Android libraries (scripts/fetch-fairplay-libs.sh),
# AAC and music video through Widevine. Build it first with: make -C drm-hybris libdrm_client.so
#
# Usage: [BACKEND=hybris] scripts/build-engine.sh OUT_DIR [extra go build flags...]
#   scripts/build-engine.sh dist
#   scripts/build-engine.sh dist -ldflags="-w -s" -trimpath

set -euo pipefail

REPO="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:?usage: build-engine.sh OUT_DIR [go build flags...]}"
shift
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"

if [ "${BACKEND:-widevine}" = hybris ]; then
    DRMDIR="$REPO/drm-hybris"; TAG=adamplay_backend
else
    DRMDIR="$REPO/drm"; TAG=widevine_backend
fi
# Check for required DRM library
if [ ! -f "$DRMDIR/libdrm_client.so" ]; then
    echo "error: $DRMDIR/libdrm_client.so not found — build the DRM client first" >&2
    exit 1
fi

# CGO splits CGO_LDFLAGS on spaces, and the repo path may contain one, so link
# against the libraries through a spaceless temporary directory.
LINKDIR="$(mktemp -d)"
trap 'rm -rf "$LINKDIR"' EXIT
ln -s "$DRMDIR/libdrm_client.so" "$LINKDIR/libdrm_client.so"

cd "$REPO/server"
CGO_ENABLED=1 CGO_LDFLAGS="-L$LINKDIR -Wl,-rpath,\$ORIGIN" \
    go build -tags $TAG "$@" -o "$OUT/musickit-engine" ./cmd/musickit-engine
cp "$DRMDIR/libdrm_client.so" "$OUT/"

echo "engine + DRM libs → $OUT"
