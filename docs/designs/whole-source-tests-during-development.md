---
id: whole-source-tests-during-development
kind: design
title: Tests that read the whole checkout run in every change's checks before review
supports:
    - v1-goals
built: built
parent: checks-design
passages:
    - id: p1.1
      at: how-a-project-declares-such-tests-in-any-language/1
      words: The harness needs no new setting for this.
      changed: 1
    - id: p1.2
      at: how-a-project-declares-such-tests-in-any-language/2
      words: A path check (path_checks). This is a command,
      changed: 1
    - id: p1.3
      at: how-a-project-declares-such-tests-in-any-language/3
      words: The project's own check command, which can read
      changed: 1
    - id: p1.4
      at: how-a-project-declares-such-tests-in-any-language/4
      words: Once the checks design's one narrowing policy is
      changed: 1
    - id: p1.5
      at: what-this-repository-does/1
      words: This repository keeps its declaration where it already
      changed: 1
    - id: p1.6
      at: what-this-repository-does/2
      words: The second line keeps the word documents, so
      changed: 1
    - id: p1.7
      at: what-this-repository-does/3
      words: This also gives the effect the checks design
      changed: 1
    - id: p1.8
      at: when-it-runs/1
      words: It runs in the checks a run makes
      changed: 1
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T21:50:20.788661Z
    reason: 'yoyodyne-hczrn: the header said proposed, but the build landed on December 27 (yoyodyne-ifd.429.312). Checked against main c64a30b0a and marked built. The decision and the rejected alternatives are unchanged; the section on what happened before is put in the past, the measured cost is written in, and the build section says what was built.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T21:50:20.788661Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 170, for document-170.1 under the automatic approval policy
---
# Tests that read the whole checkout run in every change's checks before review

Part of: overview > checks > checks-design

This design answers the item asking that tests which scan the whole source run while a change is developed (yoyodyne-ifd.429.312). It serves the goal that development runs nearly autonomously: a failure a developer could have been shown before review should not cost a repair round after it, and in the run on where each named epic stands (yoyodyne-9k1y.10) two of four repair attempts went on such tests and the stop left all three developer slots empty. It sits under [the checks design](checks-design.md), whose section on narrowing a run's checks it applies to this repository now, before that design's one narrowing policy is built.

It was written against main at commit b3584d93, and checked again on December 30, 2026 against main at c64a30b0a, once it was built.

It names no code of its own. The files its build changed, `scripts/check-scope.sh`, its test and the Makefile, are already covered by the guide on running the checks, `docs/guides/developing-yoyo/running-the-checks.md`, and that guide is the document a later change to them makes stale.

## What happened before this

Before review, this repository's `make test` runs only the Go packages a change touches, with the packages that import them, as the harness hands them in `YOYODYNE_CHANGED_GO_PACKAGES`. `scripts/check-scope.sh` decides what runs. It printed a second line reading `documents` only when the change also touched a file outside every Go package, such as a document, the Makefile, a script or the configuration. Only then did the Makefile run `DOCUMENT_TESTS` beside the packages. `DOCUMENT_TESTS` is the list of every test that reads this checkout from outside its own package.

`DOCUMENT_TESTS` was already complete. A test in `internal/composition` finds every test that climbs out of its package to the top of the checkout and fails when one is missing from the list. Both tests from that run were on it: the audit of directive disposition reads in `internal/directive`, and the audit in `internal/runstate` of what writes a run's record from outside that package.

So the list existed and was held against the source. What was missing was that a change made only of Go files never ran it, and the check of the whole module on the merge candidate was the first to meet these tests.

## Decision

### How a project declares such tests, in any language

The harness needs no new setting for this. A project already has two ways, neither of which names a language:

- A path check (`path_checks`). This is a command, plus a file listing in gitignore form the paths the command vouches for. A file listing every source path, such as `*.go` or `*.py`, adds the command to the checks of every change touching a source file. Path checks run in the same checks a run makes before review as the configured checks, and their failures reach the developer as a repair round in the same way.
- The project's own check command, which can read the changed paths itself, as this repository's `make test` does.

Once the checks design's one narrowing policy is built, either way becomes a path rule there. That design already says tests guarding code outside their package are declared by the paths they guard. This design changes nothing about that policy.

### What this repository does

This repository keeps its declaration where it already is: the Makefile's `DOCUMENT_TESTS`, held complete by `internal/composition`. `scripts/check-scope.sh` changes as follows. For `test`, whenever the change touches any file at all, other than only the tracker's exports, it prints the second line. Every narrowed `make test` therefore runs the listed tests beside the packages, whatever packages the change touches. The race check is unchanged. Formatting, vet and the other checks are unchanged. A change touching nothing still runs nothing.

The second line keeps the word `documents`, so the Makefile's loop does not change. The script's opening comment and the Makefile's comments above `test` and `DOCUMENT_TESTS` say that the list now runs for every change, and why. The same applies to the guide on running the checks, wherever it says when the list runs.

This also gives the effect the checks design wants from its path rule for `internal/runstate`: any changed Go file runs the check that refuses a whole save of a run's record from another package. That test is on the list.

### When it runs

It runs in the checks a run makes before review, whose failure goes back to the developer as a repair round. It uses the same `make test` invocation the configuration already names. Checks on a merge candidate are told the whole module and run everything already, so nothing changes there.

## Cost

The list includes the doccheck tests, and the audit that reads the types of every package in the module to find what writes a run's record. That adds time to every narrowed `make test`.

The developer of the build measured it on this machine, for a change touching one small package. The median of three runs was 35 seconds before the change (35, 26 and 40) and 169 seconds after it (169, 138 and 175). So it adds about 2 minutes 14 seconds. The figures are recorded on the item.

The limit set before measuring was five minutes. Had the median added more, the architect would have decided whether to split the list into tests that read Go source and tests that read only documents. It did not, so the list stays whole. Splitting it has a cost of its own: nothing holds a shorter list complete, and a test missing from it is the failure this design removes.

## What was built

One item, which landed on December 27, 2026 (yoyodyne-ifd.429.312):

1. `scripts/check-scope.sh` prints the second line for `test` for every change that touches a file other than only the tracker's exports, with its reason on standard error. Its comments, and the Makefile's comments above `test` and `DOCUMENT_TESTS`, say so.
2. `scripts/check-scope-test.sh` holds it. One case changes only a Go file in one scratch package, and shows that `make test` runs that package and the listed tests in other packages. Another has the stand-in `go` fail a listed test in another package, and shows that `make test` exits with a failure. A third shows that a change to only the tracker's export runs nothing.
3. The guide on running the checks, and the guide on where checks run, say the list runs for every change.
4. The measurement above.

## How a reviewer checks it

- A change touching only Go files in one package runs, in its narrowed `make test`, every test `DOCUMENT_TESTS` names, and a failure there fails the check before review.
- The race check selects exactly what it did before for every case in the scope test.
- No harness code reads a language, and no new setting exists.
- The measurement is recorded on the item.
- `make test` passes.

## Alternatives rejected

- **A new harness setting naming the tests that read the whole source.** Path checks and the project's own command already let any project say this. A third way would sit beside them and drift from them.
- **A path check in `.yoyodyne/config.yaml` running the list on every source change.** It works, but this repository's check configuration is changed through its own reviewed path rather than by a developer run. The Makefile already holds the list and its guard.
- **Adding the tests' packages to the narrowed packages.** That would run `internal/orchestrator` and `internal/runstate` whole on every change, which is the load narrowing exists to avoid. The list runs those tests by name.
- **Leaving the tests to the merge candidate's check of the whole module.** That was the behaviour before this design, and it is the cost this design removes.
- **Having the harness find tests that read the whole source.** That would build Go into the harness, which the goal of supporting any language rules out.
