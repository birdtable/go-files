# Task ci-checks's shell, kept out of Taskfile.yml, whose lint refuses it: test.yml's checks job as
# birdtable/ci tools/callers moved it. Every check runs, and any red one fails the task.
set -uo pipefail
export GOFLAGS=-mod=mod
export GOPROXY=https://proxy.golang.org
failed=
summary=${GITHUB_STEP_SUMMARY:-/dev/null}

# go mod tidy: GOFLAGS=-mod=mod lets go vet and go test pass on a go.mod or go.sum that is not
# tidy, so this fails on any change go mod tidy would make. It checks the root go.mod and each
# tools/*.mod the task tooling runs through, prints every file's change before it fails, and fails
# when no tools file is found.
tidy() {
  status=0
  go mod tidy -diff || status=1
  found=0
  for modfile in tools/*.mod; do
    [ -f "$modfile" ] || continue
    found=$((found + 1))
    # hatch.mod and gragas.mod each name a module of their own: tidied alone, as the go.mod of an
    # empty folder, so a package the tree adds is not looked for in the published go-files it
    # requires.
    if [ "$modfile" = tools/hatch.mod ] || [ "$modfile" = tools/gragas.mod ]; then
      work=$(mktemp -d)
      if ! { cp "$modfile" "$work/go.mod" && cp "${modfile%.mod}.sum" "$work/go.sum" \
        && go -C "$work" mod tidy -diff; }; then
        echo "not tidy, tidied alone: $modfile" >&2
        status=1
      fi
      continue
    fi
    go mod tidy -diff -modfile="$modfile" || { echo "not tidy: $modfile" >&2; status=1; }
  done
  if [ "$found" -eq 0 ]; then
    echo "no tools/*.mod found" >&2
    status=1
  fi
  return "$status"
}

# result names a check and runs what follows it, and writes its pass or fail line.
result() {
  name=$1
  shift
  if "$@"; then
    echo "$name: pass" | tee -a "$summary"
  else
    echo "$name: fail" | tee -a "$summary"
    failed="$failed $name"
  fi
}

# member runs one task member of the repository's own tooling with --force, so whatever .task/
# holds, the check runs.
member() {
  go tool -modfile=tools/task.mod task --force "$@"
}

# vuln is govulncheck over the module, against the Go vulnerability database as it is today, for
# darwin, windows and linux: the command built for this runner, then run with each GOOS, since
# govulncheck reads the code built for that system alone.
vuln() {
  status=0
  if bin=$(go tool -modfile=tools/govulncheck.mod -n govulncheck); then
    for os in darwin windows linux; do
      echo "govulncheck, GOOS=$os"
      GOOS=$os "$bin" ./... || status=1
    done
  else
    status=1
  fi
  return "$status"
}

result "go mod tidy" tidy

# golangci-lint and apigate are built once, here, from their tools/*.mod, into a folder outside
# the tree that GO_FILES_TOOLS names to every step after this one, and lint and api take them from
# it and build none. apigate builds apidiff itself, from tools/apidiff.mod; built here too, its
# packages are in the cache then.
tools="$RUNNER_TEMP/go-files-tools"
mkdir -p "$tools"
exe=$(go env GOEXE | tr -d '\r')
export CGO_ENABLED=0
go build -modfile=tools/golangci-lint.mod -o "$tools/golangci-lint$exe" github.com/golangci/golangci-lint/v2/cmd/golangci-lint || exit 1
go build -modfile=tools/apigate.mod -o "$tools/apigate$exe" github.com/birdtable/go-testkit/cmd/apigate || exit 1
go build -modfile=tools/apidiff.mod -o "$tools/apidiff$exe" golang.org/x/exp/cmd/apidiff || exit 1
unset CGO_ENABLED
export GO_FILES_TOOLS="$tools"

result lint member lint
result ordered-lint member ordered-lint
result api member api
result gragas member gragas
result vuln vuln
result vet member vet
result fmt member fmt
result unread member unread
result build member build
result size member size
result secrets member secrets-tree secrets
result changes member changes
result taskfile member taskfile

if [ -n "$failed" ]; then
  echo "failed:$failed" | tee -a "$summary"
  exit 1
fi
