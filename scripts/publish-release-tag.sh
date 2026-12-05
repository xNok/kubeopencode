#!/usr/bin/env bash
# Copyright Contributors to the KubeOpenCode project

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

PLAN_FILE="${RELEASE_PLAN_FILE:-${ROOT_DIR}/.release-plan.json}"

# Compare HEAD against its first parent (handles both merge and squash commits)
BASE_REF=""
if git rev-parse -q --verify HEAD^1 >/dev/null 2>&1; then
  BASE_REF="HEAD^1"
elif git rev-parse -q --verify HEAD~1 >/dev/null 2>&1; then
  BASE_REF="HEAD~1"
fi

get_prev_version() {
  local pkg_path="$1"
  if [[ -z "${BASE_REF}" ]]; then
    return 1
  fi
  if ! git cat-file -e "${BASE_REF}:${pkg_path}" 2>/dev/null; then
    return 1
  fi
  git show "${BASE_REF}:${pkg_path}" | node -e "const fs=require('fs'); const d=JSON.parse(fs.readFileSync(0,'utf8')); process.stdout.write(d.version||'');"
}

tag_exists_anywhere() {
  local tag="$1"
  if git rev-parse -q --verify "refs/tags/${tag}" >/dev/null 2>&1; then
    return 0
  fi
  if git ls-remote --tags origin "refs/tags/${tag}" 2>/dev/null | grep -q "${tag}"; then
    return 0
  fi
  return 1
}

CORE_TAG=""
CHART_VERSION=""
OPENCODE_TAG=""
DEVBOX_TAG=""
ATTACH_TAG=""
HAS_RELEASES="false"

# Package specs: <key>:<package.json path>:<tag prefix>
PACKAGES=(
  "core:package.json:v"
  "helm:charts/kubeopencode/package.json:helm-chart-v"
  "opencode:agents/opencode/package.json:agent-opencode-v"
  "devbox:agents/devbox/package.json:agent-devbox-v"
  "attach:agents/attach/package.json:agent-attach-v"
)

for entry in "${PACKAGES[@]}"; do
  IFS=":" read -r key pkg_path tag_prefix <<< "${entry}"
  cur_ver="$(node -p "require('./${pkg_path}').version")"
  prev_ver=""
  if prev_ver="$(get_prev_version "${pkg_path}")"; then
    :
  else
    # Package manifest newly introduced on this commit; do not emit a spurious release
    prev_ver="${cur_ver}"
  fi

  if [[ "${cur_ver}" != "${prev_ver}" ]]; then
    git_tag="${tag_prefix}${cur_ver}"
    if tag_exists_anywhere "${git_tag}"; then
      echo "Tag ${git_tag} already exists; skipping."
      continue
    fi

    echo "Creating and pushing release tag ${git_tag} (${key}: ${prev_ver} -> ${cur_ver})..."
    git tag -a "${git_tag}" -m "Release ${git_tag}"
    git push origin "${git_tag}"
    HAS_RELEASES="true"

    case "${key}" in
      core)     CORE_TAG="v${cur_ver}" ;;
      helm)     CHART_VERSION="${cur_ver}" ;;
      opencode) OPENCODE_TAG="v${cur_ver}" ;;
      devbox)   DEVBOX_TAG="v${cur_ver}" ;;
      attach)   ATTACH_TAG="v${cur_ver}" ;;
    esac
  fi
done

node -e '
const fs = require("fs");
const plan = {
  hasReleases: process.argv[1] === "true",
  coreTag: process.argv[2],
  chartVersion: process.argv[3],
  opencodeTag: process.argv[4],
  devboxTag: process.argv[5],
  attachTag: process.argv[6]
};
fs.writeFileSync(process.argv[7], JSON.stringify(plan, null, 2) + "\n");
console.log("Release plan:", JSON.stringify(plan));
' "${HAS_RELEASES}" "${CORE_TAG}" "${CHART_VERSION}" "${OPENCODE_TAG}" "${DEVBOX_TAG}" "${ATTACH_TAG}" "${PLAN_FILE}"
