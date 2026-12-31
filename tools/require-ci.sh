#!/bin/sh
# Succeed only when the files of this commit on main passed CI in their pull request. The build workflow
# runs no tests, so anything else must stop a release: a push without a pull request, failed checks, or a
# merge onto a main that had moved, which gives files nobody tested.
set -eu

sha=${1:?usage: tools/require-ci.sh <full commit sha>}
poll=${CI_POLL_SECONDS:-15}
appear=${CI_APPEAR_SECONDS:-120} # GitHub can need a moment to link a push to its pull request
repo=repos/${GITHUB_REPOSITORY:-IsMikeTaken/mcat}
waited=0

while :; do
    head=$(gh api "$repo/commits/$sha/pulls" \
        --jq '[.[] | select(.merged_at != null and .base.ref == "main")][0].head.sha // ""')
    [ -z "$head" ] || break
    [ "$waited" -lt "$appear" ] || { echo "no merged pull request for $sha" >&2; exit 1; }
    waited=$((waited + poll))
    sleep "$poll"
done

tested=$(gh api "$repo/git/commits/$head" --jq .tree.sha)
merged=$(gh api "$repo/git/commits/$sha" --jq .tree.sha)
if [ "$tested" != "$merged" ]; then
    echo "main has other files than the pull request: bring its branch up to date before you merge" >&2
    exit 1
fi

while :; do
    run=$(gh api "$repo/actions/workflows/ci.yml/runs?event=pull_request&head_sha=$head&per_page=1" \
        --jq '.workflow_runs[] | "\(.status) \(.conclusion) \(.html_url)"')
    case "$run" in
        "completed success "*) echo "CI passed: ${run##* }"; exit 0 ;;
        completed*) echo "CI did not pass: $run" >&2; exit 1 ;;
        "") echo "no CI run for $head" >&2; exit 1 ;;
    esac
    sleep "$poll" # merged while CI was running: the job's timeout is the limit
done
