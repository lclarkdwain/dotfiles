# Dev tasks for overdrive. User operations go through the `overdrive` CLI, not here.

set shell := ["sh", "-eu", "-c"]

bin := ".build/overdrive"

# List the recipes
default:
    @just --list

# Build the CLI into .build/overdrive
build:
    v=$(git describe --tags --match 'v*' 2>/dev/null) || v=v0.0.0-dev; \
    cd overdrive && go build -trimpath \
        -ldflags "-X overdrive/internal/core/version.Version=${v#v} \
                  -X overdrive/internal/core/version.Commit=$(git rev-parse --short HEAD) \
                  -X overdrive/internal/core/version.Date=$(date -u +%Y-%m-%d)" \
        -o ../{{bin}} ./cmd/overdrive

# Run the Go tests
test:
    cd overdrive && go test ./...

# gofmt, go vet and staticcheck (when installed)
lint:
    cd overdrive && test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }
    cd overdrive && go vet ./...
    cd overdrive && if command -v staticcheck >/dev/null; then staticcheck ./...; else echo "staticcheck not installed, skipped"; fi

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
    cd overdrive && OVERDRIVE_VM_CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/overdrive/vm" go test -tags vm -count=1 -timeout 45m -v ./internal/core/vmtest/

# Prove the shell unit's systemd behaviour on throwaway user units (under a minute)
session-test:
    cd overdrive && go test -tags session -count=1 -timeout 3m -v ./internal/desktop/sessiontest/

# Check the driver against the real Claude Code, after it updates: one small session in DIR, which it has to trust
agent-contract DIR:
    cd overdrive && OVERDRIVE_CONTRACT_DIR="{{DIR}}" OVERDRIVE_CONTRACT_RECORD="$PWD/internal/desktop/agent/claude/testdata/events.jsonl" go test -tags claudecode -count=1 -timeout 15m -v -run TestContract ./internal/desktop/agent/claude/

# Re-run the Python overdrive-theme on the repo's schemes into tests/golden, then compare the Go port
golden:
    sh tests/golden/generate.sh
    cd overdrive && go test -count=1 -run 'Golden|Theme' ./internal/core/theme/ ./internal/core/cli/
