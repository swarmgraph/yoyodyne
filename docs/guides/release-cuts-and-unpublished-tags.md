---
id: release-cuts-and-unpublished-tags
kind: guide
title: Cutting a decided release, and a pushed release tag that was never published
covers:
    - internal/releasecut
    - internal/runstate/releasecut.go
    - internal/cli/release.go
checked_at: 5a3c66e529c52db26ae3b9ef236a7e78641a9d65
built: built
parent: supervisor
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-25T14:28:38.877065Z
    reason: 'yoyodyne-3o1gn: the maintenance pass guide is over the size a guide under the supervisor part may hold. Its two release sections (lines 448 to 697 at commit 18d950c7, about 19 KB) move here word for word, with their headings raised two levels and an opening paragraph added. The old guide is revised after this lands: it drops the moved text, keeps the ''Cutting a decided release'' heading as a pointer so the five links to it still reach it, and gives these covered paths to this guide; the supervisor part then links down to this guide.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-25T14:28:38.877065Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7041, for document-7041.1 under the automatic approval policy
---
# Cutting a decided release, and a pushed release tag that was never published

Part of: overview > supervisor

This guide is for someone following a release the Lead Product Manager decided: how it is cut, by you or by the supervisor's maintenance pass, and what that pass does about a release tag on origin that GitHub never published. It describes the release step of [the maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass), and was moved out of that guide, word for word, so each guide stays well within the size a guide may hold.

## Cutting a decided release

A release is decided by the Lead Product Manager. Her sweep admits a release
item titled for its version, such as `Cut v0.6.0: …`, and that item is the
decision. Its own reviewed run does the preparation: it drafts and curates
`docs/releases/<version>.md`, stamps the readiness result into it with
`yoyo conformance --notes --from-export`, and lands both on `main` through
review like any other change. `--from-export` is there because a developer run
can open neither the tracker nor the harness's state: the run reads the work
items from the tracker's export in its worktree, and the result says so. The
cut always takes its own reading through the tracker and refuses a stamp whose
verdict or definition that reading does not match. What remains is the cut and the tag push, and who does them is
`approvals.releases`:

```yaml
approvals:
  releases: automatic   # the harness cuts; "human", the default, leaves it to you
```

**The release item stays open until its tag is on origin.** The run that lands
the notes does not close the item, whatever its developer claims: the tag is
cut after the notes land, so the item is left open and parked with a reason
beginning "The notes for `<version>` landed through run …", which keeps any
other run from being started on it. Under either setting, the maintenance
pass's release step closes the item once origin holds the tag, and the close
records the tag and the commit it names. A release whose run left it parked
in the ordinary words a run uses when its developer or reviewer called the
landing evidence, beginning "yoyodyne run `<run>` landed evidence for this
item …" or "… landed a change its independent reviewer approved as
evidence …", is read the same way: its notes landed, and what it waits on is
its tag. A release the Lead Product Manager parks for any other reason, and
one a run parked because it was raised or its claim could not be read,
carries its own reason instead and is left alone.

**Only an item that passes the release test owes a tag.** The test is the
whole of how the harness knows a release: the item is unfinished, its title
begins `Cut <version>` or `Cut release <version>`, such as `Cut v0.9.0: …`,
and the Lead Product Manager admitted it. An item titled `Release v0.8.0: …`,
or one titled as a release that another role admitted, closes on landing as
ordinary work and no tag is cut for it. So the test is asked wherever that
would otherwise go unsaid (`internal/releasecut/recognise.go`):

- **At admission.** A creation whose title opens by releasing a version in
  another form, or a release title a role other than the Lead Product Manager
  is admitting, is refused with the title and origin a release needs, and
  nothing is written. A creation that only reads like a release, because it is
  labelled `release` or its description asks for a version to be cut, is
  admitted and the role is told no tag would be cut for it. An update that
  retitles an item is judged the same way, and only a title is refused, since
  no update can change who admitted the item.
- **In what the run is shown.** The developer and the reviewer of a release, or
  of an item that reads like one, are told whether the harness owes its tag,
  and the reviewer is told that a summary promising a tag nobody owes is
  untrue.
- **On the item when it lands.** An item that reads like a release and fails
  the test has a line beginning "No release tag is owed for this item" written
  in its run's notes before it closes, naming which part of the test it failed
  and the title and origin it would have needed.

**Under `human`** the cut is yours, exactly as
[cutting a release](developing-yoyo/cutting-a-release.md#cutting-a-release) describes:
`make release VERSION=<version>` in the primary checkout, then the
`git push origin <version>` it prints. The maintenance pass's release step
runs and tags nothing. For each release whose notes have landed and whose tag
origin does not hold, it says once, in a note on the item, that cutting it is a
step only you can take, naming those two commands. It also files one warning
opening `human-gate:`, which the Lead Product Manager records as yours, so it
is listed with the other things waiting on you.

**Under `automatic`** the maintenance pass cuts it. On a pass with nothing
else in the way, the step:

1. finds the lowest-numbered release item that the Lead Product Manager
   admitted, that is not closed, and whose tag origin does not hold;
2. reads the commit origin's default branch holds, and the release's notes,
   `docs/releases/<version>.md`, as that commit carries them;
3. checks that the notes are there and last changed after the release was
   decided, and reads the commit they name, in the words "up to and including
   commit `<the commit's whole name>`". A release covers everything up to that
   commit and is tagged there, and its notes land on `main` after it, so notes
   waiting in review never claim work that landed while they waited;
4. asks GitHub how the checks that commit's `scripts/release-checks.github`
   names ended there, for the push that left `main` at that commit, and takes
   each finished pass in place of running the check here
   ([which checks run where](developing-yoyo/cutting-a-release.md#which-checks-run-where)).
   It then runs every other check a person's cut runs, in a worktree of its own detached at
   the named commit under the product's state directory, handed the notes as
   `main` holds them, since the named commit's own tree does not carry them:
   `HEAD` at the named commit, which `origin/main` holds, with a clean tree, the
   notes, release readiness matching the notes' stamp, the
   getting-started walkthrough, `make check`, and the release build. Where the
   commit carries the list, the walkthrough and `make check` give way to the
   listed checks GitHub gave no result for, each run on its own, and to
   `make test-macos` and `make test-release`, which run every time. A commit
   without the list has every check run here. Each launch takes its place in
   [the line for heavy checks](configuration/where-checks-run.md#how-many-of-a-heavy-check-may-run-at-once),
   where the project has one. These are
   `scripts/cut-release.sh` itself, run with `YOYODYNE_RELEASE_CUT=automatic`
   and the notes in `YOYODYNE_RELEASE_NOTES`, which drafts nothing, opens no
   pull request, and tags nothing. Only the readiness check reads the live
   tracker: the harness names it in `YOYODYNE_RELEASE_BEADS_DIR`, which the
   script turns into `BEADS_DIR` for that check alone, and the walkthrough,
   `make check`, and the release build run with no `BEADS_DIR` and no other
   `BEADS_` or `BD_` setting. The script takes every `YOYODYNE_RELEASE_`
   setting out of its environment once it has read them, so no step it starts
   runs in the harness's mode or reads its notes, and those three steps also
   run without `YOYODYNE_CHANGED_GO_PACKAGES` and `YOYODYNE_FAILING_TESTS`, so
   `make check` runs whole. A named commit whose script is from before
   `YOYODYNE_RELEASE_BEADS_DIR` is given no `BEADS_DIR` either, and its readiness
   check finds the tracker through the checkout being a Git worktree of the
   primary one. The worktree and the notes beside it are
   removed afterwards. Before the worktree is made, and again however the cut
   ends, whatever is at its path in the product's `release-cut` folder is
   removed, so the next pass cuts without anyone clearing it: a worktree Git
   knows through Git, the lock a stopped Git command left included, and a
   folder Git does not know directly. A cut that fails says what was removed,
   or why the path could not be cleared. A link at that path, or a name that is
   not one entry of the `release-cut` folder, is named in the failure and never
   deleted;
5. records its intent to cut in `release-cuts.json` under the product's state
   directory, before any tag exists: the version, the named commit and the
   commit `main` held, the verdict and definition the readiness stamp records,
   the notes' digest, the checks that ran here and passed, each result taken
   from GitHub with its link, and which process cut;
6. writes an annotated tag on the named commit under the harness's own
   identity (`Yoyodyne Harness`), pushes the tag alone to `execution.remote`,
   and reads
   origin back to confirm it holds the tag on that commit;
7. records the push on the release item, in a note naming the commit, the
   checks, and the readiness verdict, and on the pass, and files a `warning` so
   the channel says it. Where the run that landed the notes left the item open
   for its tag, the next pass closes it, recording the tag and its commit;
   otherwise the Lead Product Manager closes it on that note.

The tag push is what [the release workflow](../../.github/workflows/release.yml)
publishes from, so the archives that ship are built by the workflow from the
tagged commit. The archives the release build makes in the cut's worktree only prove
the build works, and they are removed with the worktree. The release page's
text is the notes: the tagged commit's tree has none, or an earlier draft that
names another commit or none, so the workflow reads them from `main` with
[`scripts/release-body.sh`](../../scripts/release-body.sh),
and takes them only where they name the tagged commit.

What it will not do:

- **Prepare anything.** Notes that are missing, older than the release
  decision, naming no commit or two, naming a commit `origin/main` does not
  hold, or carrying a readiness result that no longer matches a fresh reading
  refuse the cut, saying which. Nothing is drafted, committed, or opened, and the
  release goes back to the Lead Product Manager: a note on its item and a
  `warning` report saying its reviewed run has the notes or the stamp still to
  land. That happens once for each version of the notes, however often `main`
  moves.
- **Tag a commit that cannot publish the notes.** The release page is composed
  by the release workflow and `scripts/release-body.sh` as the tagged commit
  carries them, and the notes always land after the commit they name. So
  unless that commit's own tree holds the notes, its release workflow and
  `scripts/release-body.sh` must both read them from `main` (they mention
  `RELEASE_NOTES_FROM`). A commit from before they did, such as one older than
  the fix to the release step that reads them from `main`, would publish
  a release with no notes: the cut is refused before the walkthrough,
  `make check` or the release build runs, and handed back the same way, saying
  so, and the notes have to name a later commit. A cut already recorded
  for such a commit and not yet tagged is dropped, and the next pass starts
  afresh.
- **Act on a parked release item.** While the Lead Product Manager has the
  release item parked, the step runs none of the release checks, writes no tag, finishes no cut
  recorded for it, and writes no note or report on it; the pass's own record
  says it is parked, who parked it, why, and that it waits until she releases
  it from parking. Once she does, the next pass takes it up.
- **Cut after a failed check.** A failed walkthrough, `make check`, or release
  build writes no tag. The refusal names the check and the failures it printed:
  the walkthrough's `FAIL:` lines, or the tests and packages that failed. Where
  the check named none, or did not finish, it quotes the last lines it printed.
  All of what the checks printed is kept, up to its last 8 MiB, with secrets
  masked, in `<version>.failed-output.txt` in the product's `release-cut`
  folder, and the refusal says so. Each failed cut of a version replaces the
  output of the one before. The harness reads this from what the script prints,
  so it works for a named commit older than the harness running the cut.
  The refusal is noted on the release item once for each distinct failure: the
  same failure at another time, or with other temporary paths and durations, is
  not noted again. The next cut is tried once origin's default branch has moved
  past the commit it held. Every try, the repeated ones included, is the release
  step of the maintenance pass that finds it finished, saying when it was tried
  and what failed, and each pass that waits for the branch to move repeats the
  latest; `yoyo sweeps` shows them.
- **Overrule a check that failed on GitHub.** The release stops, and the release
  item is told once which check failed, with its link. Nothing runs here in its
  place. Every pass asks GitHub again, whether or not `main` has moved, and the
  release goes on once the check passes there on the same commit. While GitHub is
  still running a check, or does not answer, every pass asks again too, saying so
  on its own record alone; two hours after the first time, that check runs here.
- **Cut while you have paused the harness.** `yoyo pause` stops the release
  step until you resume, one waiting in line for its turn included. The intake hold does not, because a cut chooses no
  work.
- **Cut more than one release a day**, or a version whose tag is already on
  origin. One a day is the release schedule you delegated to the Lead Product
  Manager, which her sweep is told and her release items state, and the cut
  holds to it as well. A tag in this repository that is not on origin and that the harness
  did not make is left for whoever made it.
- **Deploy.** A release is not a deploy, and nothing here starts one.

**An interrupted cut is finished from its record.** If the pass is killed, or
the push is lost, after the intent is recorded, the next pass reads where the
tag stands and acts on it:

| What the next pass finds | What it does |
|---|---|
| no tag here or on origin, and origin's default branch still holds the recorded commit with the notes there still naming it | writes the tag, pushes it, and confirms it, without running the checks again |
| no tag here or on origin, and the notes on origin's default branch now name another commit, or none, or the branch no longer holds the recorded one | marks the intent stale; the pass after starts a fresh cut and runs every check again |
| the tag here on the recorded commit, not on origin | pushes it and confirms it |
| origin holding the tag on the recorded commit | adopts it as pushed: the earlier push landed |
| the tag, here or on origin, on any other commit | holds the release for the Lead Product Manager to choose a new version, with a note and a `warning`; nothing is moved or deleted |
| origin not answering | tries again on the next pass, counted; the third pass that cannot confirm the tag holds the release for the Lead Product Manager the same way |

A release held this way is not cut again under that version.

**The manual alternative stays.** Set `approvals.releases` back to `human`, or
leave it there, and `make release` is the cut. A tag you push by hand is
seen by the next pass, which then leaves that version alone.

## A pushed release tag that was never published

A tag is only half a release: the release workflow, `.github/workflows/release.yml`,
builds the archives and creates the release page from it, and until it does
the install script and the download page go on giving the version before. So
on every pass, under `human` and `automatic` alike, and for a tag a person
pushed as much as one the harness pushed, the release step asks GitHub which
release tags have no published release. It does this only where the
repository has that workflow file.

- **Which tags.** Every tag on origin shaped `vMAJOR.MINOR.PATCH` that is newer
  than the newest version with a published release (one that is not a draft),
  newest first, at most five on one pass. Older tags are never looked at.
- **When one counts.** A tag with no published release counts as unpublished
  when its newest release workflow run has ended without publishing, whatever
  way it ended; when that run has gone on for two hours without ending; or
  when GitHub holds no release run for it and two hours have passed since the
  tag was made. A run still going inside two hours is left alone. The two
  hours is held in code (`releasecut.UnpublishedAfter`).
- **What the harness does by itself.** Where the run was cancelled, ran past
  its time limit, or is stuck past two hours, and it was the run's first
  attempt, the harness asks GitHub to run it again, cancelling it first if it
  has not ended. GitHub's own attempt number keeps that to once for each tag.
  It never deletes, moves or pushes a tag because of this, and never creates a
  release page. While you have paused the harness it asks GitHub for nothing
  and still shows the tag.
- **Who acts next.** The harness, while its one run again is due or going. The
  Lead Product Manager where the run failed, where the run again also ended
  without publishing, or where GitHub holds no run: she decides on a
  replacement version, admitting the workflow's fix first where the workflow
  is what is broken. You, only where GitHub refused the run again because the
  harness's token may not run workflows on the repository
  (`repository-setting`): give the token that permission, and the next pass
  runs the workflow again.
- **Where it is shown.** What the step found is kept on the release step of
  the pass's own record, and `yoyo status` and the dashboard show one entry
  for each tag, labelled `release not published`, naming the tag, when it was
  pushed, how its release run ended, what the install script still gives, and
  what the harness asked of GitHub. One warning report is filed when a tag
  first counts as unpublished, addressed to the Lead Product Manager where she
  is the one to act, and again when who acts next changes.
- **How it clears.** It is worked out again on every pass, so it clears by
  itself once the release is published, once the tag is no longer on origin,
  or once a newer version has a published release. One note says so, and why.
  A pass on which GitHub did not answer decides nothing about a tag, and the
  entry keeps what the last answered pass said.
