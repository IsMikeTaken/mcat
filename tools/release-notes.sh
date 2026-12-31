#!/bin/sh
# Print the section of CHANGELOG.md for a version, without its heading. Fail when there is none, so a
# release never goes out without notes.
set -eu

version=${1:?usage: tools/release-notes.sh <version>}
changelog=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)/CHANGELOG.md

notes=$(awk -v head="## [$version]" '
    index($0, head) == 1 { on = 1; next }
    on && /^## / { exit }
    on
' "$changelog")
if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
    echo "CHANGELOG.md has no section for $version" >&2
    exit 1
fi
printf '%s\n' "$notes"
