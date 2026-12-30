---
id: cutting-a-release
kind: guide
title: Cutting a release of yoyo
covers:
    - scripts/cut-release.sh
    - scripts/release-notes.sh
    - scripts/release-body.sh
    - .github/workflows/release.yml
checked_at: 0e6fbb50d619429317ab8df8f740a4975af2d80f
built: built
parent: releases
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T01:48:12Z
    reason: Moved from docs/developing-yoyo.md when that guide was split by reader into four guides under docs/guides/developing-yoyo, each under 60 KB.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T14:45:15.045759Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5649, for document-5649.1 under the automatic approval policy
---
# Cutting a release of yoyo

Part of: overview > releases

For whoever cuts a release of yoyo by hand, and for someone changing how a
release is cut. It answers what `make release` checks and refuses, how a
release's readiness result and notes reach `main`, and what the release page
carries. [Running the checks](running-the-checks.md) covers the checks a cut
runs.

`make dist VERSION=<tag>` builds the release archives and their checksums into
`dist/`, and `make dist-verify VERSION=<tag>` does that and then unpacks the
archive for the platform it is running on and asserts the binary reports
`<tag>`. That target is the whole of what a release consists of: the release
workflow runs it for a pushed tag and publishes what it produced, once the
targets `make check` names have each passed in a job of their own, side by
side, on the tagged commit, and CI runs
the same target on every change [but one made only of governed
documents](running-the-checks.md#what-github-skips-for-a-documents-only-change), with a placeholder version, so a tag push
reruns a path that is already exercised rather than executing it for the first
time when a failure would mean a botched or missing release.

## Cutting a release

`make release VERSION=<tag>` is that build with its checks in front, so a daily
cadence costs two commands rather than a procedure once
[this tag's notes are on `main`](#every-cut-writes-its-notes) and
[carry their readiness result](#release-readiness):

```sh
make release VERSION=v0.3.0
git push origin v0.3.0
```

It checks for [this release's notes](../../releases/README.md), checks [release
readiness](#release-readiness) and that its result is in the notes `main`
holds, walks [the README's getting-started steps](../../../scripts/walk-getting-started.sh), runs
`check`, builds and verifies the archives for `<tag>`, then tags the commit
they were built from — in that order, so a check that fails refuses the cut, names what
was red, and leaves nothing to undo. It also refuses a tag that is not
`vMAJOR.MINOR.PATCH` or that already exists, a dirty working tree, a checkout
that is not on `main`, and a `HEAD` that is not where `origin/main` is; where
origin is unreachable it says that last one went unchecked rather than passing
over it.

**A cut writes nothing to `main`.** The tag names the commit `origin/main`
held when the checks started, which is the commit the checks ran on; the cut
makes no commit of its own, on `main` or anywhere the tag could name, and the
push it prints is the tag alone. That is what a protected default branch
allows, and it is why the v0.5.0 cut could not finish: the verb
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
walkthrough the cut runs rewrites them itself, so refusing on them would
stall most days of a daily cadence and committing them would be a commit
`main` cannot take. They are excluded from the tree check and left where they
lie; the tag is placed on the commit by hash, so what they look like on disk
changes nothing about what it names. And the readiness result reaches
`docs/releases/<tag>.md` ahead of the tag rather than under it, [through a pull
request of its own](#release-readiness), so the cut that finds it absent stops
there and the cut after the merge goes through. Between them, integration may
land more on `main`; the cut says so and tags the commit its checks ran on,
which `main` still holds, and refuses only a `main` that was rewritten
underneath it.

It stops at the tag. Publishing is the `git push`, which is the irreversible
half and what the release workflow acts on, so it stays something you do
deliberately. [`scripts/cut-release-test.sh`](../../../scripts/cut-release-test.sh)
executes every one of those refusals against fabricated repositories, and
drives a scratch remote whose `main` refuses every direct push through the
two-cut loop to a pushed tag, and `make test` runs it, so changing the verb is
checked by the same command as changing anything else.

### Which checks run where

A cut you make by hand runs every check on your machine. A cut the harness
makes takes GitHub's result for a check where GitHub has already passed it on
the exact commit being tagged, and runs the rest here:

| Check | Where it runs in the harness's cut |
|---|---|
| `make fmtcheck`, `make test`, `make race`, `make vet`, `make getting-started`, and the tracker's own tests (`go test ./internal/beads -run Conformance`), which GitHub runs in its getting-started job | GitHub's result is taken where the job passed for the push that left `main` at that commit; otherwise here |
| the notes, release readiness and the release build (`make dist-verify`) | always here |
| `make test-macos`, the tests only macOS runs | always here |
| `make test-release`, the tests GitHub's machines skip for want of a program | always here, once, without the race detector |

[`scripts/release-checks.github`](../../../scripts/release-checks.github) names
each check in the first row with its workflow and job. The harness reads it
from the commit being tagged and takes no result it does not name. A pull
request's result is never taken, because GitHub ran that on the pull request's
own commit or on a trial merge.

Where `make test` or `make race` has to run here, it leaves out the tests
`make test-release` has already run, so none of them runs twice or under the
race detector. A cut made by hand, and one of a commit with no list, runs
`make check` whole, those tests included.

What GitHub says of a check decides what happens to it:

- **Passed:** it is not run here. The release's record and the release item's
  note give its link.
- **Failed:** the release stops, says which check and gives its link. Nothing is
  run here to overrule it. Each maintenance pass asks again, and the release
  goes on once the check passes on GitHub for the same commit: run the failed
  job again there, or name a later commit in the notes.
- **Still running, or GitHub does not answer:** each pass asks again. Two hours
  after the first time, the check runs here.
- **Cancelled, skipped or never run:** it runs here.

What runs here waits in the same line as other runs' heavy checks, one release
at a time ([how the line works](../configuration/where-checks-run.md#how-many-of-a-heavy-check-may-run-at-once)).
After half an hour in line the release is the next to go. It never runs beside
more checks than the configured limits allow.

A commit from before `scripts/release-checks.github` existed carries no list, so
every check of its release runs here.

**The harness can cut it instead.** A release the Lead Product Manager decided
has its own work item, and that item's reviewed run is where the notes are
drafted, curated, and stamped. Its change lands them on `main` like any other.
Under `approvals.releases: automatic` the supervisor's maintenance pass then
runs this same verb, with `YOYODYNE_RELEASE_CUT=automatic`, as the checks of a
cut it makes itself, and pushes the tag under the harness's identity.
[Which checks run where](#which-checks-run-where) says what it takes from GitHub, and
[cutting a decided release](../supervisor-passes.md#cutting-a-decided-release) says what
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
[`yoyo conformance`](../documents/document-identity.md#asking-all-of-this-at-once-before-a-tag)
before it spends the walkthrough — the artifacts and their references, the links
the documentation makes to itself, the invariants, and every admitted work
item's attribution to a goal, with staleness surveyed alongside and refusing
nothing. A divergence refuses the tag and names every mismatch the check that
found it collected; nothing is written.

The sequence those checks run in is not in the code. It is a
[workflow definition](../configuration/goals.md#the-release-readiness-workflow) — data in
the project-owned format, selecting actions the harness registered in Go —
validated and compiled before the first check runs, and walked by the workflow
runtime one durable transition at a time. It is the first sequence this harness
runs that never existed as Go control flow, which is the point of it: the same
checks, ordered by a file a project can read and replace, and no way for that
file to make the readiness check perform anything but reads.

The cut asks for it as the Markdown section a release's notes carry, and there
is one invocation rather than two — a check read one way and a notes section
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

The section lists at most twenty notes for each check and counts the rest,
because notes refuse nothing and the staleness survey's can name nearly every
admitted item once a goals document is reworded: unbounded, that list alone
ran past what [a release page accepts](#what-a-release-page-carries).
Mismatches, which do refuse, are listed to the same number and counted the
same way. `yoyo conformance` without `--notes` lists every note.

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
[`docs/releases/<tag>.md`](../../releases/README.md) is a requirement rather than a courtesy.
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
first — and it stops it before the check for the notes, so the message you get names the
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
[`scripts/cut-release-test.sh`](../../../scripts/cut-release-test.sh) executes this
loop against a scratch repository with a real remote, unpushed notes and all,
and again against one whose `main` refuses every direct push.

The draft comes from the tracker rather than the commit log:
[`scripts/release-notes.sh`](../../../scripts/release-notes.sh) reads the work items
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
- **The title** (`<item id>`)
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
decomposing `<parent id>`: …``. An item the Lead Product Manager admitted with
neither is the ordinary case, work the operator asked for through her, and
carries no such line, because the notes do not say which person asked and
guessing would be worse than silence. The two patterns that read those
admissions are held against the harness's own note writers by a test in
`internal/chat`, so a change to either wording fails there by name rather than
quietly dropping the line.

The releases cut before this shape existed — [`v0.3.0`](../../releases/v0.3.0.md),
[`v0.4.0`](../../releases/v0.4.0.md), and [`v0.5.0`](../../releases/v0.5.0.md) — carry
titles and goals only. Redrafting one of them is `bash scripts/release-notes.sh <tag> --force`, and
it is a person's commit rather than a run's: with every description in it,
v0.5.0 redrafts to some 300 KB, which is more than the size limit on a reviewed
patch will show a reviewer and more than [the forge accepts as a release
page's body](#what-a-release-page-carries), and the draft writes over the
intro and the placement the Lead Product Manager made by hand, so both have to be
carried back into it.

The drafted shape is where curation starts, not the shape the published file
has to keep. A release covering a long stretch can draft far past what a
release page accepts: `v0.6.0`'s draft, from 632 closed items, ran to about
1.3 million characters against the forge's 125,000. Its notes,
[`v0.6.0.md`](../../releases/v0.6.0.md), therefore group the items into entries by
what they changed, each with a short account, the goals its items served, and
every item's identifier, so nothing that shipped goes unnamed and the tracker
still holds each item's own text. [The release notes' own
index](../../releases/README.md) says the same.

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
change. [`scripts/release-notes-test.sh`](../../../scripts/release-notes-test.sh)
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

[`scripts/release-body.sh`](../../../scripts/release-body.sh) is the composition,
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
