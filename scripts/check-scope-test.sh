#!/usr/bin/env bash
#
# check-scope-test.sh - exercise `make test` and `make race` given the packages
# a change touches as CHANGED_GO_PACKAGES, against fabricated repositories, so
# which packages each check runs over is executed rather than asserted.
#
#   bash scripts/check-scope-test.sh
#
# Each case builds a scratch repository holding a copy of this repository's
# Makefile, scripts/check-scope.sh, scripts/race-skip.sh and scripts/race-run.sh,
# two Go packages with testdata, documents inside and outside them, and the tracker's export,
# all committed on main. It then makes one change on a branch and runs the
# target with a stub Go command that records the packages the suite was asked
# to run over, so what is checked is the target's decision and the line it
# prints, and no Go is compiled.
#
# Everything lives under one temporary root that is removed on exit. Nothing
# outside that root is written.
#
# Requires bash, git, and make.

set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
source_root=$(cd "$here/.." && pwd)

root=$(mktemp -d "${TMPDIR:-/tmp}/check-scope-test.XXXXXX")
trap 'rm -rf "$root"' EXIT

# The stub stands in for the Go command: `go env GOCACHE` names a writable
# cache for the Makefile's cachecheck, a `go test -v -run` -- the named tests
# `make test` runs after its suite -- prints the lines those steps look for,
# a `go test -run` without -v -- the tests that read the checkout -- writes its
# pattern and packages to one marker, and fails where the pattern names the test
# STUB_FAILS names, and any other `go test` writes the packages it was given to
# another.
stub="$root/go"
cat >"$stub" <<'STUB'
#!/bin/sh
case "$1" in
env) echo "$STUB_ROOT/cache" ;;
test)
	shift
	verbose=
	pattern=
	packages=
	while [ $# -gt 0 ]; do
		case "$1" in
		-timeout) shift ;;
		-run)
			shift
			pattern=$1
			;;
		-v) verbose=1 ;;
		-*) ;;
		*) packages="$packages $1" ;;
		esac
		shift
	done
	if [ -n "$verbose" ]; then
		echo "shipped documentation is within its margin"
		echo "--- PASS: TestThePageRendersEverySectionInEveryState (0.00s)"
		exit 0
	fi
	if [ -n "$pattern" ]; then
		echo "stub go test -run $pattern over${packages}"
		echo "$pattern${packages}" >"$STUB_ROOT/named"
		if [ -n "${STUB_FAILS:-}" ] && echo "$pattern" | grep -qF -- "$STUB_FAILS"; then
			echo "--- FAIL: $STUB_FAILS (0.00s)"
			exit 1
		fi
		exit 0
	fi
	echo "stub go test over${packages}"
	echo "${packages# }" >"$STUB_ROOT/ran"
	;;
esac
STUB
chmod +x "$stub"
export STUB_ROOT="$root"

# Make runs here as a make of its own, not one joining whoever started us.
export MAKEFLAGS= MFLAGS= MAKELEVEL=0
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
# As in scripts/race-skip-test.sh: the cases name their own scope, and
# YOYODYNE_FAILING_TESTS, which the harness sets when it runs a failed check
# once more for its failing tests, would turn every target here into that
# rerun instead.
unset RACE_BASE RACE_PACKAGES CHANGED_GO_PACKAGES YOYODYNE_FAILING_TESTS STUB_FAILS

failures=0
cases=0

# fabricate makes a fresh repository with main committed and a branch checked
# out, and prints its path.
fabricate() {
	local repo="$root/repo-$cases"
	mkdir -p "$repo/scripts" "$repo/pkg/testdata" "$repo/other" "$repo/docs" "$repo/.beads"
	cp "$source_root/Makefile" "$repo/Makefile"
	cp "$source_root/scripts/check-scope.sh" "$repo/scripts/check-scope.sh"
	cp "$source_root/scripts/race-skip.sh" "$repo/scripts/race-skip.sh"
	cp "$source_root/scripts/race-run.sh" "$repo/scripts/race-run.sh"
	printf 'module example.com/fabricated\n\ngo 1.22\n' >"$repo/go.mod"
	printf 'package pkg\n' >"$repo/pkg/pkg.go"
	printf 'fixture\n' >"$repo/pkg/testdata/input.txt"
	printf '# Notes\n' >"$repo/pkg/notes.md"
	printf 'package other\n' >"$repo/other/other.go"
	printf '# Guide\n' >"$repo/docs/guide.md"
	printf '{}\n' >"$repo/.beads/issues.jsonl"
	git -C "$repo" init -q -b main
	git -C "$repo" add -A
	git -C "$repo" commit -q -m base
	git -C "$repo" checkout -q -b work
	printf '%s\n' "$repo"
}

# The tests that read the checkout, in place of the Makefile's own list: a
# package run whole, one of the fabricated packages with a test named, and the
# other with two, so which are left out and how the names are joined is exact.
documents_list="./reader=. ./pkg='^(TestReadsTheNotes)\$\$' ./other='^(TestReadsTheGuide|TestReadsTheReadme)\$\$'"

# expect runs a target in a repository and checks the packages the suite ran
# over -- "none" where it did not run -- the tests that read the checkout it ran
# by name -- "none" where it ran none, and otherwise the pattern and the
# packages -- and that the line saying why was printed.
expect() {
	expect_named "$1" "$2" "$3" none "$4" "${@:5}"
}

expect_named() {
	local name=$1 target=$2 want=$3 want_named=$4 line=$5
	shift 5
	rm -f "$root/ran" "$root/named"
	local output ran=none named=none
	if ! output=$(cd "$repo" && make --no-print-directory "$target" GO="$stub" "DOCUMENT_TESTS=$documents_list" "$@" 2>&1); then
		echo "FAIL $name: make $target failed:"
		printf '%s\n' "$output" | sed 's/^/    /'
		failures=$((failures + 1))
		return
	fi
	[ -e "$root/ran" ] && ran=$(cat "$root/ran")
	[ -e "$root/named" ] && named=$(cat "$root/named")
	if [ "$ran" != "$want" ]; then
		echo "FAIL $name: make $target ran over \"$ran\", want \"$want\"; make printed:"
		printf '%s\n' "$output" | sed 's/^/    /'
		failures=$((failures + 1))
	elif [ "$named" != "$want_named" ]; then
		echo "FAIL $name: make $target ran the listed tests \"$named\", want \"$want_named\"; make printed:"
		printf '%s\n' "$output" | sed 's/^/    /'
		failures=$((failures + 1))
	elif ! grep -qF -- "$line" <<<"$output"; then
		echo "FAIL $name: make $target did not print \"$line\"; it printed:"
		printf '%s\n' "$output" | sed 's/^/    /'
		failures=$((failures + 1))
	else
		echo "ok   $name"
	fi
}

# expect_failure runs make test for a change to one package with the stand-in Go
# command failing one listed test, and checks that the change's own package
# passed, that the listed test is the one that failed, and that make test failed.
expect_failure() {
	local name=$1 failing=$2 package=$3
	rm -f "$root/ran" "$root/named"
	local output status=0
	output=$(cd "$repo" && STUB_FAILS=$failing make --no-print-directory test GO="$stub" "DOCUMENT_TESTS=$documents_list" "CHANGED_GO_PACKAGES=$package" 2>&1) || status=$?
	if [ "$status" -eq 0 ]; then
		echo "FAIL $name: make test passed; it printed:"
	elif ! grep -qF -- "stub go test over $package" <<<"$output" || ! grep -qF -- "--- FAIL: $failing" <<<"$output"; then
		echo "FAIL $name: make test failed, but not over $package with $failing failing; it printed:"
	else
		echo "ok   $name"
		return
	fi
	printf '%s\n' "$output" | sed 's/^/    /'
	failures=$((failures + 1))
}

next() {
	cases=$((cases + 1))
	repo=$(fabricate)
}

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
expect_named "a Go change to one package tests that package and the tests in other packages that read the checkout" test "./pkg ./reader" \
	"^(TestReadsTheGuide|TestReadsTheReadme)\$ ./other" \
	"test: runs over ./pkg, the packages it was given and any holding the 1 files this change touches since its merge base with main, and the tests that read this checkout, which a change to any file can fail" CHANGED_GO_PACKAGES=./pkg
expect "a change to one package races that package" race ./pkg \
	"race: runs over ./pkg, the packages it was given and any holding the 1 files this change touches" CHANGED_GO_PACKAGES=./pkg

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
expect_failure "a Go change to one package fails make test when a test in another package that reads the checkout fails" \
	TestReadsTheGuide ./pkg

next
printf '{"id":"x"}\n' >"$repo/.beads/issues.jsonl"
expect "a change to only the tracker export tests nothing" test none \
	"test: the change touches no Go package, and none of the 1 files it touches" CHANGED_GO_PACKAGES=

next
printf 'changed fixture\n' >"$repo/pkg/testdata/input.txt"
printf '# Notes, revised\n' >"$repo/pkg/notes.md"
printf '{"id":"x"}\n' >"$repo/.beads/issues.jsonl"
git -C "$repo" commit -q -am fixtures
expect_named "testdata, a package's Markdown and the tracker export stay in the package" test "./pkg ./reader" \
	"^(TestReadsTheGuide|TestReadsTheReadme)\$ ./other" \
	"test: runs over ./pkg, the packages it was given and any holding the 3 files" CHANGED_GO_PACKAGES=./pkg

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
printf 'package other\n\nvar Y = 1\n' >"$repo/other/other.go"
expect_named "a change to two packages tests both" test "./other ./pkg ./reader" none \
	"test: runs over ./other ./pkg" CHANGED_GO_PACKAGES="./other ./pkg"

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
printf '# Guide, revised\n' >"$repo/docs/guide.md"
expect_named "a document outside every package tests the package and the tests that read the checkout" test "./pkg ./reader" \
	"^(TestReadsTheGuide|TestReadsTheReadme)\$ ./other" \
	"test: runs over ./pkg, the packages it was given and any holding the 2 files this change touches since its merge base with main, and the tests that read this checkout, which a change to any file can fail" CHANGED_GO_PACKAGES=./pkg
expect "a document outside every package races only the package" race ./pkg \
	"race: runs over ./pkg, the packages it was given and any holding the 2 files" CHANGED_GO_PACKAGES=./pkg

next
printf '# Guide, revised\n' >"$repo/docs/guide.md"
printf '# Readme\n' >"$repo/README.md"
printf '{"id":"x"}\n' >"$repo/.beads/issues.jsonl"
expect "an empty scope over documents races nothing and says so" race none \
	"race: the change touches no Go package, and none of the 3 files it touches since its merge base with main is one this check reads, so there is no package to run it over" CHANGED_GO_PACKAGES=
expect_named "an empty scope over documents runs only the tests that read the checkout" test ./reader \
	"^(TestReadsTheNotes|TestReadsTheGuide|TestReadsTheReadme)\$ ./pkg ./other" \
	"test: the change touches no Go package, and all 3 files it touches since its merge base with main are documents outside every package or tracker exports, so only the tests that read this checkout run" CHANGED_GO_PACKAGES=

next
printf '# Guide, revised\n' >"$repo/docs/guide.md"
expect_named "the listed tests of a package the change runs whole are not run again by name" test "./other ./reader" \
	"^(TestReadsTheNotes)\$ ./pkg" \
	"test: runs over ./other, the packages it was given and any holding the 1 files" CHANGED_GO_PACKAGES=./other

next
printf '# Guide, revised\n' >"$repo/docs/guide.md"
printf 'package other\n\nvar Y = 1\n' >"$repo/other/other.go"
printf '\n' >>"$repo/scripts/check-scope.sh"
expect_named "a document beside a script outside every package tests the package and the tests that read the checkout" test "./other ./reader" \
	"^(TestReadsTheNotes)\$ ./pkg" \
	"test: runs over ./other, the packages it was given and any holding the 3 files this change touches since its merge base with main; it also touches scripts/check-scope.sh outside every Go package, which the whole module's check of the merge candidate judges, and the tests that read this checkout, which a change to any file can fail" CHANGED_GO_PACKAGES=./other

next
printf '\n' >>"$repo/Makefile"
expect "an empty scope over the Makefile races the whole module" race ./... \
	"race: the change touches Makefile, outside every Go package, which the checks read, and the change names no Go package to run them over, so the whole module runs" CHANGED_GO_PACKAGES=
expect "an empty scope over the Makefile tests the whole module" test ./... \
	"test: the change touches Makefile, outside every Go package, which the checks read, and the change names no Go package to run them over, so the whole module runs" CHANGED_GO_PACKAGES=
expect_named "a scope beside a Makefile change tests only that package and the tests that read the checkout" test "./pkg ./reader" \
	"^(TestReadsTheGuide|TestReadsTheReadme)\$ ./other" \
	"test: runs over ./pkg, the packages it was given and any holding the 1 files this change touches since its merge base with main; it also touches Makefile outside every Go package" CHANGED_GO_PACKAGES=./pkg
expect "a scope beside a Makefile change races only that package" race ./pkg \
	"race: runs over ./pkg, the packages it was given and any holding the 1 files this change touches since its merge base with main; it also touches Makefile outside every Go package" CHANGED_GO_PACKAGES=./pkg

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
printf 'package other\n\nvar Y = 1\n' >"$repo/other/other.go"
printf '\n' >>"$repo/Makefile"
printf '\n' >>"$repo/scripts/race-skip.sh"
mkdir -p "$repo/.yoyodyne"
printf 'checks: []\n' >"$repo/.yoyodyne/config.yaml"
git -C "$repo" add -A
git -C "$repo" commit -q -m mixed
expect_named "two packages beside the Makefile, a script and the configuration test those packages and the ones listed whole" test "./other ./pkg ./reader" \
	"none" \
	"test: runs over ./other ./pkg, the packages it was given and any holding the 5 files" CHANGED_GO_PACKAGES="./other ./pkg"
expect "two packages beside the Makefile, a script and the configuration race only those packages" race "./other ./pkg" \
	"race: runs over ./other ./pkg, the packages it was given and any holding the 5 files" CHANGED_GO_PACKAGES="./other ./pkg"

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
expect "a scope that leaves out a changed package adds that package" race "./other ./pkg" \
	"race: runs over ./other ./pkg, the packages it was given and any holding the 1 files this change touches since its merge base with main, with ./pkg, which the packages it was given (./other) do not name" CHANGED_GO_PACKAGES=./other

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
git -C "$repo" branch -q -m main elsewhere
expect "no target branch to compare with runs the whole module" test ./... \
	"test: no merge base with origin/main main to read the change from, so the whole module runs" CHANGED_GO_PACKAGES=./pkg

next
printf '# Guide, revised\n' >"$repo/docs/guide.md"
expect "the whole module over documents alone is skipped by the race check" race none \
	"race: skipped, because all 1 files this change touches" CHANGED_GO_PACKAGES=./...
expect "the whole module tests the whole module" test ./... \
	"test: the harness asked for the whole module" CHANGED_GO_PACKAGES=./...

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
expect "the whole module over a Go change races the whole module" race ./... \
	"race: the harness asked for the whole module" CHANGED_GO_PACKAGES=./...

next
printf 'package pkg\n\nvar X = 1\n' >"$repo/pkg/pkg.go"
expect "nothing named tests the whole module" test ./... \
	"stub go test over ./..."
expect "naming the race packages runs exactly those" race ./other \
	"stub go test over ./other" RACE_PACKAGES=./other CHANGED_GO_PACKAGES=./pkg

if [ "$failures" -ne 0 ]; then
	echo "$failures of $cases cases failed"
	exit 1
fi
echo "all $cases cases passed"
