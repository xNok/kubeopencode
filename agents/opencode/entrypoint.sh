#!/bin/sh
# OpenCode Init Container Entrypoint
#
# Copies the opencode and rtk binaries to the shared tools volume at /tools/.
# The work container can then execute: /tools/opencode run ... and /tools/rtk ...
#
# Environment Variables:
#   TOOLS_DIR     - Target directory (default: /tools)
#   OPENCODE_BIN  - OpenCode binary name (default: opencode)
#   RTK_BIN       - RTK binary name (default: rtk)

set -e

TOOLS_DIR="${TOOLS_DIR:-/tools}"
OPENCODE_BIN="${OPENCODE_BIN:-opencode}"
RTK_BIN="${RTK_BIN:-rtk}"
TARGET="${TOOLS_DIR}/${OPENCODE_BIN}"
RTK_TARGET="${TOOLS_DIR}/${RTK_BIN}"

echo "[opencode-init] Copying OpenCode binary to ${TARGET}..."
mkdir -p "${TOOLS_DIR}"
cp /opencode "${TARGET}"
chmod +x "${TARGET}"

echo "[opencode-init] OpenCode binary installed successfully (version $(cat /opencode-version 2>/dev/null || echo 'unknown'))."

echo "[opencode-init] Copying RTK binary to ${RTK_TARGET}..."
cp /rtk "${RTK_TARGET}"
chmod +x "${RTK_TARGET}"

echo "[opencode-init] RTK binary installed successfully (version $(cat /rtk-version 2>/dev/null || echo 'unknown'))."
echo "[opencode-init] Work containers can use: ${TARGET} and ${RTK_TARGET}"
