# yoyodyne-ihd7.7: the epic-mode rule and the commands wait on pieces 2, 3 and 4

The last build piece of the design for design document upkeep (yoyodyne-ihd7.7)
asks for two things: in epic mode, a document that covers code a member of an
open epic touches may be landed as well as one that answers a member; and a
person running a project by hand has `yoyo document due`, `yoyo document check`
and `yoyo document update`. Neither can be built yet on main at commit
5e092a3930 (December 2, 2026), because each is built on a piece of the same
design that has not landed. This records what each waits for and where the
work goes once it can start.

## What each half is built on

The design (`docs/designs/design-document-upkeep.md`) says, under its build
pieces, that piece 6 "needs pieces 1 and 3, and piece 4 for the update
command". Its section 7 adds a fourth: the code a member touches "is found as
in section 3", which is piece 2's work.

| What piece 6 needs | Built by | Where it stands |
| --- | --- | --- |
| `covers` in headers, and the map of what covers what | Piece 1, headers and map (yoyodyne-ihd7.2) | Landed. `internal/doccoverage` and the `yoyo document covers`, `uncovered` and `behind` commands. |
| The code a work item touches: paths named in its description, notes and answering documents before a run, and the paths its runs changed after | Piece 2, part descriptions (yoyodyne-ihd7.3), done-condition 4: "every run is handed the documents covering the code its item touches" | In progress, not on main. Run records keep no list of changed paths today, so piece 2 has to add one or read it from Git. |
| The quick check after a landing, its record of checks, and the list of documents due with what the last check found | Piece 3, the quick check (yoyodyne-ihd7.4) | In progress, not on main. `doccoverage.Stand` says no document is put on the list as needing an update yet, because no check is recorded. |
| The scheduled run on one document, and the weekly budget | Piece 4, the scheduled run (yoyodyne-ihd7.5) | Open; it waits on piece 3. |

So:

- **The epic-mode rule** needs piece 2's answer to "which code does this item
  touch". Writing a second answer here would make two copies of one rule that
  the design says is the same rule, and they would drift apart as soon as
  either changed.
- **`yoyo document check`** is the quick check of piece 3 on one document. Until
  piece 3 lands there is no check to run and no record to write it to.
- **`yoyo document update`** is the scheduled run of piece 4 on one document.
- **`yoyo document due`** lists each document's state, what its last check
  found, and the budget left. The states that differ from today's
  `yoyo document behind` come from piece 3's record, and the budget from
  piece 4. Built now, it would be `behind` under another name.

The tracker records only piece 1 as blocking this item; pieces 2, 3 and 4 are
not recorded as blocking it, which is why it was started before they landed.

## Where the work goes once they land

**The epic-mode rule.** The one decision on what may start in epic mode is
`internal/maystart`. A document's run is judged by `decideDocument` in
`internal/maystart/maystart.go`, which today allows only a document whose
answered items include a member of an open epic, or the epic itself. The rule
adds a second way in:

1. `maystart.DocumentRun` gains the members of open epics whose touched code
   the document's `covers` holds, worked out by the caller with piece 2's
   function and the map's `doccoverage.Covering`. `maystart` stays free of
   tracker reads, as its package comment requires; it only checks that each
   member named is in one open epic whose progress can be read, as it already
   does for answered items.
2. The three places that build that start pass the same members:
   `StartDecision.refuseDocument` in `internal/orchestrator/namedepics.go`,
   the reservation of the run's start in `EpicStarts.reserve` in the same file
   (which otherwise refuses with "it is in no open epic the operator named"),
   and the record of refused documents, whose `settle` in
   `internal/maystart/refusals.go` decides each kept refusal again from the
   items it kept.
3. The refusal's words in `decideDocument` and in `OutsideNamedEpicsError.Clears`
   say that a document also starts when it covers code a member touches.

The second half of the done-condition, that the rest are listed as due and not
drafted, is piece 4's scheduled run asking the same decision before it drafts
a document; the list itself is piece 3's.

**The commands.** `internal/cli/document.go` already holds the `yoyo document`
group, so `due`, `check` and `update` join it there, as section 8 of the design
says, each calling the function its piece provides and doing nothing else.
