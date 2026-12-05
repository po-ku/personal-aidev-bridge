#!/bin/bash
set -euo pipefail

# ============================================================
# build.sh — Full Build & Unit Test Runner
#
# Builds the entire project and runs unit tests.
# Integration tests (under tests/) are excluded;
# use integration_test.sh for those.
#
# Usage:
#   ./scripts/process/build.sh [OPTIONS]
#
# Options:
#   --backend-only   Run only the Go backend build & tests
#   --help           Show this help message
#
# Exit Codes:
#   0 = All builds and tests passed
#   1 = Build or test failure
# ============================================================

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

# --- Colors ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color
BOLD='\033[1m'

# --- Helpers ---
info()    { echo -e "${BLUE}[INFO]${NC} $*"; }
success() { echo -e "${GREEN}[PASS]${NC} $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC} $*"; }
fail()    { echo -e "${RED}[FAIL]${NC} $*"; }
step()    { echo -e "${CYAN}${BOLD}===> $*${NC}"; }

show_help() {
    cat << 'EOF'
Usage: ./scripts/process/build.sh [OPTIONS]

Builds the entire project and runs unit tests.
Integration tests (under tests/) are excluded.

Steps:
  1. Root module (shared/libs/go/...): go test ./... and go build ./...
  2. Features (features/{name}/go.mod): go test, then one binary bin/{name}

Options:
  --skip-frontend  Skip frontend build & tests (ensures placeholder dist/.gitkeep)
  --help           Show this help message

Exit Codes:
  0 = All builds and tests passed
  1 = Build or test failure

Examples:
  # Full build
  ./scripts/process/build.sh

EOF
}

# --- Argument Parsing ---

SKIP_FRONTEND=false

while [[ $# -gt 0 ]]; do
    case "$1" in
        --skip-frontend)
            SKIP_FRONTEND=true
            shift
            ;;
        --help|-h)
            show_help
            exit 0
            ;;
        *)
            fail "Unknown option: $1"
            show_help
            exit 1
            ;;
    esac
done

# --- Track overall result ---
FAILED=false

# ============================================================
# Frontend Build & Unit Test
# ============================================================
build_frontend() {
    step "Frontend: features/web/web"
    local dir="$PROJECT_ROOT/features/web/web"
    mkdir -p "$dir/dist"
    if [[ "$SKIP_FRONTEND" == "true" ]]; then
        info "Skipping frontend (--skip-frontend). Placeholder dist/.gitkeep ensured."
        touch "$dir/dist/.gitkeep"
        return 0
    fi
    if [[ ! -f "$dir/package.json" ]]; then
        warn "No package.json found under $dir; skipping frontend."
        touch "$dir/dist/.gitkeep"
        return 0
    fi
    cd "$dir"
    if npm ci && npm run typecheck && npm test && npm run build; then
        touch dist/.gitkeep
        success "Frontend build and unit tests passed."
    else
        fail "Frontend build or unit tests failed."
        FAILED=true
        cd "$PROJECT_ROOT"
        return 1
    fi
    cd "$PROJECT_ROOT"
}

# ============================================================
# Go Build & Unit Test
# ============================================================
build_go() {
    # --- Root module (shared/libs/go/...) ---
    # tests/ is a separate module, so ./... here does not include it.
    step "Go: Root Module"
    cd "$PROJECT_ROOT"

    info "Running Go unit tests for the root module..."
    if go test -v -count=1 ./...; then
        success "Unit tests passed for the root module."
    else
        fail "Unit tests failed for the root module."
        FAILED=true
        return 1
    fi

    info "Building the root module..."
    if go build ./...; then
        success "Build succeeded for the root module."
    else
        fail "Build failed for the root module."
        FAILED=true
        return 1
    fi

    # --- Features (each feature is its own module with one binary) ---
    step "Go: Features"

    # Ensure bin/ directory exists
    mkdir -p "$PROJECT_ROOT/bin"

    # Enumerate features/{name}/ directories containing go.mod
    local found_any=false
    for feature_dir in features/*/; do
        # Skip if glob didn't match (no features/ directories)
        [[ -d "$feature_dir" ]] || continue

        # Only process directories that contain go.mod (Go projects)
        if [[ ! -f "$feature_dir/go.mod" ]]; then
            info "Skipping $feature_dir — no go.mod found."
            continue
        fi

        found_any=true
        local feature_name
        feature_name=$(basename "$feature_dir")

        step "Feature: $feature_name"
        cd "$PROJECT_ROOT/$feature_dir"

        # --- Unit Tests ---
        info "Running Go unit tests for $feature_name (excluding tests/ directory)..."

        UNIT_PKGS=$(go list ./... | grep -v '/tests/' | grep -v '/tests$' || true)

        if [[ -z "$UNIT_PKGS" ]]; then
            warn "No Go unit test packages found for $feature_name."
        elif echo "$UNIT_PKGS" | xargs go test -v -count=1; then
            success "Unit tests passed for $feature_name."
        else
            fail "Unit tests failed for $feature_name."
            FAILED=true
            return 1
        fi

        # --- Build ---
        info "Building $feature_name..."
        # Each feature has one main package at its root; -o needs a single package.
        if go build -o "$PROJECT_ROOT/bin/$feature_name" .; then
            success "Build succeeded for $feature_name → bin/$feature_name"
        else
            fail "Build failed for $feature_name."
            FAILED=true
            return 1
        fi

        cd "$PROJECT_ROOT"
    done

    if [[ "$found_any" == "false" ]]; then
        warn "No Go projects found under features/*/."
        warn "Expected structure: features/{name}/go.mod"
        return 0
    fi
}

# ============================================================
# Main
# ============================================================
main() {
    echo ""
    echo -e "${BOLD}╔══════════════════════════════════════════╗${NC}"
    echo -e "${BOLD}║     Build & Unit Test Pipeline           ║${NC}"
    echo -e "${BOLD}╚══════════════════════════════════════════╝${NC}"
    echo ""

    local start_time=$SECONDS

    build_frontend && build_go

    local elapsed=$(( SECONDS - start_time ))
    echo ""
    echo -e "${BOLD}─────────────────────────────────────────────${NC}"

    if [[ "$FAILED" == "true" ]]; then
        fail "Build pipeline FAILED (${elapsed}s)"
        echo -e "${RED}Fix the errors above before running integration tests.${NC}"
        exit 1
    else
        success "Build pipeline PASSED (${elapsed}s)"
        echo -e "${GREEN}Ready for integration tests: ./scripts/process/integration_test.sh${NC}"
        exit 0
    fi
}

main
