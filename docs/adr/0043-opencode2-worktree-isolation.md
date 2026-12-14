# ADR 0043: Native Git Worktree Isolation for Concurrent Tasks

## Status

Proposed

## Date

2026-12-06

## Context

Persistent `Agent`s support `spec.maxConcurrentTasks` to allow multiple Tasks to run concurrently against a single running `opencode serve` Deployment. However, today all concurrent Tasks targeting the same Agent execute inside the shared `workspaceDir` on the server pod:

- Concurrent Git operations collide on `.git/index.lock`.
- Parallel Tasks editing or checking out branches overwrite each other's working tree changes.
- Operators are forced to set `maxConcurrentTasks: 1` or spin up separate Agent instances for parallel work, losing shared session/cache/PVC efficiency.

OpenCode 2.x introduces native Git worktree support at both the CLI and HTTP API layers (noted in `docs/research/opencode-sdk-leverage.md`):
- CLI: `opencode run --worktree [name]` (`-w [=name]`) starts a new session inside an isolated Git worktree.
- HTTP API: `/api/worktree` endpoints (`create`, `refresh`, `remove`) allow managing project worktrees directly.

## Decision

Enable opt-in Git worktree isolation for concurrent Tasks on persistent Agents using OpenCode 2.x's native worktree support:

1. **API Configuration**:
   - Add `WorktreeIsolation *WorktreeConfig` (e.g., `enabled: bool`, `cleanupPolicy: Always | OnSuccess | Never`) on `AgentSpec` / `AgentTemplateSpec`, plus optional per-Task override on `TaskSpec`.
   - Default to disabled (`false`) to preserve backward compatibility for non-Git workspaces.

2. **Execution Flow**:
   - When enabled on an `agentRef` Task running against OpenCode 2.x:
     - Pass `--worktree <task-name>-<uid-prefix>` to `opencode run` (gated on `--worktree` support via runtime `--help` check for 1.x compatibility).
     - Record the worktree name/path in `Task.status.session` (or `Task.status.worktree`) for observability and debugging.
   - If the workspace is not a Git repository, fail fast with a clear condition or log warning rather than silently sharing the root workspace.

3. **Cleanup Lifecycle**:
   - When a Task reaches a terminal phase (`Completed` / `Failed`) and `cleanupPolicy` permits (`Always`, or `OnSuccess` when succeeded), the controller calls `OpenCodeClient.DeleteWorktree` (or prunes via `/api/worktree`) using the Agent's HTTP Basic Auth credentials so worktrees do not accumulate on persistent workspace PVCs.
   - If `cleanupPolicy: Never` (or on failure under `OnSuccess`), retain the worktree so operators can inspect uncommitted changes via the Web Terminal.

## Implementation Plan & Acceptance Criteria

- [ ] **API (`api/v1alpha1/`)**: Add `WorktreeConfig` (`enabled`, `cleanupPolicy`) to `AgentSpec`, `AgentTemplateSpec`, and `TaskSpec`; run `make update && make verify`.
- [ ] **Pod Builder (`internal/controller/pod_builder.go`)**: Pass `--worktree <id>` when enabled and supported by `/tools/opencode run --help`.
- [ ] **OpenCode Client & Task Reconciler (`internal/controller/opencode_client.go`, `task_controller.go`)**: Add authenticated worktree cleanup method and invoke on Task completion/deletion finalizer according to `cleanupPolicy`.
- [ ] **Tests**:
  - Unit tests in `pod_builder_test.go` and `opencode_client_test.go`.
  - E2E test launching two concurrent `Task`s with `maxConcurrentTasks: 2` on a Git-backed Agent, verifying isolated file writes and worktree cleanup.
- [ ] **Docs**: Update `website/docs/features.md`, `website/docs/architecture.md`, and `docs/opencode-2.x-migration.md`.

## Consequences

- **Positive**: Unlocks safe `maxConcurrentTasks > 1` on shared persistent Agents with zero custom Git locking or worktree shell scripts.
- **Negative**: Requires the Agent `workspaceDir` to be a Git repository; disk usage on workspace PVCs grows proportionally to concurrent/retained worktrees.
- **Compatibility**: Gracefully falls back (omits `--worktree`) on OpenCode 1.x images where `--worktree` is absent.
