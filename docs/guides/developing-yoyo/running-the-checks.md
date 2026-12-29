---
id: running-the-checks
kind: guide
title: Running yoyo's checks while changing yoyo itself
covers:
    - Makefile
    - .github/workflows/ci.yml
    - scripts/check-scope.sh
    - scripts/race-skip.sh
    - scripts/race-run.sh
    - scripts/walk-getting-started.sh
    - scripts/walk-adoption.paths
    - scripts/validate-machine-home.sh
    - scripts/validationfixture
    - scripts/twofactory
    - scripts/teambranch
    - scripts/ci-documents-only-test.sh
    - scripts/dashboard-browser.paths
    - internal/dashboard/browser
    - internal/dashboard/fixtureserver
    - internal/execution/gocache.go
checked_at: 84865505f09c1cabee30b4e368d012acbbc7c3c9
built: built
parent: checks
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:41:38.520467Z
    reason: The guide said only a change Git cannot read runs the whole module. The harness's own list also names the whole module for a root that is not a Go module, a change to the module or workspace files, a change to vendored code, and imports that cannot be read. The one sentence is corrected; every heading is kept exactly so the links into this guide still resolve.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-26T07:41:38.520467Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 108, for document-108.1 under the automatic approval policy
---
# Running yoyo's checks while changing yoyo itself

Part of: overview > checks

For someone changing yoyo itself who needs to run its checks. It answers which
checks there are and what each one runs, what a change made only of documents
runs, what a checkout needs besides Go, how to run the dashboard's browser
tests, which Go version the checks use, and where the build cache goes. [What
the checks hold](what-the-checks-hold.md) says what the tests themselves must
and must not do, [cutting a release](cutting-a-release.md) covers releases, and
[the tracker version CI pins](the-tracker-ci-pins.md) covers the tracker. All
four are part of [yoyo's documentation](../../../README.md#further-reading).

`yoyo` is configured against its own repository, so a checkout of it is a
project like any other. From one, verify the tools, run every check, and open
the conversation:

```sh
claude auth status --json
bd where
make check
make build
./bin/yoyo config validate
./bin/yoyo chat
```

`make check` is `fmtcheck`, `test`, `race`, and `vet`, and it is what a person
runs before handing work over. CI runs the same four: `test`, `race` and `vet` as
jobs of those names, which are the forge checks `execution.ci_checks.required`
waits for, and `fmtcheck` in the `build` job. A pull request that changes only
governed documents is the exception: [its jobs pass without running
them](#what-github-skips-for-a-documents-only-change).

This project declares six [checks](../configuration/runs.md#checks): those four, `make build`
and `make test-macos`. It also turns on `execution.ci_checks`, so a run does not
apply all six before review. It applies the short local check named in
`execution.ci_checks.local` (`make fmtcheck`, `make vet`, `make build` and
`make test-macos`), then the harness pushes the candidate and waits for the
`test`, `race` and `vet` jobs on GitHub before review. The full declared checks
still run on this machine over the approved merge candidate before it is
promoted, and over the same commit as the fallback when a required check does
not finish, is cancelled or never starts. Anything a run has to exercise has to
reach one of those jobs or the local check, and for content that is not Go that
means `make test`.

On macOS `make test` starts the suite under `taskpolicy -d throttle`, so its disk
use gives way to everything else's on the machine, the harness's readings of the
real tracker first among them. Its processor time is left alone. Where
`taskpolicy` is missing or refused, and on any other system, the suite starts
without it.

`make test` and `make race` take the Go packages a change touches as
`CHANGED_GO_PACKAGES`, and are the whole module when nothing names them, which
is what `make check`, CI, and a person's own run want. Where the full checks run
here, the harness names them: it hands every check the packages the change
touches, and every package that imports one of them directly or through
others, as `YOYODYNE_CHANGED_GO_PACKAGES`, and the check list passes them on as
`make test CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"` and the
same for `make race`. Once the reviewer approves, the harness runs the list again over the merge
candidate told `./...`, with checks on CI on or off, so the whole suite runs on
this machine before anything is promoted. See
[where the whole suite runs](../configuration/where-checks-run.md#where-the-whole-suite-runs). The
unset-only default is what makes those lines safe to run outside the harness —
the probe a developer runs in its worktree, or your own hand — where the
variable is not set and the whole module is what should run. A developer's
evidence for its change is not that run: it names the packages the change
touches, such as `make test CHANGED_GO_PACKAGES=./internal/config`, or the
named tests, as the developer persona says.
[`scripts/check-scope.sh`](../../../scripts/check-scope.sh) decides what a named list
becomes: the listed packages and only those, with any package the change,
read from Git since its merge base with `main`, touches that the list leaves
out added to them. A file outside every package — the Makefile, a script, the
configuration, a document — widens neither target on its own. The whole module
runs where the harness's own list already names it (a root that is not a Go
module, a change to the module or workspace files, a change to vendored code,
or imports that cannot be read, with the reason on the check's start event),
and where Git cannot say what changed. An empty list runs the whole module when the change
touches such a file other than Markdown, because there are no packages to stand
in for it. For `make race` a file outside every package is left out, and an
empty list over a change made only of Markdown outside every directory holding
Go source runs the race detector over nothing and says so. `make test` always
runs, beside the packages, the tests that read this checkout, which
`DOCUMENT_TESTS` in the `Makefile` names: the doccheck list
[below](#what-a-document-landing-runs-make-doccheck) and every other test that reaches this checkout — the personas, the guides, the
coined-term register, and the Go source some audits read — each by name, so a
change to a guide never runs `internal/orchestrator` whole. They run for every
change, one made only of Go files included, because a change in one package can
fail such a test in a package that does not import it; running them here shows
that before review. Only a change to nothing but the tracker's exports leaves
them out. An empty list over documents alone runs those tests and nothing else.
`internal/composition` finds
every test that climbs out of its package to the top of the checkout and fails
when one is missing from `DOCUMENT_TESTS`, so a new test of that kind is added
there in the same change; one it cannot see is still run by the whole check of
the merge candidate before anything is promoted.

`make race` with neither `CHANGED_GO_PACKAGES` nor `RACE_PACKAGES` named also
skips by itself, saying so and why, when every file changed since the merge
base with `main` — committed, uncommitted, or not yet tracked — is Markdown or
one of the tracker's exports (`.beads/issues.jsonl`,
`.beads/interactions.jsonl`) outside every directory holding Go source.
Anything else, a package's testdata and `go.mod` included, runs it, and so does
a checkout with no `main` to compare with or nothing changed.
[`scripts/race-skip.sh`](../../../scripts/race-skip.sh) makes that decision, the
list naming the whole module goes through it too, and naming `RACE_PACKAGES`, even as
`./...`, runs exactly those packages and bypasses both scripts.
The check
stage as a whole is bounded by `execution.check_stage_timeout`, scaled for
the machine's load;
[what a whole check stage may cost](../configuration/runs.md#what-a-whole-check-stage-may-cost)
is the arithmetic, and [where the whole suite runs](../configuration/where-checks-run.md#where-the-whole-suite-runs)
is the arrangement.

`make test-macos` runs the tests only macOS exercises (the keychain, launchd,
and file system, process and terminal handling). It runs the packages the
Makefile's `MACOS_TEST_PACKAGES` names whole, then each entry of `MACOS_TESTS`,
which names single tests by package and `-run` pattern. Among them are the
two tests that reproduce the developer sandbox under `sandbox-exec`, in
`internal/beads` and `internal/backend/claudecode`, and the test of how the
live sandbox checks are judged, also in `internal/backend/claudecode`, because
the check of `mktemp` is taken only on macOS.
Every test that skips itself off macOS or inside a sandbox has to be in one of
the two lists, because GitHub's Linux machines and a developer run's sandboxed
checks both skip it and this is the one place it runs before landing. A package
is listed whole by default; where running the whole package costs far more than
its few such tests, those tests are named instead, as `internal/orchestrator`'s
one is. A test in `internal/composition` finds every such test in the source —
a test file built only on macOS, a skip inside an `if` comparing `runtime.GOOS`
with `"darwin"`, or a skip whose message says "sandbox" — and fails, naming the
package and the test, when neither list covers it. A package listed by name
passes only when every such test in it is named, and a whole file built only on
macOS, or a skip in a helper rather than in the test itself, is covered only by
listing its package whole.
This repository turns on `execution.ci_checks`, so a run's short local check is
`make fmtcheck`, `make vet`, `make build` and `make test-macos`, and GitHub's
required checks cover the rest; CI runs on Ubuntu and cannot stand in for these.
Off macOS it says so and passes.

`make race-macos` runs the race detector over exactly the packages
`make test-macos` runs whole, the Makefile's `MACOS_TEST_PACKAGES`. It is the
one check `.yoyodyne/config.yaml` runs on main here, in `main_checks`, while
`main_forge_checks` reads GitHub's `race`, `test` and `vet` jobs for main's head
instead of running them on this machine: GitHub's race job already runs the
whole `make race` on Ubuntu for every commit that lands, so what only this
machine can add is the race detector over the code built only on macOS (race
point 4 of
[one owner for each guarantee](../../designs/one-owner-for-each-guarantee.md)).
`execution.heavy_checks` gives it one place of its own to run in, because
`make race-macos` does not count under the name `make race`.
Off macOS it says so and passes, and told `YOYODYNE_FAILING_TESTS` it runs only
those tests, as `make race` does. A test in `internal/composition` fails if its
packages stop being that list.

`make getting-started` is deliberately not one of the declared checks. It runs
[`scripts/walk-getting-started.sh`](../../../scripts/walk-getting-started.sh), which
executes the
README's "Getting started" against a throwaway Python project — its own scratch
repository and state directory, removed when it exits — and asserts what each
step is documented to do. It is the check on a change to the README's install or
getting-started sections, and it is a check a change must pass to merge rather than a habit: the
`getting-started` job in [`.github/workflows/ci.yml`](../../../.github/workflows/ci.yml)
installs `bd` — at [a pinned version this repository
owns](the-tracker-ci-pins.md#the-tracker-version-ci-pins) — and runs this target on every pull
request [but one that changes only governed
documents](#what-github-skips-for-a-documents-only-change). On a machine with no `bd` at all, the walk fetches that same pinned
release itself, from [the one home Beads has](https://github.com/gastownhall/beads)
into its scratch root, so a fresh machine and CI install the tracker from the
same place; a machine that has `bd` walks with the one it has.

The harness runs it too, for the changes that can break it, once
`.yoyodyne/config.yaml` names it under `path_checks`:

```yaml
path_checks:
  - command: make getting-started
    paths: scripts/walk-adoption.paths
```

The walk was called `adoption` until it was renamed for the README section it
walks. This repository's own `.yoyodyne/config.yaml` still names it
`make adoption`, which the Makefile keeps as another name for
`make getting-started` until a person changes that file, and the paths list
keeps its old name, `scripts/walk-adoption.paths`, for the same reason.

It stays out of
`check`, which every run applies to every change, because most changes touch
nothing the walk vouches for and the walk is a build and a scratch project
every time. Instead it is a [path check](../configuration/runs.md#checks-a-change-runs-only-when-it-touches-what-they-vouch-for):
[`scripts/walk-adoption.paths`](../../../scripts/walk-adoption.paths) is the one
place the paths it vouches for are declared — the README, the walk itself, the
Makefile and module files, and the program under `cmd` and `internal` less its
tests and test fixtures — and a run whose change touches any of them runs
the walk after the declared checks, as a further check whose result
the review is shown. A change touching none of them, a document elsewhere or a
test, does not pay for it, and a change that edits the list runs the walk
whatever the edited list says. Without that entry, a change to what
`yoyo status` prints can pass every check the harness runs and turn `main` red
for whoever merges next, because the only thing that runs the walk is the
forge; two changes have done exactly that.
The harness's checks run outside any agent's sandbox, so the `bd` and the
network the walk may need are the machine's own, and it walks in about thirty
seconds.
It needs no provider unless you pass `WALK_PROVIDER=1`, and it names any claim
it could not exercise rather than passing over it. It does need a scratch root
outside every git repository, which `$TMPDIR` and `/tmp` are on an ordinary
machine: the throwaway project lives under that root, and `bd init` in a project
inside another repository discovers that repository's tracker remote and tries
to clone it over the network. A `TMPDIR` pointing into a repository — an agent
run's scratch directory inside the `worktrees` folder of a repository's Git
directory is the case this came from — is
refused up front, naming the enclosing repository, rather than dying at the
tracker step with nothing in the log.
The walk clears every `BEADS_` and `BD_` variable it was started with, so its
`bd` commands reach only its own scratch projects, and a `bd` command that fails
prints `bd`'s own message and a `FAIL:` line and ends the walk.
[`scripts/walk-getting-started-output.md`](../../../scripts/walk-getting-started-output.md) is the
last recorded walk, kept from the README split as a readable record of what the
walkthrough actually prints; CI is what re-runs it now, so the file is a
snapshot rather than the evidence anything rests on.

`make validate-machine-home` is the walk's sibling for the machine home, and
the validation project. It runs
[`scripts/validate-machine-home.sh`](../../../scripts/validate-machine-home.sh)
against fresh Git repositories holding none of the harness's files, each
started under a home directory of its own inside a temporary root it removes on
exit, so the real `~/.yoyodyne` is never read or written. It asserts the seven
checks the validation project's work item records from the architect's ruling
on validating the machine home: home layout, first start, second clone, moved
clone, old home only, migration by `yoyo home migrate`, and the companion intent
repository,
printing each check's number and name as it passes or fails, and then records
what it measured of first use: when the empty repository was made, the
decisions asked of the person, with brief and goals approvals listed apart, and
every setup failure with its message and whether the next step it names was
tried. A measurement it cannot take is recorded as not taken, with the reason,
never as zero: the time to the first independently reviewed change integrated
needs a provider and a forge, and the script reaches neither.
`VALIDATION_RECORD=<file>` keeps a copy of those measurements. It exits non-zero
when any of the seven checks fails. Check 7 proves less than the design's
wording, and prints where: `yoyo init --external --intent` keeps the governed
homes in the intent repository and nothing in the project's, the intent checks
pass on what init wrote and refuse a deliberately broken goals document, and
the harness's own document route lands a decision record in the intent
repository's target branch through real worktrees, the real intent checks and
the real run store, with a record naming the intent commit and project commit.
The independent reviewer there is scripted, because the script has no
provider, so it does not show that a provider reviewed the document; the
refusal of a run's write into a governed home without a grant and the
worktree's exclude file need a developer run, and are printed as not taken
with the reason while the rest of the check runs and counts. A run in flight,
and that landing, are driven by
[`scripts/validationfixture`](../../../scripts/validationfixture/main.go) through the
harness's own run store; the lease it holds for a run in flight lasts at most
two minutes. Like the
walk it needs a scratch root outside every Git repository. CI does not run it
yet, because checks 1, 5 and 6 fail on behaviour the harness does not have yet,
and a job that failed on every pull request would stop every change; the job
joins `getting-started` in [`.github/workflows/ci.yml`](../../../.github/workflows/ci.yml)
once those checks pass. [The machine home design's own
validation](../../designs/machine-home.md#validation) numbers and scopes its checks
differently, and two of them are not covered here: its check 5, `yoyo project
bind --replace` and `yoyo project rename` with a committed id that does not
read the new name, and its check 6, the supervisor moving the state by itself,
with `moving.json`, the drain limit, a supervisor stopped before or during the
move, and a failing step undone.

`scripts/twofactory/validate.sh` is the validation for working alongside other
contributors ([the design](../../designs/working-alongside-other-contributors.md),
build item 14). [The script](../../../scripts/twofactory/validate.sh)
sets up two harness homes on one machine, each with a machine identity of
its own and its own clone of one throwaway bare remote, inside a temporary root
it removes on exit, with `HOME` pointed there so the real `~/.yoyodyne` is never
read or written. The checks are the Go test in
[`scripts/twofactory`](../../../scripts/twofactory/twofactory_test.go), which drives
the harness's own claims, pipeline, scheduler, forge check and status line, with
the stand-in forge the harness's own tests use in place of GitHub. It prints
each check's number and name as it passes or fails: an item waiting for a person
names its pull request, closes on merge and goes to the Lead Product Manager
when closed unmerged; requested changes start a repair round and an ordinary
comment reaches the development manager's list; each run records the target it
started from and whether it was fetched; a conflict while bringing a pull
request up to date is a repair round under its own limit; at the limit on
waiting pull requests no new work starts and the status line names them; two
factories racing for one item, exactly one claim push succeeds; a claim
unrenewed for two hours is taken over naming the earlier holder; and, once their
pieces land, reports and their handling travelling between factories, one
directive from one Slack reply, repair budgets shared across factories, a spend
whose push fails not acted on, and the team pause. A check whose piece has not
landed is reported as not yet built, naming the work it waits on, and counted
neither passed nor failed; when that piece lands, its check is written in
`scripts/twofactory` and the line naming what it waits on goes. It exits
non-zero when any check fails. Run any other way, the Go test skips, so
`make test` keeps it compiling without running it. It stays out of `check`
because it takes a minute or two and vouches for the team-mode work only, and
CI does not run it yet.

`scripts/teambranch/validate.sh` is the validation for integrating to a local
branch ([the design](../../designs/integrating-to-a-local-branch.md), piece 6). [The
script](../../../scripts/teambranch/validate.sh) takes items through the whole flow
against a scratch Git repository with `execution.upstream_branch` set, asserts
every line under "What a reviewer can check" in that design, and fails if any
step does not happen. It needs no outside account and no network: the checks are
the Go test in [`scripts/teambranch`](../../../scripts/teambranch/teambranch_test.go),
which drives the harness's own pipeline, forge check, update of the target
branch, landing hold and run store over real Git, with the stand-in forge,
tracker and provider the harness's own tests use, in a temporary root it removes
on exit and with `HOME` pointed there, so the real `~/.yoyodyne` is never read
or written. It prints each step by number and name as it passes or fails.

Steps 1 to 8 follow one item from its start to its closing, in order: it runs
and lands on the project's own branch and not the team's; it is left open,
waiting for the team's merge, with its developer slot freed, the status line
saying so, and asking for it to run again starts nothing; the pull request
into the team's branch is refused where it is wrong and recorded where the forge
confirms it; requested changes on it reach the development manager's list naming
the item and start no run; the pull request still open leaves the item waiting;
the team's branch moves and the target branch gains one merge that passed the
checks and the independent review, with the status line saying when the target
branch was last brought up to date; the team merges the pull request and the item
closes naming the merge commit; and nothing is left waiting afterwards. A step
that fails stops the ones after it, which are reported as not run.

Steps 9 to 17 are cases of their own, each against a project of its own, so one
failing hides no other: with the team's branch unset an item closes when it
lands; an item depending on a waiting item starts on the same target branch and
one depending on any other open item does not; naming an item whose landing
commit is not among the pull request's commits is refused unless it is marked
unverified; a pull request closed without merging gives its items back to the
Lead Product Manager with the change kept; an item that lands while the pull
request's head is the target branch is added to its record with a note; squash
merging closes the items although the merge commit does not hold their landing
commits; a conflict while bringing the target branch up to date reaches the
development manager's list naming the path and the item, while landing carries
on and she is not told twice; and with a landing hold set nothing lands while
the run's checks and review finish, and landing resumes when the hold expires
with nobody releasing it (step 16); and a comment on a line of a file reaches
the development manager's list naming the items whose landed commits touched that
file and not the others, while an ordinary comment names none and no run starts
(step 17).

Step 18, the development manager's decision to repair an item whose run has
ended, tracks an item to a pull request, puts a line comment on it, records her
decision against that entry, and carries it out: a new run of the item, whose
selection names the decision and the entry, lands on the target branch, the
earlier run stays ended as integrated, the item stays waiting for the team's
merge, and the tracked pull request picks the new landing commit up; asking for
the same entry again is refused as already answered and spends nothing. A step
whose piece has not landed is reported as not yet built, naming the work it
waits on, and counted as neither passed nor failed; none is at present. The script exits non-zero when any step fails or is not run, and
zero otherwise. Run any other way, the Go test skips, so `make test` keeps it
compiling without running it. It stays out of `check` because it takes from half
a minute to two minutes, depending on the machine's load, and vouches for the
work on the team's branch only, and CI does not run it yet. Its last recorded
result was eighteen steps passed.

`scripts/director/validate.sh` is the validation for the director
([the design](../../designs/director.md#what-a-reviewer-can-check), piece 9).
[The script](../../../scripts/director/validate.sh) builds `yoyo` from the
checkout and sets up two throwaway factories, `shop` and `mill`, in a machine
home inside a temporary root it removes on exit, with `HOME` pointed there so
the real `~/.yoyodyne` and `~/Library/LaunchAgents` are never read or written.
Each factory is a real project bound to a Git repository of its own and run by
that build, and each has a launch agent naming a stand-in for its binary: the
stand-in passes every command to the build unless a check has told it to
answer one differently, such as a running supervisor, a provider nobody is signed in
to, a command that never answers or a release being cut, and every wait in it ends by
itself. The checks are the Go test in
[`scripts/director`](../../../scripts/director/director_test.go), which runs the
director's own commands and code against those factories and prints each of the
thirteen lines under "What a reviewer can check" by number as it passes or
fails. Two of them drive code rather than a factory: `yoyo item live`'s answers
under each release setting are judged by the harness's own judging code, with a
real live check script and the landing and a person's record given to it, since
neither factory has landed anything; and the Lead Product Manager's handling of
the director's request is recorded through the factory's own report store, as
her conversation records it. No provider is called and nothing leaves the
machine. It runs on macOS only, because the director reads a factory's binary
from its launch agent only there, and exits non-zero when any check fails. Run
any other way, the Go test skips, so `make test` keeps it compiling without
running it. It stays out of `check` because it takes about half a minute and
vouches for the director only, and CI does not run it yet. Its check of the AI
director reads every factory's own `yoyo status --json` before comparing the
files, as a turn reads them when it opens, and leaves out of the comparison
only each factory's `tracker-calls` folder, where that command logs its tracker
calls. Its last recorded result, at 13:06 PST on December 23, 2026, on main at
commit 75556846 with this validation added, was thirteen checks passed and none
failed; the change that has every AI director turn read the factories first
(yoyodyne-f2krl) was not yet on main, so its reads were the ones this check
makes itself.

## What a document landing runs: `make doccheck`

A design, a decision, or the goals a role writes in conversation lands through a
run of its own that changes nothing outside the governed homes —
`docs/product`, `docs/designs`, `docs/decisions` and its invariants, with each
home's `README.md` — and that run applies this project's
[document checks](../configuration/runs.md#the-document-checks) in place of the four
above. Here those are `make doccheck` and nothing else: the tests whose result
depends on those homes, or on the documentation the Lead Product Manager is
shown as what the product ships, and none whose result does not. `make race` is
not among them, because a change made only of Markdown in those homes cannot
introduce a data race, and the race detector would run the same tests again
several times slower.

| Package | Tests | What they read |
| --- | --- | --- |
| `internal/terms` | all | the governed documents and the guides, held to [the register](../../terms.md) of coined terms |
| `scripts/vocabulary` | all | the vocabulary inventory the terms check reads, beside the register |
| `internal/doclink` | all | every Markdown link and `#fragment` in the repository, the governed documents' among them; every repository path written in code formatting in the README, the docs folder's own README, the part descriptions and the guides in `docs/guides`; and the selection rules three guides list |
| `internal/artifact` | all | the artifact loader, and this repository's homes through it |
| `internal/conformance` | all | the release-readiness assessment, which reads the artifacts, invariants, and goals |
| `internal/cli` | `TestThisRepositoryDocumentTreeHolds`, `TestThisRepositoryOwnArtifacts…`, `TestThisRepositoryOwnInvariantsAreAllReadByTheLoader`, `TestThisRepositoryOwnOperatingRulesLoadAsAnArtifact`, `TestThisRepositoryOwnGoals…`, `TestEveryWrappedGoal…`, `TestEveryDuplicatedGoalIdentity…`, `TestTheSetupSkillIsReachableFromTheReadme`, `TestTheOperatorQuestionsSkillIsReachableFromTheReadme`, `TestTheEpicModeSkillIsReachableFromTheReadme` | every artifact and invariant in the homes as the loader reads them, their chain and owners, and the goals; the document tree check; and the README |
| `internal/goal` | `TestYoyodynesOwnArtifactsLoadAndItsGoalsAreReadFromThem`, `TestNoDocumentUnderDocsCarriesIdentityOutsideAConfiguredHome` | the goals read from the artifacts, and every document under `docs` for identity outside a home |
| `internal/invariant` | `TestThisRepositorysInvariantsHomeLoadsWithNoGapToReport` | `docs/decisions/invariants` |
| `internal/doctor` | `TestThisRepositoryReportsItsOwnArtifactHomesDocumented`, `TestTheIndexesThisRepositoryCarriesAreNotReadAsGovernedDocuments` | each home's `README.md`, and the homes loaded around them |
| `internal/contextbundle` | `TestShippedDocumentationNamesDocumentsThisRepositoryHas`, `TestShippedDocumentationFitsTheBriefingBesideEverythingElse`, `TestARoleBriefingOnThisRepositoryNamesTheOverview` | the shipped documentation's size against its ceiling, `docs/product` beside it in the briefing, and that a role's briefing names and carries `docs/overview.md` |
| `internal/composition` | `TestThisRepositoryIsAllAccountedFor`, `TestShippedDocumentationNamesEveryGuideInTheListedFolders` | every file the repository carries, the homes' included, held to a content class, so a file in a home that is not Markdown is caught; and `product.shipped_documentation` in `.yoyodyne/config.yaml` naming every Markdown guide under `docs/guides/work`, `docs/guides/providers`, `docs/guides/configuration` and `docs/guides/documents`, and nothing that does not exist |
| `internal/beads` | `TestEveryBeadsHomeThisRepositoryNamesIsTheCanonicalOne`, `TestTheReadmeAndTheInstallScriptAgreeOnTheBeadsHome`, `TestTheDocumentsStateTheRemedyDoctorPrints` | every file the repository tracks, the homes' included, for the address of the tracker's home; the README and `docs/guides/setting-up.md` |
| `internal/orchestrator` | `TestNonGoFixtureVerifiesTheLanguageAgnosticInvariant`, `TestThisRepositoryDeliversThePromotionInvariantToEveryRoleThatCouldBreakIt`, `TestRunAgainstAProjectRepositoryWithNoneOfTheHarnessFiles` | a sentence of `docs/designs/v1-harness-design.md`, and the one-promotion invariant under `docs/decisions/invariants` |
| `internal/orchestrator/scheduletests` | `TestTheReliabilitySlotPullsReliabilityWorkFirstAndFallsBackWhenNoneRemains` | the developer-slot example in `docs/guides/configuration/scheduling.md` |

The `DOCCHECK_TESTS` list in the `Makefile` is where they are named, by package
and `-run` pattern, and it is the only list:
`.yoyodyne/config.yaml` names the target rather than repeating it. Every entry
runs even after one fails, so a landing hears of every test its document broke,
and the target fails if any did. `internal/composition` fails when a name there
matches no test in its package, because `go test -run` passes when its pattern
matches nothing.

**A new test that reads the governed homes or the shipped documentation is
added to that list in the same change**, and to the table above. A test missing
from it still runs in every ordinary run's `make test`, so it is found, but only
after a document that breaks it has landed. Everything else GitHub runs on a
pull request — the build, the release archives, the release and install
scripts' suites, and the getting-started walk — works on this repository's code
or on scratch projects of its own, so a document landing that passes `make doccheck`
does not then fail there on account of its document.

### What GitHub skips for a documents-only change

A pull request made only of governed documents passes every GitHub job without
running the job's checks. Every job in
[`.github/workflows/ci.yml`](../../../.github/workflows/ci.yml) starts with the same
step, which asks GitHub for the paths a pull request or merge group changes and,
when every one is a Markdown file under `docs/product`, `docs/designs`,
`docs/decisions` or `docs/parts`, skips the job's other steps, so the job passes at once and the
required checks are there for the merge. Anything else, a push to `main`
included, runs every job in full. It is a first step rather than a path filter
on the workflow because a filtered workflow never starts, which leaves a
required check missing and the pull request unable to merge.
`scripts/ci-documents-only-test.sh`, run by `make test`, runs that step against a
stub of GitHub.

## What a checkout needs besides Go

**Node**, for the dashboard. The page is drawn by its own script, which a Go
test cannot run, so its only behavioural evidence is
`internal/dashboard/testdata/render.js` running that script under Node against
the fixtures and the result being held to the renders under
`internal/dashboard/testdata/renders`. A machine without Node produces none of
that, so `make test` **fails** there rather than skipping:

```text
--- FAIL: TestThePageRendersEverySectionInEveryState
    node is not on the PATH, so the page's script was never run and the renders
    under testdata/renders were never compared …
```

Install it — `brew install node` on macOS, your package manager elsewhere — and
`yoyo doctor` says so too, under `node`, before a check has to.

The fixtures say every moment in their sentences in Pacific time, as the
read model says one in its reader's zone, and a standing read back is held to
the sentences its records derive. So the dashboard's Go tests and the sample
data server read them in `America/Los_Angeles` whatever the machine's zone
(`internal/dashboard/zone_test.go`, `internal/dashboard/fixtureserver/zone.go`);
a fixture edited by hand writes its moments in that zone too.

**An environment that deliberately has no Node declares it**, in
`YOYODYNE_NODE_UNAVAILABLE`, whose value says which environment that is; the
render test then skips, quoting the declaration, and the fixture-shape and route
tests hold as they always did. Nothing in the harness sets it, and nothing here
sets it today — the machine the checks run on has Node — so it is there for a
container or a sandbox somebody builds without one, and setting it is that
person saying so. Nothing else skips, because the whole point is that a machine
that simply never installed Node stops reading as a green run — which is what
`make test` printing the render test's own line, after the suite, is there to
make visible either way:

```text
--- PASS: TestThePageRendersEverySectionInEveryState (3.36s)
```

Go and Git are the rest of it, and `bd` for the tracker; `make check` and
`yoyo doctor` between them name anything missing.

## Running the dashboard's browser tests

The render tests above run the page's script against an imitation of a
browser, so they never load the stylesheet or lay the page out. The browser
tests under `internal/dashboard/browser` open the real page in Chromium, with
no window, at two sizes: a desktop window 1440 by 900 pixels and a phone window
390 by 844 pixels with a touch screen. One file, `tests/document-page.spec.js`,
sets its own two sizes instead, as below.
[The design](../../designs/dashboard-design.md#browser-tests) says what they check and why.

They use Playwright Test, pinned at exactly 1.56.1 in that folder's own
`package.json`, with no lock file, and their packages live in that folder's
own `node_modules`, which Git ignores. Install them once in your checkout, and
again whenever `package.json` changes:

```sh
cd internal/dashboard/browser
npm install --no-package-lock --ignore-scripts
npx playwright install chromium
```

The second command installs the one Chromium build that Playwright release
was made for, outside the checkout. Then, from the top of the checkout:

```sh
make dashboard-browser              # every test, in both windows
make dashboard-browser-ready        # the readiness test alone, in the desktop window
make dashboard-browser-one-process  # every test, in both windows, Chromium as one process
```

Playwright's setup (`setup.js`) builds the sample data server,
`internal/dashboard/fixtureserver`, with the `go` the Makefile uses, starts it
with `-json` and `-scenario` for the samples the tests open, and stops it when
the tests end; the server also stops when the setup's process closes its
standard input, so a killed run does not leave it serving. Each test puts the
sample's token in the page's local storage before the page loads, as a person
who entered it once would have it. Nothing they write lands in the checkout:
the built server, Playwright's results and any screenshot of a failure go to
`$YOYODYNE_TEST_SCRATCH/dashboard-browser` where the harness sets that folder,
and to a new temporary folder anywhere else.

One file, `tests/onedashboard.spec.js`, opens the one dashboard's page
(`internal/machinedash/assets`) rather than a factory's. Its tests of the
token need no sample: each serves the page's files from the checkout and
answers its readings itself, so it can refuse a token or change the token it
accepts as a restart would. They check what the page says when it asks for a token on a first visit, after a
token typed in is refused, and after a kept token stops working because the one
dashboard restarted. Its last test opens the `one-dashboard` sample, which is
the `work-items` sample behind a real one dashboard as its factory `yoyodyne`
(`internal/dashboard/fixtureserver/onedashboard.go`), and follows the front
page's link to every work item there.

The saved samples are short, and a list that never shortens looks fine with
three rows, so the server also offers a `long` sample, built when it starts
rather than saved (`internal/dashboard/fixtureserver/long.go`). It repeats the
busy sample's entries with new identifiers until every list the main page
draws as rows holds at least 50 entries, and the merge queue 60 with a third
handed back; some repeats carry a 240-character title or an unbroken path of
more than 80 characters, and each repeat's times move back, so the sample spans
several days. It also carries epic mode with the three open epics of
`testdata/fixtures/epics-cards.json`, so the Open epics section is on it too.
The readiness test runs on it as well as on the `quiet` sample.
Its Go tests hold every list to its length, and hold every list of the standing
the page's script reads to being lengthened or named in `longExempt` with the
reason it is never long, so a list the page starts drawing cannot stay short
unnoticed. Run `go run ./internal/dashboard/fixtureserver -scenario long` to
look at it in your own browser.

Two more samples are the quiet page with the standing's epics replaced: `epics`,
in epic mode with the open epics of `epics-cards.json`, and `goal`, in goal
mode.

Besides the readiness test, these checks run. The first four run in both
windows, each as one test for each list or section so a failure names what it
found:

- `tests/order.spec.js`: on the busy sample and on the long sample, the main
  page's sections appear in the order `sections.json` lists, by each heading's
  name without the count some headings carry, and the long sample shows every
  section the file lists. The file records the order the dashboard page
  design pass sets; a change that reorders the page changes it.
- `tests/folding.spec.js`: on the long sample, every list `lists.js` names has
  one button in its heading carrying `aria-expanded`, which folds and unfolds
  its rows and opens no pop-up.
- `tests/rows.spec.js`: on the long sample, no list shows more than 10 rows on
  load, and a longer one has a "Show all N" button that shows the rest.
- `tests/fit.spec.js`: on the long sample, the page does not scroll sideways
  and nothing in its header or in any section reaches past the window's right
  edge.
- `tests/documents.spec.js`: on the `documents` sample, whose reading is
  `internal/dashboard/testdata/fixtures/documents-tree.json` and whose one
  document's text is under `testdata/fixtures/documents`, the Design Documents
  page's tree. It checks the summary of how much needs work; that branches
  open and close with their caret and start closed below level 1; that each
  line shows its built value, then its state, then its size against its
  limit; the filter and the switch for only what can be worked now; that each
  name links to `/documents/<id>` in a tab of its own, with nothing on the
  page cancelling a click made with Cmd, Ctrl or the middle button; that the
  page at that address shows the document's header and text and the commit;
  that an id naming no document gets the answer for a path the dashboard
  does not serve; and the switch between the formatted text and the text as
  written. That last test asks the page whether the build carries the
  Markdown library. Where it does, it checks that the page opens Formatted,
  with headings, lists, a table, code and links drawn; that HTML in the text
  is shown as text and never run; where each kind of link leads; and that the
  switch changes to Raw, keeps `?view=raw` across a reload, and changes back.
  Where it does not, it checks that the page shows Raw and says the formatted
  view is not available. These run in both windows, except the test that clicks a
  name with Ctrl or Cmd held and follows the new tab: it runs only in the desktop
  window, and only in `make dashboard-browser`. In the one-process run it is
  skipped, because Chromium as one process closes when a second page opens,
  so it is counted as skipped there and not as run.
- `tests/epics.spec.js`: on the `epics` sample, in both windows, the Open
  epics cards: an epic with work running shows its bar, its counts and the
  members running now by title; an epic with everything done is a short card
  whose long history is folded under one control until opened, each list in
  it showing 10 rows before its Show all; an epic waiting on the operator says
  so in words and lists his waits first; the section sits straight after
  Waiting on you with one card for each open epic in the read model's order,
  and the header names no epic. On the `goal` sample, the page shows no cards.
  The last test checks the layout: cards side by side, at most three to a row
  and each about 45 to 75 characters wide, in the desktop window, and one
  column in the phone window.
- `tests/empty-sections.spec.js`: in both windows, on the `quiet`, `busy` and
  `goal` samples, the line at the foot of the main page naming the sections with
  nothing in them: which it names, which keep their place, a section leaving and
  returning without a reload, and what a screen reader and the keyboard meet.
- `tests/work-items.spec.js`: in both windows, the work items page's rows,
  filter and search.
- `tests/page-style.spec.js`: in both windows, that Waiting on a decision has
  its content under its heading, in the colour other sections use, and the
  line saying a page is reading keeps its look; that, in the light and the
  dark colours, every link on a document's page is the dashboard's blue and
  underlined, and every box to write in there has the dashboard's style and
  ordinary text; and that the Design Documents, backlog and delivery pages say
  when they were read in the reader's zone, named, with no seconds.
- `tests/document-page.spec.js`: on the `documents` sample, the page for one
  document read as the product's specification, against section 7 and the two
  rules of section 8 of
  [the owner document page design](../../designs/document-tree-as-the-specification.md).
  Every test but one runs twice, at 1366 by 850 and at 390 by 844 pixels, the
  sizes the design names; the desktop project runs both, and the phone project
  skips them, since it would only repeat them. The one other test runs once, in
  the desktop project at its own window size, because what it checks does not
  depend on the size. The tests open the sample's design and `sample-goals`, a
  goals document kept under `testdata/fixtures/documents` for its agreed Goals
  section, and the one run once opens all five documents kept there. It checks the text's size, line height, measure and
  contrast and its three heading sizes; the Agreed mark; the lines about the document set
  apart from its text; that only the selected
  passage shows its small button and no passage is named by its address, with
  Tab and Enter selecting; the menu of actions, by a right click and by that
  button, and where the browser's own is kept; the tree, each name
  indented under its parent, in title order and wrapped under itself, and the
  button that hides it and is remembered; the folding tree with the read
  model's counts, the same as the Design Documents page's, and each problem
  with who fixes it; the stage and the check against
  the code in words; search; a copied link and the return to the passage last
  read; the thread, the graph with its list form, and editing in place, each
  opened and closed by keyboard; asking about highlighted words, by the
  button Tab reaches and from the menu; each sidebar's width, by drag and by
  keyboard, its limits and that it is remembered; the button that hides the
  conversation, and an answer said on it; passages marked Thread and opened by a
  click; and a highlight over several
  passages sent whole about the passage it starts in; that a click never drops
  or misdirects unsent words; an answer in three parts, each
  shown as it arrives, with the indicator on from sending until the whole
  answer has ended; that a question for the owner opens the impact panel, its
  buttons in view; that no sidebar's button lies over words; Changes and Conflicts, opened and closed by
  keyboard, Changes also while its history is still being read and Conflicts
  also where none is recorded, drawn from the sample's records and never headed
  as an example, each entry with a passage opening it in place, selected and in
  view, what was marked as seen kept over a reload, and the kinds of conflict
  nothing checks said as not checked; the impact, outcome, delivery and verification panels,
  each opened and closed by keyboard beside the passage it quotes, every
  outcome and state in its own words, and nothing but passing evidence called
  verified; that every area drawn from the example file
  carries its heading; that an action there sends no request; that a first
  reading still under way is said as loading and turns into the document
  without a reload, while a reading that failed is said as an error; that the
  side panels' plain notes are not drawn in the problem colour; that the
  thread sets your messages and hers apart by side, rule and colour, also with
  forced colours; that replies, passage marks and the count of what waits on you
  update without a reload, and a changed text is offered in words without moving
  what is read or covering the message box, on Playwright's clock; that those
  readings leave an opened work item, a half-written reason and the focus
  alone, keep what was last read when one fails, say when the token is
  refused, and stop while the tab is hidden; and, in the
  test run once, that for every one of those five documents the page's
  passages, by address, order and Agreed mark, are the ones
  `/api/documents/<id>` names, including those around the code block, table
  and nested list in `documents-pass`.

`lists.js` says how each test finds a list (the part of the page it sits in,
its heading, and its rows) and how many entries the long sample gives it, so a
change that moves a list or its heading changes it there.

Every check must pass on the page as it is. No browser test is marked as
expected to fail on `main`: `internal/dashboard/browsermarks_test.go`, run by
`make test`, fails, naming the file and line, on any entry in a spec's `marks`
or any direct call to Playwright's `test.fail` under
`internal/dashboard/browser/tests`. A new check that today's page fails lands
in the same change as the fix that makes the page pass it; where that fix is
more than the change should carry, leave the check out and report the problem
with the check it would add, so both are admitted as work of their own. A check
is never skipped or deleted to make the suite pass. Each spec may keep its
empty `marks` and the helper that applies them, so a mark can be used on your
own branch while you work, as long as none is left when the change is handed
over; a mark naming no test stops the spec from loading.

Where Node, the packages, or Chromium is missing, each target prints a line
starting `yoyo check could not run:` naming what is missing and the command
that installs it, and exits non-zero. The harness reads that as a check that
could not run rather than one that failed, so it spends no repair attempt.

A run that checked nothing fails. The tests' own reporter, `count.js`, ends
every run with a line saying how many tests ran and how they ended, then one
such line for each sample a test opened, and one for tests that ended before
opening any sample, such as a test whose browser did not start:

```
dashboard browser tests: 109 tests ran: 109 passed, 0 marked as expected to fail and still failing, 0 failed, 1 skipped
  on the busy sample: 2 tests ran: 2 passed, 0 marked as expected to fail and still failing, 0 failed
  on the documents sample: 11 tests ran: 11 passed, 0 marked as expected to fail and still failing, 0 failed
  on the long sample: 95 tests ran: 95 passed, 0 marked as expected to fail and still failing, 0 failed
  on the quiet sample: 1 test ran: 1 passed, 0 marked as expected to fail and still failing, 0 failed
```

Where no test ran, or the browser did not start or closed under a test, it
prints a line starting `the dashboard browser check failed:` naming the cause,
and the run fails even where Playwright would have passed it: a test marked as
expected to fail would otherwise count a browser that went away as the failure
it expects. In the one-process run described below, Chromium not starting or
closing says nothing against the change, so there the reporter prints a line
starting `the dashboard browser run could not start Chromium as one process:`
where Chromium would not start that way, and fails only a run in which no test
ran. Only each test's last attempt counts, so a test tried again with
`--retries` that passed is counted as passing. The reporter also writes how
many tests ran to the file the Makefile names in `DASHBOARD_BROWSER_COUNT`, and
each target fails with the same opening words where the tests exit zero
without writing a number above zero there, so a run whose reporter never ended
cannot pass either. Like any check's output, all of it, Playwright's list of
tests included, is kept in the run's event log,
`runs/<run>.events.jsonl` under the product's folder in the harness's state
directory. Where the browser tests run as a check and pass, the run record
keeps their closing lines, the count lines among them, in
`checks_passed.ran`; where they run as the test of the environment that
provides a browser, the record keeps their last 200 lines with that test's
result, passed or not
([what a run keeps of a check's output](../configuration/runs.md#what-a-run-keeps-of-a-checks-output)).

`internal/composition` holds all three targets to that, over a stand-in
`node`: missing tools as a check that could not run, and tests that exit zero
having run none, or without saying how many ran, as a failure. It holds the
one-process target alone to starting the tests with
`DASHBOARD_BROWSER_ONE_PROCESS` set to 1, and holds
`scripts/dashboard-browser.paths` to choosing the tests for a change to
`internal/dashboard`, to the one dashboard's page under
`internal/machinedash/assets`, or to the list itself, and for nothing else.

**A developer may run them as one process, as its own evidence; the harness's
run decides.** Chromium will not start normally inside the developer's
sandbox, because it cannot create the socket file it makes as it starts, but
started with its `--single-process` option it does.
`make dashboard-browser-one-process` runs every test in both windows with
`DASHBOARD_BROWSER_ONE_PROCESS` set to 1, which is the only thing that makes
`playwright.config.js` add that option. A developer whose change touches
`internal/dashboard` runs it before submitting and records the result as its
own evidence. Chromium as one process closes when a second page is opened in
the same browser, and Playwright opens a new page for every test, so in this
run alone `playwright.config.js` has each worker keep one page for all its
tests: Playwright's context reuse sends the page to `about:blank` and clears
its cookies and storage between tests instead of opening another. A test that
fails still ends its worker, and the next test starts a new browser. So every
test that fails here is one the change is answerable for, and the target
fails, naming it. At the end, `oneprocess.js` prints how many tests ran and
how many failed, says that the page was kept, and names apart any test that
still ended with `Target page, context or browser has been closed`. Such a
test means keeping one page stopped working, most likely after a Playwright
upgrade, and says nothing about the change; it spends no repair attempt
([the design](../../designs/dashboard-design.md#browser-tests)).

The run that decides a
change is the harness's, where it runs its own checks outside that sandbox,
once `.yoyodyne/config.yaml` names them: as the path check
`make dashboard-browser` over `scripts/dashboard-browser.paths`, and as the
test of the environment that provides a browser, with
`make dashboard-browser-ready` as its readiness check. That configuration, and
the installs on this machine, are the operator's, and
[the design](../../designs/dashboard-design.md#browser-tests)
says what that configuration holds.

## Which Go version the checks use

Every Go target in the Makefile — `build`, `test`, `race`, `vet`, `test-macos`,
`race-macos`, `doccheck` and `codex-resume` — runs on the Go version `go.mod`
names: its `toolchain` line where it has one, and its `go` line otherwise. That
is the version GitHub's checks install (`go-version-file: go.mod`), so a change
cannot pass here on a newer Go and then fail there on the difference. The
Makefile does it with Go's own toolchain selection, by exporting `GOTOOLCHAIN`
set to that version, and its `toolchaincheck` target prints the version used
before anything else runs:

```
Go checks run on go1.25.0, the version go.mod names.
```

Go fetches that version into its module cache the first time it is asked for
it, which needs the internet and a writable module cache. The harness's own
checks have both. An agent sandbox has neither, so inside one, until the version
has been fetched on the machine, the Go targets stop at once with the line the
harness reads as a check that could not run, carrying Go's own reason, rather
than building or testing on another version. Running `go version` once outside
the sandbox, with `GOTOOLCHAIN` set to that version, fetches it; after that a
sandbox only reads it.

A `GOTOOLCHAIN` you set yourself is kept. `GOTOOLCHAIN=local make test` runs on
this machine's own Go, and the check says which version that was beside the one
`go.mod` names. A Go command you run directly, such as a focused `go test`,
is not run through the Makefile, so it uses this machine's Go unless you set
`GOTOOLCHAIN` for it too. `gofmt`, which `make fmtcheck` runs, is this machine's
own.

## Where the build cache goes

The Go toolchain writes what it has compiled to `$GOCACHE`, which defaults to a
directory under your home. Every command above needs it before it compiles
anything, so an environment that does not grant writes there fails all four
checks at setup — `operation not permitted` on a path, and no mention of a cache
anywhere in the message — which reads as a broken toolchain rather than as a
directory nobody granted. An agent sandbox is exactly such an environment: a
writable worktree and `TMPDIR` do not grant a cache under the user's home.

The harness sets `GOCACHE` for every run it makes, and for every check it runs
itself, to the folder `cache/go-build/` in the harness's state directory, the
same directory that holds each run's `scratch/<run id>/` folder. It is outside
every working tree, so it is never untracked content in anybody's checkout, and
outside the repository's `.git` directory, so a git server a project declares,
which reads the whole of `.git` before it answers each call, does not read the
cache ([the decision](../../decisions/shared-build-cache-outside-git.md)).
Every worktree shares it, so a run's own execution probe and the checks the
harness then applies to its change compile against one cache rather than two.
`internal/execution/gocache.go` names the folder and makes it through the
confined writer before a developer is granted it or a check is run, and the
supervisor holds it under `execution.build_cache_limit_gib`
([the design](../../designs/shared-build-cache-size.md)). A folder the harness
used to name, `yoyodyne/go-build` inside the repository's `.git` directory, is
no longer written by anything, and the supervisor's maintenance pass removes it
once nothing can still point at it
([the maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass)).

Sharing one cache saves work only where the cache's entries do not name the
folder they were compiled in. Go keys a package's entry on its absolute source
folder unless it is built with `-trimpath`, so without the flag every worktree
compiles this module's own packages cold and stores them again. The Makefile
therefore exports `GOFLAGS` with `-trimpath` added to whatever it already
carried, for every target and every script a target calls. A Go command run
directly — a focused `go test` while developing — needs the flag too
(`go test -trimpath ./internal/beads -run TestA`), or it compiles against
entries nothing else reads. With the flag, source paths in compiled code are
module paths rather than absolute ones, so a test finds its files from its
working folder, which Go sets to the package's folder: the path
`runtime.Caller` reports is not a file, and `go/build` can no longer find a
package by its import path or Go's own folder. `make build` names that folder
again when it links, for the readiness check that reads Go's standard library.
`go run ./scripts/movetests` checks types against Go's source, so run it without
the flag.

For Codex developers, the adapter creates and explicitly admits only that cache,
through the confined filesystem writer, and the run's own scratch folder,
`scratch/<run id>/` in the harness's state directory, which the harness cut
before the run started, on initial launch and native resume. It sets `GOCACHE` to the resolved path it
admits; it grants no write to `.git` or to anything else in the state directory. See
[the environment a check runs in](../configuration/check-environment.md#the-environment-a-check-runs-in)
for the native sandbox regression and its execution requirements.

For Claude Code developers the harness grants two write paths, the shared build
cache and the run's own scratch folder, both in the state directory, as the
sandbox's `filesystem.allowWrite`, and sets `GOCACHE` to that cache; a developer
with them is probed against the installed CLI by
`TestLocalConformanceADeveloperWritesOnlyItsOwnScratchInTheStateDirectory`,
which also fails if another run's folder, a run record's folder, or the state
directory itself is writable. The CLI's own sandbox also admits the
repository's Git directory, which the Git commands a developer runs in its
worktree write to, and yoyo depends on it without controlling it. It depends on
a second thing the same way — that a
developer run can read absolute paths outside its worktree (`services/` in the
state directory is the exception the harness makes), the primary
checkout's tracker export among them. A Claude Code release that took either
away would break runs with nothing going red, so both are probed against the
installed CLI by the live sandbox checks (`SandboxChecks` in
`internal/backend/claudecode`), which
[the supervisor's maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass)
takes itself. The write probe also writes once beside `.git`,
and fails if that is not refused, so a pass means the Git directory is granted
rather than that nothing is confined. Nobody has to run them by hand; tests that
call the same checks are there for work on them, opt-in because each check spends
a provider invocation:

```sh
YOYODYNE_CLAUDE_CONFORMANCE=1 go test ./internal/backend/claudecode -run Conformance -count=1
```

Run them from a shell outside any agent's sandbox. What
the declared checks cover on their own is the fixture the probes stand on: that
each target really is outside the worktree the run works in, so a green probe
means a grant rather than a place the run could reach anyway.

Nothing sets `GOCACHE` for an environment the harness did not make, so
redirect it yourself in one:

```sh
export GOCACHE="${TMPDIR:-/tmp}/go-build"
```

`make build`, `make test`, `make race`, and `make vet` refuse before they spend
anything when the cache cannot be written, and the refusal names that redirect,
so it costs a message rather than a diagnosis. `GOTMPDIR` is deliberately left
alone: it defaults into `TMPDIR`, which every environment that runs these grants
already, and the Go command refuses a `GOTMPDIR` that does not exist — naming
one would add a way to fail rather than remove one.
