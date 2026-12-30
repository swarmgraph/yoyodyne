---
id: releases
kind: part
title: 'Releases: how a version''s notes are drafted, how it is cut and tagged, and how its page is published'
supports:
    - design-document-upkeep
covers:
    - scripts/release-notes.sh
    - scripts/release-notes-test.sh
    - scripts/cut-release.sh
    - scripts/cut-release-test.sh
    - scripts/release-body.sh
    - .github/workflows/release.yml
    - .github/release-notes-preamble.md
checked_at: 0e6fbb50d619429317ab8df8f740a4975af2d80f
built: built
parent: overview
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-09T01:49:06.080937Z
    reason: 'Placement work under the document set epic (yoyodyne-fq4h): two documents name this part as their parent, the alpha releases design and the guide to cutting a release, and the part linked to neither. This adds one point linking both and leaves the existing points word for word. The covered-code list is unchanged except that a repeated entry for scripts/release-notes-test.sh is removed.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-12T08:23:31.174781Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5856, for document-5856.1 under the automatic approval policy
---
Part of: overview

## What the part does

This part turns work that has landed on the default branch into a published release: a version's notes, a tag on a commit the default branch holds, and a release page with its archives.

It does four things:

- Drafts one release's notes from the tracker's export rather than from the commit log. Commits in the range are read only to find which work items were touched; an item reaches the notes only where the tracker says it is closed. Each item takes a fixed shape: its title and identifier, the goal it serves, who asked for it where that was a role rather than a person, and its description. Items are placed under key functionality, enhancements and bug fixes by their type, as a starting point the Lead Product Manager edits.
- Cuts a release: refuses unless the notes are present, the release readiness reading passes and is recorded in the notes on the default branch, the getting-started walkthrough passes, `make check` passes, and the archives build and name the tag. Only then does it tag the commit those checks ran on. A person's cut prints the one push command and stops; the harness's own cut, started with `YOYODYNE_RELEASE_CUT=automatic`, first takes GitHub's passing results for the exact commit in place of the checks `scripts/release-checks.github` names there, runs the rest here, writes no tag, prints the commit they ran on, and leaves the tag, its push and the record of both to the harness.
- Publishes: a tag push starts the release workflow, which runs the targets `make check` names (`fmtcheck`, `test`, `race` and `vet`) as jobs side by side, and only once all of them pass checks that it is building the tagged commit, builds and verifies the archives, composes the page body from the version's notes with the install text under them, and creates the release page.
- Notices a pushed release tag that was never published: on every maintenance pass, under either setting of `approvals.releases`, the harness's release step looks at the release tags on the remote newer than the newest published release, at most five, and asks GitHub how each one's release workflow run ended. A first attempt that was cancelled, timed out or is stuck past two hours is run again once; a tag still unpublished is recorded on the step and shown on `yoyo status` and the dashboard until the release is published or the tag is gone. The design is [a pushed release tag with no published release](../designs/unpublished-release-tags.md).

## Rules that must hold

1. A cut writes nothing to the default branch. A readiness result missing from the notes reaches it through a pull request on a branch of its own, and the cut after that merge goes through.
2. Every check runs before anything is written, and the tag is created last, so a refusal leaves the checkout as it was. The two refusals that leave something behind, a drafted notes file and a readiness branch, each say so.
3. The tag names the commit the checks ran on. Where the default branch has moved on since, that is said and the tag still names that commit; where the branch was rewritten so it no longer holds it, the cut is refused.
4. A release tag is `vMAJOR.MINOR.PATCH` and nothing else, spelled the same in the notes script and the cut script. A version string from `git describe` is refused, so a build's own default version is never cut as a release.
5. Only items the tracker calls closed reach the notes, and what is put aside is counted in the output rather than dropped.
6. In the harness's mode, missing notes or a readiness result that is not current refuse with exit status 3 and write nothing, which is how the harness tells a release to hand back from a failed check. An unreachable origin refuses in that mode rather than being named as unchecked.
7. Every setting beginning `YOYODYNE_RELEASE_` is removed from the environment once read, and every build, walk and test runs with the tracker's settings removed, so nothing the cut starts reaches a live tracker or runs in the harness's mode.
8. The page body is the version's notes and the install text, and nothing else: the forge's own generated changelog is never added. A body over the forge's limit of 125,000 characters is refused before it is sent, and one past 75 percent of it is warned about.
9. A tagged commit whose tree has no notes takes them from the default branch only where they name that commit, in the words the releases guide gives. A tag with notes in neither place publishes the install text alone rather than failing.

## What it connects to

- The tracker's export, `.beads/issues.jsonl`, which the notes are drafted from.
- The release readiness reading, `yoyo conformance --notes`, whose result the cut records in the notes.
- The getting-started walkthrough, `scripts/walk-getting-started.sh`, which the cut runs.
- The Makefile's `check` and `dist-verify` targets.
- The forge's command line, optional, which the cut uses to ask whether the default branch is protected and to open the readiness pull request.
- The machine's line for heavy checks, which what the harness's own cut runs waits in.
- The harness's own release cut, which runs the cut script in its mode, and the releases guide, `docs/releases/README.md`, which says what a release's notes hold.
- GitHub, which the release step asks for the results of the listed checks on the commit being tagged, the remote's release tags, its published releases, and each tag's release workflow runs, and asks to run a release run again.
- The documents filed under this part: [the alpha releases design](../designs/alpha-releases.md), which says how alpha versions are cut and published, [a pushed release tag with no published release](../designs/unpublished-release-tags.md), which says how such a tag is found, run again once and shown, and [the guide to cutting a release](../guides/developing-yoyo/cutting-a-release.md), which walks a person through a cut.

## Where its code is

- `scripts/release-notes.sh` drafts a version's notes into `docs/releases/<tag>.md`, or prints them; its tests are `scripts/release-notes-test.sh`.
- `scripts/cut-release.sh` runs the checks and cuts the tag; its tests are `scripts/cut-release-test.sh`.
- `scripts/release-body.sh` composes the release page's body and measures it.
- `.github/workflows/release.yml` publishes a release on a tag push.
- `.github/release-notes-preamble.md` is the install text under every release page's notes.

- `internal/releasecut/github.go` decides which checks of the harness's cut GitHub has answered for and which run here, and takes the cut's turn in the line for heavy checks; `internal/publish/commitchecks.go` is what it asks GitHub; `scripts/release-checks.github` is the list; and the Makefile's `test-release` runs the tests GitHub's machines skip, held to the source by `internal/composition/releasetests_test.go`.
- `internal/releasecut/unpublished.go` is the release step's reading of the release tags with no published release, the one run again, and the reports it files; `internal/publish/releasetags.go` is what it asks GitHub; the reading is kept on the step as `runstate.ReleaseTagReading` (`internal/runstate/releasetags.go`); `internal/readmodel/unpublishedtags.go` turns the newest reading into one entry per tag; and who acts next is `internal/ownership/unpublishedtag.go`.

The same part also has code this description does not yet list as covered, because it was not read when this was written: the rest of the harness's own release cut in `internal/releasecut`, and the `yoyo release` command in `internal/cli`. A developer changing either reads the code first, and adds its path and what it does here in the same change.

## How to test it

Run `scripts/release-notes-test.sh` and `scripts/cut-release-test.sh`; `make check` runs both. `internal/cli`'s release test fails if the workflow's publishing job stops waiting on a job running each target `make check` names, and its job limits test holds the workflow's `test` and `race` jobs to the same limits as CI's. A change to the tag format needs a test that a `git describe` version is still refused. A change to the page body needs a test that the forge's changelog is not added and that an over-long body is refused.

## Known traps

- **The tag format is spelled in more than one script.** Change it in one and not the other and the notes are written under a name the cut never looks for.
- **The tracker's exports are left dirty on purpose.** They change whenever anything touches the tracker, the walkthrough included, so the cut leaves them out of its clean-tree check and never commits them.
- **The harness cuts behind the tip.** In its mode the checkout is on a detached head at the commit the notes name, which is older than the notes, so the notes are handed over in the file `YOYODYNE_RELEASE_NOTES` names rather than read from the tree.
- **Whether the branch is protected is read from the branch itself.** The protection endpoint answers an account without administrator rights as if the branch were open, so it is asked only once the branch is known to be protected.