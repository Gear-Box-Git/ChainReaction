#!/usr/bin/env bash
# Cross-compiles the Windows release into dist/ChainReaction.exe.
set -euo pipefail
cd "$(dirname "$0")/.."

GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
	-ldflags "-s -w -H windowsgui" -o dist/ChainReaction.exe ./cmd/chainreaction
echo "Built dist/ChainReaction.exe"
