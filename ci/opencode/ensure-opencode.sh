#!/bin/bash
# Copyright Contributors to the KubeOpenCode project

# OpenCode binary setup script for KubeOpenCode harness integration tests.
#
# Downloads and caches the pinned OpenCode binary (matching OPENCODE_VERSION
# in agents/Makefile unless overridden). Outputs ONLY the resolved absolute path
# to stdout; all progress/diagnostic messages go to stderr, so Makefiles can
# capture the path via $(shell ...).
#
# Usage:
#   Makefile integration:
#     opencode-integration-test:
#       OPENCODE_BIN="$$(LOCALBIN=$(LOCALBIN) ./ci/opencode/ensure-opencode.sh)" go test ...
#
# Environment variables:
#   OPENCODE_VERSION  - Override version detected from agents/Makefile (e.g. "2.3.2")
#   OPENCODE_VARIANT  - Optional variant ("baseline" for non-AVX2 x86_64 Linux CPUs)
#   LOCALBIN          - Binary install directory (default: ./bin)

set -eo pipefail

log() {
    echo "$@" >&2
}

detect_opencode_version() {
    if [[ -n "${OPENCODE_VERSION:-}" ]]; then
        log "Using user-specified OpenCode version: ${OPENCODE_VERSION}"
        echo "${OPENCODE_VERSION}"
        return
    fi

    if [[ ! -f "agents/Makefile" ]]; then
        log "Error: agents/Makefile not found and OPENCODE_VERSION not set"
        exit 1
    fi

    local version
    version=$(grep -E '^OPENCODE_VERSION\s*\?=' agents/Makefile | head -1 | sed -E 's/^OPENCODE_VERSION\s*\?=\s*([^[:space:]]+).*/\1/' || true)
    if [[ -z "${version}" ]]; then
        log "Error: Could not detect OPENCODE_VERSION from agents/Makefile"
        log "Set OPENCODE_VERSION explicitly"
        exit 1
    fi

    log "Detected OpenCode version from agents/Makefile: ${version}"
    echo "${version}"
}

detect_asset_name() {
    local os arch variant
    os="$(uname -s)"
    arch="$(uname -m)"
    variant="${OPENCODE_VARIANT:-}"

    case "${os}" in
        Linux)
            case "${arch}" in
                x86_64|amd64)
                    if [[ -z "${variant}" ]] && [[ -r /proc/cpuinfo ]] && ! grep -q '\bavx2\b' /proc/cpuinfo; then
                        variant="baseline"
                        log "CPU lacks avx2 flag; selecting baseline Linux x64 binary"
                    fi
                    if [[ "${variant}" == "baseline" ]]; then
                        echo "opencode-linux-x64-baseline.tar.gz"
                    else
                        echo "opencode-linux-x64.tar.gz"
                    fi
                    ;;
                aarch64|arm64)
                    echo "opencode-linux-arm64.tar.gz"
                    ;;
                *)
                    log "Error: Unsupported Linux architecture: ${arch}"
                    exit 1
                    ;;
            esac
            ;;
        Darwin)
            case "${arch}" in
                arm64)
                    echo "opencode-darwin-arm64.zip"
                    ;;
                x86_64|amd64)
                    if [[ "${variant}" == "baseline" ]]; then
                        echo "opencode-darwin-x64-baseline.zip"
                    else
                        echo "opencode-darwin-x64.zip"
                    fi
                    ;;
                *)
                    log "Error: Unsupported macOS architecture: ${arch}"
                    exit 1
                    ;;
            esac
            ;;
        *)
            log "Error: Unsupported OS: ${os}"
            exit 1
            ;;
    esac
}

download_and_install() {
    local version="$1"
    local filename="$2"
    local bin_dir="$3"
    local dest="${bin_dir}/opencode"
    local version_marker="${bin_dir}/.opencode-version"
    local marker_value="${version}:${filename}"

    if [[ -x "${dest}" ]] && [[ -f "${version_marker}" ]] && [[ "$(cat "${version_marker}")" == "${marker_value}" ]]; then
        log "OpenCode ${version} (${filename}) already installed at ${dest}"
        echo "${dest}"
        return
    fi

    local tmpdir
    tmpdir="$(mktemp -d)"
    trap 'rm -rf "${tmpdir}"' EXIT

    local archive="${tmpdir}/${filename}"
    local url="https://github.com/anomalyco/opencode/releases/download/v${version}/${filename}"

    log "Downloading OpenCode v${version} (${filename})..."
    if ! curl --retry 5 --retry-delay 2 -fsSL "${url}" -o "${archive}"; then
        if command -v gh >/dev/null 2>&1; then
            log "curl download failed; retrying with gh release download..."
            gh release download "v${version}" -R anomalyco/opencode --pattern "${filename}" --dir "${tmpdir}" --clobber >&2
        else
            log "Error: failed to download ${url}"
            exit 1
        fi
    fi

    case "${filename}" in
        *.tar.gz)
            tar -xzf "${archive}" -C "${tmpdir}"
            ;;
        *.zip)
            unzip -qo "${archive}" -d "${tmpdir}"
            ;;
        *)
            log "Error: Unsupported archive format: ${filename}"
            exit 1
            ;;
    esac

    local extracted
    extracted="$(find "${tmpdir}" -maxdepth 3 -type f -name "opencode" | head -1 || true)"
    if [[ -z "${extracted}" ]]; then
        log "Error: could not find opencode binary inside ${filename}"
        exit 1
    fi

    mv -f "${extracted}" "${dest}"
    chmod +x "${dest}"
    echo "${marker_value}" > "${version_marker}"
    log "Installed OpenCode to ${dest}"
    echo "${dest}"
}

main() {
    log "=== OpenCode binary setup ==="

    local version filename bin_dir
    version="$(detect_opencode_version)"
    filename="$(detect_asset_name)"
    bin_dir="${LOCALBIN:-$(pwd)/bin}"

    mkdir -p "${bin_dir}"
    bin_dir="$(cd "${bin_dir}" && pwd)"

    download_and_install "${version}" "${filename}" "${bin_dir}"
}

main "$@"
