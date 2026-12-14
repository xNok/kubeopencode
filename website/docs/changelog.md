---
id: changelog
title: Changelog
sidebar_label: Changelog
description: Release history and changelog for KubeOpenCode components
---

{/* Auto-generated from CHANGELOG.md files by scripts/sync-changelog.sh. Do not edit directly. */}

## KubeOpenCode (Core)

### 0.2.0

#### Minor Changes

- **OpenCode 2.x support & dual-version compatibility**: Support OpenCode 2.x (`--server`, `/api/session` envelope format, direct session tokens/cost) while maintaining concurrent backward compatibility with OpenCode 1.x agents.
- **Bundled `rtk` binary in default agent images**: Include the `rtk` (`v1.3.0`) static binary by default in both `kubeopencode-agent-opencode` (`/tools/rtk`) and `kubeopencode-agent-devbox` (`/usr/local/bin/rtk`), with opt-in command-rewriting hooks via `opencode-rtk-plugin` in `spec.plugins` and the Registry catalog.
- **Community fork transition**: Continued maintenance under `xNok/kubeopencode` with updated documentation and Docusaurus site publishing.

## Agent: OpenCode (`@kubeopencode/agent-opencode`)

### 0.2.1

#### Patch Changes

- 9405707: Publish signed agent images (`opencode` and `devbox`) with the bundled `rtk` (`v1.3.0`) binary and Cosign attestations via the Changesets release pipeline.

## Agent: Devbox (`@kubeopencode/agent-devbox`)

### 0.2.1

#### Patch Changes

- 9405707: Publish signed agent images (`opencode` and `devbox`) with the bundled `rtk` (`v1.3.0`) binary and Cosign attestations via the Changesets release pipeline.
