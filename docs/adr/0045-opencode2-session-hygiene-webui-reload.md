# ADR 0045: OpenCode 2.x Session Hygiene, Native Web UI Proxy, and Live Config Reload

## Status

Proposed

## Date

2026-12-06

## Context

OpenCode 2.x adds several server and CLI capabilities that can simplify KubeOpenCode's operational footprint and user experience:

1. **Session List Clutter from Automated Tasks (`--archived`)**: High-frequency `CronTask`s and automated `Task`s targeting a persistent `Agent` create sessions that clutter interactive session pickers in TUI and Web UI. OpenCode 2.x adds `opencode run --archived` specifically for scripted/CI runs.
2. **Native Web Server on `opencode serve`**: In OpenCode 2.x, `opencode serve` is described as *"Start the v2 API and web server"*. Today, KubeOpenCode only offers an interactive terminal via `pod exec` + xterm.js PTY running the TUI. Since `AgentProxyHandler` already injects HTTP Basic Auth (`OPENCODE_PASSWORD`), KubeOpenCode can also proxy OpenCode's native Web UI with lower pod resource overhead than spawning an interactive TUI process per browser tab.
3. **Config Rollouts vs. `opencode reload`**: Today, updating `Agent.spec.config` or ConfigMap contexts updates `kubeopencode.io/context-hash` in `agent_controller.go`, forcing a full Deployment rolling restart and interrupting active sessions. OpenCode 2.x includes `opencode reload` to reload configuration in-place.
4. **Submission Client Duplication (`opencode run --server` vs. `kubeopencode task-submit`)**: `pod_builder.go` uses `opencode run --server`, while `cmd/kubeopencode/task_submit.go` maintains a separate hand-rolled HTTP/SSE client that previously drifted on OpenCode 2.x auth.

## Decision

Evaluate and adopt these four OpenCode 2.x runtime improvements behind clean, backward-compatible boundaries:

1. **Archived Sessions for Automated / Cron Tasks**:
   - Add an optional `archived *bool` field on `TaskSpec` (defaulting to `true` for `CronTask`-generated Tasks or configurable in `CronTask.spec.taskTemplate`).
   - Pass `--archived` to `opencode run` when enabled and supported by `/tools/opencode run --help`.
   - Ensure `TaskReconciler.resolveSessionInfo` and `TaskSessionHandler` still resolve archived sessions by title/ID.

2. **Native OpenCode Web UI Proxy Option**:
   - Verify OpenCode 2.x's embedded web UI routing and asset base-path behavior behind `/api/v1/namespaces/{ns}/agents/{name}/proxy/`.
   - Expose an optional **"OpenCode Web"** tab alongside the existing xterm.js **Terminal** tab on the Agent detail page (`ui/`) without removing the PTY terminal.

3. **Live Config Reload (`opencode reload`)**:
   - Investigate whether `opencode reload` updates `opencode.json`, skills, and instructions without dropping running sessions.
   - If supported cleanly, add a `HotReload` option for Agent config updates (mirroring Git-sync's `HotReload` vs `Rollout` policy) rather than forcing Deployment restarts on every ConfigMap edit.

4. **Consolidate or Deprecate `kubeopencode task-submit`**:
   - Audit whether any supported workflows or users depend on `kubeopencode task-submit`.
   - Either deprecate and remove `task-submit` in favor of `opencode run --server`, or clearly scope it with contract tests against OpenCode 2.x so auth/API drift cannot recur.

## Implementation Plan & Acceptance Criteria

- [ ] **Session Hygiene (`--archived`)**: Add `TaskSpec.Archived *bool`, pass `--archived` in `pod_builder.go` when supported, and verify `FindSessionByTitle` still resolves archived sessions in E2E tests.
- [ ] **Native Web UI Proxy**: Spike and verify asset/WebSocket/SSE routing through `AgentProxyHandler`; add UI toggle/tab in `ui/` if base-path rewriting works cleanly.
- [ ] **Live Config Reload**: Verify `opencode reload` behavior against `opencode serve` in a container; document or implement hot-reload path if safe for active sessions.
- [ ] **`task-submit` Audit**: Confirm callers, either mark deprecated in CLI help/docs or add full 2.x HTTP/SSE contract tests.
- [ ] **Docs**: Update `website/docs/features.md` and `docs/opencode-2.x-migration.md`.

## Consequences

- **Positive**: Cleaner interactive session lists for CronTask users, lower PTY overhead for browser users, zero-downtime config updates, and reduced maintenance surface.
- **Negative**: Additional UI/proxy testing needed if OpenCode's native web UI assumes root `/` paths (may require subpath or rewrite handling).
- **Compatibility**: All flags (`--archived`, `opencode reload`) remain gated on runtime detection or opt-in so OpenCode 1.x Agents are unaffected.
