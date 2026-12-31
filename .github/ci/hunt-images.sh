#!/usr/bin/env bash
# A throwaway hunt, on a branch that never merges: the tests that mount a disk image, one at a time,
# until the job's time is nearly up, beside the rest of the module as a tier runs it, and last the
# control, which alone runs diskutil on purpose. What it finds is in go-files-hunt.log, by hunt-print.sh.
set -uo pipefail
export CGO_ENABLED=1
log="$RUNNER_TEMP/go-files-hunt.log"
stop=$((JOB_START + 480 - 120))
say() { printf '%s [hunt] %s\n' "$(date -u +'%Y-%m-%d %H:%M:%S.000000')" "$*" >>"$log"; }

say "starts: $(sw_vers -productVersion) $(uname -m); storagekitd: $(ps -axo pid=,uid=,lstart=,comm= | grep '[s]toragekitd' || echo 'not running')"
sudo -n log stream --style syslog --level debug \
  --predicate 'process == "diskarbitrationd" OR process == "storagekitd" OR process BEGINSWITH "diskimages" OR process == "hdiutil"' \
  >"$RUNNER_TEMP/go-files-hunt-system.log" 2>&1 </dev/null &

tests=$(grep -v '^#' .github/ci/image-tests.txt | grep -v TestHuntControl)
skip='^TestHuntControl$'
while read -r _ test; do
  skip="$skip|^$(printf '%s' "$test" | sed 's,/,$/^,g')\$"
done <<<"$tests"
(
  while [ "$(date +%s)" -lt "$stop" ]; do
    go test -race -count=1 -timeout 7m "-skip=$skip" ./...
  done
) >"$RUNNER_TEMP/go-files-hunt-load.txt" 2>&1 </dev/null &

red=0 ran=0
while [ "$(date +%s)" -lt "$stop" ]; do
  while read -r package test; do
    [ "$(date +%s)" -lt "$stop" ] || break
    ran=$((ran + 1))
    say "test $ran: $package $test"
    run="^$(printf '%s' "$test" | sed 's,/,$/^,g')\$"
    if ! go test -json -race -count=1 -timeout 4m -run "$run" "./$package" >>"$CI_TEST_JSON" 2>>"$log" </dev/null; then
      red=1
      say "test $ran is red"
    fi
  done <<<"$tests"
done
say "the control starts, after $ran tests"
if ! go test -json -race -count=1 -timeout 100s -run '^TestHuntControl$' ./internal/imagetest >>"$CI_TEST_JSON" 2>>"$log" </dev/null; then
  red=1
  say "the control is red"
fi
say "ends"
exit "$red"
