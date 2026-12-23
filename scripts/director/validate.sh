#!/usr/bin/env bash
#
# validate.sh - the director's validation. It sets up two throwaway factories,
# shop and mill, in a machine home of their own, and asserts every check under
# "What a reviewer can check" in docs/designs/director.md, printing each by
# number and name as it passes or fails.
#
#   scripts/director/validate.sh
#
# It lives beside its Go test, in that package's directory, and has no make
# target, so a change to it is checked as a change to that package alone.
#
# Each factory is a real project bound to a Git repository of its own, run by
# the yoyo binary this script builds from the checkout, and the director's own
# commands are that binary too. Each factory's launch agent names a stand-in
# for its binary, which passes every command on to it unless a check tells it
# to answer one differently: a running supervisor, a provider nobody is signed
# in to, a command that never answers, a release being cut. No provider is called and
# no request leaves the machine.
#
# Everything is made under one temporary root, which is removed on exit however
# the script ends. HOME is pointed inside it, so the machine home and the launch
# agents are the root's own, and YOYODYNE_STATE_HOME and XDG_STATE_HOME are
# unset, so the real ~/.yoyodyne and ~/Library/LaunchAgents are never read or
# written.
#
# It runs on macOS only, because the director finds a factory's binary in its
# launch agent only there. It exits non-zero when any check fails, or when the
# checks could not be built or run. Nothing it starts outlives it: every
# command a check starts ends by its own deadline.

set -uo pipefail

repository="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

if [ "$(uname -s)" != Darwin ]; then
  echo "scripts/director/validate.sh runs on macOS only: the director reads a factory's binary from its launch agent only there" >&2
  exit 2
fi
for tool in go git; do
  command -v "$tool" >/dev/null 2>&1 || { echo "scripts/director/validate.sh needs $tool" >&2; exit 2; }
done

scratch="$(mktemp -d "${TMPDIR:-/tmp}/yoyodyne-director.XXXXXX")"
scratch="$(cd "$scratch" && pwd)"
cleanup() {
  chmod -R u+rwx "$scratch" 2>/dev/null || true
  rm -rf "$scratch"
}
trap cleanup EXIT

# The Go caches are settled before HOME moves, because Go finds them from HOME.
GOCACHE="${GOCACHE:-$(go env GOCACHE)}"
GOMODCACHE="${GOMODCACHE:-$(go env GOMODCACHE)}"
GOFLAGS="${GOFLAGS:+$GOFLAGS }-trimpath"
export GOCACHE GOMODCACHE GOFLAGS

mkdir -p "$scratch/home" "$scratch/tmp" "$scratch/bin"
printf 'The director validation: two factories in one throwaway machine home\n'
printf 'scratch root: %s (removed on exit)\n' "$scratch"

log="$scratch/go-test.log"
if ! (cd "$repository" && go build -o "$scratch/bin/yoyo" ./cmd/yoyo) >"$log" 2>&1; then
  printf 'yoyo could not be built; go build said:\n' >&2
  tail -40 "$log" >&2
  exit 2
fi

export HOME="$scratch/home" TMPDIR="$scratch/tmp"
unset YOYODYNE_STATE_HOME XDG_STATE_HOME
export GIT_CONFIG_NOSYSTEM=1
# Every tracker setting is cleared, so no factory's command reaches a live
# tracker.
for name in $(env | sed -n -E 's/^((BEADS|BD)_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$name"; done

(cd "$repository" && YOYODYNE_DIRECTOR_VALIDATION_ROOT="$scratch" YOYODYNE_DIRECTOR_VALIDATION_YOYO="$scratch/bin/yoyo" \
  go test -count=1 -v -timeout 15m -run '^TestDirector$' ./scripts/director) >"$log" 2>&1
code=$?

passed=0 failed=0
# The test's own result lines, one per check, in the order they were written.
# Go writes a subtest's name with its spaces as underscores; they are put back
# here so each check reads as its name.
while IFS= read -r line; do
  verdict="$(printf '%s' "$line" | sed -E 's/^ *--- (PASS|FAIL): .*/\1/')"
  name="$(printf '%s' "$line" | sed -E 's/^ *--- [A-Z]+: TestDirector\/(.*) \([0-9.]+s\)$/\1/' | tr '_' ' ')"
  case "$verdict" in
    (PASS) passed=$((passed + 1)); printf 'check %s: passed\n' "$name" ;;
    (FAIL)
      failed=$((failed + 1)); printf 'check %s: FAILED\n' "$name"
      key="$(printf '%s' "$line" | sed -E 's/^ *--- FAIL: (TestDirector\/[^ ]*).*/\1/')"
      # What the check said, kept with the check it belongs to.
      awk -v key="=== RUN   $key" '
        $0 == key { on = 1; next }
        on && /^=== RUN/ { exit }
        on && /^ *--- (PASS|FAIL|SKIP):/ { exit }
        on { print "      " $0 }' "$log" | grep -v -E '^ *$' | head -40
      ;;
  esac
done < <(grep -E '^ +--- (PASS|FAIL): TestDirector/' "$log")

printf '\n%d passed, %d failed\n' "$passed" "$failed"

# A test that panicked stops before it reports the checks after it, so it is
# shown whole rather than counted.
if [ "$((passed + failed))" -eq 0 ] || { [ "$code" -ne 0 ] && [ "$failed" -eq 0 ]; } || grep -q '^panic: ' "$log"; then
  printf 'the checks could not be built or run; go test said:\n' >&2
  tail -40 "$log" >&2
  exit 2
fi
[ "$failed" -eq 0 ]
