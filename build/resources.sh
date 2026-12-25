#!/usr/bin/env bash
# Regenerates the icon and the Windows resources that go build embeds. Run it
# after changing build/icon or build/winres and commit what it writes.
set -euo pipefail
cd "$(dirname "$0")/.."

go run ./build/icon
go run github.com/tc-hib/go-winres@v0.3.3 make \
	--in build/winres/winres.json --arch amd64 --out cmd/chainreaction/rsrc
