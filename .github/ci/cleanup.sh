#!/usr/bin/env bash
# What go-files' test jobs print after their tests, run by go-lib.yml, go-nightly.yml,
# go-flake-hunt.yml and go-release-proof.yml as their cleanup step (if: always()), in each job that
# runs prepare.sh. Every disk image held past its cleanup's deadline by storagekitd alone, as root,
# on a hosted runner, is not red: imagetest appends its fixed line to $RUNNER_TEMP/go-files-held.log,
# the one file prepare.sh names in GO_FILES_HELD, and this prints each line to the job log, where
# grep -c 'imagetest: held by storagekitd: ' counts them. A passing test's own log reaches no job
# log, so this is the line's one way there. It exits 0 whatever it finds: a hold whose line cannot
# be written is red in its test, not here.
set -uo pipefail

bash .github/ci/hunt-print.sh

held="${RUNNER_TEMP:-}/go-files-held.log"
if [ -z "${RUNNER_TEMP:-}" ] || [ ! -f "$held" ]; then
  echo "go-files: no disk image was held by storagekitd alone in this job"
  exit 0
fi
echo "go-files: disk images held by storagekitd alone in this job: $(grep -c '' "$held")"
cat "$held"
exit 0
