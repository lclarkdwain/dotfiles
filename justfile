# Dev tasks for overdrive. User operations go through the `overdrive` CLI, not here.

set shell := ["sh", "-eu", "-c"]

bin := ".build/overdrive"

# List the recipes
default:
    @just --list

# Build the CLI into .build/overdrive
build:
    v=$(git describe --tags --match 'v*' 2>/dev/null) || v=v0.0.0-dev; \
    cd cli && go build -trimpath \
        -ldflags "-X overdrive/internal/version.Version=${v#v} \
                  -X overdrive/internal/version.Commit=$(git rev-parse --short HEAD) \
                  -X overdrive/internal/version.Date=$(date -u +%Y-%m-%d)" \
        -o ../{{bin}} ./cmd/overdrive

# Run the Go tests
test:
    cd cli && go test ./...

# gofmt, go vet and staticcheck (when installed)
lint:
    cd cli && test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }
    cd cli && go vet ./...
    cd cli && if command -v staticcheck >/dev/null; then staticcheck ./...; else echo "staticcheck not installed, skipped"; fi

# Every linter and validator over the tree
check: build
    {{bin}} dev check

# Lint, test and check exactly as CI does; RANGE is a git range for the public-repo scan
ci RANGE="HEAD~1..HEAD": lint test build
    {{bin}} dev check --strict --range {{RANGE}}

# Use the repo's git hooks (pre-commit, commit-msg, pre-push)
setup:
    git config core.hooksPath .githooks
    @echo "hooks enabled from .githooks"

# Install on a fresh Arch VM and check the result (needs qemu-base; about 20 minutes)
vm-test:
    cd cli && OVERDRIVE_VM_CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/overdrive/vm" go test -tags vm -count=1 -timeout 45m -v ./internal/vmtest/

# Prove the shell unit's systemd behaviour on throwaway user units (under a minute)
session-test:
    cd cli && go test -tags session -count=1 -timeout 3m -v ./internal/sessiontest/

# Re-run the Python overdrive-theme on the repo's schemes into tests/golden, then compare the Go port
golden:
    sh tests/golden/generate.sh
    cd cli && go test -count=1 -run 'Golden|Theme' ./internal/theme/ ./internal/cli/
