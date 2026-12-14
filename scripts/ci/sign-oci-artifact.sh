#!/usr/bin/env bash
# Copyright Contributors to the KubeOpenCode project

set -euo pipefail

# Sign an OCI artifact (container image or Helm chart) by immutable digest using keyless Cosign.
# Usage: ./scripts/ci/sign-oci-artifact.sh <tags_newline_or_space_separated> <sha256_digest>

if [[ $# -ne 2 ]]; then
  echo "Usage: $0 <tags> <digest>" >&2
  exit 1
fi

TAGS="$1"
DIGEST="$2"

if [[ -z "${DIGEST}" ]]; then
  echo "ERROR: digest is empty" >&2
  exit 1
fi

declare -A SIGNED_REPOS=()
TAG_LIST=()

while IFS= read -r raw_tag; do
  tag="$(echo "${raw_tag}" | xargs)"
  [[ -z "${tag}" ]] && continue
  TAG_LIST+=("${tag}")

  # Strip tag suffix (:tag) while preserving optional registry port (host:port/repo:tag)
  repo="${tag}"
  last_segment="${repo##*/}"
  if [[ "${last_segment}" == *:* ]]; then
    repo="${repo%:*}"
  fi

  if [[ -z "${SIGNED_REPOS[${repo}]+x}" ]]; then
    echo "Signing ${repo}@${DIGEST}..."
    cosign sign --yes "${repo}@${DIGEST}"
    SIGNED_REPOS["${repo}"]=1
  fi
done <<< "${TAGS}"

if [[ ${#TAG_LIST[@]} -eq 0 ]]; then
  echo "ERROR: no valid tags provided to sign" >&2
  exit 1
fi

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  {
    echo "### :closed_lock_with_key: OCI Artifact Signed with Cosign"
    echo "**Digest**: \`${DIGEST}\`"
    echo "**Tags**:"
    for tag in "${TAG_LIST[@]}"; do
      echo "- \`${tag}\`"
    done
  } >> "${GITHUB_STEP_SUMMARY}"
fi
