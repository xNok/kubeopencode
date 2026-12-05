#!/usr/bin/env bash
# Copyright Contributors to the KubeOpenCode project

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="${ROOT_DIR}/CHANGELOG.md"
DEST="${ROOT_DIR}/website/docs/changelog.md"

if [[ ! -f "${SRC}" ]]; then
  echo "ERROR: ${SRC} not found" >&2
  exit 1
fi

{
  cat <<'EOF'
---
id: changelog
title: Changelog
sidebar_label: Changelog
description: Release history and changelog for KubeOpenCode
---

{/* Auto-generated from CHANGELOG.md by scripts/sync-changelog.sh. Do not edit directly. */}

EOF
  # Strip leading package/changelog H1 heading so Docusaurus uses the frontmatter title cleanly.
  awk 'NR == 1 && /^# / { next } NR == 2 && /^$/ { next } { print }' "${SRC}"
} > "${DEST}"

echo "Synced ${SRC} -> ${DEST}"
