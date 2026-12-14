# GitOps Multi-Tenant Enrollment

In multi-tenant clusters, teams want each repository to define its own AI agent behavior while platform administrators retain centralized control over namespaces, secrets, AI gateways, RBAC, and pod security policies.

This guide documents a clean **two-repository GitOps pattern** (using Flux or Argo CD + Kustomize) where application repositories own `.kubeopencode/` and the cluster GitOps repository enrolls each tenant with central overlays and policies.

> **Live Example:** This repository's own [`.kubeopencode/`](https://github.com/xNok/kubeopencode/tree/main/.kubeopencode) directory uses this exact pattern.

## Architecture Overview

```
┌─────────────────────────────────────────┐     ┌───────────────────────────────────────────┐
│ Application Repository (.kubeopencode/) │     │ Cluster GitOps Repo (tenants/<name>/)     │
│                                         │     │                                           │
│  • agent-template.yaml (base spec)      │────▶│  • Namespace: tenant-<name>               │
│  • agents.yaml         (templateRef)    │     │  • RBAC & NetworkPolicy / Pod isolation   │
│  • registry.yaml       (optional)       │     │  • patch-agent-template.yaml (overlay):   │
│  • crontask-*.yaml     (optional)       │     │      - Secret credentials                 │
│                                         │     │      - AI Gateway provider config         │
│  No secrets, no cluster URLs            │     │      - Bot git identity                   │
└─────────────────────────────────────────┘     │      - SecurityContext hardening          │
                                                └───────────────────────────────────────────┘
```

### Separation of Responsibilities

| Layer | Owner | Owns | Does Not Own |
|---|---|---|---|
| **Repository (`.kubeopencode/`)** | Repo maintainers | `AgentTemplate`, `Agent`, `CronTask`, optional `Registry`, Git context, skills, plugins (e.g., `opencode-rtk-plugin`), model selection, quotas | Secrets, AI gateway URLs/headers, cluster RBAC, network isolation |
| **Cluster GitOps (`tenants/`)** | Platform team | `tenant-<name>` namespace, ServiceAccount + RBAC, Kyverno/network policies, Kustomize patches for credentials & gateway routing, shared `Registry` (optional) | Repo-specific workflows, prompts, or `CronTask` schedules |

## 1. Repository Side (`.kubeopencode/`)

Keep all tenant-defined manifests in a `.kubeopencode/` directory with a `kustomization.yaml` entrypoint and **one `AgentTemplate`** as the patch target for the cluster.

### `kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

resources:
  - agent-template.yaml
  - agents.yaml
  - registry.yaml
```

### `agent-template.yaml`

Define the base execution environment, Git `HotReload` context, opt-in plugins, default model, and concurrency/quota guardrails — without any secret references or gateway credentials:

```yaml
apiVersion: kubeopencode.io/v1alpha1
kind: AgentTemplate
metadata:
  name: my-app-base
  namespace: tenant-my-app
  labels:
    app.kubernetes.io/part-of: my-app
    app.kubernetes.io/component: agent-template
spec:
  agentImage: ghcr.io/kubeopencode/kubeopencode-agent-opencode:latest
  executorImage: ghcr.io/kubeopencode/kubeopencode-agent-devbox:latest
  attachImage: ghcr.io/kubeopencode/kubeopencode-agent-attach:latest

  workspaceDir: /workspace
  serviceAccountName: kubeopencode-agent

  contexts:
    - name: repository
      type: Git
      git:
        repository: https://github.com/my-org/my-app.git
        ref: main
        sync:
          enabled: true
          interval: 5m
          policy: HotReload
      mountPath: .

  # Opt-in RTK hooks: uses the rtk binary bundled in the default opencode/devbox images
  plugins:
    - name: "opencode-rtk-plugin@^0.1.10"
      target: server

  config:
    $schema: https://opencode.ai/config.json
    model: google/gemini-flash-lite-latest
    small_model: google/gemini-flash-lite-latest

  podSpec:
    labels:
      app.kubernetes.io/part-of: my-app
    securityContext:
      runAsNonRoot: true

  maxConcurrentTasks: 3
  quota:
    maxTaskStarts: 20
    windowSeconds: 3600
```

### `agents.yaml`

Keep `Agent` definitions minimal by referencing the single `AgentTemplate`:

```yaml
apiVersion: kubeopencode.io/v1alpha1
kind: Agent
metadata:
  name: my-app-agent
  namespace: tenant-my-app
  labels:
    app.kubernetes.io/part-of: my-app
    app.kubernetes.io/component: agent
spec:
  templateRef:
    name: my-app-base
  profile: "My App Development and Maintenance Agent"
  standby:
    idleTimeout: "30m"
```

## 2. Cluster GitOps Side (`tenants/my-app/`)

The cluster GitOps repository pulls `.kubeopencode/` (for example via a Flux `GitRepository` + `Kustomization`, or a Kustomize remote base) and applies a strategic-merge patch targeting the tenant's `AgentTemplate`.

### `patch-agent-template.yaml`

```yaml
apiVersion: kubeopencode.io/v1alpha1
kind: AgentTemplate
metadata:
  name: my-app-base
spec:
  # Credentials managed centrally in the tenant namespace
  credentials:
    - name: github-token
      secretRef:
        name: github-creds
        key: token
      env: GITHUB_TOKEN
    - name: ai-api-key
      secretRef:
        name: ai-gateway-creds
        key: api-key
      env: OPENCODE_API_KEY

  # Central AI Gateway routing
  config:
    provider:
      google:
        options:
          baseURL: "https://gateway.example.com/v1"
          apiKey: "{env:OPENCODE_API_KEY}"
          headers:
            Authorization: "Bearer {env:OPENCODE_API_KEY}"

  # Bot git identity & hardened Pod security context
  podSpec:
    extraEnv:
      - name: GIT_AUTHOR_NAME
        value: "kubeopencode-bot"
      - name: GIT_AUTHOR_EMAIL
        value: "kubeopencode-bot@users.noreply.example.com"
      - name: GIT_COMMITTER_NAME
        value: "kubeopencode-bot"
      - name: GIT_COMMITTER_EMAIL
        value: "kubeopencode-bot@users.noreply.example.com"
    securityContext:
      runAsNonRoot: true
      allowPrivilegeEscalation: false
      capabilities:
        drop:
          - ALL
      seccompProfile:
        type: RuntimeDefault
```

### Why a Single `AgentTemplate`?

Patching **one** `AgentTemplate` in the cluster overlay automatically propagates credentials, gateway routing, git identity, and security hardening to every `Agent` and `CronTask` defined in the repository — even as teams add more agents or scheduled tasks later.

## 3. How `Registry` and Shared Tools Fit In

### Namespace-Scoped Catalog (`Registry`)

`Registry` (`kubeopencode.io/v1alpha1`) is a **namespace-scoped catalog** for asset discovery and health checks (images, Git skills, and npm plugins) in the KubeOpenCode UI:

- **Natural discovery per tenant:** Because the UI filters by namespace, each `tenant-<name>` namespace shows the registries deployed into it — whether stamped by the platform team from a shared Kustomize base or declared in `.kubeopencode/registry.yaml`.
- **No runtime coupling:** Neither `Agent` nor `AgentTemplate` has a `registryRef` or `pluginRef` field; `AgentTemplate` declares `spec.plugins` explicitly. Deleting or editing a `Registry` does not mutate running agents, and RBAC + cluster policies (e.g., Kyverno) remain the enforcement boundary.

### Default Tools vs. Opt-In Hooks (`rtk` Example)

KubeOpenCode's default `opencode` init image and `devbox` executor image both ship the [`rtk`](https://github.com/rtk-ai/rtk) static binary on `PATH` (`/tools/rtk` and `/usr/local/bin/rtk`), so teams do **not** need custom `*-rtk` variant images for each executor.

- Without a plugin enabled, `rtk` sits idle on `PATH` with zero side effects.
- Tenants opt in to automatic command rewriting per `AgentTemplate` or `Agent` by declaring `opencode-rtk-plugin` in `spec.plugins` (and optionally cataloging it in `Registry.spec.plugins` for UI assembly).
