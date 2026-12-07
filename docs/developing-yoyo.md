# Working on yoyo itself

*For someone changing yoyo itself. Part of
[yoyo's documentation](../README.md#further-reading).*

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

This project declares six [checks](configuration.md): those four, `make build`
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
[where the whole suite runs](configuration.md#where-the-whole-suite-runs). The
unset-only default is what makes those lines safe to run outside the harness —
the probe a developer runs in its worktree, or your own hand — where the
variable is not set and the whole module is what should run. A developer's
evidence for its change is not that run: it names the packages the change
touches, such as `make test CHANGED_GO_PACKAGES=./internal/config`, or the
named tests, as the developer persona says.
[`scripts/check-scope.sh`](../scripts/check-scope.sh) decides what a named list
becomes: the listed packages and only those, with any package the change,
read from Git since its merge base with `main`, touches that the list leaves
out added to them. A file outside every package — the Makefile, a script, the
configuration, a document — widens neither target; only a change Git cannot
read runs the whole module. An empty list runs the whole module when the change
touches such a file other than Markdown, because there are no packages to stand
in for it. For `make race` a file outside every package is left out, and an
empty list over a change made only of Markdown outside every directory holding
Go source runs the race detector over nothing and says so. For `make test` it
adds the tests that read this checkout, which `DOCUMENT_TESTS` in the `Makefile`
names: the doccheck list [below](#what-a-document-landing-runs-make-doccheck)
and every other test that reaches this checkout — the personas, the guides, the
coined-term register, and the Go source some audits read — each by name, so a
change to a guide never runs `internal/orchestrator` whole. An empty list over
documents alone runs those tests and nothing else. `internal/composition` finds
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
[`scripts/race-skip.sh`](../scripts/race-skip.sh) makes that decision, the
list naming the whole module goes through it too, and naming `RACE_PACKAGES`, even as
`./...`, runs exactly those packages and bypasses both scripts.
The check
stage as a whole is bounded by `execution.check_stage_timeout`, scaled for
the machine's load;
[what a whole check stage may cost](configuration.md#what-a-whole-check-stage-may-cost)
is the arithmetic, and [where the whole suite runs](configuration.md#where-the-whole-suite-runs)
is the arrangement.

`make test-macos` runs the tests only macOS exercises (the keychain, launchd,
and file system, process and terminal handling). It runs the packages the
Makefile's `MACOS_TEST_PACKAGES` names whole, then each entry of `MACOS_TESTS`,
which names single tests by package and `-run` pattern. `MACOS_TESTS` holds the
two tests that reproduce the developer sandbox under `sandbox-exec`, in
`internal/beads` and `internal/backend/claudecode`.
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
`make test-macos` runs whole, the Makefile's `MACOS_TEST_PACKAGES`. It is meant
for the checks on main, which run it only once `.yoyodyne/config.yaml` names it
there: GitHub's required race job already runs the whole `make race` on Ubuntu
for every commit that lands, so what only this machine can add is the race
detector over the code built only on macOS (race point 4 of
[one owner for each guarantee](designs/one-owner-for-each-guarantee.md)).
Off macOS it says so and passes, and told `YOYODYNE_FAILING_TESTS` it runs only
those tests, as `make race` does. A test in `internal/composition` fails if its
packages stop being that list.

`make getting-started` is deliberately not one of the declared checks. It runs
[`scripts/walk-getting-started.sh`](../scripts/walk-getting-started.sh), which
executes the
README's "Getting started" against a throwaway Python project — its own scratch
repository and state directory, removed when it exits — and asserts what each
step is documented to do. It is the gate on a change to the README's install or
getting-started sections, and it is a merge gate rather than a habit: the
`getting-started` job in [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)
installs `bd` — at [a pinned version this repository
owns](#the-tracker-version-ci-pins) — and runs this target on every pull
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
every time. Instead it is a [path check](configuration.md#checks-a-change-runs-only-when-it-touches-what-they-vouch-for):
[`scripts/walk-adoption.paths`](../scripts/walk-adoption.paths) is the one
place the paths it vouches for are declared — the README, the walk itself, the
Makefile and module files, and the program under `cmd` and `internal` less its
tests and test fixtures — and a run whose change touches any of them runs
the walk after the declared checks, as a further check whose result
the review is shown. A change touching none of them, a document elsewhere or a
test, does not pay for it, and a change that edits the list runs the walk
whatever the edited list says. With that entry in the configuration, this closes
the gap two changes fell through on 2026-09-29, pull requests 902 and 907: each changed what `yoyo status`
printed, passed every check the harness ran, and turned `main` red for
whoever merged next, because the only thing that ran the walk was the forge.
The harness's checks run outside any agent's sandbox, so the `bd` and the
network the walk may need are the machine's own, and it walks in about thirty
seconds.
It needs no provider unless you pass `WALK_PROVIDER=1`, and it names any claim
it could not exercise rather than passing over it. It does need a scratch root
outside every git repository, which `$TMPDIR` and `/tmp` are on an ordinary
machine: the throwaway project lives under that root, and `bd init` in a project
inside another repository discovers that repository's tracker remote and tries
to clone it over the network. A `TMPDIR` pointing into a repository — an agent
run's scratch directory under `.git/worktrees` is the case this came from — is
refused up front, naming the enclosing repository, rather than dying at the
tracker step with nothing in the log.
The walk clears every `BEADS_` and `BD_` variable it was started with, so its
`bd` commands reach only its own scratch projects, and a `bd` command that fails
prints `bd`'s own message and a `FAIL:` line and ends the walk.
[`scripts/walk-getting-started-output.md`](../scripts/walk-getting-started-output.md) is the
last recorded walk, kept from the README split as a readable record of what the
walkthrough actually prints; CI is what re-runs it now, so the file is a
snapshot rather than the evidence anything rests on.

`make validate-machine-home` is the walk's sibling for the machine home, and
the validation project. It runs
[`scripts/validate-machine-home.sh`](../scripts/validate-machine-home.sh)
against fresh Git repositories holding none of the harness's files, each
started under a home directory of its own inside a temporary root it removes on
exit, so the real `~/.yoyodyne` is never read or written. It asserts the seven
checks the validation project's work item (yoyodyne-ifd.434.14) records from the
architect's ruling of October 13: home layout, first start, second clone, moved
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
[`scripts/validationfixture`](../scripts/validationfixture/main.go) through the
harness's own run store; the lease it holds for a run in flight lasts at most
two minutes. Like the
walk it needs a scratch root outside every Git repository. CI does not run it
yet, because checks 1, 5 and 6 fail on behaviour the harness does not have yet,
and a job that failed on every pull request would stop every change; the job
joins `getting-started` in [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)
once those checks pass. [The machine home design's own
validation](designs/machine-home.md#validation) numbers and scopes its checks
differently, and two of them are not covered here: its check 5, `yoyo project
bind --replace` and `yoyo project rename` with a committed id that does not
read the new name, and its check 6, the supervisor moving the state by itself,
with `moving.json`, the drain limit, a supervisor stopped before or during the
move, and a failing step undone.

`scripts/twofactory/validate.sh` is the validation for working alongside other
contributors ([the design](designs/working-alongside-other-contributors.md),
build item 14). [The script](../scripts/twofactory/validate.sh)
sets up two harness homes on one machine, each with a machine identity of
its own and its own clone of one throwaway bare remote, inside a temporary root
it removes on exit, with `HOME` pointed there so the real `~/.yoyodyne` is never
read or written. The checks are the Go test in
[`scripts/twofactory`](../scripts/twofactory/twofactory_test.go), which drives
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
branch ([the design](designs/integrating-to-a-local-branch.md), piece 6). [The
script](../scripts/teambranch/validate.sh) takes items through the whole flow
against a scratch Git repository with `execution.upstream_branch` set, asserts
every line under "What a reviewer can check" in that design, and fails if any
step does not happen. It needs no outside account and no network: the checks are
the Go test in [`scripts/teambranch`](../scripts/teambranch/teambranch_test.go),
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
work on the team's branch only, and CI does not run it yet. Its last result, on 2026-11-20, was eighteen steps passed.

## What a document landing runs: `make doccheck`

A design, a decision, or the goals a role writes in conversation lands through a
run of its own that changes nothing outside the governed homes —
`docs/product`, `docs/designs`, `docs/decisions` and its invariants, with each
home's `README.md` — and that run applies this project's
[document checks](configuration.md#the-document-checks) in place of the four
above. Here those are `make doccheck` and nothing else: the tests whose result
depends on those homes, or on the documentation the Lead Product Manager is
shown as what the product ships, and none whose result does not. `make race` is
not among them, because a change made only of Markdown in those homes cannot
introduce a data race, and the race detector would run the same tests again
several times slower.

| Package | Tests | What they read |
| --- | --- | --- |
| `internal/terms` | all | the governed documents and the guides, held to [the register](terms.md) of coined terms |
| `scripts/vocabulary` | all | the vocabulary inventory the terms check reads, beside the register |
| `internal/doclink` | all | every Markdown link and `#fragment` in the repository, the governed documents' among them; every repository path written in code formatting in the README, `docs/README.md`, the part descriptions and the guides in `docs/guides`; and the selection rules three guides list |
| `internal/artifact` | all | the artifact loader, and this repository's homes through it |
| `internal/conformance` | all | the release-readiness assessment, which reads the artifacts, invariants, and goals |
| `internal/cli` | `TestThisRepositoryOwnArtifacts…`, `TestThisRepositoryOwnInvariantsAreAllReadByTheLoader`, `TestThisRepositoryOwnOperatingRulesLoadAsAnArtifact`, `TestThisRepositoryOwnGoals…`, `TestEveryWrappedGoal…`, `TestEveryDuplicatedGoalIdentity…`, `TestTheSetupSkillIsReachableFromTheReadme`, `TestTheOperatorQuestionsSkillIsReachableFromTheReadme`, `TestTheEpicModeSkillIsReachableFromTheReadme` | every artifact and invariant in the homes as the loader reads them, their chain and owners, and the goals; and the README |
| `internal/goal` | `TestYoyodynesOwnArtifactsLoadAndItsGoalsAreReadFromThem`, `TestNoDocumentUnderDocsCarriesIdentityOutsideAConfiguredHome` | the goals read from the artifacts, and every document under `docs` for identity outside a home |
| `internal/invariant` | `TestThisRepositorysInvariantsHomeLoadsWithNoGapToReport` | `docs/decisions/invariants` |
| `internal/doctor` | `TestThisRepositoryReportsItsOwnArtifactHomesDocumented`, `TestTheIndexesThisRepositoryCarriesAreNotReadAsGovernedDocuments` | each home's `README.md`, and the homes loaded around them |
| `internal/contextbundle` | `TestShippedDocumentationNamesDocumentsThisRepositoryHas`, `TestShippedDocumentationFitsTheBriefingBesideEverythingElse` | the shipped documentation's size against its ceiling, and `docs/product` beside it in the briefing |
| `internal/composition` | `TestThisRepositoryIsAllAccountedFor` | every file the repository carries, the homes' included, held to a content class, so a file in a home that is not Markdown is caught |
| `internal/beads` | `TestEveryBeadsHomeThisRepositoryNamesIsTheCanonicalOne`, `TestTheReadmeAndTheInstallScriptAgreeOnTheBeadsHome`, `TestTheDocumentsStateTheRemedyDoctorPrints` | every file the repository tracks, the homes' included, for the address of the tracker's home; the README and `docs/operations.md` |
| `internal/orchestrator` | `TestNonGoFixtureVerifiesTheLanguageAgnosticInvariant`, `TestThisRepositoryDeliversThePromotionInvariantToEveryRoleThatCouldBreakIt`, `TestRunAgainstAProjectRepositoryWithNoneOfTheHarnessFiles`, `TestTheReliabilitySlotPullsReliabilityWorkFirstAndFallsBackWhenNoneRemains` | a sentence of `docs/designs/v1-harness-design.md`, the one-promotion invariant under `docs/decisions/invariants`, and an example in `docs/configuration.md` |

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
[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) starts with the same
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
390 by 844 pixels with a touch screen.
[The design](designs/dashboard-browser-tests.md) says what they check and why.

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

The saved samples are short, and a list that never shortens looks fine with
three rows, so the server also offers a `long` sample, built when it starts
rather than saved (`internal/dashboard/fixtureserver/long.go`). It repeats the
busy sample's entries with new identifiers until every list the main page
draws as rows holds at least 50 entries, and the merge queue 60 with a third
handed back; some repeats carry a 240-character title or an unbroken path of
more than 80 characters, and each repeat's times move back, so the sample spans
several days. The readiness test runs on it as well as on the `quiet` sample.
Its Go tests hold every list to its length, and hold every list of the standing
the page's script reads to being lengthened or named in `longExempt` with the
reason it is never long, so a list the page starts drawing cannot stay short
unnoticed. Run `go run ./internal/dashboard/fixtureserver -scenario long` to
look at it in your own browser.

Besides the readiness test, four checks run in both windows, each as one test
for each list or section so a failure names what it found:

- `tests/order.spec.js`: on the busy sample, the main page's sections appear
  in the order `sections.json` lists, by each heading's name without the
  count some headings carry. The file records the order the dashboard page
  design pass sets; a change that reorders the page changes it.
- `tests/folding.spec.js`: on the long sample, every list `lists.js` names has
  one button in its heading carrying `aria-expanded`, which folds and unfolds
  its rows and opens no pop-up.
- `tests/rows.spec.js`: on the long sample, no list shows more than 10 rows on
  load, and a longer one has a "Show all N" button that shows the rest.
- `tests/fit.spec.js`: on the long sample, the page does not scroll sideways
  and nothing in its header or in any section reaches past the window's right
  edge.

`lists.js` says how each test finds a list (the part of the page it sits in,
its heading, and its rows) and how many entries the long sample gives it, so a
change that moves a list or its heading changes it there. A check today's page
fails is marked as expected to fail with `test.fail`, and its reason, in the
`marks` near the top of its spec. Such a test passes while the page still has
the problem and fails once the page no longer does, so the change that fixes
the page removes the mark; a mark naming no test stops the spec from loading.

Where Node, the packages, or Chromium is missing, each target prints a line
starting `yoyo check could not run:` naming what is missing and the command
that installs it, and exits non-zero. The harness reads that as a check that
could not run rather than one that failed, so it spends no repair attempt.

A run that checked nothing fails. The tests' own reporter, `count.js`, ends
every run with a line saying how many tests ran and how they ended, then one
such line for each sample a test opened, and one for tests that ended before
opening any sample, such as a test whose browser did not start:

```
dashboard browser tests: 98 tests ran: 98 passed, 0 marked as expected to fail and still failing, 0 failed
  on the busy sample: 2 tests ran: 2 passed, 0 marked as expected to fail and still failing, 0 failed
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
([what a run keeps of a check's output](configuration.md#what-a-run-keeps-of-a-checks-output)).

`internal/composition` holds all three targets to that, over a stand-in
`node`: missing tools as a check that could not run, and tests that exit zero
having run none, or without saying how many ran, as a failure. It holds the
one-process target alone to starting the tests with
`DASHBOARD_BROWSER_ONE_PROCESS` set to 1, and holds
`scripts/dashboard-browser.paths` to choosing the tests for a change to
`internal/dashboard` or to the list itself and for nothing else.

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
([the ruling](designs/dashboard-browser-tests.md#where-the-tests-run-outside-the-developers-sandbox-in-two-ways)).

The run that decides a
change is the harness's, where it runs its own checks outside that sandbox,
once `.yoyodyne/config.yaml` names them: as the path check
`make dashboard-browser` over `scripts/dashboard-browser.paths`, and as the
test of the environment that provides a browser, with
`make dashboard-browser-ready` as its readiness check. That configuration, and
the installs on this machine, are the operator's, and
[the design](designs/dashboard-browser-tests.md#what-the-operator-does-once)
lists them.

## The files an AI session reads on its own

[`CLAUDE.md`](../CLAUDE.md) and [`AGENTS.md`](../AGENTS.md) are loaded by every
Claude Code and Codex session in this repository without being asked for,
developer runs included. They are the architect's: instructions to such a
session about how this repository is worked on — the checks, the tracker, where
scratch files go, what a background process must do. They state no product
intent. What the product is for and the standing rules every role works under
are in [the product home](product/README.md), which the files link, and a
change to one of those rules is proposed to the Lead Product Manager rather than
written into the session files.

The two are one file kept in two places, because each tool reads only its own
name. `make test` fails when they differ, and when either carries the section
`bd setup` writes between `BEADS INTEGRATION` or `BEADS CODEX SETUP` markers —
that section tells every session to use `bd` for all its tracking, which a
developer run cannot do, and nothing in `bd` can be told not to write it. So
running `bd setup claude` or `bd setup codex` here is followed by removing what
it wrote.

## The tracker version CI pins

The `getting-started` job installs `bd` from a prebuilt upstream release at a pinned
version: `BD_VERSION` in
[`.github/workflows/ci.yml`](../.github/workflows/ci.yml), one line, used both
to build the download URL and to check that the binary which arrived is the one
that was asked for. Nothing in CI follows the upstream's release schedule, and
that is the whole point of the line: on 2026-09-05 an unpinned
`go install …@latest` moved and turned every pull request here red at a step
nobody had changed, where it read as a broken getting-started walkthrough rather than
as somebody else's release.

The pin is this repository's, not the upstream's. There is nobody to ask and
nothing that moves it automatically: it moves when a person edits that line in
an ordinary pull request, reviewed like any other change, and it is allowed to
go stale — a pinned version that still behaves as the harness assumes is not a
version that needs bumping.

To bump it deliberately:

1. Edit `BD_VERSION` in the `getting-started` job. It is the only place the version is
   written; the URL and the check on the installed binary both read it.
2. Install that version locally and run the checks that pin what the harness
   assumes of `bd`:

   ```sh
   go test ./internal/beads -run Conformance -count=1
   ```

   They skip where `bd` is not on `PATH`, so a green run on a machine without
   the tracker has verified nothing. `-count=1` because the test cache is keyed
   on this repository's inputs rather than on which `bd` answered, so a rerun
   after installing a different version can otherwise replay the old pass.
3. Open the change. CI runs those same checks against the pinned binary, before
   it walks the README's getting-started steps.

That third step is what a bad bump fails, and it fails naming the assumption the
new version broke rather than the walkthrough — the walkthrough never runs. A
version that is not there to download, an archive with no binary in it, or a
binary reporting some version other than the one asked for, fails earlier still,
at the install step, which names `BD_VERSION` and this section. The download is
tried five times first, so a release host or network that fails for a moment
does not turn the job red, and a download that still fails says it may have been
the network rather than the pin.

What cannot happen quietly is the pin turning back into a floating reference.
`make test` holds every workflow in this repository to installing tools at
versions it names — `@latest`, a branch tip, and the forge's moving release URL
are each reported by `internal/composition` — so replacing the version with
whatever is newest fails a declared check on the machine of whoever wrote it,
rather than on somebody else's release day.

## When a dependency was added, as the tracker records it

bd 1.1.2 stamps a dependency — the `created_at` of each entry under an item's
`dependencies` in `.beads/issues.jsonl`, and in `bd list --json` and
`bd ready --json` — with the wall-clock time of the zone the `bd` process ran
in, followed by a `Z` that says UTC. Every other stamp it writes, the item's own
`created_at` among them, is real UTC. So a link added on a machine in Pacific
daylight time reads seven hours before the moment it was made, eight in winter,
and one added in a zone east of UTC reads late by that zone's offset. Nothing in
the harness converts it on the way: the export is `bd export`'s own output,
copied byte for byte.

The harness runs every `bd` command with `TZ=UTC`, so the links it adds itself —
a child admitted under a parent, a blocker recorded between two items — are
stamped at the instant they were made. That leaves two kinds of record wrong:

- **Every link added before that change.** In the export of 2026-10-07, 1,084
  links read as made before the item that carries them, 1,003 of them by seven
  hours give or take a couple of minutes.
- **Every link somebody adds with `bd` by hand**, which runs in their own zone.

Those records are left as they are. The tracker wrote them, not the harness, and
correcting them would mean rewriting a store that lives outside Git on a guess:
a link added later than its item looks the same whether it was stamped in UTC or
not, so nothing in a record says which of them are wrong.

What the harness does instead is correct the ones that are provably wrong when it
reads them. A link cannot have been made before the item that carries it, so
`beads.Dependency.CreatedAt` reads a stamp more than a minute before its item's
creation again as wall-clock time in the machine's own zone, and takes that if it
is no longer impossible (`internal/beads/dependencystamp.go`). A link stamped
after its item is taken as written. So anything that measures from these stamps —
lead time from a link to the work it unblocked, or when an item was queued under
a parent — reads the correction through that field rather than parsing the
export's stamp itself, and still treats a link added well after its item, by hand
or before the change, as possibly off by the writer's offset. `bd show --json`
does not carry a link's stamp at all: the `created_at` beside each dependency
there is when the linked item was made.

`TestDependencyStampConformance` in `internal/beads` makes links with `bd`
running nine hours east of UTC and fails if their stamps are not the instant they
were made, so a `bd` on which running in UTC no longer gives a correct stamp is
noticed when [the pinned version is bumped](#the-tracker-version-ci-pins). A
`bd` that stamps links in UTC whatever its zone passes it, and needs nothing
changed here: the correction on read touches only stamps that are impossible.

## Before you change how a run works

[What the delivery pipeline actually guarantees](delivery-pipeline-baseline.md)
enumerates the paths a run can take and the boundaries it holds — the phases,
the pause cases, the shared repair budget and the counters beside it, the
reconciliation actions, and the terminal outcomes. It is the specification the
code never had, and it is kept true by golden traces that record what each path
actually produced, so a change in behavior shows up as a diff rather than as a
document nobody re-read.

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

The harness sets `GOCACHE` for every run it makes, at `.git/yoyodyne/go-build`
in the repository the run works in. It is outside the working tree so it is not
untracked content in anybody's checkout, and every
worktree of one repository shares it — so a run's own execution probe and the
checks the harness then applies to its change compile against one cache rather
than two. `internal/execution/gocache.go` names that path without creating it,
and the supervisor holds the folder under `execution.build_cache_limit_gib`
([the design](designs/shared-build-cache-size.md)).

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
admits; it grants no write to the rest of `.git`. See
[the environment a check runs in](configuration/runs.md#the-environment-a-check-runs-in)
for the native sandbox regression and its execution requirements.

For Claude Code developers the harness grants one write path, the run's own
scratch folder in the state directory, as the sandbox's
`filesystem.allowWrite`; a developer with it is probed against the installed CLI
by `TestLocalConformanceADeveloperWritesOnlyItsOwnScratchInTheStateDirectory`,
which also fails if another run's folder, a run record's folder, or the state
directory itself is writable. Nothing in the harness grants the write to the
build cache: the CLI's own sandbox admits the repository's Git directory, and yoyo
depends on it without controlling it. It depends on a second thing the same way — that a
developer run can read absolute paths outside its worktree (`services/` in the
state directory is the exception the harness makes), the primary
checkout's tracker export among them. A Claude Code release that took either
away would break runs with nothing going red, so both are probed against the
installed CLI by
`TestLocalConformanceARunWritesInsideItsRepositorysGitDirectory` and
`TestLocalConformanceARunReadsAnAbsolutePathOutsideItsWorktree` in
`internal/backend/claudecode`. The write probe also writes once beside `.git`,
and fails if that is not refused, so a pass means the Git directory is granted
rather than that nothing is confined. Each spends a provider invocation, so like
the rest of that suite they are opt-in:

```sh
YOYODYNE_CLAUDE_CONFORMANCE=1 go test ./internal/backend/claudecode -run Conformance -count=1
```

Run them after upgrading the CLI, from a shell outside any agent's sandbox. What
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

## A test never bounds a wait in wall-clock time

A test here waits on a signal it controls — a lock the test releases, a channel
something under test sends on, a budget or a clock the test advances itself —
and never on a length of time it hopes is long enough. No `time.After` guarding
a channel read, no deadline on a loop polling for a state, no sleep that gives a
goroutine a chance to have done something.

The reason is the machine these run on. The checks are applied to more than one
change at a time — a minute-zero probe overlaps a repair round, concurrent
seats run their race suites together — so load is the ordinary case rather than
the exception, and under the race detector at a load average past twenty a
five-second bound on a shutdown, a ten-second bound on a loop reaching a state,
and a thirty-second bound on a queued lock have each been reached with the code
working. Every one of those failed a change that never touched the package, and
each cost a repair round or a triage round on it. A bound that fails on load
rather than on the change is not a gate.

What a bound bought was a failure instead of a hang when the code is wrong, and
that is bought already: `go test` fails the whole binary at its own `-timeout`
with a dump of every goroutine, which names what was waited on and where. So a
test that would have hung waits instead, and a wait that never ends is reported
by something that reads the stack rather than a clock.

That `-timeout` is the one wall-clock bound the rule cannot remove, because it
is what replaces every bound it does remove — so it is sized for the loaded
machine rather than left at Go's ten minutes, which is a figure this repository
reaches without hanging. `TEST_TIMEOUT` in the `Makefile` is the whole of it, at
forty-three minutes. `internal/orchestrator` is what needs it: with a second
check stage running beside it, the package took 1,439 seconds under `make race`
and up to 1,170 seconds under `make test`
([the record](diagnoses/yoyodyne-ifd-429-69-orchestrator-test-limit.md)), and
on a busier machine `make race` has needed about 26.5 minutes, and later 40 to
46 minutes at load averages of 25 to 45, past the limit. So `make race` splits
that package's tests into `RACE_PARTS` parts, three by default, each its own
`go test -race` under the limit, run side by side with one `go test` for every
other package ([`scripts/race-run.sh`](../scripts/race-run.sh)). Each part but
the last runs the test names dealt to it, and the last runs everything the
others do not name, so every test still runs exactly once with the race
detector on; `scripts/race-run-test.sh` holds the script to that. On November
11, 2026 the package as one binary took 1,395 seconds at one-minute load
averages of 10 to 50, and split in three its parts took 839, 940 and 963
seconds at load averages of 10 to 319. `RACE_PARTS=1` is the single run. The
figure stays under
[`execution.check_timeout`](configuration.md#how-long-a-check-may-take), which
load only ever lengthens, so a hang is still reported by `go test` with its dump
of every goroutine before the harness ends the check. This project's
configuration raises that limit from its thirty-minute default to forty-five
minutes as a stopgap, and forty-three is a minute of compiling and a margin
under it. The figure goes back to twenty-eight minutes when the package split
(yoyodyne-ifd.429.14) lands or the check limit returns to thirty minutes, and a
package that grows until it needs more than the check limit allows is a
package to split, not a figure to raise again.

The shape that replaces a bound is one of three. Where the code under test
already says when it has got somewhere, wait on that: a claim returns its hold, a
process returns its result, and the test reads `<-done` with nothing beside it.
Where it does not say, give it a way to — a seam the harness never sets, that a
test fills with a channel or a step: the Slack sink's wait between passes, the
conversation store's word that a claim has queued, and the process runner's
total budget and its limit on how long a process may go without output are
each one of those, and each is a test driving
the thing it is about rather than polling at a millisecond and giving up at ten
seconds. And
where the claim is about promptness, read it off what happened rather than off
how long it took: a sink that was stopped before it started asked the workspace
nothing, and a descendant the group kill reached never wrote the marker it
would have written after its sleep. What remains wall-clock in those tests is
the code's own timer where it is the thing under test, which is not a bound the
test set and not one load can turn into a failure.

The same rule covers a test that launches a process and reads what it wrote,
and a suite in shell run from Go: the wait is for the process, and the working
directory is one the suite owns rather than a package directory beside a census
that will list what the shell leaves there.

One bound the rule does not reach is the harness's own on a local Git command.
It was a flat thirty seconds, and at a load average near forty that flat figure
killed `git worktree list` and `git status` in the middle of a suite that was
passing. So the figure is the idle machine's, and the manager scales it by how
far the one-minute load average exceeds the cores, per command and capped at
ten times (`internal/gitworktree`). That is the right figure for a run, and the
tests whose subject is it hold it there.

It is not a figure the other tests can run under. Under a full suite the scaled
budget has been reached by Git that was working — a replay killed at 66.8
seconds with the load at 36, a one-file checkout at 31 seconds near 50, and a
replay at the idle thirty seconds with the load at 11 to 13 on sixteen cores,
which the scaling reads as an idle machine — each in a test that passed in
seconds on its own. A lagging one-minute average does not measure what a
suite's own race binaries do to a Git command started beside them. And those
tests are about what Git and the harness do, never about how long Git took, so
the tests in `internal/gitworktree` and `internal/orchestrator` give every
manager they build a budget of their own, `testGitBudget`, ten minutes, and so
does a Git command a test runs beside one. So does the Git manager
`internal/review` builds, in a `testGitBudget` of its own. The tracker's
conformance checks in `internal/beads`, and its client tests that run a stub
`bd`, bound each command the same way, in `conformanceTimeout`, and the tests in
`internal/execution` that run a real process for what it saw or printed give
it `testProcessBudget`. Ten minutes catches a command that has hung, which any
figure does, and it sits under `TEST_TIMEOUT`, so the hang is reported as the
command it was. [The record](diagnoses/yoyodyne-ifd-429-11-git-budget-under-load.md)
has the reports this came from and the suite passing with the load between 34
and 54 on sixteen cores. What a suite is held to in total is still
[`execution.check_timeout`](configuration.md#how-long-a-check-may-take), which
is the operator's to set against the concurrency they run.

The rule was checked the way the failures arrived: `make race` ten times in a
row with a second `make race` looping beside it on the same tree, at one-minute
load averages from 13 to 59 on sixteen cores, twenty-one runs and no failure.
[The record](diagnoses/yoyodyne-ifd-389-race-beside-race.md) has the numbers,
and one thing worth knowing before repeating it: `make race` on an unchanged
tree is served from Go's test cache, so a repetition that is meant to execute
anything runs under `GOFLAGS=-count=1`.

The repetition was then run over `make check` itself — the whole gate rather
than its race half — and
[that record](diagnoses/yoyodyne-ifd-270-ten-checks-under-load.md) has those
numbers. `GOFLAGS=-count=1` covers it for the same reason: `make test` is
served from the cache exactly as `make race` is, so any repetition of the gate
that is meant to execute anything says so on the command line.

## A test never measures a fixed date against the real clock

A test that sets a fixed date and lets it meet `time.Now()` passes on the day it
was written and fails on some later day, on every machine at once, with nothing
changed to blame. Give the code under test a clock the test sets, and measure
against that.

`make test` finds the plainest form of it in this repository's own tests
(`internal/composition`, `fixeddates_test.go`): `time.Since` or `time.Until` of
a fixed date, or `Before`, `After`, `Equal`, `Compare` or `Sub` between a fixed
date and `time.Now()`, where a fixed date is `time.Date` or `time.Unix` with a
number written in the source, or a name in the same function or file given only
such a value. It cannot see a fixed date reached through a struct field, or the
real clock read inside the code under test, which is how most of these arise.
The reviewer is asked about those, and about each new or changed test's place:
whether it runs to completion in the developer's sandbox, on GitHub's Linux
checks, or in the daily macOS check of main, and whether it passes only within a
short time limit an idle machine meets and a busy one does not.

## What a surface may do with emphasis

This is the contract for anything that writes output an operator reads — a
command, a listing, the conversation, a run's closing lines, a message posted to
Slack, and whatever surface comes after them. It is recorded once, here, because
it was argued separately for the conversation, for the goals listing, and for the
reports listing, and three surfaces that agree by coincidence are not a
discipline. A new surface cites this section rather than deriving the rules
again.

The goal it serves is stated in [the v1 goals](product/goals/v1-goals.md#goals):
*the harness's surfaces read clearly: boundaries between topics and speakers are
visible, important findings stand out, and every distinction survives a terminal
that cannot render emphasis.* Every rule below is that sentence made checkable.

**A surface asks for a theme; it does not write an escape.**
`console.ThemeFor(out, os.Getenv)` is the whole of the question for a command,
and a conversation asks the console it opened. Both answer with a
`console.Theme` whose zero value dresses nothing, so a surface calls
`theme.Entry`, `theme.Detail`, `theme.State`, `theme.Severity`, `theme.Card`, or
`theme.Rule` unconditionally and the theme decides whether that is anything at
all. That is where a surface inherits the rest of this: no package outside
`internal/console` writes an escape into its output, and a surface reaching for
one has found something the theme should be taught rather than a licence to dress
itself.

**The words carry the meaning; the dressing only makes it findable.** Every
distinction the dressing draws is one the text already makes — a question ends in
a question mark, a group says `blocked (2)` in words, a goal that may no longer
be named is marked `[no longer active]`, a proposal says what it is proposing.
The test is mechanical rather than a matter of taste: strip every escape from the
output and it must say everything it said dressed. If stripping loses a
distinction, the distinction was never in the text and the layout is what has to
change.

**Where the words will not carry it, put a mark in them.** A report's severity is
`!!` for critical and `!` for warning, in the column before the identifier, so a
pile can be scanned down its margin and a critical report does not read like a
note on a terminal that may not be dressed at all. Reaching for a louder colour
instead is how a distinction ends up living only in the decoration.

**Emphasis is spent, not spread.** A note is dressed as nothing on purpose: a
listing where every line is coloured has no emphasis left for the line that
matters. The same reasoning is why structure is weighted rather than recoloured —
a heading, a bold run, and a listing's entries are the text's own emphasis, not a
kind of thing the harness is telling apart, so they leave the colours to mean
what they mean.

**The vocabulary is named, and the theme decides what it looks like.** A surface
names `console.StateBlocked` or `console.SeverityCritical`; it does not choose an
orange. That is what keeps blocked work the same colour in `/status`, in a run's
closing lines, and in a listing, and it is why the set is fixed rather than free
text.

**Permission is all or nothing, and it is asked rather than assumed.**
`NO_COLOR`, a `TERM` that says `dumb` or says nothing, and a stream that is not a
terminal each suppress every escape there is — the colour, the rules, the cards,
the bell, the window title — and with them anything that depends on there being a
moment at which something unprompted can be written. Somebody who asked for an
undecorated conversation asked for all of it, which is why `Theme.Permitted` is
one question rather than several.

**Machine-readable output carries none of it.** `--json` states a severity as a
field, and dressing it would be corrupting the field. The same goes for anything
else written for a program to read.

**A surface that is not a terminal holds the same contract in its own
materials.** Slack has no ANSI, so severity is said in words there — a `critical`
says "Critical" — and an ordinary fact carries no marker at all, which is the
words carrying the meaning and emphasis being spent rather than spread, in a
medium that renders emoji instead of escapes. A future dashboard inherits the
reasoning, not the escape codes.

What an operator is told they will see is written where they read it — [the
conversation on a terminal](guides/conversation/slack-and-the-terminal.md#what-the-conversation-looks-like-on-a-terminal),
[the goals listing](artifacts.md#goals-and-what-work-serves-them), [what a
report looks like](guides/reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you), and
[severity in Slack](guides/slack/slack-channel.md#what-it-posts). Those describe what
one surface does; this section is the rule they are each an instance of, and it
is the one a new surface has to satisfy.

## Where a surface reads the work's own state from

A surface that answers a question about the work reads the answer from the shared
read model in [`internal/readmodel`](../internal/readmodel/standing.go), and never
from a second reading of its own. That is the architect's standing ruling rather than a
per-surface preference, and it has two halves worth naming where somebody will
meet them:

- **Decision 5 of the Slack reporting design.** A question asked in a thread is
  answered by the harness from the read model, under the exception that design
  states; anything that needs a role's judgement instead routes as a turn into
  that role's durable conversation once the conversational client lands. So a
  surface may read to answer, and may not decide.
- **The `surfaces-project-one-read-model` invariant.** Every operator surface
  projects the one derivation, reimplements none of it, and keeps no state of its
  own. Two surfaces computing one answer differently is a disagreement only the
  operator can settle.

What that decided most recently: a Slack reply settling the pause on its own item
without naming it has to know which directives are holding that item, and it asks
`readmodel.Pausing` — the same reading the run pipeline enforces on. The sink's
own `Directives` interface stays the two write methods it was drawn as, because
widening the half that records directives into one that also reads them would put
a second authority over the record in the reporting process.

A surface acting on a reading says how far the thing it acted on reaches. A
directive recorded against no work item holds every item in the product, so a
thread that settles one has lifted a pause on far more than the item it is about,
and the acknowledgment says so — a reader has nothing else to tell them, because
the thread they are in is about one item.

## What `test` checks besides the code

Some of what `make test` runs is not about the Go code at all: it reads this
repository's own documents, it executes the part of the build that is shell, and
it holds every other kind of file the repository carries to something, so a
mechanical defect in any of them fails a check instead of costing a reviewer a
paragraph or waiting for the day it matters. Each one exists because a reviewer
wrote that paragraph, more than once, and because the thing being checked is one
nobody can verify by eye — a relative path resolves only against the directory
layout, a `#fragment` names a heading through a slug nothing writes down, and no
Go check has ever run a line of bash.

| What fails | Where it lives | What it means |
| --- | --- | --- |
| A link in any Markdown file here resolving to nothing — a path that is not in the repository, or a fragment naming a heading the target does not carry — or a fragment cited from Go, YAML, or shell source naming a heading the document it names does not carry | `internal/doclink` | Fix the link, or the heading it points at. A link written in a file under `docs/history` is not checked, because a file there is never edited and rightly points at what was there when it was written. Absolute URLs are not resolved: they are somebody else's to keep working, and reaching for one would put the network in a deterministic check. The exception is a URL naming this repository's own forge home, derived from go.mod's module path — the repository root carrying a fragment, which is a link into the README because that is where the forge renders it, and a file in the blob view. That spelling is not somebody else's and it is the one a document has to use when it is read outside a checkout: `.github/release-notes-preamble.md` points at `README.md#getting-started` that way, and it is appended to the notes of every release already published, which no change here can correct. Anything else under that home — a release, a pull request, an issue — is the forge's own furniture and stays unresolved. Source is read for citations because prose is not the only thing that names a heading: `docs/configuration.md#checks` is written into every `.yoyodyne/config.yaml` `yoyo init` has ever generated, on disks this repository cannot reach. A cited path is resolved in the three spellings one is written in — from the repository root, from the citing file's own directory, and inside a forge blob URL — so `../README.md#further-reading` in a script counts like `README.md#further-reading` in a Go string. A citation naming a document this repository does not have in any of the three is passed over rather than reported — a fixture written to be broken is a path too, and guessing would be worse than saying nothing — so a fixture in a test must name a document this repository has not got, which is the convention the fixtures in `internal/doclink` keep. A broken link written in a file no developer's change may touch — under an artifact home or `.yoyodyne` — is escalated rather than failed; see [what these checks report and do not fail](#what-these-checks-report-and-do-not-fail). |
| A report about this repository's own goals that names no place to open — a goals document that could not be read with no path beside it, a goal whose link upstream does not hold and that does not name the document it is written in, a wrapped goal with no file and line, an identity two active goals carry that does not say which documents state it, or a recorded brief the collected goals do not say where to find | `internal/goal` (`goal_test.go`) and `internal/cli` (`goals_repository_test.go`) | Carry the path, the artifact, or the line into the report. Nothing about what the documents themselves say fails here, which is [the decision below](#why-nothing-a-goals-document-says-reddens-this-build): a goal written across more than one physical line, a goal that has not said yet what it supports, a goal naming a brief claim the brief does not state, a goals document stating no goals, a repository with no active goal, a brief stating none, and a configured artifact home nobody has created are all reported by `yoyo goals list` and carried into `yoyo release`'s goals check instead. The artifacts `goal_test.go` loads to read the goals from are held the same way: a `supports` entry naming nothing, an artifact nothing connects to the brief, and a revision under a role that does not own the document are escalated rather than failed — see [what these checks report and do not fail](#what-these-checks-report-and-do-not-fail) — and only a document the loader cannot read fails there. |
| A document under `docs/product`, `docs/designs`, or `docs/decisions`, or an invariant under `docs/decisions/invariants`, that the harness's own loader refuses to read — or a load of those homes, as the configuration names them, that reads no artifact of some kind this repository ships, or no active invariant | `internal/cli` (`governed_documents_repository_test.go`) | The loader and the documents it governs disagree, and the failure names the file. If a change to the loader or to what `Validate` accepts caused it, that change is what broke: every other artifact and invariant test reads a synthetic store, so this is the only check that sees the documents this repository actually ships. If an edit to the document caused it, fix the document. What the documents say about each other — a `supports` link that does not hold, a revision recorded under a role that does not own the document — is logged here and not failed, for [the same reason](#why-nothing-a-goals-document-says-reddens-this-build) as the goals rows, and `yoyo artifact list` reports it. |
| A coined term in a document under `docs/product`, `docs/designs`, or `docs/decisions`, or in a string literal of `internal/cli`, `internal/chat`, `internal/notify`, `internal/slack`, `internal/readmodel`, `internal/dashboard`, `internal/directive`, `internal/goal`, `internal/backend`, `internal/config`, `internal/orchestrator`, `internal/runstate`, or `internal/triage`, or in the dashboard's assets, or in a persona — the templates under `internal/config/builtin` and the copies a project binds under `.yoyodyne/personas` — that [the register](terms.md) does not define — or a compound word nothing accounts for anywhere a person or a role reads the harness's words — or a register entry with no definition, no place of use, or a second row for a term already listed — or a term the register lists as replaced written anywhere in a shipped persona, a role contract, or a pass prompt, outside the quoted example of what not to write | `internal/terms` | Write the ordinary word, or add the entry. The register decides and the check only reports: adding a row permits a term and removing it refuses the term again, neither of which is a change to any code; a replaced term's row may name the governed documents that still carry it while their owner amends them, and those are excused for that term and nothing else is. A row still naming a document that no longer carries its term does not fail: the test logs it as ready for the document to come off the row, because the change that rewords the document may be one that may write only that document. Frontmatter, fenced blocks, struct tags, and string literals with no space in them are not read — a revision's recorded reason is what somebody decided in their own words, a fenced block is code, and a struct tag or a one-word literal is a key, a file name, or a cause a record is filed under. A few names written with a replaced term keep their names, because a person or a role types them or the harness stores and checks them — the reason `human-gate`, the `yoyo gate` command, a file path such as `docs/designs/needs-design-gate.md` — and `terms.KeptNames` lists them; the term is refused everywhere else. A wording a durable record already carries, which a newer build has to go on reading, is excused as that exact literal in the one file `terms.RecordedValues` names for it, and the excuse is reported once the file no longer carries it. A replaced term's row may excuse a bound persona copy as it excuses a governed document, because the copy is the project's to change; a template under `internal/config/builtin` is never excused. A term of more than one word is looked for however its parts are spaced, so a hyphen, a doubled space, or a line wrap between them does not get one past the check, and a row permits every spelling of its term rather than the one the row happens to write. A new compound is refused by [the rule below](#what-the-terms-check-counts-as-a-new-term); an ordinary word given a new sense has no shape a check can see, which is why the reviewer persona carries the same rule as a finding class. |
| The eight documents this repository carries to its own Lead Product Manager as [what the product ships](configuration.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not) adding up to the ceiling on that set, one of them no longer being where the set names it, or the set no longer fitting the briefing beside the specifications and the bounded sections | `internal/contextbundle` (`product_test.go`) | Reaching the ceiling is a product decision rather than a documentation edit: the set is carried in full by the Lead Product Manager's decision, and the constant's comment says what carrying it costs at the ceiling and names the reduction (yoyodyne-ifd.117.4). It is the one row here that warns before it fails — `make test` prints the set's size after the suite, and a `WARNING:` line for the length of the margin under the ceiling, because `go test ./...` discards what a passing test says. A path that stops resolving is a document the Lead Product Manager silently stops being given, and a set that passes its ceiling and still does not fit the briefing is the specifications having outgrown the reserve, which the failure says. |
| A place the harness enforces role authority that [the authority inventory](authority-inventory.md) does not list, or a listed check whose declaration has moved or been renamed | `internal/authority` | Add the row, or correct the one that moved. The inventory is the statement of what the harness authorizes today and the ground truth the capability registry re-expresses, so an authorization site nothing lists is authority nobody wrote down. The document decides and the check only reports: adding a row lists a check and moving one to the second table excuses it, neither of which is a change to any code. What the sweep can recognize is a floor — a function that names a role and refuses, a name carrying `authoriz` or `authorit`, and the `protect`, `independen`, and `lease` boundaries — so a check outside all of those is still a reviewer's to catch. |
| A place that ends a developer run, a typed cause outside the work or stop class, or a bound's source value that [the run-stop inventory](guides/run-stops/run-ending-sites.md) does not account for — or a listed site that moved, changed count, or disappeared | `internal/orchestrator` (`run_stops_inventory_test.go`) | Account for the new stop, its budget cost, and what remains of the change, or correct the stale row. The sweep counts ending calls and status writes per declaration, so another stop inside an already-listed function also fails; recognized syntax that does not end a run is listed separately with its reason. |
| A row of [the authority inventory](authority-inventory.md) that the role-capability registry neither expresses as a capability question nor names as a gap | `internal/rolecapability` | Answer the row: write the question a call site would ask instead of the role's name, or the reason there is not one yet. The registry is the inventory said once more in capabilities, so a check nobody re-expressed is one the conversion would silently drop — and a gap written down is the honest half of the claim, which is why an unanswered row fails and a gap does not. |
| A place in the Go sources that reads what became of a directive — `Resolved()`, or the `ResolvedAt` behind it — that the audit in `internal/directive` (`disposition_audit_test.go`) does not list, or a listed reader that has moved, gone, or changed how many times it reads | `internal/directive` | Add the row, or correct the one that moved, saying what the read means where it sits. `Resolved` is has-a-disposition and `InForce` is still-applies: a standing instruction carries an outcome the moment somebody records what came of it and goes on applying until the operator withdraws it, so a filter that asked `Resolved` to find out what still constrains work would retire that instruction as soon as its first item was admitted, silently. The audit is the list of every reader and what each one meant by reading it; the sweep is a floor rather than a fence, because it recognizes the call and the field by name, and a reader that reaches the same question another way is still a reviewer's to catch. |
| A place in the Go sources that refuses a record for carrying a field it does not know — a call to `DisallowUnknownFields`, or to the run store's `decodeStrictly` — that the audit in `internal/runstate` (`strictdecode_audit_test.go`) does not list, or a listed site that no longer refuses anything | `internal/runstate` | Decide which the new site is. A read that only says what a record holds — a listing, a dashboard panel, the Slack sink, a command that shows one record — goes through the tolerant door (`decodeTolerating`, or a store's `Read`) instead, because a strict one there stops reporting for as long as a record a newer build wrote stands. A read that precedes a write, or one whose refusal is a visible failure somebody is owed — an agent's reply held to its block, a gate that declines to proceed on a record it can only read part of — is listed with which it is and why. The sweep is a floor: strictness reached another way, such as a `Validate` refusing a value it has no word for, is still a reviewer's to catch. |
| A durable field that [the delivery-pipeline baseline](delivery-pipeline-baseline.md) states, that no recorded trace carries, and that its own not-covered section does not name | `internal/orchestrator` (`baseline_test.go`) | Record a trace that carries the field, or name it in the gap list. The document promises a parity harness that what it does not measure is written down, and that promise was broken three times running while every check was green, because nothing but a reader was holding it. The sweep is a floor: it recognizes field names, so an ordering or a refusal the document states in prose alone is still a reviewer's to catch. |
| A recorded delivery trace that no parity scenario walks, or a scenario whose transcript the trace does not evidence | `internal/orchestrator` (`parity_test.go`) | Write the transcript the trace evidences, name why no built-in definition can express that path, or fix the definition. The built-in workflow definitions are the delivery loop as data, and the only thing that makes them the pipeline rather than a plausible state machine is that every frozen path walks through them. A trace nothing walks is measured by nothing and looks exactly like one that passed. |
| This repository's own copy of the delivery definition, `.yoyodyne/workflows/delivery.yaml`, differing from the built-in it was copied from anywhere but a transition the built-in routes and the copy does not route at all | `internal/orchestrator` (`definition_repository_test.go`) | Carry the change into both files, or, if the divergence is meant, change the test that holds them together. This project keeps its own definition like any other project does, so its runs execute the copy while the parity harness measures the built-in; editing one alone would leave the two measuring different sequences with nothing saying so. The one difference allowed is a transition added to the built-in and not yet adopted by the copy, which is a protected path: the test names each one in its log, and `yoyo config drift` reports it as available. Comments are not compared — the decoded definition is what the digest an instance pins is taken over, and the copy carries a header of its own. |
| No artifact recorded at all in this repository, or a kind this repository files that no role owns | `internal/cli` (`artifact_repository_test.go`) | That is the reader looking in the wrong place, or the ownership table in `internal/artifact` disagreeing with itself, which is code. What the same test reads about a document that loaded — a `supports` entry naming nothing, an artifact reaching no brief, a revision recorded by a role that does not own the document — is escalated rather than failed; see [what these checks report and do not fail](#what-these-checks-report-and-do-not-fail). |
| A claim in the release verb's own suite, [`scripts/cut-release-test.sh`](../scripts/cut-release-test.sh), that no longer holds | `internal/cli` (`release_repository_test.go`) | Read the claim it named and fix `scripts/cut-release.sh`. The verb is shell, so no other check here executes it, and its value is entirely in cuts it refuses — a refusal first exercised on the day it was needed is one nobody had. |
| A claim in the notes writer's own suite, [`scripts/release-notes-test.sh`](../scripts/release-notes-test.sh), that no longer holds | `internal/cli` (`release_repository_test.go`) | Read the claim it named and fix `scripts/release-notes.sh` or `scripts/release-body.sh`. The same argument as the row above, for the other half of the release path: what a release page publishes would otherwise first execute during a publication. |
| The release verb excusing from its clean-tree check a derived export that a run does not declare as churn the primary checkout may acquire | `internal/cli` (`release_repository_test.go`) | Either declare the path in `AllowedPrimaryChanges` as well, or take it back out of `derived_exports`. The containment is one-way on purpose: a run may come to tolerate a path the cut has no business leaving dirty under a tag, so widening the run's list alone is fine and widening the cut's alone is not. |
| A shell file a shell will not parse — every `.sh` here, the tools in `bin`, and the hooks the tracker installs | `internal/composition` | Fix the syntax. Parsing is `bash -n`, which reads a script and runs none of it, so it is safe to point at the release verb and the getting-started walkthrough. It is the floor rather than the gate: shell with a suite gets executed as well. |
| A claim in the install script's own suite, [`scripts/install-test.sh`](../scripts/install-test.sh), that no longer holds — including the `dist` target and [`scripts/install.sh`](../scripts/install.sh) disagreeing about the platforms a release covers, the archive's name, what it holds, or how `checksums.txt` is written | `internal/composition` | Read the claim it named and fix `scripts/install.sh`, or the Makefile line it drifted from. The script is the README's first line and the one part of the install path that is not the binary, because it is the part that fetches the binary; the suite runs it against a fabricated release and a fabricated machine — `curl` and `uname` are stubs on `PATH`, the releases are files under a temporary root — so a platform with no release binary, a download that does not match the published checksums, a `PATH` the binary is not on, and a missing prerequisite are executed rather than asserted, with no network and no published release. The fixtures are packaged the way the installer unpacks, so they cannot disagree with it; the Makefile is the one place the two can drift, and the last block of the suite compares them directly. |
| A YAML or JSON file that does not decode | `internal/composition` | Fix the file. What each one means belongs to whatever reads it — Claude Code, Codex, the tracker, the harness — but one that nothing can parse is this repository's defect whoever owns the schema, and it is not a defect a reviewer reading a diff reliably sees. |
| A workflow that is not shaped like one — no trigger, no jobs, or a job with no runner or no steps | `internal/composition` | Fix the workflow. Decoding is not enough for these: the release workflow is triggered by a tag push, so what is wrong with it would otherwise first misbehave during a real publication. |
| A page the dashboard's script draws from the fixtures under `internal/dashboard/testdata/fixtures` differing from the render recorded under `internal/dashboard/testdata/renders`, a section of the page that reaches none of its four states in any scenario, or a fixture that is not the read model's own shape | `internal/dashboard` (`page_test.go`) | Look at the diff, and if the change to the page was meant, rerun with `-update-renders` and commit the renders with the change. The renders are the evidence a reviewer is handed for each section in each state, so they change when the page does and not otherwise. The script is run by `node`, which this check looks for on the `PATH` and fails without, naming it: a machine without Node compares no renders at all, so passing there would say nothing about the page. The one environment that skips instead is one declaring its own absence of Node in `YOYODYNE_NODE_UNAVAILABLE`, which nothing here sets — see [what a checkout needs besides Go](#what-a-checkout-needs-besides-go). Either way the fixtures' shape and the routes are held. The fixtures are decoded refusing unknown fields, so a field the read model stops carrying fails here rather than leaving the renders showing a page nothing can produce. |
| `CLAUDE.md` and `AGENTS.md` differing by a byte, either one carrying the section `bd setup` writes, or `CLAUDE.md`'s opening no longer saying it is the architect's instructions and linking the product home | `internal/composition` (`sessionfiles_test.go`) | Make the change in both files, or remove what `bd setup` wrote. See [the files an AI session reads on its own](#the-files-an-ai-session-reads-on-its-own). |
| A file no content class recognizes, a class that recognizes nothing, or a class crediting its coverage to a check the project no longer declares | `internal/composition` | Write the class, retire it, or say what covers it now. This is the audit rather than a gate: it holds what this repository is made of against what its declared checks actually exercise, so a new kind of content cannot arrive covered by nothing and unnoticed — which is how shell got here. |

Fixtures written to be malformed on purpose are not walked: anything under a
`testdata` directory is skipped, along with `.git`, `.dolt`, and `dist`.

### What these checks report and do not fail

Some of the checks above read this repository's governed documents — the brief,
the goals, the designs, the decision records, the invariants, and the index at
the door of each of their homes — and some of what they find there is escalated
rather than failed: a `supports` entry naming a document nobody wrote, an
artifact reaching no brief, a revision recorded by a role that does not own the
file, a home whose index is missing or has stopped answering, and a broken link
in a file no developer's change may touch. Each is written to standard error,
opening with `defect in a governed document (escalated;` and naming the role
that owns the home the file is in and the command that reaches that role, and
`make test` stays green.

`go test ./...` discards everything a passing package printed, standard error
included, so the suite's own output never shows them. `make test` therefore runs
the tests that escalate once more with `-v` after the suite — the Makefile names
them in `GOVERNED_DOCUMENT_TESTS` and their packages in
`GOVERNED_DOCUMENT_GATES` — and prints each escalation once, with its route
under it, however many of those tests found it, or
`no defect in a governed document was escalated`. That last step keeps the
tests' own result, so it fails only if one of them fails.
`internal/governeddoc` (`repository_test.go`) fails if a test that escalates is
missing from that list, if the list names a test that does not escalate, or if
the prefix the step looks for no longer opens what `governeddoc.Escalate`
writes, so the step cannot go on saying there was nothing while defects go
unprinted. The same file fails if any test reading this repository's own
documents fails on a `supports` entry naming nothing, an artifact nothing
connects to the brief, or a revision under a role that does not own the file,
so a new test cannot bring back the red build this section describes. Running
`go test` yourself without `-v` shows none of this.

That is not the check going soft. Those files live in directories every
developer's change is refused in
([`internal/protectedpath`](../internal/protectedpath/protectedpath.go)), so a
red build over one stopped every run in the project on a defect no developer
could fix, with the only way out an amendment proposal made while every run
stayed red. The rule is in
[`internal/governeddoc`](../internal/governeddoc/governeddoc.go), and it is drawn
by whether the change in hand may edit the file rather than by what is wrong with
it: a defect in a protected path is its owner's, and one anywhere else is still
the change's and still fails. A document the loader refuses to read at all is
the exception, and fails as the row above says, because a loader that stopped
accepting what this repository ships is code.

Where the escalated ones do fail is `yoyo artifact check`, which reads the
artifacts, the goals stated in them, the invariants, the index at the door of
each home, and every Markdown link written in a protected file, and exits
non-zero on any defect in them. It decides which links are its own by asking
`governeddoc.Protected`, the same question the escalation is decided by, so a
defect escalated here is never one it passes over. It is the command the index
at the door of each home tells an owner to run after editing there — the index
the generator writes does; the committed indexes in this repository do not say
so yet, because an index that already answers its three questions is left as it
is and these are in paths no developer's change may write.

### Why nothing a goals document says reddens this build

Two of the rows above used to fail on the contents of `docs/product`: a goal
written across more than one physical line, and a goal whose `*Supports: ...*`
trailer named a claim the brief does not state. Both are worth fixing and
neither is a defect in any code here. They are how somebody typed a document
they own, and either one can appear from an ordinary edit — rewording a claim in
the brief breaks every trailer that named the old wording, and a hard wrap is
what most editors do to a long sentence.

A build that goes red on that makes the harness the editor of the documents it
exists to serve, and it makes rewriting the document to suit the checker the
cheapest way to get back to green. That is the pressure the states beside them
were already tolerated to avoid, and holding the line halfway was the
inconsistency: the same finding was a note on a release assessment and a red
suite in every developer's `make test`.

So the checks moved to the surfaces that can afford to be right about them,
which are the ones that read a document in front of the person who owns it:

- `yoyo goals list` names each of them on stderr and carries them in `--json` —
  `goals not read`, `goal not linked to the brief`, `goal not written on one
  line`, and `goal identity stated twice`.
- `internal/conformance`'s goals check carries the same set into a release
  assessment, and grades them. A goals document nobody can read, and a
  repository with nothing to check an attribution against, are mismatches and
  refuse the cut. A broken link upstream, a wrapped goal, and an identity two
  active goals carry are notes beside it, because each goal is still stated and
  the work already naming one still resolves.
- `yoyo goals attribution` exits non-zero for a work item naming a goal no goals
  document states, and for one whose recorded goal was written over. That is the
  harm a wrapped or reworded goal actually causes, and it is judged against the
  tracker's own record rather than against anybody's prose.

What the two rows kept is the half that was never about the documents: a report
naming no file, no artifact, or no line is unusable, and that is this
repository's defect rather than the Lead Product Manager's.

### What the terms check counts as a new term

The register lists the terms somebody has already found. To refuse the next one
before it reaches a person, `internal/terms` also reads the harness's own words
wherever a person or a role reads them — every string literal holding a space in
the Go source under `cmd` and `internal`, outside tests and test data; the
personas under `internal/config/builtin` and `.yoyodyne/personas`; the guides;
and the governed documents — and picks out one shape of word mechanically: a
compound, two or more runs of letters joined by hyphens. Nothing else has a
shape a check can tell from ordinary English.

A compound is not read where it is not prose: inside a code span, a link's
target, an HTML tag or comment, a fenced block, or frontmatter; touching a
character that makes it part of a flag, a path, a file name, an address, or a
key (`--stall-after`, `run-stops.md`, `docs/run-stops.md`); between a pair of quotes,
where it is a value being named; in a string with no space in it, which is a
key or an identifier; or as the identifier a Markdown list entry opens with,
such as a goal's `- [visible-spend] The operator can see...`. That identifier
is letters, digits, and single hyphens in square brackets straight after the
list marker, at most 64 bytes, the same form the goals reader takes an
identifier in. The same word anywhere else on the line, or in running prose, is
still read.

What is left is ordinary English, and passes, when:

- its first part is a prefix English builds words with — `re`, `non`, `self`,
  `pre`, `co`, `un`, `mid`, `per`, `in`, and the rest listed in
  `internal/terms/compounds.go`: `re-run`, `non-zero`, `mid-turn`;
- its last part is one English builds adjectives with — `only`, `wide`,
  `facing`, `based`, `local`, `relative`, `time`, and the rest listed there — or
  ends in *-ed*: `read-only`, `operator-facing`, `hand-edited`;
- a part is a number word, or the first part is a single letter: `two-hour`,
  `e-mail` — a single letter further in is an article in a phrase, as in
  `needs-a-human`, and does not count;
- every part is capitalised, which is a name;
- it starts with the harness's own name or a tool's: `yoyodyne-report`,
  `claude-code`;
- it is the name of a Markdown document under `docs/`, which is how a design or
  a decision is cited;
- it is listed under [ordinary compounds](terms.md#ordinary-compounds) in the
  register.

Otherwise it is a term of art, and passes only where the register accounts for
it: a row in either of its tables, whose pattern matches anywhere in the
compound; a term in the vocabulary inventory, whatever its proposed decision,
while that decision is pending; or one of the compounds listed as still to be decided
in `internal/terms/inventory`, which are the ones already written the day this
half of the check began, allowed by name until somebody decides each. A
compound that passes none of these fails `make test`, naming the file and line
and the three answers: the ordinary words, a row in the register, or a place
on the ordinary list for a word nobody would have to look up. A word on the
list of compounds still to be decided that nothing writes any more does not
fail: the test logs it as ready to be taken off the list. Taking a coined word
out of a document is what the list is waiting for, and the run doing it may be
one that may write only documents and cannot edit the list.

The inventory's list of terms is read from `internal/terms/inventory`, the same
package `go run ./scripts/vocabulary` writes
[the inventory document](vocabulary-inventory.md) from, so the check never
depends on that document having been regenerated. Regenerating it after a
decision changes the list is still what keeps the document true.

`make dist VERSION=<tag>` builds the release archives and their checksums into
`dist/`, and `make dist-verify VERSION=<tag>` does that and then unpacks the
archive for the platform it is running on and asserts the binary reports
`<tag>`. That target is the whole of what a release consists of: the release
workflow runs it for a pushed tag and publishes what it produced, and CI runs
the same target on every change [but one made only of governed
documents](#what-github-skips-for-a-documents-only-change), with a placeholder version, so a tag push
reruns a path that is already exercised rather than executing it for the first
time when a failure would mean a botched or missing release.

## What the checks cover, and what they own up to not covering

The declared checks are Go commands, so on their own they read none of the
shell, Markdown, workflow YAML, or Makefile this repository is also made of. A
change made entirely of those passed every gate a run applied with nothing having
exercised it, which is not a gate that was weak — it is a gate that never ran.

`internal/composition` is where that is written down. Every file the repository
carries belongs to a content class there, and every class records either the
declared checks that exercise it and what those checks do with it, or why
nothing does. "Nothing exercises this, and here is why" is a legitimate answer —
a `.png` avatar's defect is how it looks, and the tracker's `.jsonl` exports are
rewritten wholesale from a store that is authoritative elsewhere. What is not
legitimate is the class going unwritten, and that is what the audit holds: a
file no class recognizes fails, so the question gets asked rather than skipped.
So does a class crediting its coverage to a check the configuration no longer
declares, which is the same loss arriving from the other direction.

The census is git's own list — what the repository tracks, plus what it carries
untracked and is not ignoring. Both halves matter. A directory walk would find
build output and scratch files, and a gate failing on those is one people learn
to run with a flag; tracked files alone would miss a run's own new files, which
are untracked at the moment its checks run, and a run introducing a new kind of
content is the case the audit is for.

## Cutting a release

`make release VERSION=<tag>` is that build with its gate in front, so a daily
cadence costs two commands rather than a procedure once
[this tag's notes are on `main`](#every-cut-writes-its-notes) and
[carry their readiness result](#release-readiness):

```sh
make release VERSION=v0.3.0
git push origin v0.3.0
```

It gates on [this release's notes](releases/README.md), on [release
readiness](#release-readiness) and on that result being in the notes `main`
holds, walks [the README's getting-started steps](../scripts/walk-getting-started.sh), runs
`check`, builds and verifies the archives for `<tag>`, then tags the commit
they were built from — in that order, so a red gate refuses the cut, names what
was red, and leaves nothing to undo. It also refuses a tag that is not
`vMAJOR.MINOR.PATCH` or that already exists, a dirty working tree, a checkout
that is not on `main`, and a `HEAD` that is not where `origin/main` is; where
origin is unreachable it says that last one went unchecked rather than passing
over it.

**A cut writes nothing to `main`.** The tag names the commit `origin/main`
held when the gates started, which is the commit the gates ran on; the cut
makes no commit of its own, on `main` or anywhere the tag could name, and the
push it prints is the tag alone. That is what a protected default branch
allows, and it is how the v0.5.0 cut on 2026-09-20 could not finish: the verb
then committed its own housekeeping on `main` and tagged that, and a branch
that requires a pull request refused the push — a pull request produces a
different commit, so the tag named a tree `main` would never hold, and a
second cut had fresh housekeeping it could not push either. So whether `main`
is protected is now asked of the forge before anything is built, both ways a
forge can protect a branch — the `protected` field of
`repos/{owner}/{repo}/branches/<branch>`, which any account that can read the
repository may read, and then the rulesets that apply to it — and the cut says
what that changes rather than
finding out at the push: on a protected branch the readiness result reaches
the notes only through the pull request the cut opens, and publishing is the
tag alone. On a branch that is not protected the path is the same. Where the
forge cannot be asked — `gh` not installed, or a remote it does not know — the
cut says that went unchecked and takes the same path. The branch's protection
endpoint, `repos/{owner}/{repo}/branches/<branch>/protection`, is asked only
once the branch is known to be protected, and only to say which rules apply:
it needs administrator rights and answers anybody else with the 404 it gives
an unprotected branch, so a cut that decided from it told a non-administrator
that a protected `main` was open. Where it will not answer, the cut says the
branch is protected and that its rules could not be read.

Two things the tree carries are handled differently because of that. The
tracker's own exports — `.beads/interactions.jsonl` and `.beads/issues.jsonl`
— do not count as a dirty tree and are never committed: they are derived from
a store that is authoritative elsewhere, the archives a release ships are not
built from them (the notes are drafted from one, and are committed before the
cut), a harness running beside the cut refreshes them for readers and the
walkthrough this gate runs rewrites them itself, so refusing on them would
stall most days of a daily cadence and committing them would be a commit
`main` cannot take. They are excluded from the tree check and left where they
lie; the tag is placed on the commit by hash, so what they look like on disk
changes nothing about what it names. And the readiness result reaches
`docs/releases/<tag>.md` ahead of the tag rather than under it, [through a pull
request of its own](#release-readiness), so the cut that finds it absent stops
there and the cut after the merge goes through. Between them, integration may
land more on `main`; the cut says so and tags the commit its gates ran on,
which `main` still holds, and refuses only a `main` that was rewritten
underneath it.

It stops at the tag. Publishing is the `git push`, which is the irreversible
half and what the release workflow acts on, so it stays something you do
deliberately. [`scripts/cut-release-test.sh`](../scripts/cut-release-test.sh)
executes every one of those refusals against fabricated repositories, and
drives a scratch remote whose `main` refuses every direct push through the
two-cut loop to a pushed tag, and `make test` runs it, so changing the verb is
checked by the same command as changing anything else.

**The harness can cut it instead.** A release the Lead Product Manager decided
has its own work item, and that item's reviewed run is where the notes are
drafted, curated, and stamped. Its change lands them on `main` like any other.
Under `approvals.releases: automatic` the supervisor's maintenance pass then
runs this same verb, with `YOYODYNE_RELEASE_CUT=automatic`, as the checks of a
cut it makes itself, and pushes the tag under the harness's identity.
[Cutting a decided release](operations.md#cutting-a-decided-release) says what
it checks, what it refuses, and how an interrupted cut is finished. In that
mode the verb prepares nothing and tags nothing. Notes that are missing, or a
readiness result that is not current, make it exit 3, writing no draft, no
branch, and no pull request, and the harness hands the release back to the Lead
Product Manager. A checkout on a detached `HEAD` is accepted, because the
harness cuts in a worktree of its own at the commit the release's notes name.
That commit has to be one `origin/main` holds, but not its tip, because the
notes land on `main` after it. The notes are read from the file
`YOYODYNE_RELEASE_NOTES` names, which the harness writes from `origin/main`,
because the named commit's own tree does not carry them. Origin being
unreachable refuses the cut rather than being named as unchecked. Once every
check passes, the verb prints `checked commit: <commit>` and exits 0 without writing a tag.
Under `human`, the default, everything above is yours, unchanged.

## Release readiness

`make check` says the code does what its tests say. A tag says more than that:
that the system still matches what it records about itself. So the cut runs
[`yoyo conformance`](artifacts.md#asking-all-of-this-at-once-before-a-tag)
before it spends the walkthrough — the artifacts and their references, the links
the documentation makes to itself, the invariants, and every admitted work
item's attribution to a goal, with staleness surveyed alongside and refusing
nothing. A divergence refuses the tag and names every mismatch the check that
found it collected; nothing is written.

The sequence those checks run in is not in the code. It is a
[workflow definition](configuration.md#the-release-readiness-workflow) — data in
the project-owned format, selecting actions the harness registered in Go —
validated and compiled before the first check runs, and walked by the workflow
runtime one durable transition at a time. It is the first sequence this harness
runs that never existed as Go control flow, which is the point of it: the same
checks, ordered by a file a project can read and replace, and no way for that
file to make the gate perform anything but reads.

The cut asks for it as the Markdown section a release's notes carry, and there
is one invocation rather than two — a gate read one way and a notes section
written from a second run would be two results, and only one of them would be
the one that refused or did not. On a green cut that section has to be in
`docs/releases/<tag>.md` on `main` before the tag exists, between two
HTML-comment markers, replacing an earlier one rather than accumulating beside
it, and leaving everything the Lead Product Manager wrote around it alone. It gets
there the way every other change reaches `main`: a cut that finds the notes
carrying no result, or a stale one, commits the stamped notes on a branch
named `release/<tag>-readiness-<commit>` on top of the commit `origin/main`
holds — with plumbing, so nothing in the checkout is touched — pushes it, opens
the pull request for it where `gh` is installed, says so, and stops before
spending the walkthrough. Merge it and cut again; the second cut finds the
result current and goes through. A cut run again before the merge finds the
branch and says so rather than pushing over it.

"Current" is the verdict and the pinned definition, not the whole section: the
counts in a reading move with the tracker every day, and a harness running
beside the cut moves them between the merge and the next cut, so a stamp held
to the whole text would never be current and the loop would never close. What
the notes record is the reading the first cut took, one commit behind the tag;
what the tag certifies is that a second reading, on the tree it names, ended
the same way — and a mismatch on that second reading refuses the tag before
anything is stamped.

## Every cut writes its notes

A release nobody can read is a release nobody adopts, so
[`docs/releases/<tag>.md`](releases/README.md) is a gate rather than a courtesy.
For a release the Lead Product Manager decided, the loop below is the release
item's reviewed run, not yours. It drafts the notes with
`scripts/release-notes.sh`, curates them, puts the section
`yoyo conformance --notes --from-export` prints between the readiness markers,
and lands the file through review. The harness's cut then finds it on `main`
([above](#cutting-a-release)). What follows is the manual cut, which is what a
project under `approvals.releases: human` runs.
The cut checks for it before it spends the walkthrough, and a tag with no notes
is the first of the two refusals that leave something behind: it drafts them
and stops. The second is the readiness stamp, committed on a branch and opened
as a pull request, which is the second `make release` in the loop below.

```sh
make release VERSION=v0.3.1        # drafts docs/releases/v0.3.1.md and refuses
$EDITOR docs/releases/v0.3.1.md    # place each item; the judgement is yours
git add docs/releases/v0.3.1.md    # the draft is a new file, so -a will not do
git commit -m "v0.3.1 release notes"
git push origin main               # or a pull request, where main is protected
make release VERSION=v0.3.1        # stamps the readiness result on a branch,
                                   # opens its pull request, and stops
                                   # ...merge it, and bring main up to date...
make release VERSION=v0.3.1        # green, and the tag names what main holds
git push origin v0.3.1
```

The `git add` is not a flourish: the drafted notes are a file git has never seen,
so `git commit -a` stages nothing and stops with "no changes added to commit".

**The push is not optional, and it is not the tag push.** The cut
refuses a `HEAD` that is not where `origin/main` is, so a notes commit that
exists only in your checkout stops the *second* `make release` rather than the
first — and it stops it before the notes gate, so the message you get names the
remote rather than the notes. This repository protects `main` against direct
pushes, so its own notes commit reaches `main` the way every other change does,
through a branch and a merged pull request; the direct push above is the short
form for a repository that permits one. Either way the cut runs once
`origin/main` carries the notes. Only a checkout whose origin is unreachable
skips this, and the cut says that went unchecked rather than passing over it.

**The second `make release` is not a retry.** The notes you committed carry no
readiness result — a draft never does — so the cut that finds them on `main`
[stamps the result into them on a branch and opens the pull request for
it](#release-readiness), and that is the second stop. It is a pull request like
any other, so it goes through the same review and checks, and the cut after
the merge is the one that tags. Nothing here is written to `main` by the cut
itself, which is what a protected `main` permits.
[`scripts/cut-release-test.sh`](../scripts/cut-release-test.sh) executes this
loop against a scratch repository with a real remote, unpushed notes and all,
and again against one whose `main` refuses every direct push.

The draft comes from the tracker rather than the commit log:
[`scripts/release-notes.sh`](../scripts/release-notes.sh) reads the work items
closed between the previous tag and this one out of the tracker's export,
`.beads/issues.jsonl`, and carries their titles, their descriptions, their
types, the goals they served, and — for an item that did not come from a person
— which persona asked for it. A commit message says what one change did; the
item behind it says what somebody wanted, which is the difference between notes
and a changelog. The export rather than `bd` is what it reads, so a draft needs
no tracker on the machine and can be made from any checkout carrying the
export. `make release-notes VERSION=<tag>` drafts one on its own, and
`bash scripts/release-notes.sh <tag> --print` shows one without writing it.

Every entry the draft writes has one shape, which is the operator's:

```markdown
- **The title** (`yoyodyne-ifd.404`)
  Serves: the goal the item names
  Requested by the reviewer: the reason, in the reviewer's own words

  The item's description, paragraph by paragraph.
```

The `Requested by` line is there only for an item that did not originate with a
person, and which those are is read off the admission the item's own notes
record rather than guessed from its description: an item admitted from a role's
collected report names that role and carries the report's own words; an item
the development manager carved out of a parent names the development manager,
the parent, and the reason recorded — ``Requested by the development manager,
decomposing `yoyodyne-ifd.209`: …``. An item the Lead Product Manager admitted with
neither is the ordinary case, work the operator asked for through her, and
carries no such line, because the notes do not say which person asked and
guessing would be worse than silence. The two patterns that read those
admissions are held against the harness's own note writers by a test in
`internal/chat`, so a change to either wording fails there by name rather than
quietly dropping the line.

The releases cut before this shape existed — [`v0.3.0`](releases/v0.3.0.md),
[`v0.4.0`](releases/v0.4.0.md), and [`v0.5.0`](releases/v0.5.0.md) — carry
titles and goals only. Redrafting one of them is `bash scripts/release-notes.sh <tag> --force`, and
it is a person's commit rather than a run's: with every description in it,
v0.5.0 redrafts to some 300 KB, which is more than the review gate's patch
bound will show a reviewer and more than [the forge accepts as a release
page's body](#what-a-release-page-carries), and the draft writes over the
intro and the placement the Lead Product Manager made by hand, so both have to be
carried back into it.

The drafted shape is where curation starts, not the shape the published file
has to keep. A release covering a long stretch can draft far past what a
release page accepts: `v0.6.0`'s draft, from 632 closed items, ran to about
1.3 million characters against the forge's 125,000. Its notes,
[`v0.6.0.md`](releases/v0.6.0.md), therefore group the items into entries by
what they changed, each with a short account, the goals its items served, and
every item's identifier, so nothing that shipped goes unnamed and the tracker
still holds each item's own text. [The release notes' own
index](releases/README.md) says the same.

Only what the tracker calls **closed** reaches the notes. An id in a commit
message says work touched that item, not that the item is done — a parent epic
is named by every child's commit, and a multi-part item by each part as it lands
— so publishing either as shipped is the one lie this is careful about. Items
dropped for not being closed are counted in the output, alongside the tokens
that looked like ids and are not in the tracker at all, so neither exclusion is
silent.

Where the draft puts each item is placed from its type, and **that placement is
a starting point rather than an answer**: which work is key functionality, which
is an enhancement, and which fix is critical enough to go up to the top is the
Lead Product Manager's judgement until the post-v1 release-manager role exists. The
three sections and their order are the operator's and are not the draft's to
change. [`scripts/release-notes-test.sh`](../scripts/release-notes-test.sh)
executes the placement rule, the section order, the entry shape — three items
side by side, one the operator asked for, one from a reviewer's report, one the
development manager decomposed — and the refusals against a fabricated
repository and a fabricated export, and `make test` runs it.

## What a release page carries

The release workflow publishes that same file as the release page's body, with
the install preamble under it, so the release page and the repository tell one
story rather than two. That is the whole of the page: the tag's notes, the
preamble, the three platforms' archives, and their checksums. The forge is
never asked for its own generated notes. Those are a changelog — every commit
since the previous tag, each saying what one change did — and the distinction
above is not a nicety: on v0.5.0 the publish step passed `--generate-notes`
beside `--notes-file`, the forge appended some six hundred commits under 84,765
characters of curated notes, and refused the whole body as longer than the
125,000 characters it accepts. The notes grow with the backlog, so that would
have refused every release from there. `internal/cli`'s release test reads the
workflow's publish step and fails on the flag by name.

The archives are built at the commit the tag names. A binary records the commit
it was built from beside the version it is stamped with, and v0.5.0's local cut
built its archives before its own housekeeping commit, so they named a commit
the tag did not and were rebuilt by hand. A cut makes no such commit any more
— [it writes nothing to `main`](#cutting-a-release), and tags the commit its
archives were built from — so a local cut's archives and its tag now name the
same commit. What ships is still the workflow's own build rather than a local
one: its checkout is the tag's own commit, and a step ahead of the build
asserts `HEAD` is what the tag resolves to rather than trusting that it is.

[`scripts/release-body.sh`](../scripts/release-body.sh) is the composition,
kept as a script rather than inline in the workflow because workflow YAML on a
tag trigger first executes during a real publication. It measures what it
composed: at 75 percent of the forge's limit it warns on stderr, where the
workflow's log shows it, and over the limit it refuses, naming the length and
the file to shorten, so a body too long is refused here with a reason rather
than by the forge with a status code. Both figures are read from the
environment, `RELEASE_BODY_LIMIT` and `RELEASE_BODY_WARN_PERCENT`, which is how
the test above drives them against notes a few hundred bytes long. That test
holds the body to being the notes and the preamble and nothing else, byte for
byte, and covers what a tag with no notes file publishes.

A release is tagged at the commit its notes name, and the notes land on `main`
after it, so the tagged commit's own tree has no notes, or an earlier draft that
names another commit or none. The script then
reads them from the branch `RELEASE_NOTES_FROM` names — the workflow sets it to
the repository's default branch, and it is `origin/main` otherwise — and takes
them only where they
say "up to and including commit `<sha>`" of the very commit the tag names.
Notes there that name another commit, or none, publish the install preamble
alone, saying why on stderr, or the tree's own notes where it has some, with a
warning where those name a different commit.
