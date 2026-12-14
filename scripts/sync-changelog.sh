#!/usr/bin/env bash
# Copyright Contributors to the KubeOpenCode project

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="${ROOT_DIR}/website/docs/changelog.md"

python3 - "${ROOT_DIR}" "${DEST}" <<'PY'
import os
import re
import sys

root_dir, dest = sys.argv[1], sys.argv[2]

sources = [
    ("KubeOpenCode (Core)", os.path.join(root_dir, "CHANGELOG.md")),
    ("Helm Chart (`@kubeopencode/helm-chart`)", os.path.join(root_dir, "charts/kubeopencode/CHANGELOG.md")),
    ("Agent: OpenCode (`@kubeopencode/agent-opencode`)", os.path.join(root_dir, "agents/opencode/CHANGELOG.md")),
    ("Agent: Devbox (`@kubeopencode/agent-devbox`)", os.path.join(root_dir, "agents/devbox/CHANGELOG.md")),
    ("Agent: Attach (`@kubeopencode/agent-attach`)", os.path.join(root_dir, "agents/attach/CHANGELOG.md")),
]

def normalize_body(path: str) -> str:
    if not os.path.exists(path):
        return ""
    lines = open(path, encoding="utf-8").read().splitlines()
    # Strip leading package H1 title
    if lines and lines[0].startswith("# "):
        lines = lines[1:]
    while lines and not lines[0].strip():
        lines = lines[1:]
    if not lines:
        return ""
    # Shift markdown headings down by 1 level so sections nest cleanly under ## <Component>
    shifted = []
    in_fence = False
    for line in lines:
        if line.strip().startswith("```"):
            in_fence = not in_fence
            shifted.append(line)
            continue
        if not in_fence and re.match(r"^#{1,5}\s", line):
            shifted.append("#" + line)
        else:
            shifted.append(line)
    return "\n".join(shifted).strip()

out = [
    "---",
    "id: changelog",
    "title: Changelog",
    "sidebar_label: Changelog",
    "description: Release history and changelog for KubeOpenCode components",
    "---",
    "",
    "{/* Auto-generated from CHANGELOG.md files by scripts/sync-changelog.sh. Do not edit directly. */}",
    "",
]

for title, path in sources:
    body = normalize_body(path)
    if body:
        out.append(f"## {title}")
        out.append("")
        out.append(body)
        out.append("")

with open(dest, "w", encoding="utf-8") as fh:
    fh.write("\n".join(out).rstrip() + "\n")

print(f"Synced changelogs -> {dest}")
PY
