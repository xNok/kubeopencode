# Architecture Decision Records

This directory contains **active** Architecture Decision Records (ADRs) for the KubeOpenCode project.
ADRs document significant architectural and design decisions along with their context and consequences.

> **For AI agents**: Only ADRs in this directory are relevant for current development.
> The `archived/` subdirectory contains superseded, fully-implemented, and research-only ADRs
> that are kept for historical reference but should NOT be loaded into context unless explicitly needed.

## Active ADRs

### Partially Implemented

| # | Title | Notes |
|---|-------|-------|
| 0016 | [Human-in-the-Loop (HITL) Design](0016-human-in-the-loop-design.md) | Simplified model adopted; needs refining for OpenCode 2.x HITL & ADR 0042 |
| 0035 | [Exposing OpenCode Sessions in Task Status](0035-task-session-integration.md) | Phase 1 + Phase 3 implemented; refined by ADR 0044 for OpenCode 2.x zero-scan telemetry |
| 0040 | [OpenTelemetry Metrics & Observability Integration](0040-opentelemetry-metrics-observability.md) | Phase 1 implemented; complemented by ADR 0044 |

### Proposed (future work)

| # | Title | Date | Notes |
|---|---|---|---|
| 0026b | [MCP Server Support in Agent API](0026b-mcp-support.md) | 2026-04-02 | Needs reframing around A2A / MCP agent-to-agent swarm communication with OpenCode 2.x |
| 0030 | [Graceful Task Termination on Deletion](0030-task-deletion-graceful-stop.md) | 2026-04-06 | |
| 0036 | [Agent Registry — Enterprise Agent Asset Management and Visual Agent Assembly](0036-agent-registry.md) | 2026-05-07 | Needs revisiting |
| 0042 | [OpenCode 2.x Server Authentication and Per-Invocation Permissions](0042-opencode2-auth-and-permissions.md) | 2026-12-06 | |
| 0043 | [Native Git Worktree Isolation for Concurrent Tasks](0043-opencode2-worktree-isolation.md) | 2026-12-06 | |
| 0044 | [Zero-Scan Task Telemetry (Cost, Tokens, Diffs, and Memory)](0044-opencode2-zero-scan-telemetry.md) | 2026-12-06 | |
| 0045 | [OpenCode 2.x Session Hygiene, Native Web UI Proxy, and Live Config Reload](0045-opencode2-session-hygiene-webui-reload.md) | 2026-12-06 | |

## Archived ADRs

Archived ADRs are in [`archived/`](archived/). They include:

- **Superseded**: Decisions replaced by newer ADRs or absorbed into newer design (`0002`, `0011`, `0012`, `0013`, `0015`, `0017`, `0023`, `0031`)
- **Fully Implemented / Absorbed**: Decisions absorbed into code and `AGENTS.md` (`0001`, `0006`–`0010`, `0014`, `0018`–`0019`, `0021`–`0022`, `0024`–`0028`, `0029`, `0033`, `0034` Part 1, `0037`–`0038`)
- **Research / Informational / Roadmap**: Analysis and roadmap documents with no direct code impact (`0020`, `0032`, `0039`, `0041`)

### Archive Policy

An ADR is archived when:
1. It is **superseded** by a newer ADR
2. It is **fully implemented** and its key decisions are summarized in `AGENTS.md`
3. It is a **research/informational** document with no actionable code changes

Archived ADRs are never deleted — they remain available for historical context.
When a new feature fully implements an Accepted ADR, move it to `archived/` and ensure
the key decisions are captured in `AGENTS.md`.
