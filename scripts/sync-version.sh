#!/usr/bin/env bash
# Copyright Contributors to the KubeOpenCode project

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

CORE_VERSION="$(node -p "require('./package.json').version")"
CHART_VERSION="$(node -p "require('./charts/kubeopencode/package.json').version")"

if [[ -z "${CORE_VERSION}" || "${CORE_VERSION}" == "undefined" ]]; then
  echo "ERROR: could not read core version from package.json" >&2
  exit 1
fi
if [[ -z "${CHART_VERSION}" || "${CHART_VERSION}" == "undefined" ]]; then
  echo "ERROR: could not read chart version from charts/kubeopencode/package.json" >&2
  exit 1
fi

CORE_TAG="v${CORE_VERSION}"

echo "Synchronizing repository files (core=${CORE_TAG}, helm-chart=${CHART_VERSION})..."

# 1. Makefile and agents/Makefile default VERSION
sed -i -E "s|^VERSION \?= .*|VERSION ?= ${CORE_TAG}|" Makefile
sed -i -E "s|^VERSION \?= .*|VERSION ?= ${CORE_TAG}|" agents/Makefile

# 2. Helm Chart (independent chart version + core appVersion)
sed -i -E "s|^version: .*|version: ${CHART_VERSION}|" charts/kubeopencode/Chart.yaml
sed -i -E "s|^appVersion: .*|appVersion: \"${CORE_TAG}\"|" charts/kubeopencode/Chart.yaml

# 3. UI package.json (tracks core version)
node -e '
const fs = require("fs");
const path = "ui/package.json";
const pkg = JSON.parse(fs.readFileSync(path, "utf8"));
pkg.version = process.argv[1];
fs.writeFileSync(path, JSON.stringify(pkg, null, 2) + "\n");
' "${CORE_VERSION}"

# 4. AGENTS.md Project Status version
sed -i -E "s|^- \*\*Version\*\*: .*|- **Version**: ${CORE_TAG}|" AGENTS.md

# 5. Sync root + package CHANGELOG.md files -> website/docs/changelog.md
"${ROOT_DIR}/scripts/sync-changelog.sh"

echo "Version sync complete: core=${CORE_TAG}, helm-chart=${CHART_VERSION}"
