#!/usr/bin/env bash
# What release-static and release-module need on a runner, run by release-tier.yml before each:
# prepare.sh's setup without the tests' tools, as neither runs a test, then the tools the checks run,
# built once, and the build cache warmed for api. A job that runs test, a part of it or release has
# prepare.sh instead.
set -euo pipefail

GO_FILES_NO_TEST_TOOLS=1 bash .github/ci/prepare.sh

# The tools the lint and API gates run, built here with no cgo and found through GO_FILES_TOOLS, so
# no step of the task builds them under its own timeout.
tools="$RUNNER_TEMP/go-files-tools"
mkdir -p "$tools"
exe=$(go env GOEXE | tr -d '\r')
CGO_ENABLED=0 go build -modfile=tools/golangci-lint.mod -o "$tools/golangci-lint$exe" github.com/golangci/golangci-lint/v2/cmd/golangci-lint
CGO_ENABLED=0 go build -modfile=tools/apigate.mod -o "$tools/apigate$exe" github.com/birdtable/go-testkit/cmd/apigate
CGO_ENABLED=0 go build -modfile=tools/apidiff.mod -o "$tools/apidiff$exe" golang.org/x/exp/cmd/apidiff
echo "GO_FILES_TOOLS=$tools" >> "$GITHUB_ENV"

# api builds the tree for each system it reads.
for goos in darwin linux windows; do
  CGO_ENABLED=0 GOOS=$goos go build ./...
done
