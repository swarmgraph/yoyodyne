#!/bin/sh
#
# goals-guard-hook.sh - the notes guard, as a Claude Code PreToolUse hook on
# Bash for an interactive session in this checkout.
#
#   "$CLAUDE_PROJECT_DIR"/scripts/goals-guard-hook.sh   (the hook's command)
#
# It hands the tool call on stdin to `yoyo goals guard` and passes the guard's
# answer back unchanged. Which yoyo it asks is the point of the script:
#
#   1. this checkout's own bin/yoyo, the one `make build` writes, because it is
#      the build that matches the rules this checkout's sessions work under;
#   2. otherwise the first yoyo on the PATH.
#
# A yoyo it finds that cannot run the guard - one built before `goals guard`
# existed, or one that fails - is passed over for the next. When none of them
# runs the guard the command is refused, because the guard is what stops a
# command that would destroy a work item's notes, and letting commands through
# unguarded would hide that it is missing. The refusal names each yoyo it
# tried by its path and version and says what to do, rather than passing on an
# old build's list of commands.
#
# The refusal is a "deny" decision on stdout with exit status 0, the shape the
# guard itself answers in, so Claude Code shows the reason to the session.
#
# Its tests are internal/cli/goals_guard_hook_repository_test.go.

payload=$(cat)

checkout=$(cd "$(dirname "$0")/.." 2>/dev/null && pwd -P)
own="$checkout/bin/yoyo"

errors=$(mktemp "${TMPDIR:-/tmp}/goals-guard-hook.XXXXXX" 2>/dev/null) || errors=
trap 'if [ -n "$errors" ]; then rm -f "$errors"; fi' EXIT

# plain prints its argument on one line with control characters removed and
# quotes and backslashes escaped, so it can sit inside a JSON string.
plain() {
	printf '%s' "$1" | tr '\000-\037' ' ' | sed 's/\\/\\\\/g; s/"/\\"/g'
}

# versionof prints what a yoyo says its version is, or "an unknown version".
versionof() {
	said=$("$1" version 2>/dev/null | head -n 1)
	if [ -n "$said" ]; then
		printf 'version %s' "$said"
	else
		printf 'an unknown version'
	fi
}

findings=
tried=

# try runs one yoyo's guard. It exits with the guard's answer when the guard
# ran, and otherwise records why that yoyo could not be used and returns.
try() {
	candidate=$1
	tried=yes

	if [ -n "$errors" ]; then
		answer=$(printf '%s' "$payload" | "$candidate" goals guard 2>"$errors")
	else
		answer=$(printf '%s' "$payload" | "$candidate" goals guard 2>/dev/null)
	fi
	status=$?
	if [ "$status" -eq 0 ]; then
		if [ -n "$errors" ]; then
			cat "$errors" >&2
		fi
		if [ -n "$answer" ]; then
			printf '%s\n' "$answer"
		fi
		exit 0
	fi

	version=$(versionof "$candidate")
	if "$candidate" goals --help 2>&1 | grep -q 'goals <[^>]*guard'; then
		said=
		if [ -n "$errors" ]; then
			said=$(head -n 1 "$errors")
		fi
		finding="The yoyo at $candidate ($version) has the notes guard, but it failed with exit status $status${said:+: $said}."
	else
		finding="The yoyo at $candidate is $version, which is too old to run the notes guard: it has no \`goals guard\` command."
	fi
	findings="$findings $finding"
}

if [ -x "$own" ]; then
	try "$own"
fi
on_path=$(command -v yoyo 2>/dev/null)
case "$on_path" in
/*) if [ "$on_path" != "$own" ]; then try "$on_path"; fi ;;
*) on_path= ;;
esac

if [ -z "$tried" ]; then
	findings=" No yoyo was found: there is none at $own, and none on the PATH."
fi

remedy="To fix it, run \`make build\` in $checkout from a terminal outside this session, so this checkout's own yoyo at $own is the one used."
if [ -n "$on_path" ] && [ "$on_path" != "$own" ]; then
	remedy="$remedy If a yoyo on the PATH is too old, you can instead remove or rename it, or install a newer one in its place."
fi
reason="This command was refused because the notes guard could not run.$findings Every shell command is refused until the guard runs, because it is what stops a command that would destroy a work item's notes. $remedy Then run the command again."

printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"%s"}}\n' "$(plain "$reason")"
exit 0
