#!/usr/bin/env bash
# Copyright Contributors to the KubeOpenCode project

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

VERSION="$(node -p "require('./package.json').version")"
if [[ -z "${VERSION}" || "${VERSION}" == "undefined" ]]; then
  echo "ERROR: could not read version from package.json" >&2
  exit 1
fi
TAG="v${VERSION}"

echo "Synchronizing repository files to version ${VERSION} (${TAG})..."

# 1. Makefile and agents/Makefile (VERSION ?= vX.Y.Z)
sed -i -E "s|^VERSION \?= .*|VERSION ?= ${TAG}|" Makefile
sed -i -E "s|^VERSION \?= .*|VERSION ?= ${TAG}|" agents/Makefile

# 2. Helm Chart (version: X.Y.Z, appVersion: "vX.Y.Z")
sed -i -E "s|^version: .*|version: ${VERSION}|" charts/kubeopencode/Chart.yaml
sed -i -E "s|^appVersion: .*|appVersion: \"${TAG}\"|" charts/kubeopencode/Chart.yaml

# 3. UI package.json (version: X.Y.Z)
node -e '
const fs = require("fs");
const path = "ui/package.json";
const pkg = JSON.parse(fs.readFileSync(path, "utf8"));
pkg.version = process.argv[1];
fs.writeFileSync(path, JSON.stringify(pkg, null, 2) + "\n");
' "${VERSION}"

# 4. AGENTS.md Project Status version
sed -i -E "s|^- \*\*Version\*\*: .*|- **Version**: ${TAG}|" AGENTS.md

# 5. Sync CHANGELOG.md -> website/docs/changelog.md
"${ROOT_DIR}/scripts/sync-changelog.sh"

echo "Version sync complete: ${TAG}"
