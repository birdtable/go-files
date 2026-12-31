#!/usr/bin/env bash
# Prints what the throwaway hunt found: its log, what failed, the system log of the disk daemons in
# each window the log names, and the end of the load beside it.
set -uo pipefail
log="${RUNNER_TEMP:-}/go-files-hunt.log"
system="${RUNNER_TEMP:-}/go-files-hunt-system.log"
[ -f "$log" ] || exit 0
echo "=== hunt: detaches $(grep -c '\] DETACH of' "$log"), failed tries $(grep -c ': FAILED: ' "$log")"
cat "$log"
echo "=== what the red tests said:"
jq -R -r 'fromjson? | select(type == "object" and .Action == "output") | .Output' "$RUNNER_TEMP/go-lib-test.json" |
  grep -E "cleanup, not the rule|--- FAIL|panic|root's lsof|storagekitd|Resource busy" | cut -c1-600 | head -200
echo "=== the system log: $(grep -c '' "$system") lines, and those in a window:"
awk 'NR == FNR { if ($4 == "WINDOW") { from[++n] = $5 " " $6; to[n] = $7 " " $8 } next }
  { at = substr($0, 1, 26)
    for (i = 1; i <= n; i++) if (at >= from[i] && at <= to[i]) {
      if (++said[i] <= 400 && ++all <= 5000) print substr($0, 1, 400)
      break
    } }
  END { for (i = 1; i <= n; i++) printf "window %d, %s to %s: %d lines\n", i, from[i], to[i], said[i] }' "$log" "$system"
echo "=== the load:"
tail -n 60 "$RUNNER_TEMP/go-files-hunt-load.txt" | cut -c1-300
exit 0
