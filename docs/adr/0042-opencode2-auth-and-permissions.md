# ADR 0042: OpenCode 2.x Server Authentication and Per-Invocation Permissions

## Status

Proposed

## Date

2026-12-06

## Context

In OpenCode 2.x, two foundational behaviors changed compared to OpenCode 1.x:

1. **Mandatory Server Authentication**: `opencode serve` enforces HTTP Basic Authentication (`username: opencode`, password via `OPENCODE_PASSWORD`) on all endpoints except `/session/status`. When `OPENCODE_PASSWORD` is unset, `opencode serve` generates a random password at startup, locking out Task Pods, controller session resolution, UI proxies, and CLI attach sessions.
2. **Per-Invocation Permissions (`--auto`)**: OpenCode 2.x removed the server-wide `OPENCODE_PERMISSION` environment variable and replaced it with a per-invocation `--auto` flag on `opencode run`. Previously, KubeOpenCode had to set `OPENCODE_PERMISSION={"*":"allow"}` at the Agent server level, forcing a tradeoff between non-interactive Task execution and interactive HITL approval prompts in terminal attach sessions ([ADR 0016](0016-human-in-the-loop-design.md)).

While initial hotfixes provisioned an auto-generated `{agent-name}-server-auth` Secret and passed `--auto` when `Agent.spec.config` omits `permission`, several design decisions remain for production hardening and API completeness.

## Decision

1. **Formalize Per-Agent Server Auth Secret Lifecycle**:
   - Standardize `{agent-name}-server-auth` (`kubeopencode.io/server-auth` label) as an Agent-owned Kubernetes `Secret` storing `OPENCODE_PASSWORD` under key `password`.
   - Add optional `Agent.spec.auth.secretRef` (and `AgentTemplate.spec.auth.secretRef`) so enterprises can supply externally managed/rotated credentials (e.g., External Secrets Operator or Vault) instead of controller-generated Secrets.
   - Support safe password rotation: when the Secret's `resourceVersion` or content hash changes, annotate the Agent Deployment pod template (`kubeopencode.io/auth-hash`) to trigger a Task-protected rolling restart (reusing the Git-sync Rollout protection pattern).
   - Ensure `kubeopencode-server` reads `{agent-name}-server-auth` strictly with its own ServiceAccount **after** enforcing the requesting user's RBAC on the `Agent`/`Task`, keeping Secret read access out of user ClusterRoles.

2. **Separate Interactive Agent Permissions from Automated Task Execution**:
   - Deprecate `OPENCODE_PERMISSION` injection on OpenCode 2.x Agents (keep only as a 1.x compatibility fallback).
   - Allow an `Agent` to configure restrictive or interactive `permission` rules in `Agent.spec.config` (`opencode.json`) for human terminal sessions (`Web Terminal`, `Share Link`, `kubeoc agent attach`).
   - Add an explicit optional `Task.spec.autoApprove` (`*bool`, defaulting to `true` for non-interactive Kubernetes Tasks) so individual Tasks can opt out of `--auto` when HITL approval is desired (extending [ADR 0016](0016-human-in-the-loop-design.md)).

## Implementation Plan & Acceptance Criteria

- [ ] **API (`api/v1alpha1/`)**: Add `AuthConfig` (`secretRef`) on `AgentSpec`/`AgentTemplateSpec` and `AutoApprove *bool` on `TaskSpec`; run `make update && make verify`.
- [ ] **Controller (`internal/controller/`)**:
  - Update `reconcileServerAuthSecret` to skip Secret creation when `spec.auth.secretRef` is set and compute an auth hash annotation on the Deployment pod template for zero-drift rotation.
  - Update `pod_builder.go` to honor `Task.spec.autoApprove` when injecting `--auto` for `opencode run`.
  - Stop injecting `OPENCODE_PERMISSION` when targeting OpenCode 2.x images or provide an explicit deprecation notice in `docs/opencode-2.x-migration.md`.
- [ ] **Tests**: Unit + envtest integration tests for external `secretRef`, rotation rollout, and `Task.spec.autoApprove`; E2E test verifying auth rotation and interactive vs `--auto` permission isolation.
- [ ] **Docs**: Update `website/docs/architecture.md`, `website/docs/features.md`, and `website/docs/security.md`.

## Consequences

- **Positive**: Clean separation between automated Task execution (`--auto`) and interactive HITL sessions (`opencode.json` permissions); enterprise-ready credential management and rotation.
- **Negative**: Adds one Secret lookup/watch per Agent when external `secretRef` rotation is enabled.
- **Compatibility**: Preserves fallback behavior for OpenCode 1.x (`OPENCODE_PERMISSION` and `opencode attach`).
