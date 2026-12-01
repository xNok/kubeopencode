# OpenCode Tool Init Container
#
# This minimal image provides the OpenCode CLI and RTK (Rust Token Killer) binaries
# for copying to shared volumes. Used as an init container to provision tools to
# work containers regardless of executor image.
#
# Architecture:
#   Init Container (this image) → copies → /tools/opencode, /tools/rtk → Work Container uses them
#
# Usage:
#   # As init container in Kubernetes Pod:
#   initContainers:
#     - name: opencode-init
#       image: ghcr.io/kubeopencode/kubeopencode-agent-opencode:latest
#       volumeMounts:
#         - name: tools
#           mountPath: /tools
#   containers:
#     - name: agent
#       image: ghcr.io/kubeopencode/kubeopencode-agent-common-dev:latest
#       command: ["/tools/opencode", "run", "--format", "json", "..."]
#       volumeMounts:
#         - name: tools
#           mountPath: /tools
#
# Binary Source:
#   - OpenCode: https://github.com/anomalyco/opencode/releases
#     - Linux x64: opencode-linux-x64.tar.gz (glibc)
#     - Linux arm64: opencode-linux-arm64.tar.gz (glibc)
#   - RTK: https://github.com/rtk-ai/rtk/releases
#     - Linux x64: rtk-x86_64-unknown-linux-musl.tar.gz (static musl)
#     - Linux arm64: rtk-aarch64-unknown-linux-musl.tar.gz (static musl)
#
# Note: OpenCode is a glibc variant, executed by the glibc-based work container;
# RTK is statically linked (musl) so it works across any executor image.
# The init container (Alpine) only stores and copies the binaries — it does not run them.
# The entrypoint version check gracefully skips if a binary is incompatible at copy time.
#
# Version Management:
#   OPENCODE_VERSION and RTK_VERSION are defined in agents/Makefile (single source of truth).
#   When building via make, they are passed automatically as --build-arg.
#   For standalone docker build, pass them explicitly:
#     docker build --build-arg OPENCODE_VERSION=2.3.2 --build-arg RTK_VERSION=1.3.0 -t opencode .
#

# Stage 1: download and verify the binary using glibc (Debian)
FROM debian:bookworm-20260713-slim AS downloader

# OpenCode version to download — must be passed via --build-arg (no default).
# Single source of truth: agents/Makefile (OPENCODE_VERSION variable).
ARG OPENCODE_VERSION

# Install curl for downloading
RUN apt-get update && apt-get install -y --no-install-recommends \
    curl \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Optional variant (e.g. "baseline" for non-AVX2 CPUs on x64)
ARG OPENCODE_VARIANT=""

# Detect architecture and download appropriate binary
ARG TARGETARCH
RUN set -ex; \
    case "${TARGETARCH}" in \
        amd64) \
            if [ "${OPENCODE_VARIANT}" = "baseline" ]; then \
                ARCH="x64-baseline"; \
            else \
                ARCH="x64"; \
            fi ;; \
        arm64) ARCH="arm64" ;; \
        *) echo "Unsupported architecture: ${TARGETARCH}" && exit 1 ;; \
    esac; \
    FILENAME="opencode-linux-${ARCH}.tar.gz"; \
    URL="https://github.com/anomalyco/opencode/releases/download/v${OPENCODE_VERSION}/${FILENAME}"; \
    echo "Downloading OpenCode v${OPENCODE_VERSION} from ${URL}..."; \
    curl --retry 5 --retry-delay 3 --retry-all-errors -fsSL "${URL}" -o /tmp/opencode.tar.gz; \
    tar -xzf /tmp/opencode.tar.gz -C /tmp; \
    mv /tmp/opencode /opencode; \
    chmod +x /opencode; \
    rm -f /tmp/opencode.tar.gz; \
    # Verify the binary
    /opencode --version | tee /opencode-version

# RTK version to download — single source of truth: agents/Makefile (RTK_VERSION variable).
ARG RTK_VERSION=1.3.0
RUN set -ex; \
    case "${TARGETARCH}" in \
        amd64) RTK_TARGET="x86_64-unknown-linux-musl" ;; \
        arm64) RTK_TARGET="aarch64-unknown-linux-musl" ;; \
        *) echo "Unsupported architecture: ${TARGETARCH}" && exit 1 ;; \
    esac; \
    FILENAME="rtk-${RTK_TARGET}.tar.gz"; \
    URL="https://github.com/rtk-ai/rtk/releases/download/v${RTK_VERSION}/${FILENAME}"; \
    echo "Downloading RTK v${RTK_VERSION} from ${URL}..."; \
    curl --retry 5 --retry-delay 3 --retry-all-errors -fsSL "${URL}" -o /tmp/rtk.tar.gz; \
    tar -xzf /tmp/rtk.tar.gz -C /tmp rtk; \
    mv /tmp/rtk /rtk; \
    chmod +x /rtk; \
    rm -f /tmp/rtk.tar.gz; \
    /rtk --version | tee /rtk-version

# Stage 2: minimal Alpine image that carries the binaries
FROM alpine:3.24.1

# Default environment variables
ENV TOOLS_DIR=/tools
ENV OPENCODE_BIN=opencode
ENV RTK_BIN=rtk

# Copy binaries and entrypoint script
COPY --from=downloader /opencode /opencode
COPY --from=downloader /opencode-version /opencode-version
COPY --from=downloader /rtk /rtk
COPY --from=downloader /rtk-version /rtk-version
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

ENTRYPOINT ["/entrypoint.sh"]
