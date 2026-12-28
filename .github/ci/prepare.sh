#!/usr/bin/env bash
# What go-files' tests need on a runner, run by go-lib.yml before each of its test jobs, and by
# test.yml's hunt job. What it writes to GITHUB_ENV holds for the steps after it.
set -euo pipefail

# Every module is read as the pull request's own go.mod and go.sum may need it, and fetched through
# the public Go module proxy alone, as a program that imports go-files fetches them.
echo "GOFLAGS=-mod=mod" >> "$GITHUB_ENV"
echo "GOPROXY=https://proxy.golang.org" >> "$GITHUB_ENV"
# The daily's Intel Mac leg runs without the tests that mount a disk image: that runner does not
# always let an image's disk go. The leg is known by its workflow and its job, birdtable/ci's
# os-report, which holds the Intel Mac legs alone, and never by its processor: anyone's Intel Mac
# runs them. go test takes -skip from GOFLAGS, and no other go command reads it; this line of
# GITHUB_ENV replaces the one above. The log names each test left out, as a green job says nothing of
# a test that did not run.
if [ "${GITHUB_WORKFLOW:-}/${GITHUB_JOB:-}" = daily/os-report ]; then
  skip=
  while read -r package test; do
    case "$package" in ''|'#'*) continue;; esac
    echo "left out of this leg, as it mounts a disk image: $package $test"
    # Each name whole: ^test$, and a subtest as ^test$/^subtest$.
    skip="$skip${skip:+|}^$(printf '%s' "$test" | sed 's,/,$/^,g')\$"
  done < .github/ci/image-tests.txt
  echo "GOFLAGS=-mod=mod -skip=$skip" >> "$GITHUB_ENV"
fi
# go-lib's checkout of the tree is one commit: the tests read the history and its tags.
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
  git fetch --quiet --unshallow --tags origin
fi

case "$RUNNER_OS" in
  Linux)
    # Ubuntu refuses unprivileged user namespaces by AppArmor: confine's ResolveVia row walks one.
    sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
    # An automount point for that row.
    sudo systemd-mount --automount=yes --type=tmpfs tmpfs /run/go-files-automount
    echo "GO_FILES_AUTOMOUNT=/run/go-files-automount" >> "$GITHUB_ENV"
    # Two accounts for confine's MkdirGroup row: one in a group of the runner's account, one not.
    primary=$(id -gn)
    group=
    for g in $(id -Gn); do
      case "$g" in "$primary"|root|sudo|wheel|admin|docker|lxd) continue;; esac
      if [ "$g" = users ]; then
        group=users
        break
      fi
      [ -n "$group" ] || group=$g
    done
    if [ -z "$group" ]; then
      echo "the runner's account is in no group beside $primary to give the row's folder to: $(id -Gn)" >&2
      exit 1
    fi
    sudo useradd -M -N -g nogroup -G "$group" go-files-in
    sudo useradd -M -N -g nogroup go-files-out
    sudo install -d -m 0755 -o "$(id -un)" /run/go-files-group
    echo "GO_FILES_GROUP_ROW=/run/go-files-group $group go-files-in go-files-out" >> "$GITHUB_ENV"
    # A file system that clones, for clone's reflink row: an XFS image with reflink on, or btrfs on a
    # runner that carries no mkfs.xfs, loop-mounted and given to the runner's account. Neither is red.
    img="$RUNNER_TEMP/go-files-reflink.img"
    truncate -s 512M "$img"
    if command -v mkfs.xfs >/dev/null; then
      mkfs.xfs -q -m reflink=1 "$img"
    elif command -v mkfs.btrfs >/dev/null; then
      mkfs.btrfs -q "$img"
    else
      echo "the runner carries neither mkfs.xfs nor mkfs.btrfs for clone's reflink row" >&2
      exit 1
    fi
    sudo install -d -m 0755 /run/go-files-reflink
    sudo mount -o loop "$img" /run/go-files-reflink
    sudo chown "$(id -un):$(id -gn)" /run/go-files-reflink
    echo "GO_FILES_REFLINK=/run/go-files-reflink" >> "$GITHUB_ENV"
    echo "clone's reflink row has $(findmnt -no FSTYPE /run/go-files-reflink) on /run/go-files-reflink"
    ;;
  macOS)
    # The membership row wants the account in 17 groups or more.
    me=$(id -un)
    held() { id -G "$me" | wc -w | tr -d ' '; }
    i=0
    while [ "$i" -eq 0 ] || [ "$(held)" -lt 17 ]; do
      if [ "$i" -ge 20 ]; then
        echo "$me is in $(held) groups after $i made, and the row wants 17" >&2
        exit 1
      fi
      i=$((i + 1))
      sudo dseditgroup -o create -r "go-files group row $i" "go-files-row-$i"
      sudo dseditgroup -o edit -a "$me" -t user "go-files-row-$i"
    done
    echo "$me is in $(held) groups, $i of them made here"
    # A temp folder whose path is 90 bytes or more, past darwin's sun_path, in a group not the
    # account's: a Mac's TMPDIR may be both.
    TMPDIR=$(mktemp -d /private/tmp/go-test-runs-in-a-temp-folder-whose-path-is-past-ninety-bytes-and-whose-group-is-wheel.XXXXXX)
    if [ "${#TMPDIR}" -lt 90 ] || [ "$(stat -f %g "$TMPDIR")" = "$(id -g)" ]; then
      echo "the temp folder $TMPDIR is ${#TMPDIR} bytes in the group $(stat -f %g "$TMPDIR"), and wants 90 or more in a group not $(id -g)" >&2
      exit 1
    fi
    echo "TMPDIR=$TMPDIR" >> "$GITHUB_ENV"
    echo "go test's TMPDIR is $TMPDIR, ${#TMPDIR} bytes in the group $(stat -f %g "$TMPDIR")"
    # imagetest appends the fixed line of each disk image held past its cleanup's deadline by
    # storagekitd alone to this one file, and cleanup.sh prints it to the job log: a passing test's
    # own log reaches none. Where the file cannot be written, the hold is red in its test.
    echo "GO_FILES_HELD=$RUNNER_TEMP/go-files-held.log" >> "$GITHUB_ENV"
    ;;
esac

# The tools the root package's tests run, built before any test starts: on a runner whose cache holds
# none, the first test to want one waited for the build beside every other test's load, 29 minutes
# on an Intel Mac. Each call is one of pushToolBuilds in taskfile_test.go, in its order, then one of
# gateToolBuilds in prepare_other_test.go, and TestThePrepareScriptBuildsWhatTheTestsWarm holds the
# two alike.
#
# The jobs named here build none, each by its id in birdtable/ci's workflows, as none of them runs a
# test that wants a tool:
# - changes lists the packages, and every other job waits for it;
# - static runs gofmt, go vet and golangci-lint;
# - deps, deps-leg and deps-leg-macos check the modules, with govulncheck;
# - build-matrix runs go vet and go build for one system, a job for each;
# - fuzz runs the fuzz targets, all in packages that run no tool.
# Any other job builds them. A name that is wrong here costs seconds and never the tools: a job left
# out builds what it does not need, and a test in a job named by mistake builds the tool it wants.
#
# GO_FILES_NO_TEST_TOOLS, set to anything, says the same of a job by hand: no test runs after this
# script, so it builds no tool. release-prepare.sh sets it, for its jobs share the id extra-check
# with the release tier's test jobs, which need the tools and never set it.
if [ -n "${GO_FILES_NO_TEST_TOOLS:-}" ]; then
  echo "GO_FILES_NO_TEST_TOOLS is set, so this job runs no test that wants a tool: none is built"
  exit 0
fi
case "${GITHUB_JOB:-}" in
  changes|static|deps|deps-leg|deps-leg-macos|build-matrix|fuzz)
    echo "the job $GITHUB_JOB runs no test that wants a tool: none is built"
    exit 0
    ;;
esac
# GITHUB_ENV reaches the steps after this one alone, and these calls read modules as the tests do.
export GOFLAGS=-mod=mod GOPROXY=https://proxy.golang.org
build_tool() {
  local start=$SECONDS
  if ! go tool -modfile="tools/$1.mod" -n "$1"; then
    echo "prepare.sh: the tool $1 did not build, from tools/$1.mod with CGO_ENABLED=${CGO_ENABLED:-as the job has it}" >&2
    exit 1
  fi
  echo "built $1, CGO_ENABLED=${CGO_ENABLED:-as the job has it}, in $((SECONDS - start)) s"
}
CGO_ENABLED=0 build_tool hatch
CGO_ENABLED=0 build_tool gitleaks
CGO_ENABLED=0 build_tool task
build_tool task
# The API gate's test builds apigate and apidiff for itself, by go build -o, whatever GO_FILES_TOOLS
# holds, so it is given neither here: built into a folder that is removed again, they leave their
# modules and packages in the caches. A module proxy that fails is then red here, before any test,
# and not in the test (go-files' run 51443223151). It is not asked again: a rerun of the job does that.
fetched="$RUNNER_TEMP/go-files-fetched"
mkdir -p "$fetched"
build_gate_tool() {
  local start=$SECONDS
  if ! CGO_ENABLED=0 go build -modfile="tools/$1.mod" -o "$fetched/" "$2"; then
    echo "prepare.sh: the tool $1 did not build, from tools/$1.mod with CGO_ENABLED=0" >&2
    exit 1
  fi
  echo "built $1, CGO_ENABLED=0, in $((SECONDS - start)) s"
}
build_gate_tool apigate github.com/birdtable/go-testkit/cmd/apigate
build_gate_tool apidiff golang.org/x/exp/cmd/apidiff
rm -rf "$fetched"
