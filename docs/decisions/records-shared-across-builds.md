---
id: records-shared-across-builds
kind: decision
title: A record several builds share keeps the fields an older build does not know, and a change an older build cannot safely ignore raises the record's version
supports:
    - v1-goals
covers:
    - internal/recordjson
    - internal/runstate/tolerantread.go
    - internal/runstate/amendment.go
    - internal/runstate/triage*.go
    - internal/runstate/stopdecisionspend.go
    - internal/runstate/strictdecode_audit_test.go
    - internal/epicprogress/epicprogress.go
    - internal/epicprogress/store.go
    - internal/epicprogress/tie.go
checked_at: 41424b1de5396ad14cfec1a19ef4f17ae858f2a0
built: partly built
parent: supervisor
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:26:02.684857Z
    reason: Document-tree catch-up (yoyodyne-wk3ma.3), fourth of the twelve listed documents. The decision said nothing was built. At main 960ac65b, pieces 1 (yoyodyne-33g4l) and 2 (yoyodyne-p96e2) have landed, and piece 3 is open as yoyodyne-tvd1u. It now says partly built, covers the shared package and the files moved onto it, names the one detail the code adds (version fields are written only above version 1), and records what was checked. No rule changes.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T06:26:02.684857Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7197, for document-7197.1 under the automatic approval policy
---
# A record several builds share keeps the fields an older build does not know

Part of: overview > supervisor

## What happened

The harness is rebuilt many times a day, and the supervisor moves its parts onto a new build together. A move can still be held for hours while a long run finishes, so for that time two builds read and write the same records in the state folder. Three times now a change that added one field to such a record stopped work on the older build:

- the amendment log, in the work that names the approved proposals a document write carries (yoyodyne-ifd.430.71);
- the record of decisions already carried out on a stopped run (yoyodyne-ifd.428.99.4.2);
- the epics' progress record, which gains a `closed` field once a new correcting piece may replace a retired one (yoyodyne-aept1). The older build refused the file, and every epic-mode start waited until the build move ended.

The development manager reported it on December 23 and again at 10:45 PST on December 24. Each change was correct on its own: it added a field and its own build read it. What broke lay outside what each change touched, which is why this is ruled once here rather than once per field.

## What the code did when this was decided

`internal/runstate/tolerantread.go` splits reads in two. A read that only shows a record steps over fields it does not know, and says once per process which ones. A read that comes before a write refuses them, because decoding without the field and saving the record back would drop it. Other packages that keep their own records, `internal/epicprogress` among them, decoded strictly for every read, including a read that only decides whether something may start.

Refusing a record is a safe way to keep a field from being lost. It also stops the older build from doing its work until the build move ends. This decision keeps the protection without stopping the work.

## The decision

1. **A read that only decides steps over fields it does not know.** This covers a listing, a surface, and a check that only decides whether something may start, such as epic mode's check on whether an item may start. It keeps every field it knows, says once per process which fields it stepped over, and writes nothing back. This is the rule `tolerantread.go` already applied to listings, now extended to checks that decide a start.
2. **A read that comes before a write keeps what it does not know and writes it back unchanged.** The record is read into its type and also kept as it was written. When the record is saved, every field this build's type lacks is copied back into the saved record at the same place. A field inside a map is matched by its key. A field inside a list element is matched by the identity the element type declares: a method `RecordKey() string`. An element with no declared identity is matched by position, and only when the list has the same length it had when read. Where no match is possible, the save is refused, and the refusal names the field and the record. Nothing is written without the field.
3. **Every record several builds share carries a version number, `record_version`.** A build reads a record whose version is at most the highest it knows. A record with a higher version is refused, and the refusal names the version, the record and the build that wrote it. A record with no version number reads as version 1.
4. **A change that adds a field decides which of two kinds the field is, and says so in its description.**
   - **A field an older build can do without.** The older build leaves the field untouched and acts as if it were not there, and nothing it does then is something its own rules did not already allow. Such a field needs no version change. Rules 1 and 2 carry it across the build move.
   - **A field whose absence would make an older build do something wrong.** For example, the older build might undo what the field records, or allow what the field exists to forbid. Such a field raises the record's version number. An older build then refuses the record by rule 3 until it is moved onto the new build. That stop is visible and ends with the move, because the supervisor moves every part together.
   The reviewer judges which kind a new field is, from this rule and the change's description.
5. **The epics' progress record goes first.** Its `closed` field is the first kind. An older build never replaces a correcting piece, so ignoring the list of retired pieces lets it do nothing its own rules forbid, and rule 2 carries the list through its writes unchanged. The amendment log and the record of decisions carried out are moved next. Both are the first kind as well, by the same test.
6. **This is held in code by a check in `make test`.** The list of strict reads in `strictdecode_audit_test.go` covers the whole tree. Every read of a record in the state folder either goes through the shared reader of rules 1 to 3, or is listed with why it may not. The list may only shrink.

## Rejected

- **Keep refusing, and rely on the build move.** Three stops in two days show that a held move leaves an older build at work for hours. A refusal that stops starts for that long works against the autonomy goal, which asks that development run nearly autonomously: for those hours ready work waits, and no role decided that it should.
- **Step over unknown fields everywhere, writes included.** An older build's save would drop the field. This is the loss the strict read exists to prevent.
- **Raise the version on every new field.** Every addition would stop every older build. That is the old stop under another name.
- **Keep records shared across builds in a separate store with its own schema migrations.** The state folder holds plain JSON files on purpose. A migration step would add a new mechanism next to the one already in use, and it would still need rule 4 for the time two builds overlap.

## Build pieces

The development manager splits these. Each is sized to the project's range of about 300 to 600 changed lines.

1. A small shared package, `internal/recordjson`, that does rules 1 to 3: a read that only decides, a read before a write that keeps unknown fields, a save that writes them back as rule 2 says, and the version check. Tests cover a field added at the top level, inside a map entry, and inside a list element with and without a declared identity. The epics' progress record moves onto it in the same piece, with a test in which an older build's type writes a record carrying `closed` and the field is still there afterwards. Built (yoyodyne-33g4l).
2. The amendment log and the record of decisions carried out on a stopped run move onto the shared package. Built (yoyodyne-p96e2).
3. The `make test` check of rule 6, listing every remaining strict read, which may only shrink. Records in `internal/runstate` then move onto the shared package in groups, each group one piece, with the list shrinking as each lands. Not built yet; admitted as yoyodyne-tvd1u.

A reviewer can check each piece against this decision alone. No read that only decides refuses a record for a field it does not know. No save drops a field the build does not know. A record with a higher version is refused with its version, record and writing build named. The list of strict reads only shrinks.

## What was checked, at main 960ac65b

- `internal/recordjson/recordjson.go` holds rules 1 to 3. `Kind.Decide` steps over unknown fields and says each set once per process, on standard error. `Kind.Load` keeps the record as written, and `Kept.Save` copies unknown fields back: by key inside a map, by `RecordKey()` inside a list where the element type declares it, and by position only where the list kept its length. Otherwise it refuses, naming the field and the record. A record whose `record_version` is higher than the build knows is refused, naming the version, the record, the build that wrote it (`record_build`) and this build. One detail the rules did not state: a save writes `record_version` and `record_build` only above version 1, so a record at version 1 stays readable by builds from before the shared package.
- The epics' progress record (`internal/epicprogress/epicprogress.go`, `store.go`, `tie.go`) reads and saves through it.
- The amendment log (`internal/runstate/amendment.go`) and the stopped-run decision records (`internal/runstate/triage*.go`, `stopdecisionspend.go`) read and save through it.
- `internal/runstate/strictdecode_audit_test.go` already sweeps `internal` and `cmd`, and fails on a strict read it does not list or a listed one that is gone. It does not yet treat the shared reader as the route rule 6 names, and does not hold the list to shrinking. That, and moving the 21 `internal/runstate` files that still read strictly, is piece 3 (yoyodyne-tvd1u).
- `internal/runstate/tolerantread.go` is unchanged and remains the door for the records piece 3 has not moved yet.
