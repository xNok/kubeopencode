# KubeOpenCode Tenant Enrollment

This directory contains the self-contained KubeOpenCode manifests for enrolling this repository into a multi-tenant Kubernetes cluster via GitOps (Flux / Argo CD + Kustomize).

## Contents

- `kustomization.yaml` — Kustomize entrypoint referencing all tenant resources.
- `agent-template.yaml` — Single `AgentTemplate` (`kubeopencode-base` in `tenant-kubeopencode`) defining the container images, `HotReload` Git context, opt-in `opencode-rtk-plugin` hook, model defaults, and concurrency/quota limits.
- `agents.yaml` — `Agent` (`kubeopencode-agent`) referencing `kubeopencode-base` with `30m` standby auto-suspend.
- `registry.yaml` — Namespace-scoped `Registry` (`kubeopencode-catalog`) indexing the `opencode`/`devbox` images and `rtk-token-optimizer` plugin for UI discovery.

## Cluster Overlay Pattern

Secrets, AI gateway endpoints, bot Git credentials, and Pod security hardening (`seccompProfile`, `drop: [ALL]`) are intentionally omitted here and injected centrally by the cluster GitOps repository (e.g., via a `patch-agent-template.yaml` strategic-merge patch).

See [GitOps Multi-Tenant Enrollment](../website/docs/use-cases/gitops-multi-tenant.md) for the full architecture and overlay example.
