# ADR 0044: Zero-Scan Task Telemetry (Cost, Tokens, Diffs, and Memory)

## Status

Implemented (Refines [ADR 0035](../0035-task-session-integration.md); complements [ADR 0040](../0040-opentelemetry-metrics-observability.md))

## Date

2026-12-06

## Implemented

2026-12-20

## Context

In [ADR 0035](../0035-task-session-integration.md), `TaskReconciler.resolveSessionInfo` (`internal/controller/task_controller.go`) populates `Task.status.session.summary` (token counts, cost, message count, file diffs) by calling `OpenCodeClient.AggregateMessageStats`. That implementation:

1. Downloads the **entire** `/api/session/:id/message` JSON array (all prompts, assistant responses, tool outputs, and parts) into controller memory on Task completion.
2. Iterates every message in Go to sum `cost` and `tokens`.
3. Scales poorly on long-running agentic sessions—a multi-turn coding session with large file reads/diffs can produce megabytes of JSON per Task, driving controller memory spikes and OOM risk when reconciling many Tasks concurrently.

OpenCode 2.x directly exposes aggregated telemetry without transferring or scanning message bodies:
- `GET /api/session/:id` (and `/api/session?search=...`) returns `session.Tokens`, `session.Cost`, `session.Summary` (`Additions`, `Deletions`, `Files`), and lightweight metadata directly on the `OpenCodeSession` object (structs already partially modeled in `internal/controller/opencode_client.go`).
- `GET /api/session/:id/diff` returns concise per-file diff summaries without full conversation payloads.
- OpenTelemetry Layer 1–3 ([ADR 0040](../0040-opentelemetry-metrics-observability.md)) already streams per-LLM-call spans and token metrics out-of-band.

## Decision

Eliminate full message-history downloads and stdout/output scanning in the controller for OpenCode 2.x:

1. **Direct Session Telemetry First (`Zero-Scan` Path)**:
   - In `TaskReconciler.resolveSessionInfo`, inspect `session.Tokens` and `session.Cost` returned by `FindSessionByTitle` / `GetSession` first.
   - When `session.Tokens != nil || session.Cost != nil` (OpenCode 2.x), populate `Task.status.session.summary` directly from the session object (and optionally `GetSessionDiff` only if `session.Summary` is absent) **without** calling `AggregateMessageStats` (`GET /api/session/:id/message`).
   - Optionally expose message count from a lightweight header/count field or omit full message downloads when unavailable, keeping `AggregateMessageStats` strictly as an **OpenCode 1.x fallback** (with a bounded response size limit, e.g., `io.LimitReader`, to guard controller memory).

2. **Streaming / Bounded HTTP Decoding & Memory Guards**:
   - Replace unbounded `io.ReadAll` in `OpenCodeClient.getWithFallback` with a configurable max response cap and streaming `json.Decoder` where appropriate.
   - Never buffer or scan Task Pod stdout logs in the controller for cost/token extraction.

3. **Export Direct Prometheus Metrics from Controller**:
   - Emit `kubeopencode_task_cost_dollars` and `kubeopencode_task_tokens_total` (by `namespace`, `agent`, `token_type`) in `internal/controller/metrics.go` directly from the resolved `SessionSummary` so cluster dashboards get cost/token visibility without requiring an OTel collector or message scanning.

## Implementation Plan & Acceptance Criteria

- [x] **OpenCode Client (`internal/controller/opencode_client.go`)**:
  - Mapped OpenCode 2.x `tokens`, `cost`, and `summary` fields via `HasDirectStats()` / `DirectStats()`.
  - Added bounded reading (`maxResponseBytes` / `readBoundedBody`) in `getWithFallback` to prevent unbounded memory allocation in the controller.
- [x] **Task Reconciler (`internal/controller/task_controller.go`)**:
  - Short-circuits `resolveSessionInfo` when `session.HasDirectStats()` is true so `GetSessionMessages` is **not** called on OpenCode 2.x sessions (with lightweight `GetSessionDiff` fallback when `session.Summary` is absent).
  - Retains `AggregateMessageStats` only as a fallback when direct session stats are absent (OpenCode 1.x).
- [x] **Metrics (`internal/controller/metrics.go`)**:
  - Records `kubeopencode_task_cost_dollars_total` and `kubeopencode_task_tokens_total` once upon initial `SessionSummary` resolution (guarded against double-counting on repeated reconciles).
- [x] **Tests**:
  - Unit tests in `opencode_client_test.go` and `task_telemetry_test.go` asserting `/message` is **never called** when 2.x `session.Tokens`/`session.Cost` are present, verifying 1.x fallback, and verifying bounded response errors.
- [x] **Docs**: Updated `docs/adr/0035-task-session-integration.md`, `docs/adr/README.md`, `docs/opencode-2.x-migration.md`, archived this ADR under `docs/adr/archived/`, and summarized key decisions in `AGENTS.md`.

## Consequences

- **Positive**: Dramatically lowers controller memory consumption and HTTP payload sizes on long OpenCode 2.x sessions; zero output/log scanning in the controller; native Prometheus cost/token metrics.
- **Negative**: On OpenCode 2.x, if `MessageCount` is not returned on the session object, `SessionSummary.MessageCount` may be omitted (`0`) unless fetched lazily by the UI via `TaskSessionHandler`.
- **Compatibility**: OpenCode 1.x agents continue using `AggregateMessageStats` fallback transparently.
