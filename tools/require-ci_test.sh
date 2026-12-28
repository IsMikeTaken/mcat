#!/bin/sh
# Checks tools/require-ci.sh against a fake gh. Each case lists what gh answers, one line per call.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cat > "$tmp/gh" <<'FAKE'
#!/bin/sh
line=$(sed -n 1p "$ANSWERS")
[ "$(wc -l < "$ANSWERS")" -le 1 ] || sed -i 1d "$ANSWERS"
[ "$line" != error ] || exit 1
[ -z "$line" ] || printf '%s\n' "$line"
FAKE
chmod +x "$tmp/gh"

failed=0
check() { # name, wanted exit status, gh answers...
    name=$1 want=$2
    shift 2
    printf '%s\n' "$@" > "$tmp/answers"
    got=0
    ANSWERS="$tmp/answers" PATH="$tmp:$PATH" CI_POLL_SECONDS=1 CI_APPEAR_SECONDS=2 \
        timeout 10 "$here/require-ci.sh" abc123 >/dev/null 2>&1 || got=1
    if [ "$got" -ne "$want" ]; then
        echo "FAIL $name: exit $got, want $want" >&2
        failed=1
    fi
}

check passed                0 "completed success url"
check failed                1 "completed failure url"
check cancelled             1 "completed cancelled url"
check skipped               1 "completed skipped url"
check running-then-passed   0 "in_progress  url" "completed success url"
check queued-then-failed    1 "queued  url" "completed failure url"
check appears-late          0 "" "completed success url"
check never-appears         1 ""
check gh-error              1 error

[ "$failed" -eq 0 ] && echo "require-ci: all cases passed"
exit "$failed"
