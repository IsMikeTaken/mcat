#!/bin/sh
# Succeed only when CI passed for this commit's push to main. The release workflow runs no tests of its
# own, so anything else, including no run at all, must stop it.
set -eu

sha=${1:?usage: tools/require-ci.sh <full commit sha>}
poll=${CI_POLL_SECONDS:-15}
appear=${CI_APPEAR_SECONDS:-120} # a tag pushed together with main can be seen before the run exists
waited=0

while :; do
    run=$(gh run list --workflow ci.yml --branch main --event push --commit "$sha" --limit 1 \
        --json status,conclusion,url --jq '.[] | "\(.status) \(.conclusion) \(.url)"')
    case "$run" in
        "completed success "*) echo "CI passed: ${run##* }"; exit 0 ;;
        completed*) echo "CI did not pass: $run" >&2; exit 1 ;;
        "")
            [ "$waited" -lt "$appear" ] || { echo "no CI run on main for $sha" >&2; exit 1; }
            waited=$((waited + poll))
            ;;
    esac
    sleep "$poll" # queued or running: the job's timeout is the limit
done
