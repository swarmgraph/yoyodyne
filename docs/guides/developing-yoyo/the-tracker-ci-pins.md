---
id: the-tracker-ci-pins
kind: guide
title: The tracker version CI pins, and the times the tracker records
covers:
    - .github/workflows/ci.yml
    - internal/beads/dependencystamp.go
checked_at: 74e8965371e854fa6377eb57a1820e607b1df5d9
built: built
parent: tracker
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
    at: 2026-12-08T14:41:52.742529Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5647, for document-5647.1 under the automatic approval policy
---
# The tracker version CI pins, and the times the tracker records

Part of: overview > tracker

For someone changing yoyo itself who has to move the tracker version CI
installs, or who reads when a dependency between work items was added. It
answers who owns the pinned version and how to move it, and which tracker
records carry a wrong time and how the harness reads them. [Running the
checks](running-the-checks.md) covers the checks themselves.

## The tracker version CI pins

The `getting-started` job installs `bd` from a prebuilt upstream release at a pinned
version: `BD_VERSION` in
[`.github/workflows/ci.yml`](../../../.github/workflows/ci.yml), one line, used both
to build the download URL and to check that the binary which arrived is the one
that was asked for. Nothing in CI follows the upstream's release schedule, and
that is the whole point of the line: an unpinned
`go install …@latest` once moved and turned every pull request here red at a step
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

- **Every link added before that change.** When this was measured, 1,084 links
  in the export read as made before the item that carries them, 1,003 of them by
  seven hours give or take a couple of minutes.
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
