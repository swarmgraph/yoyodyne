GO ?= go
BINARY ?= bin/yoyo
DIST ?= dist

# What a build reports as its version. A release passes the tag in; a build
# from a checkout describes itself from git, so a bug report about a local
# binary names a commit rather than only saying "dev".
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

# The platforms a release ships prebuilt binaries for. macOS is where Yoyodyne
# is actually used; linux/amd64 is built and run by CI and nothing else. See
# the README's install section, which says so rather than implying parity.
PLATFORMS ?= darwin/arm64 darwin/amd64 linux/amd64

# Every Go command a target runs, and every script a target calls, compiles with
# -trimpath. Without it a package's entry in the build cache is keyed on the
# absolute folder it was compiled in, so each worktree compiles this module's
# packages cold and stores them again in the cache every worktree shares
# (docs/designs/shared-build-cache-size.md). The flag is added to whatever
# GOFLAGS the environment or the command line already carries rather than
# replacing it, and is exported so the scripts the targets call inherit it.
override GOFLAGS := $(strip $(filter-out -trimpath,$(GOFLAGS)) -trimpath)
export GOFLAGS

# Every Go command a target runs uses the Go version go.mod names: its
# toolchain line where it has one, and otherwise its go line, which is what
# GitHub's checks install (`go-version-file: go.mod` in .github/workflows). A
# newer Go on this machine would otherwise build and test the change, and a
# change can pass here and fail there on a difference between the two. Go's
# own toolchain selection does the work: GOTOOLCHAIN set to an exact version
# runs that version, fetching it into the module cache the first time. A go
# line with no patch number, such as `go 1.24`, means that version's first
# release, go1.24.0. A GOTOOLCHAIN already set in the environment or on the
# command line is a person's choice and is kept; toolchaincheck then says
# which version that gave, beside the one go.mod names.
GO_MOD_VERSION := $(firstword $(shell sed -n -e 's/^toolchain \(go[0-9][0-9a-z.]*\).*/\1/p' go.mod 2>/dev/null) $(shell sed -n -e 's/^go \([0-9]*\.[0-9]*\)[[:space:]]*$$/go\1.0/p' -e 's/^go \([0-9]*\.[0-9]*\.[0-9][0-9a-z]*\).*/go\1/p' go.mod 2>/dev/null))
ifeq ($(strip $(GOTOOLCHAIN)),)
GOTOOLCHAIN := $(GO_MOD_VERSION)
GO_TOOLCHAIN_CHOSEN := go.mod
else
GO_TOOLCHAIN_CHOSEN := person
endif
export GOTOOLCHAIN

# How long one package's test binary may run. Go's own figure is ten minutes,
# and that is a bound on the machine rather than on the change: this repository
# is checked at the concurrency it develops at -- several runs' suites at once,
# one-minute load averages past fifty on sixteen cores. internal/orchestrator is
# the package that sets the figure, because it is the slowest by far and its
# tests wait on the parallel limit rather than fail when the machine is busy.
#
# With a second check stage running beside it, the package took 1,439 seconds
# (24 minutes) under `make race` and 870 seconds under `make test`; the
# harness's own `make test` has reached 1,170 seconds, and on a busier machine
# `make race` has needed about 26.5 minutes, and later about 40 to 46 minutes at
# load averages of 25 to 45, past this limit.
# docs/history/diagnoses/yoyodyne-ifd-429-69-orchestrator-test-limit.md has the first
# figures and the load they were taken at.
#
# So `make race` now splits that package into RACE_PARTS parts run side by side
# (scripts/race-run.sh), each its own `go test` under this limit. Measured on
# November 11, 2026: the package as one binary took 1,395 seconds at one-minute
# load averages of 10 to 50; split in three, the parts took 839, 940 and 963
# seconds, 969 in all, at load averages of 10 to 319 -- each part about 37% of
# 43 minutes. Moving the tests that touch no internals out of the package
# (yoyodyne-ifd.429.14) is still the lasting fix; the split keeps any one binary
# well inside the limit until then.
#
# The figure is set by the check's limit rather than by those measurements,
# because what the bound buys is a dump of every goroutine instead of a hang,
# and that is bought only while go test's timeout ends first. A check is given
# `execution.check_timeout`, which is not scaled for load
# (docs/guides/configuration/runs.md, "How long a check may take")
# and which this project's configuration raises from its 30-minute default to
# 45 minutes as a stopgap. `make race` spends about a minute compiling before
# the package starts, so 43 minutes leaves that minute and a margin under 45: a
# test that genuinely hangs is still reported by the binary naming what it
# waited on, rather than killed by the harness with nothing to read. The check
# stage's own limit is wider still.
#
# The figure is interim. It returns to 28m when the package split
# (yoyodyne-ifd.429.14) moves the tests that touch no internals out of
# internal/orchestrator, or when the check limit returns to 30 minutes,
# whichever comes first. It never goes past the check's limit: a package that
# outgrows it is a package to split.
TEST_TIMEOUT ?= 43m

.PHONY: build test race race-macos vet test-macos test-release fmt fmtcheck toolchaincheck cachecheck check doccheck getting-started adoption validate-machine-home codex-resume dashboard-browser dashboard-browser-ready dashboard-browser-one-process dashboard-browser-tools dist dist-verify clean-dist release release-notes
.NOTPARALLEL: check

# Says which Go version the Go targets run on, before any of them runs. Where
# the version go.mod names cannot be run -- Go cannot fetch it, because the
# machine is offline or the module cache cannot be written, as inside an agent
# sandbox -- the target fails with the line the harness reads as a check that
# could not run (internal/checks/couldnotrun.go): that is a fact about the
# machine rather than the change, and quietly falling back to this machine's
# own Go is the difference this exists to remove. A person who wants this
# machine's Go anyway sets GOTOOLCHAIN=local and is told what that differs
# from. Go's first fetch prints a line of its own ahead of the version, so the
# version is the last line Go printed.
toolchaincheck:
	@want='$(GO_MOD_VERSION)'; \
	if ! said=$$($(GO) env GOVERSION 2>&1); then \
		echo "$$want, the version go.mod names and GitHub's checks use, cannot be run on this machine, so nothing was built or tested on another version instead. Go said:" >&2; \
		printf '%s\n' "$$said" | sed 's/^/  /' >&2; \
		echo "Running Go once where it can reach the internet and write its module cache fetches it: GOTOOLCHAIN=$$want go version" >&2; \
		echo "To run these checks on this machine's own Go regardless, set GOTOOLCHAIN=local; the result may then differ from GitHub's." >&2; \
		echo "yoyo check could not run: $$want, the version go.mod names, could not be fetched or run on this machine: $$(printf '%s\n' "$$said" | tail -n 1)" >&2; \
		exit 1; \
	fi; \
	used=$$(printf '%s\n' "$$said" | tail -n 1); \
	if [ -z "$$want" ]; then \
		echo "Go checks run on $$used; go.mod names no Go version to hold them to."; \
	elif [ "$$used" = "$$want" ]; then \
		echo "Go checks run on $$used, the version go.mod names."; \
	elif [ '$(GO_TOOLCHAIN_CHOSEN)' = person ]; then \
		echo "Go checks run on $$used, because GOTOOLCHAIN is set to $(GOTOOLCHAIN); go.mod names $$want, which GitHub's checks use, so a result here may differ there." >&2; \
	else \
		echo "Go checks run on $$used, not $$want, the version go.mod names: the Go command $(GO) did not take the version GOTOOLCHAIN asked for, so a result here may differ from GitHub's." >&2; \
	fi

# Every Go command below writes what it compiles to the build cache before it
# compiles anything, so a cache the environment does not grant fails the whole
# gate at setup -- "operation not permitted" on a path in the message and no
# mention of a cache anywhere, which reads as a broken toolchain rather than as
# a directory nobody granted. That is exactly what an agent sandbox looks like
# from in here: it grants writes to the worktree and TMPDIR, and the cache
# defaults under the user's home. The harness sets GOCACHE and explicitly
# admits the assigned cache and scratch directories for Codex developers. This
# warning is also needed in an environment the harness did not make -- an
# interactive agent session, or any other sandbox -- and it names the redirect
# rather than leaving it to be rediscovered.
#
# It runs after toolchaincheck, because asking Go where its cache is runs the
# version GOTOOLCHAIN names, and a version that cannot be fetched would
# otherwise surface here as a cache nobody can write.
cachecheck: toolchaincheck
	@cache="$$($(GO) env GOCACHE)"; \
	if ! mkdir -p "$$cache" 2>/dev/null || ! touch "$$cache/.yoyodyne-writable" 2>/dev/null; then \
		echo "The Go build cache at $$cache cannot be written, so every Go command here fails at setup." >&2; \
		echo "Point it somewhere this environment grants, such as its temporary directory:" >&2; \
		echo "  export GOCACHE=\"$${TMPDIR:-/tmp}/go-build\"" >&2; \
		echo "docs/guides/developing-yoyo/running-the-checks.md says what else this affects." >&2; \
		exit 1; \
	fi; \
	rm -f "$$cache/.yoyodyne-writable"

# -trimpath leaves Go's own folder out of the binary, and the readiness check
# (internal/readiness) reads Go's standard library from it. So the link, and only
# the link, names the folder again: compiled packages stay shared, and a local
# build goes on checking the names an item cites from it. A release names no machine's.
# The folder is asked of the Go version the build uses: the make macOS ships
# does not pass exported variables to $(shell), so GOTOOLCHAIN is given to it
# by hand.
build: cachecheck
	mkdir -p $(dir $(BINARY))
	$(GO) build -ldflags '$(LDFLAGS) -X "runtime.defaultGOROOT=$(shell GOTOOLCHAIN='$(GOTOOLCHAIN)' $(GO) env GOROOT)"' -o $(BINARY) ./cmd/yoyo

# The repository tests that escalate a defect in a governed document rather
# than failing on it, the packages holding them, and the start of the line each
# escalation is written on. The test step below prints what they escalated.
GOVERNED_DOCUMENT_GATES = ./internal/cli ./internal/doctor ./internal/doclink ./internal/goal
GOVERNED_DOCUMENT_TESTS = ^(TestThisRepositoryOwnArtifactsAreReadableByTheHarness|TestThisRepositoryOwnDocumentHeadersHoldAgainstItsHistory|TestThisRepositoryReportsItsOwnArtifactHomesDocumented|TestThisRepositoryOwnDocumentationLinksResolve|TestYoyodynesOwnArtifactsLoadAndItsGoalsAreReadFromThem)$$
GOVERNED_DOCUMENT_PREFIX = defect in a governed document (escalated;

# Given the packages a change touches, this runs the tests DOCUMENT_TESTS names
# beside them, whatever the change touches: those tests read files all over the
# checkout, Go source included, so a change in one package can fail one in a
# package that does not import it. The scope script's second line asks for them,
# and is left out only where nothing but the tracker's exports changed. The
# whole packages the list names run with the change's own, in one `go test`, and
# the named tests in a second, every name joined into one -run pattern. A
# package the change already runs whole is left out of the second.
#
# The shipped-documentation gate warns for the length of a margin before it
# fails, and `go test ./...` discards everything a passing test says -- so the
# gate's readout -- its total size, the room left under the limit, and the five
# largest documents -- and its warning are printed here, after the suite that
# judges the set, where a person running the checks can read them. They are
# printed whether the suite passed or failed, before the exit that carries its
# result; the grep keeps the lines that matter and the sed drops the test's
# file-and-line prefix. The suite above is still the verdict.
#
# DISK_YIELD is what the suite's own `go test` commands are started with, here
# and in `make race`, so that on macOS their disk use gives way to everything
# else's and their processor time is left alone: the harness's real tracker is on
# the same disk. It is empty, and the tests start as they would without it, on
# any other system and where taskpolicy is missing or refused.
DISK_YIELD = $(shell [ "$$(uname -s)" = Darwin ] && taskpolicy -d throttle true 2>/dev/null && echo taskpolicy -d throttle)

test: cachecheck
	@$(LEAVE_OUT_RELEASE_TESTS); \
	if [ -n "$$YOYODYNE_FAILING_TESTS" ]; then \
		sh scripts/rerun-failing.sh '$(GO)' '$(TEST_TIMEOUT)'; \
		exit; \
	fi; \
	documents=; \
	if [ "$(origin CHANGED_GO_PACKAGES)" = undefined ]; then \
		packages=./...; \
	else \
		scope=$$(sh scripts/check-scope.sh test '$(CHANGED_GO_PACKAGES)') || scope=./...; \
		packages=$$(printf '%s\n' "$$scope" | sed -n 1p); \
		documents=$$(printf '%s\n' "$$scope" | sed -n 2p); \
	fi; \
	named=; names=; \
	if [ -n "$$documents" ]; then \
		for entry in $(DOCUMENT_TESTS); do \
			package=$${entry%%=*}; pattern=$${entry#*=}; \
			case " $$packages " in *" $$package "*) continue ;; esac; \
			if [ "$$pattern" = . ]; then packages="$$packages $$package"; continue; fi; \
			case " $$named " in *" $$package "*) ;; *) named="$$named $$package" ;; esac; \
			names="$$names|$$(printf '%s' "$$pattern" | sed -e 's/^^(//' -e 's/)\$$$$//')"; \
		done; \
		packages=$$(echo $$packages); \
		for package in $$packages; do \
			named=$$(echo " $$named " | sed "s| $$package | |"); \
		done; \
		named=$$(echo $$named); \
	fi; \
	failed=0; \
	if [ -z "$$packages" ] && [ -z "$$named" ]; then \
		echo "test: no Go package to run the tests of"; \
	fi; \
	if [ -n "$$packages" ]; then \
		echo "$(GO) test -timeout $(TEST_TIMEOUT)$${leave_out:+ -skip '$$leave_out'} $$packages"; \
		$(DISK_YIELD) $(GO) test -timeout $(TEST_TIMEOUT) $${leave_out:+-skip "$$leave_out"} $$packages || failed=1; \
	fi; \
	if [ -n "$$named" ]; then \
		pattern="^($${names#|})\$$"; \
		echo "$(GO) test -timeout $(TEST_TIMEOUT) -run '$$pattern' $$named"; \
		$(DISK_YIELD) $(GO) test -timeout $(TEST_TIMEOUT) -run "$$pattern" $$named || failed=1; \
	fi; \
	readout=$$($(GO) test -v -run '^TestShippedDocumentationNamesDocumentsThisRepositoryHas$$' ./internal/contextbundle 2>&1 \
		| grep -E 'shipped documentation is|largest shipped document|WARNING:' \
		| sed -E 's/^ *[A-Za-z0-9_]+\.go:[0-9]+: //'); \
	if [ -n "$$readout" ]; then printf '%s\n' "$$readout"; \
	else echo "the shipped documentation's size could not be measured: the test that measures it printed nothing"; fi; \
	exit $$failed
	@# The dashboard page's only behavioural evidence is its render comparison,
	@# and `go test ./...` prints one line per package -- so a run that compared
	@# every render and a run where the render test skipped for want of Node read
	@# identically as `ok ... internal/dashboard`. That is the silence the render
	@# test's own failure was written to end, and a package line cannot end it.
	@# So the one line that says which of the two happened is printed here.
	@#
	@# It is captured rather than piped, because a pipe would make grep's status
	@# the step's and a failing render test would pass the gate. -count=1 is for
	@# the same reason in the other direction: a cached line is the last run's
	@# answer printed as this run's. The status is held in a name of its own
	@# rather than in `status`, which zsh reserves read-only -- make runs this
	@# under /bin/sh, so that is a trap for whoever copies the step rather than
	@# a defect here, and the way not to leave it is not to write it.
	@[ -z "$$YOYODYNE_FAILING_TESTS" ] || exit 0; \
	render=$$($(GO) test -count=1 -v -run '^TestThePageRendersEverySectionInEveryState$$' ./internal/dashboard 2>&1); \
	rendered=$$?; \
	line=$$(printf '%s\n' "$$render" | grep -E '^--- (PASS|SKIP|FAIL): TestThePageRendersEverySectionInEveryState'); \
	case "$$line" in \
		"--- PASS:"*) printf '%s\n' "$$line" ;; \
		*) printf '%s\n' "$$render" ;; \
	esac; \
	exit $$rendered
	@# A defect in a document no developer's change may edit is escalated rather
	@# than failed (internal/governeddoc): the gates below write it to standard
	@# error and pass. `go test ./...` discards a passing package's output, so
	@# without this step the escalation would reach nobody. The gates are run
	@# again with -v and each escalation is printed once with the route under it,
	@# however many of the gates found it, or one line saying there was none. It is captured and its status kept, for
	@# the reasons the render step above gives. internal/governeddoc's
	@# repository_test.go fails if the list or the prefix stop matching the code.
	@[ -z "$$YOYODYNE_FAILING_TESTS" ] || exit 0; \
	gates=$$($(GO) test -count=1 -v -run '$(GOVERNED_DOCUMENT_TESTS)' $(GOVERNED_DOCUMENT_GATES) 2>&1); \
	gated=$$?; \
	found=$$(printf '%s\n' "$$gates" | awk -v prefix='$(GOVERNED_DOCUMENT_PREFIX)' \
		'index($$0, prefix) == 1 { shown = !seen[$$0]++; if (shown) print; next } shown && /^\t/ { print; next } { shown = 0 }'); \
	if [ $$gated -ne 0 ]; then printf '%s\n' "$$gates"; \
	elif [ -n "$$found" ]; then printf '%s\n' "$$found"; \
	else echo "no defect in a governed document was escalated"; fi; \
	exit $$gated

# The race suite is the expensive one -- several times the plain suite, and
# under two concurrent runs the check that took a run's check stage past two
# hours on 2026-09-19 -- so it and the plain suite take the packages a change
# touches as CHANGED_GO_PACKAGES. The harness works those out, adds every
# package that imports one of them directly or through others, and hands every
# check them as YOYODYNE_CHANGED_GO_PACKAGES, and this project's checks pass
# them on:
#
#   checks:
#     - make test CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
#     - make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
#
# The harness runs the checks narrowed before review, and once more told
# "./..." over the approved merge candidate before it is promoted -- by the run
# itself, or with the merge queue switched on by the queue over the candidate
# it lands -- so nothing reaches the forge on narrowed checks alone
# (docs/guides/configuration/where-checks-run.md, "Where the whole suite runs").
#
# The shell's unset-only default is the point of that line. The variable is set
# only by the harness's check runner, so the same line run anywhere else -- a
# developer executing the declared checks in its worktree for its probe, a
# person running the list by hand -- tests the whole module rather than reading
# an unset variable as "nothing to test" and passing on that. A developer's
# evidence for its change names the packages it touches instead.
#
# What the harness names is only where the changed Go files are, so
# scripts/check-scope.sh reads the change from Git. A list runs those packages
# and only those: a package the change touches that the list leaves out is
# added to them, and a file outside every package -- the Makefile, a script,
# the configuration, a document -- widens neither. `make test` runs
# DOCUMENT_TESTS beside the packages, whatever the change touches, and the race
# check never does. Only a change Git cannot read runs the whole module. Set
# and empty is the harness saying the change touches no Go package: where the
# change is only Markdown outside every package, the race check then runs over
# nothing and `make test` over DOCUMENT_TESTS alone, each saying so, and the
# whole module runs otherwise. That script says what it compares and why. Left
# undefined, as
# `make check`, CI, and a person's own run leave it, `make test` is the whole
# module.
#
# `make race` with neither variable named first asks scripts/race-skip.sh
# whether the change can affect Go code at all, and skips -- saying so and why
# -- only when every file changed since the merge base with main is Markdown or
# a tracker export outside every directory holding Go source. That script says
# what it compares and why each other kind of file runs the check. Naming
# RACE_PACKAGES, even as ./..., is asking for exactly those packages, so nothing
# is skipped or widened; an empty one runs nothing. `check` below keeps the
# whole module: it is what a person runs before handing work over, and it does
# not know what the change touches.
RACE_PACKAGES ?= ./...

# When the harness runs a failed check a second time, YOYODYNE_FAILING_TESTS
# names the tests and packages the first run named failing, and only those
# run, through scripts/rerun-failing.sh; nothing above decides anything then.
# The checks on main do it for `make race`, and a run does it for `make test`,
# `make race` and `make test-macos` where a failure is confined to tests the
# change does not touch (internal/checks/untouchedrerun.go); `make test` then
# skips its steps after the suite. A test that passes there fails only under
# load, or only now and then.
#
# Whichever packages that leaves, scripts/race-run.sh runs them, and where
# internal/orchestrator is among them it splits that package's tests into
# RACE_PARTS parts, each its own `go test -race` under TEST_TIMEOUT, run side by
# side with one `go test` for the other packages. Every test still runs, once,
# with the race detector on; the script says how it makes sure. RACE_PARTS=1 is
# the single run it replaces. The script is started with DISK_YIELD, above `test`,
# which every `go test` it starts inherits.
RACE_PARTS ?= 3

race: cachecheck
	@$(LEAVE_OUT_RELEASE_TESTS); \
	if [ -n "$$YOYODYNE_FAILING_TESTS" ]; then \
		sh scripts/rerun-failing.sh '$(GO)' '$(TEST_TIMEOUT)' -race; \
		exit; \
	fi; \
	if [ "$(origin RACE_PACKAGES)" != file ]; then \
		packages='$(RACE_PACKAGES)'; \
		[ -n "$$packages" ] || echo "race: no Go package was named, so there is nothing to run the race detector over"; \
	elif [ "$(origin CHANGED_GO_PACKAGES)" != undefined ]; then \
		packages=$$(sh scripts/check-scope.sh race '$(CHANGED_GO_PACKAGES)') || packages=./...; \
	elif sh scripts/race-skip.sh; then \
		packages=; \
	else \
		packages=./...; \
	fi; \
	if [ -n "$$packages" ]; then \
		$(DISK_YIELD) sh scripts/race-run.sh '$(GO)' '$(TEST_TIMEOUT)' '$(RACE_PARTS)' $${leave_out:+-skip "$$leave_out"} $$packages; \
	fi

# The tests only macOS exercises: the keychain, launchd, and the file system,
# process and terminal handling that behave differently there. CI runs on Ubuntu
# and cannot stand in for them (section 1 of docs/designs/checks-design.md), so
# with execution.ci_checks on, this target is part of every run's short local
# check. It runs the packages MACOS_TEST_PACKAGES names whole, then each
# MACOS_TESTS entry, and a failure of any of them fails the target. On any other
# system there is nothing to run, and it says so and passes.
#
# Every package with a test that skips itself off macOS or inside a sandbox has
# to be in one of the two lists, because GitHub's Linux machines and a developer
# run's sandboxed checks both skip that test, and this target is the one place
# it runs before landing. A package goes in MACOS_TEST_PACKAGES, whole, by
# default. Where running the whole package costs far more than its few such
# tests, as for internal/orchestrator, those tests are named in MACOS_TESTS
# instead: each entry is a package and the -run pattern naming its tests, as in
# DOCUMENT_TESTS. MACOS_TESTS also holds the two tests, in internal/beads and
# internal/backend/claudecode, that reproduce the developer sandbox under
# sandbox-exec, and the one in internal/backend/claudecode that judges the live
# sandbox checks, whose mktemp check is taken only on macOS. internal/composition finds every such test in the source and
# fails, naming the package and the test, when neither list covers it, or when
# a name in MACOS_TESTS matches no test in its package.
MACOS_TEST_PACKAGES = ./internal/checks ./internal/console ./internal/mcpcredential ./internal/maintenancejob ./internal/supervise ./internal/execution ./internal/gitworktree ./internal/runstate \
	./internal/backend/codex ./internal/composition

MACOS_TESTS = \
	./internal/beads='^(TestTheOperatingSystemProbeTriesTheConnectionUnderTheDeveloperSandbox)$$' \
	./internal/backend/claudecode='^(TestAServerOnAPortTheSystemChoosesAnswersUnderADevelopersSettings|TestEachSandboxCheckIsJudgedByWhatTheSessionDid)$$' \
	./internal/orchestrator='^(TestADeveloperEnvironmentsCheckRunsUnderTheDevelopersRestrictions|TestADeclaredAndroidEmulatorRefusedByTheDevelopersRestrictionsSaysWhy|TestADeveloperEnvironmentsCheckIsGivenTheServicesTheProjectsSettingsAdd)$$'

test-macos: cachecheck
	@if [ "$$(uname -s)" != Darwin ]; then \
		echo "test-macos: this is not macOS, so there are no macOS-only tests to run here"; \
		exit 0; \
	fi; \
	if [ -n "$$YOYODYNE_FAILING_TESTS" ]; then \
		sh scripts/rerun-failing.sh '$(GO)' '$(TEST_TIMEOUT)'; \
		exit; \
	fi; \
	echo "$(GO) test -timeout $(TEST_TIMEOUT) $(MACOS_TEST_PACKAGES)"; \
	$(GO) test -timeout $(TEST_TIMEOUT) $(MACOS_TEST_PACKAGES) || exit 1; \
	for entry in $(MACOS_TESTS); do \
		package=$${entry%%=*}; pattern=$${entry#*=}; \
		echo "$(GO) test -timeout $(TEST_TIMEOUT) -run '$$pattern' $$package"; \
		$(GO) test -timeout $(TEST_TIMEOUT) -run "$$pattern" "$$package" || exit 1; \
	done

# The tests that skip themselves on GitHub's machines for want of a program
# those lack, such as the installed Claude Code program. A release takes
# GitHub's passing results in place of running make check here, and a test that
# passed there by skipping was never run, so the release step runs these once
# here, as ordinary tests and not under the race detector
# (scripts/cut-release.sh). Each entry is as in MACOS_TESTS. -count=1 has each
# one really run, because Go's stored results do not see such a program change.
# internal/composition finds every test of this kind in the source and fails
# when nothing here, in the macOS lists above or in its own list of reasons
# covers it.
RELEASE_TESTS = \
	./internal/backend/claudecode='^(TestTheInstalledCLIIsRefusedTheServicesFolderInAPrompt|TestTheInstalledCLIIsSeenToRunTheReadingGuard|TestTheInstalledCLIKnowsEveryFlagThisBackendPasses|TestTheInstalledCLIOffersADeveloperOnlyItsTools|TestTheInstalledCLIRunsOnlyGitAndReadsNothingOutsideTheCheckout|TestTheInstalledCLIRunsTheSandboxProbe|TestTheInstalledCLISendsNoFileAToolFreePromptNames|TestTheInstalledCLISendsTheInstructionsFilesText)$$' \
	./internal/beads='^(TestACallWaitsBehindTheExclusiveStoreLock|TestAListingUnderACompetingWriterCompletesOrNamesTheFailure|TestARebuildGoesAheadWhileAHarnessCallHasTheStoreOpen|TestARebuildReplacesTheLiveDatabaseAndKeepsTheOldOne|TestARebuildWaitsForAStoreSomeoneHasOpen|TestARehearsalBuildsAStoreFromACopyAndLeavesTheLiveStoreAlone|TestARehearsalIsNotStoppedByAStoreSomeoneHasOpen|TestARehearsalPassesOnAStoreHoldingTheServersLinkAndNoOther|TestExportCleanupKeepsEverythingWhenLsofReallyFails|TestExportCleanupRecognizesARealOpenFileThroughAHardLink|TestImportTakesOnlyALaterRowAndRefusesConflictMarkers|TestTwoTrackersMergingOneSharedExport)$$' \
	./internal/beads/trackertest='^(TestEachCopyIsATrackerOfItsOwn|TestInitMakesATrackerWithTheArgumentsGiven)$$' \
	./internal/cli='^(TestGatherWindowsTheDocketAgainstTheRealTracker|TestTrackerExportMaintenanceRecordsAndReportsItsRemovals)$$' \
	./internal/mcpcall='^(TestTheGitServerAnswersWithALinkLeftInAStateDirectoryScratch|TestTheGitServerReadsADeveloperRunsOwnWorktree)$$' \
	./internal/orchestrator='^(TestALiveGitLockStopsAGrantedRoundAndGivesTheGrantBack)$$' \
	./internal/readmodel='^(TestClosedWorkIsTitledFromTheRealListing)$$'

# What `make test` and `make race` begin with. A release that has to run one of
# them here has run RELEASE_TESTS already, so scripts/cut-release.sh sets
# YOYODYNE_LEAVE_OUT_RELEASE_TESTS and leave_out becomes the pattern of those
# names, for go test's -skip; anywhere else it is empty and every test runs. A
# name is left out of every package, so internal/composition fails when a listed
# name is also a test of another package. The setting is taken out of the
# environment, so no make a test starts reads it.
LEAVE_OUT_RELEASE_TESTS = leave_out=; \
	if [ -n "$$YOYODYNE_LEAVE_OUT_RELEASE_TESTS" ]; then \
		for entry in $(RELEASE_TESTS); do \
			leave_out="$$leave_out|$$(printf '%s' "$${entry\#*=}" | sed -e 's/^^(//' -e 's/)\$$$$//')"; \
		done; \
		leave_out="^($${leave_out\#|})\$$"; \
	fi; \
	unset YOYODYNE_LEAVE_OUT_RELEASE_TESTS

test-release: cachecheck
	@failed=; \
	for entry in $(RELEASE_TESTS); do \
		package=$${entry%%=*}; pattern=$${entry#*=}; \
		echo "$(GO) test -count=1 -timeout $(TEST_TIMEOUT) -run '$$pattern' $$package"; \
		$(GO) test -count=1 -timeout $(TEST_TIMEOUT) -run "$$pattern" "$$package" || failed="$$failed $$package"; \
	done; \
	if [ -n "$$failed" ]; then \
		echo "test-release: tests GitHub's machines skip failed in$$failed" >&2; \
		exit 1; \
	fi

# The race detector over exactly the packages MACOS_TEST_PACKAGES lists, meant
# for the checks on main once the project configuration names it there. GitHub's
# required race job runs the whole race check on Linux for every commit that
# lands and every push to main, so what only a check on this machine can add is
# the code built only on macOS. The architect's ruling is race point 4 of
# docs/designs/one-owner-for-each-guarantee.md. On any other system there is
# nothing here that CI does not already run, and it says so and passes. A run
# told YOYODYNE_FAILING_TESTS runs only those, through the same
# scripts/rerun-failing.sh `make race` uses. internal/composition fails if the
# packages this runs stop being MACOS_TEST_PACKAGES.
race-macos: cachecheck
	@if [ "$$(uname -s)" != Darwin ]; then \
		echo "race-macos: this is not macOS, so there is no code built only on macOS to run the race detector over here"; \
		exit 0; \
	fi; \
	if [ -n "$$YOYODYNE_FAILING_TESTS" ]; then \
		sh scripts/rerun-failing.sh '$(GO)' '$(TEST_TIMEOUT)' -race; \
		exit; \
	fi; \
	echo "$(GO) test -race -timeout $(TEST_TIMEOUT) $(MACOS_TEST_PACKAGES)"; \
	$(GO) test -race -timeout $(TEST_TIMEOUT) $(MACOS_TEST_PACKAGES)

vet: cachecheck
	$(GO) vet ./...

fmt:
	gofmt -w .

# Formatting is a gate, not a suggestion: gofmt -l exits 0 even when it finds
# unformatted files, so the result has to be inspected rather than trusted.
# Parse and tool failures must also fail the gate; stderr remains visible.
fmtcheck:
	@unformatted=$$(gofmt -l .) || exit $$?; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed:"; echo "$$unformatted"; exit 1; \
	fi

check: fmtcheck test race vet

# The tests whose result depends on this repository's governed documents -- the
# product specifications, designs, and decisions homes, with the invariants and
# each home's README.md -- or on the shipped documentation the Lead Product
# Manager is given, and nothing else. It is what a confirmed document's landing
# runs in place of the full checks (document_checks in .yoyodyne/config.yaml):
# such a landing changes nothing but those homes, so the rest of the suite and
# the race check judge code it cannot have touched.
#
# Each entry is a package and the -run pattern naming its tests; `.` runs the
# whole package. Every entry runs even after one fails, so a landing is told
# every test its document broke, and the target fails if any did. A test that
# reads those documents and is not listed here is one to add:
# docs/guides/developing-yoyo/running-the-checks.md says which these are and why each is here, and
# internal/composition fails when a name below matches no test in its package.
DOCCHECK_TESTS = \
	./internal/terms=. \
	./scripts/vocabulary=. \
	./internal/doclink=. \
	./internal/artifact=. \
	./internal/conformance=. \
	./internal/cli='^(TestThisRepositoryDocumentTreeHolds|TestThisRepositoryOwnArtifactsAreReadableByTheHarness|TestThisRepositoryOwnDocumentHeadersHoldAgainstItsHistory|TestThisRepositoryOwnArtifactsRecordAnOwnerForEveryKind|TestThisRepositoryOwnArtifactsAreAllReadByTheLoader|TestThisRepositoryOwnInvariantsAreAllReadByTheLoader|TestThisRepositoryOwnOperatingRulesLoadAsAnArtifact|TestThisRepositoryOwnGoalsAreReadableByTheHarness|TestThisRepositoryOwnGoalsResolveAsAttributions|TestEveryWrappedGoalInThisRepositoryIsReportedWithAPlaceToOpen|TestEveryDuplicatedGoalIdentityInThisRepositoryIsReportedWithAPlaceToOpen|TestTheSetupSkillIsReachableFromTheReadme|TestTheOperatorQuestionsSkillIsReachableFromTheReadme|TestTheEpicModeSkillIsReachableFromTheReadme)$$' \
	./internal/goal='^(TestYoyodynesOwnArtifactsLoadAndItsGoalsAreReadFromThem|TestNoDocumentUnderDocsCarriesIdentityOutsideAConfiguredHome)$$' \
	./internal/invariant='^TestThisRepositorysInvariantsHomeLoadsWithNoGapToReport$$' \
	./internal/doctor='^(TestThisRepositoryReportsItsOwnArtifactHomesDocumented|TestTheIndexesThisRepositoryCarriesAreNotReadAsGovernedDocuments)$$' \
	./internal/contextbundle='^(TestShippedDocumentationNamesDocumentsThisRepositoryHas|TestShippedDocumentationFitsTheBriefingBesideEverythingElse|TestARoleBriefingOnThisRepositoryNamesTheOverview)$$' \
	./internal/composition='^(TestThisRepositoryIsAllAccountedFor|TestShippedDocumentationNamesEveryGuideInTheListedFolders)$$' \
	./internal/beads='^(TestEveryBeadsHomeThisRepositoryNamesIsTheCanonicalOne|TestTheReadmeAndTheInstallScriptAgreeOnTheBeadsHome|TestTheDocumentsStateTheRemedyDoctorPrints|TestThisRepositorysTrackerWritesDoNotExport|TestACommitCarryingTheExportCarriesOneTakenJustBeforeIt)$$' \
	./internal/orchestrator='^(TestNonGoFixtureVerifiesTheLanguageAgnosticInvariant|TestThisRepositoryDeliversThePromotionInvariantToEveryRoleThatCouldBreakIt|TestRunAgainstAProjectRepositoryWithNoneOfTheHarnessFiles)$$' \
	./internal/orchestrator/scheduletests='^(TestTheReliabilitySlotPullsReliabilityWorkFirstAndFallsBackWhenNoneRemains)$$'

# The tests that read this checkout from outside their own package: its
# documents, its scripts and configuration, and the Go source of every other
# package. `make test` runs them beside the packages a change touches, for every
# change, in place of the whole module (scripts/check-scope.sh), because a
# change in one package can fail one of them in a package the change never
# touches, and the developer should be shown that before review. This is where
# this repository declares its tests that read the whole source. It is the
# doccheck list and the tests below it, which read documents outside the
# governed homes -- the guides, the personas, the coined-term register -- or
# reach the checkout for something else, and are listed by name so that
# internal/orchestrator, the slowest package, is never run whole for a change
# elsewhere. An entry's names are joined with any other entry's for the same
# package, and `.` runs the whole package.
# internal/composition finds every test that reaches the checkout and fails when
# one is missing here, or when a name here matches no test.
DOCUMENT_TESTS = $(DOCCHECK_TESTS) \
	./internal/authority='^(TestThisRepositoryOwnAuthorityChecksAreListed)$$' \
	./internal/backend='^(TestEveryProviderRequestTheHarnessBuildsAsksTheBudget)$$' \
	./internal/beads/trackertest='^(TestEveryScratchTrackerComesFromThisPackage)$$' \
	./internal/chat='^(TestHealthRulesAreInLivePersonasTemplatesAndBuiltPrompts|TestTheOperatorsGuidesNameTheReasonsTheResolverAccepts|TestADecodedLaneReportAndDigestCarryCorrectionsToTheirPass|TestAnInteractiveConversationFlagsADigestAsSoonAsItIsFiled|TestConversationPostMortemsAreFlaggedWhetherStreamedOrHeld|TestStreamingFlagsTheWordsShownBeforeATurnIsCutOff|TestTheConversationReportsListingFlagsADigestsWords|TestTheReleaseNotesReadTheAdmissionsThisPackageWrites|TestThePlanningRolesInstructionsSayHowToUseTheRangeWithoutItsNumbers)$$' \
	./internal/checks='^(TestTheGettingStartedWalksListCoversTheReadmeAndTheProgram)$$' \
	./internal/cli='^(TestAFailedOneShotTurnStillFlagsItsCollectedDigest|TestAOneShotConversationFlagsADigestAsSoonAsItIsFiled|TestAReleasesNotesSayWhatLanded|TestCIPassesAtOnceOnlyForChangesMadeOfGovernedDocuments|TestChatResolvesTheConfiguredProductManager|TestEveryConversationOpensThroughTheCallThatCarriesTheDefinitionsToolSet|TestEveryHarnessOpeningIsWrittenByTheHarness|TestEveryReaderOfAgentsLoadsThroughTheActivationRecord|TestGitHubsTestJobsOutlastTheSuitesOwnTimeLimit|TestNothingOpensTheStateRootUnguarded|TestPipelineGivesChecksTheConfiguredBudget|TestPipelineIsWiredToLandAndToFileARedLanding|TestRepositoryConfigurationEnforcesAutomaticIntegration|TestTheAccountScriptRefusesWithoutAYoyoToAsk|TestTheProductionWiringKeepsWhatEveryDeveloperAndReviewerInvocationIsSent|TestTheAccountScriptSignsInWhereTheHarnessReadsTheAccount|TestTheChecksNarrowOnlyToWhatTheChangeCanReach|TestTheOperatorQuestionsSkillNamesOnlyCommandsThatExist|TestTheOperatorQuestionsSkillNamesWhatADecisionCarries|TestTheEpicModeSkillNamesOnlyCommandsThatExist|TestTheEpicModeSkillNamesTheStatusItReadsFrom|TestTheGuardHookFallsBackToTheYoyoOnThePath|TestTheGuardHookInALinkedWorktreeAsksThePrimaryCheckoutBeforeThePath|TestTheGuardHookInALinkedWorktreePassesOverAnOldPrimaryBuild|TestTheGuardHookInALinkedWorktreePrefersItsOwnBuild|TestTheGuardHookInALinkedWorktreeWithNoBuildUsesThePrimaryCheckoutsYoyo|TestTheGuardHookInALinkedWorktreeWithNoYoyoAnywhereRefuses|TestTheGuardHookInThePrimaryCheckoutUsesItsOwnYoyo|TestTheGuardHookInThePrimaryCheckoutWithNoYoyoNamesOnlyItsOwnBuild|TestTheGuardHookPassesOverAnOldCheckoutYoyoForTheOneOnThePath|TestTheGuardHookPrefersTheCheckoutsOwnYoyo|TestTheGuardHookRefusesAndNamesAnOldYoyoOnThePath|TestTheGuardHookRefusesWhenNoYoyoIsFound|TestTheGuardHookRunsTheRealGuard|TestTheRaceCheckRunOnceMoreRunsOnlyTheFailingTests|TestTheRaceCheckRunsEveryOrchestratorTestOnceWhenSplit|TestTheRaceCheckSkipsOnlyChangesThatCannotReachGo|TestTheReleaseVerbExcusesOnlyExportsARunAllows|TestTheReleaseVerbRefusesWhatItShould|TestTheReleaseWorkflowPublishesTheCuratedNotesAlone|TestTheReleaseWorkflowRunsEveryCheckBeforePublishing|TestTheReportsCommandFlagsWordsInADigestAndItsHandling|TestTheSetupSkillExampleIsAReportThisBuildCouldHaveProduced|TestTheSetupSkillIsWrittenAgainstTheSchemaThisBuildEmits|TestTheSetupSkillNamesEveryFieldOfTheReportsItActsOn|TestTheSweepListingFlagsTheSummaryQuestionsAndFindings|TestThisRepositoryOwnOperatorsBindTheirNamespaces|TestThisRepositorySlackAllowListDerivesFromItsGrants)$$' \
	./internal/composition='^(TestEveryShellFileInThisRepositoryParses|TestEveryStructuredFileInThisRepositoryDecodes|TestEveryTestGitHubsMachinesSkipIsRunForARelease|TestTheChecksGitHubAnswersForAreTheOnesItsJobsRun|TestTheReleaseTestsRunOnceWithoutTheRaceDetector|TestAReleasesOwnTestAndRaceChecksLeaveOutTheListedTests|TestEveryTestThatReadsThisCheckoutIsAmongTheDocumentTests|TestEveryTestTheDoccheckTargetNamesExists|TestEveryTestTheDocumentTestsNameExists|TestEveryWorkflowInThisRepositoryIsShapedLikeOne|TestEveryWorkflowInThisRepositoryPinsWhatItInstalls|TestEveryPackageWhoseTestsSkipOffMacOSOrInASandboxIsAMacOSTestPackage|TestFmtcheck|TestNoTestInThisRepositoryMeasuresAFixedDateAgainstTheRealClock|TestTheGettingStartedWalkthroughRefusesAScratchRootInsideARepository|TestTheGoTargetsKeepAGoToolchainAPersonSetAndSaySo|TestTheGoTargetsReadTheVersionFromGoMod|TestTheGoTargetsRunOnTheVersionThisRepositorysGoModNames|TestTheGoTargetsSayPlainlyWhenGoModsVersionCannotBeRun|TestTheMacOSRaceCheckRunOnceMoreRunsOnlyTheFailingTests|TestTheMacOSRaceCheckRunsExactlyTheMacOSTestPackages|TestTheMacOSRaceCheckSaysSoAndPassesOffMacOS|TestTheCodexResumeCheckRunsOnlyForTheCodexAdapter|TestTheCodexResumeTargetSaysWhenItCouldNotRun|TestTheDashboardBrowserCheckRunsOnlyForTheDashboard|TestTheDashboardBrowserTargetsSayWhenTheyCouldNotRun|TestTheDoccheckTargetRunsEveryEntryAndFailsIfAnyFails|TestTheDocumentChecksAreTheDoccheckTarget|TestTheTestAndRaceTargetsGiveWayOnDiskUseOnlyWhereTheyCan|TestTheInstallScriptDoesWhatItSaysOnAMachineThatHasNothing|TestTheSessionInstructionFilesAreOneFile|TestTheSessionInstructionsCarryNoGeneratedTrackerSection|TestTheSessionInstructionsSayWhoseTheyAre)$$' \
	./internal/config='^(TestEveryPersonaNamesTheReasonsTheResolverAccepts|TestNothingButTheMigrationNamesTheEarlierConfigurationsHome|TestNothingOnTheLaunchOrInstructionPathReadsTheMCPConfiguration|TestNothingOnTheLaunchRecordOrSurfacePathReadsTheIntakeSection|TestPersonasAndPassPromptsApplyStandingGoals|TestPersonasJudgeWhatAPersonNeeds|TestPersonasThatAskTheOperatorAskOneDecisionAndOfferDiscussion|TestPersonasPassPromptsAndRemitWriteForAPerson|TestRemitsApplyStandingGoals|TestReviewerPersonaJudgesEveryChangeAgainstStandingGoals|TestSchemaKeysReadEveryKeyTheTemplateAndThisProjectWrite|TestTheBatchWorkedExampleLoadsThroughOrdinaryConfigurationLoading|TestTheIntakeWorkedExampleLoadsIntoAnInitProject|TestTheMCPWorkedExampleLoadsIntoAnInitProject|TestTheNewestMessagesWorkedExampleLoadsIntoAnInitProject|TestTheShippedInstructionsTellBothOwnersToKeepTheDocumentTree|TestThisProjectsArchitectPassUsesPriorityThenAgeEvery45Minutes|TestThisProjectsGoChecksNameTheirFailingTestsWithTheirFiles|TestThisRepositorysPersonasCarryEveryTemplatePassage)$$' \
	./internal/intakerules='^(TestTheIntakeRulesWorkedExampleReadsAsOneDeliveryRule)$$' \
	./internal/cost/costevent='^(TestOnlyThisPackageDecodesACostEvent)$$' \
	./internal/contextbundle='^(TestTheHarnessRecognizesThisRepository)$$' \
	./internal/directive='^(TestEveryReadOfADirectiveDispositionIsAudited)$$' \
	./internal/doctor='^(TestThisRepositoryIsAskedAboutTheNodeItsDashboardNeeds)$$' \
	./internal/epicprogress='^(TestEveryWriterOfTheThreeFilesIsListed)$$' \
	./internal/epicscope='^(TestOnlyAnOperatorsCommandWritesTheRecord)$$' \
	./internal/followup/checkrun='^(TestNothingOutsideTheCheckRunnerRunsAHoldsCheck)$$' \
	./internal/goal='^(TestGoalStatementsAgreeWithTheGoalsPackage)$$' \
	./internal/governeddoc='^(TestNoTestOfThisRepositorysOwnDocumentsFailsOnTheirReferences|TestTheMakefilePrintsWhatEveryEscalatingGateEscalates)$$' \
	./internal/home='^(TestOnlyThisPackageNamesTheEarlierProductsDirectory)$$' \
	./internal/landing='^(TestEveryRouteThatClosesAWorkItemIsAudited)$$' \
	./internal/maystart='^(TestEveryLaunchOfADeveloperRunIsOnTheClosedList|TestEverySessionAndEveryLeaseOnARunIsOnTheClosedList)$$' \
	./internal/mcpcall='^(TestNoOtherPackageSpeaksMCP)$$' \
	./internal/oneline='^(TestEveryCutAgainstAValidatedByteBoundFallsOnARuneBoundary|TestNoPackageTheConversationReadsThroughCutsASingleLineOfItsOwn)$$' \
	./internal/orchestrator='^(TestReadmeNamesOnlyFilesThatExist|TestReadmeNamesOnlySymbolsThatExist|TestTwoChangesThatEachAddAFileMergeWithoutTouchingTheReadme|TestAPassRecordsItsLanguageFindingsAndTellsTheNextPass|TestBaselineDocumentDisclosesEveryFieldNoTraceHolds|TestMeasureHeavyCheckPermits|TestPermanentCarryOutCausesAreNamedInTheRunStopInventory|TestRunEndingSitesAreInventoried|TestRunStopBoundValuesMatchInventory|TestTheModelARunStartsOnIsChosenByTheItemsLabels|TestThisRepositorysDeliveryDefinitionMatchesTheBuiltIn|TestThisRepositorysDeliveryDefinitionSaysWhereTheBuiltInIs|TestThisRepositorysOwnDeliveryDefinitionIsWhatItsRunsExecute|TestThisRepositorysStepsAreRead)$$' \
	./internal/orchestrator/orchestratortest='^(TestThePackageImportsNothingFromTheOrchestrator)$$' \
	./internal/protectedpath='^(TestNoGrantOpensTheWholeRepository)$$' \
	./internal/readmodel='^(TestALaneReportIsShownWithoutAWordCheckNoteAndUnchanged|TestNoWordCheckNoteIsPrintedWhereTheHarnessStands|TestADirtyPrimaryCheckoutOpensTheSummaryUntilItClears|TestTheSummaryReadsInOrdinaryWordsAndKeepsTheDetailBehindIt|TestWordingRenderIsRepeatableAndKeepsTheOriginalText|TestStatusPrintsTheGroupsAndTheOperatorsStepsInPlainWords)$$' \
	./internal/rolecapability='^(TestEveryInventoriedCheckIsExpressedOrNamedAsAGap)$$' \
	./internal/review='^(TestALargeChangeIsReviewedOrRefusedBeforeItsChecksNeverAfter)$$' \
	./internal/runstate='^(TestEveryStrictDecodeIsAWriterOrAValidator|TestNoRoutineReaderReadsEveryRunRecordUnlisted|TestNoRunRecordWriterOutsideThisPackageIsUnlisted|TestOnlyTheCommandLineRecordsARoleActivation|TestOnlyTheCommandLineWritesARecordedHumanAct|TestTheBoundedReadSweepNamesAnAddedReader|TestTheOutsideSweepFailsAListedEntryWithNoSite|TestTheOutsideSweepNamesEachAddedSite)$$' \
	./internal/slack='^(TestEverySlackPostFlagsRetiredWordsEvenWithoutATracker)$$' \
	./internal/toolcatalog='^(TestTheGuidesToolsExamplesLoad|TestTheToolsSectionUsesOrdinaryWords)$$' \
	./internal/watchdog='^(TestTheStallAndStaleDerivationsReachNoProviderCall|TestTheLivenessSweepRecognisesAProviderInvocation)$$' \
	./internal/workflow/drawing='^(TestNoEndForAStoppedRunSaysWhoDecides|TestTheShippedSummariesUseOrdinaryWords)$$' \
	./internal/workflow/handoffs='^(TestEveryCallThatDeliversWorkIsNamed|TestEveryEntryIsCrossed|TestEveryCrossingReadsItsEnds)$$' \
	./scripts/director='^(TestDirector)$$'

doccheck: cachecheck
	@failed=; \
	for entry in $(DOCCHECK_TESTS); do \
		package=$${entry%%=*}; pattern=$${entry#*=}; \
		echo "$(GO) test -timeout $(TEST_TIMEOUT) -run '$$pattern' $$package"; \
		$(GO) test -timeout $(TEST_TIMEOUT) -run "$$pattern" "$$package" || failed="$$failed $$package"; \
	done; \
	if [ -n "$$failed" ]; then \
		echo "doccheck: tests that read the governed or shipped documents failed in$$failed" >&2; \
		exit 1; \
	fi

# The README's "Getting started" executed against a throwaway project that is
# neither this one nor written in Go, so that section is verified rather than
# asserted. It is the gate on a change to the README's install or
# getting-started sections, and CI runs it on every change but one made only of governed documents:
# the `getting-started` job
# in .github/workflows/ci.yml installs `bd` and calls this target, so the gate
# is enforced rather than left to somebody remembering it.
#
# It stays out of `check` all the same, because `check` is every change's gate
# and most changes touch nothing this vouches for. Once .yoyodyne/config.yaml
# names it under `path_checks`, the harness runs it as a path check instead,
# for a change touching a path scripts/walk-adoption.paths lists;
# docs/guides/developing-yoyo/running-the-checks.md says when.
#
#   make getting-started                    every step that needs no provider
#   WALK_PROVIDER=1 make getting-started    also hand an item to a developer agent
getting-started:
	scripts/walk-getting-started.sh

# `adoption` is this walk's old name. It stays only because
# .yoyodyne/config.yaml names `make adoption` and scripts/walk-adoption.paths
# under `path_checks`, and that file is changed by hand; once it names
# `make getting-started` and scripts/walk-getting-started.paths, this target
# goes and the paths file takes the new name.
adoption: getting-started

# The validation project: fresh repositories holding none of the harness's
# files, each under a home directory of its own, held to the seven checks the
# work item (yoyodyne-ifd.434.14) records from the architect's ruling of
# October 13, and the first-use measurements. The machine home design's own
# validation section numbers and scopes its checks differently;
# docs/guides/developing-yoyo/running-the-checks.md names what of it this does not cover. It fails when any of checks 1 to 6 does; check 7
# waits on the contributor-mode work. Like `getting-started` it stays out of `check`,
# and docs/guides/developing-yoyo/running-the-checks.md says why CI does not run it yet.
validate-machine-home:
	scripts/validate-machine-home.sh

# The Codex native-resume test, run where it can run and required to have run,
# with the other tests that start the installed Codex CLI. Each of them skips
# unless YOYODYNE_CODEX_INSTALLED_CLI=1, which only this target sets, so
# `make test` never starts a real Codex; installedCLITests in
# internal/backend/codex/installedcli_test.go lists them, and the -run pattern
# below names the same four. The harness's checks -- which hide the provider
# CLIs from every other check -- run this only as the path check
# .yoyodyne/config.yaml names with `needs_provider_clis: true`, for a change
# touching a path scripts/codex-resume.paths lists. A failure of any of the
# four fails it; only the native-resume test has to have passed, because the
# other three skip on their own where the CLI cannot show what they ask. The
# native-resume test skips where Codex
# is not installed, and inside a developer run, whose sandbox will not let Codex
# apply its own. A skip checked nothing, so it never reads as a pass: this
# target exits non-zero with the line that tells the harness the check could
# not run, carrying the test's own reason, so it spends no repair attempt. Only
# a test that ran and failed is a failure. docs/guides/configuration/runs.md says
# where the test runs.
codex-resume: cachecheck
	@result=$$(YOYODYNE_CODEX_INSTALLED_CLI=1 $(GO) test -count=1 -v -run '^(TestNativeResumeReplacesSavedDirectoryGrants|TestTheInstalledCLIKeepsTheCommandContract|TestTheInstalledCLIResolvesEachProfileAsDeclared|TestTheInstalledCLIStartsNoMCPServerForADeveloper)$$' ./internal/backend/codex 2>&1); \
	tested=$$?; \
	printf '%s\n' "$$result"; \
	if [ $$tested -ne 0 ]; then exit $$tested; fi; \
	if ! printf '%s\n' "$$result" | grep -q '^--- PASS: TestNativeResumeReplacesSavedDirectoryGrants'; then \
		reason=$$(printf '%s\n' "$$result" | sed -n 's/^ *native_resume_test\.go:[0-9]*: //p' | head -n 1); \
		echo "yoyo check could not run: the Codex native-resume test did not run here, so nothing was checked: $${reason:-the test neither passed nor said why}" >&2; \
		exit 1; \
	fi

# The dashboard's browser tests: Playwright Test driving Chromium with no window
# against the real page, served by the sample data server
# (docs/designs/dashboard-design.md, under "Browser tests"). The run that
# decides a change is the harness's, where it runs its own checks outside a
# developer run's sandbox: as the path check for a change touching a path
# scripts/dashboard-browser.paths lists, and as the test of the environment that
# provides a browser. `dashboard-browser-ready` runs the readiness test alone,
# in the desktop window; `dashboard-browser` runs every test in both windows.
# Chromium will not start normally inside a developer run's sandbox, but started
# as one process it does, so a developer may run
# `dashboard-browser-one-process`, every test in both windows with Chromium
# started that way, as its own evidence; the harness's run outside the sandbox
# still decides, and a crash of Chromium as one process counts nothing against a
# change. Node, the packages, or Chromium missing is a fact about the machine
# rather than the change, so each target then prints the line that tells the
# harness the check could not run, naming the install command, and spends no
# repair attempt. A run in which no browser test ran, or the browser did not
# start, checked nothing, so it fails with a line starting `the dashboard
# browser check failed:` that names the cause: the tests' own reporter
# (count.js) fails it and writes how many tests ran to the file named in
# DASHBOARD_BROWSER_COUNT, and a run that exits zero without writing a number
# above zero there fails here. That reporter also runs again, once and by
# themselves, up to 20 tests that ended on their time limit or lost their page
# (again.js), except in the one-process run. The reporter's last lines say how
# many tests ran and how they ended, in all and on each sample, then name each
# test run again, then say whether a browser was slow to close, which alone does
# not fail the check (close.js). Every line is kept in the run's event log as
# any check's output is.
# docs/guides/running-the-dashboards-browser-tests.md says how to run them
# by hand.
DASHBOARD_BROWSER ?= internal/dashboard/browser
NODE ?= node
DASHBOARD_BROWSER_INSTALL = npm install --no-package-lock --ignore-scripts && npx playwright install chromium
DASHBOARD_BROWSER_COMMAND = cd '$(DASHBOARD_BROWSER)' && $(DASHBOARD_BROWSER_ENV) YOYODYNE_GO='$(GO)' '$(NODE)' node_modules/@playwright/test/cli.js test $(DASHBOARD_BROWSER_ARGS)
DASHBOARD_BROWSER_RUN = count=$$(mktemp "$${TMPDIR:-/tmp}/dashboard-browser-count.XXXXXX") || exit 1; \
	trap 'rm -f "$$count"' EXIT; \
	echo "$(DASHBOARD_BROWSER_COMMAND)"; \
	(export DASHBOARD_BROWSER_COUNT="$$count"; $(DASHBOARD_BROWSER_COMMAND)); \
	tested=$$?; \
	if [ $$tested -ne 0 ]; then exit $$tested; fi; \
	ran=$$(cat "$$count"); \
	case "$$ran" in \
	''|*[!0-9]*) echo "the dashboard browser check failed: the browser tests ended without saying how many of them ran, so nothing shows a browser test ran" >&2; exit 1 ;; \
	0) echo "the dashboard browser check failed: no browser test ran, so nothing was checked" >&2; exit 1 ;; \
	esac

dashboard-browser-tools:
	@if ! command -v '$(NODE)' >/dev/null 2>&1; then \
		echo "yoyo check could not run: node is not on the PATH, so the dashboard's browser tests cannot start; install Node, then in $(DASHBOARD_BROWSER) run: $(DASHBOARD_BROWSER_INSTALL)" >&2; \
		exit 1; \
	fi; \
	if [ ! -f '$(DASHBOARD_BROWSER)/node_modules/@playwright/test/package.json' ]; then \
		echo "yoyo check could not run: the Playwright packages are not installed in $(DASHBOARD_BROWSER); there, run: $(DASHBOARD_BROWSER_INSTALL)" >&2; \
		exit 1; \
	fi; \
	if ! missing=$$(cd '$(DASHBOARD_BROWSER)' && '$(NODE)' -e 'const p = require("@playwright/test").chromium.executablePath(); if (!require("fs").existsSync(p)) { console.log(p); process.exit(1); }'); then \
		echo "yoyo check could not run: the Chromium that Playwright drives is not installed$${missing:+ (it looked for $$missing)}; in $(DASHBOARD_BROWSER), run: npx playwright install chromium" >&2; \
		exit 1; \
	fi

dashboard-browser-ready: DASHBOARD_BROWSER_ARGS = --project desktop --grep @ready
dashboard-browser-ready: dashboard-browser-tools cachecheck
	@$(DASHBOARD_BROWSER_RUN)

dashboard-browser: dashboard-browser-tools cachecheck
	@$(DASHBOARD_BROWSER_RUN)

dashboard-browser-one-process: DASHBOARD_BROWSER_ENV = DASHBOARD_BROWSER_ONE_PROCESS=1
dashboard-browser-one-process: dashboard-browser-tools cachecheck
	@$(DASHBOARD_BROWSER_RUN)

clean-dist:
	rm -rf $(DIST)

# One release's binaries. This is the whole of what makes a release, so a later
# release is a rerun of this target rather than a fresh act of judgement: pass
# the tag as VERSION and the archives, their names, and their checksums follow.
# CGO is off and paths are trimmed so the build does not depend on the machine
# it ran on.
dist: clean-dist
	mkdir -p $(DIST)
	@set -e; for platform in $(PLATFORMS); do \
		goos=$${platform%/*}; goarch=$${platform#*/}; \
		stem=yoyo_$(VERSION)_$${goos}_$${goarch}; \
		echo "building $$stem"; \
		mkdir -p $(DIST)/$$stem; \
		GOOS=$$goos GOARCH=$$goarch CGO_ENABLED=0 $(GO) build -trimpath \
			-ldflags '$(LDFLAGS)' -o $(DIST)/$$stem/yoyo ./cmd/yoyo; \
		tar -czf $(DIST)/$$stem.tar.gz -C $(DIST)/$$stem yoyo; \
		rm -rf $(DIST)/$$stem; \
	done
	@set -e; cd $(DIST); \
	if command -v shasum >/dev/null 2>&1; then \
		shasum -a 256 *.tar.gz > checksums.txt; \
	elif command -v sha256sum >/dev/null 2>&1; then \
		sha256sum *.tar.gz > checksums.txt; \
	else \
		echo "dist needs shasum or sha256sum to write checksums" >&2; exit 1; \
	fi
	@# This path has consumers outside this file: the release workflow publishes
	@# it by name, and `make release` reports the cut's checksums from it. A
	@# rename that missed them would otherwise surface as a published release
	@# with no checksums, or a cut that prints none, so it fails here instead --
	@# in the target CI runs on every change but one made only of governed documents.
	@if [ ! -f $(DIST)/checksums.txt ]; then \
		echo "dist: no $(DIST)/checksums.txt; the checksum step wrote somewhere the release does not read" >&2; \
		exit 1; \
	fi
	@echo "wrote $(DIST)/checksums.txt"

# A release whose binaries do not name the tag they were built from is worse
# than no release, because every report filed against it is unattributable.
# This unpacks the archive for whatever platform it is running on and asks the
# binary what it is, so the check that guards a release is the same one CI runs
# on every change but one made only of governed documents, rather than a copy of it that first executes at a tag push.
dist-verify: dist
	@set -e; \
	goos=$$($(GO) env GOOS); goarch=$$($(GO) env GOARCH); \
	stem=yoyo_$(VERSION)_$${goos}_$${goarch}; \
	archive=$(DIST)/$$stem.tar.gz; \
	if [ ! -f "$$archive" ]; then \
		echo "dist-verify: no $$archive; PLATFORMS does not cover $$goos/$$goarch" >&2; \
		exit 1; \
	fi; \
	unpacked=$(DIST)/.verify; \
	rm -rf "$$unpacked"; mkdir -p "$$unpacked"; \
	trap 'rm -rf "$$unpacked"' EXIT; \
	tar -xzf "$$archive" -C "$$unpacked"; \
	reported=$$("$$unpacked/yoyo" version); \
	if [ "$$reported" != "$(VERSION)" ]; then \
		echo "dist-verify: yoyo version reported '$$reported', expected '$(VERSION)'" >&2; \
		exit 1; \
	fi; \
	echo "$$stem reports version $$reported"

# Cutting one release, gate included. `dist` is what a release consists of;
# this is the one invocation around it that makes a daily cadence cheap enough
# to keep and safe enough to trust: the getting-started walkthrough and `check` green
# first, then the archives and checksums for the tag, then the tag itself, on
# the commit origin's default branch already holds -- the cut writes nothing to
# that branch. A red gate refuses the cut, names what was red, and writes
# nothing. Publishing stays the operator's own `git push origin <tag>`, which
# the release workflow acts on.
#
# VERSION carries a git-describe default so `build` and `dist` work from a
# checkout, and that default is not a release tag. Pass it on only where
# somebody actually set it, so `make release` with nothing set asks for a tag
# rather than cutting whatever the checkout happens to describe itself as.
release:
	scripts/cut-release.sh $(if $(filter command line environment,$(origin VERSION)),$(VERSION))

# One release's notes, drafted from the work items that landed since the last
# tag and then edited: which work is key functionality, which is an enhancement,
# and which fix is critical enough to go to the top is a judgement the draft
# does not make. `release` above refuses a tag whose notes are missing and
# drafts them for you, so this is for drafting ahead of the cut, or again after
# more work lands. VERSION is withheld the same way, for the same reason.
release-notes:
	bash scripts/release-notes.sh $(if $(filter command line environment,$(origin VERSION)),$(VERSION))
