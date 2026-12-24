---
id: records-shared-across-builds
kind: decision
title: A record several builds share keeps the fields an older build does not know, and a change an older build cannot safely ignore raises the record's version
supports:
    - v1-goals
covers:
    - internal/runstate/tolerantread.go
    - internal/epicprogress/epicprogress.go
checked_at: 7928a72c658ff1394af4410f530eec1155d15806
built: proposed
parent: supervisor
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-24T20:54:32.827677Z
    reason: The development manager reported on December 23 and 24 that older builds refused a new field in a shared record three times. The latest case is the epics' progress record for retired correcting pieces (yoyodyne-aept1), which stops epic-mode starts during a held build move. This records the ruling that stops it from happening again with each new field.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-24T20:54:32.827677Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6886, for document-6886.1 under the automatic approval policy
---
# A record several builds share keeps the fields an older build does not know

Part of: overview > supervisor

## What happened

The harness is rebuilt many times a day, and the supervisor moves its parts onto a new build together. A move can still be held for hours while a long run finishes, so for that time two builds read and write the same records in the state folder. Three times now a change that added one field to such a record stopped work on the older build:

- the amendment log, in the work that names the approved proposals a document write carries (yoyodyne-ifd.430.71);
- the record of decisions already carried out on a stopped run (yoyodyne-ifd.428.99.4.2);
- the epics' progress record, which gains a `closed` field once a new correcting piece may replace a retired one (yoyodyne-aept1). The older build refuses the file, and every epic-mode start waits until the build move ends.

The development manager reported it on December 23 and again at 10:45 PST on December 24. Each change was correct on its own: it added a field and its own build read it. What broke lay outside what each change touched, which is why this is ruled once here rather than once per field.

## What the code does today

`internal/runstate/tolerantread.go` splits reads in two. A read that only shows a record steps over fields it does not know, and says once per process which ones. A read that comes before a write refuses them, because decoding without the field and saving the record back would drop it. Other packages that keep their own records, `internal/epicprogress` among them, decode strictly for every read, including a read that only decides whether something may start.

Refusing a record is a safe way to keep a field from being lost. It also stops the older build from doing its work until the build move ends. This decision keeps the protection without stopping the work.

## The decision

1. **A read that only decides steps over fields it does not know.** This covers a listing, a surface, and a check that only decides whether something may start, such as epic mode's check on whether an item may start. It keeps every field it knows, says once per process which fields it stepped over, and writes nothing back. This is the rule `tolerantread.go` already applies to listings. It now also covers checks that decide a start, which today refuse.
2. **A read that comes before a write keeps what it does not know and writes it back unchanged.** The record is read into its type and also kept as it was written. When the record is saved, every field this build's type lacks is copied back into the saved record at the same place. A field inside a map is matched by its key. A field inside a list element is matched by the identity the element type declares: a method `RecordKey() string`. An element with no declared identity is matched by position, and only when the list has the same length it had when read. Where no match is possible, the save is refused, and the refusal names the field and the record. Nothing is written without the field.
3. **Every record several builds share carries a version number, `record_version`.** A build reads a record whose version is at most the highest it knows. A record with a higher version is refused, and the refusal names the version, the record and the build that wrote it. A record with no version number reads as version 1.
4. **A change that adds a field decides which of two kinds the field is, and says so in its description.**
   - **A field an older build can do without.** The older build leaves the field untouched and acts as if it were not there, and nothing it does then is something its own rules did not already allow. Such a field needs no version change. Rules 1 and 2 carry it across the build move.
   - **A field whose absence would make an older build do something wrong.** For example, the older build might undo what the field records, or allow what the field exists to forbid. Such a field raises the record's version number. An older build then refuses the record by rule 3 until it is moved onto the new build. That stop is visible and ends with the move, because the supervisor moves every part together.
   The reviewer judges which kind a new field is, from this rule and the change's description.
5. **The epics' progress record goes first.** Its `closed` field is the first kind. An older build never replaces a correcting piece, so ignoring the list of retired pieces lets it do nothing its own rules forbid, and rule 2 carries the list through its writes unchanged. The amendment log and the record of decisions carried out are moved next. Both are the first kind as well, by the same test.
6. **This is held in code by a check in `make test`.** The existing list of strict reads in `strictdecode_audit_test.go` is widened to the whole tree. Every read of a record in the state folder either goes through the shared reader of rules 1 to 3, or is listed with why it may not. The list may only shrink.

## Rejected

- **Keep refusing, and rely on the build move.** Three stops in two days show that a held move leaves an older build at work for hours. A refusal that stops starts for that long breaks the goal that the factory runs with nobody at the controls.
- **Step over unknown fields everywhere, writes included.** An older build's save would drop the field. This is the loss the strict read exists to prevent.
- **Raise the version on every new field.** Every addition would stop every older build. That is today's stop under another name.
- **Keep records shared across builds in a separate store with its own schema migrations.** The state folder holds plain JSON files on purpose. A migration step would add a new mechanism next to the one already in use, and it would still need rule 4 for the time two builds overlap.

## Build pieces

The development manager splits these. Each is sized to the project's range of about 300 to 600 changed lines.

1. A small shared package, `internal/recordjson`, that does rules 1 to 3: a read that only decides, a read before a write that keeps unknown fields, a save that writes them back as rule 2 says, and the version check. Tests cover a field added at the top level, inside a map entry, and inside a list element with and without a declared identity. The epics' progress record moves onto it in the same piece, with a test in which an older build's type writes a record carrying `closed` and the field is still there afterwards.
2. The amendment log and the record of decisions carried out on a stopped run move onto the shared package.
3. The `make test` check of rule 6, listing every remaining strict read. Records in `internal/runstate` then move onto the shared package in groups, each group one piece, with the list shrinking as each lands.

A reviewer can check each piece against this decision alone. No read that only decides refuses a record for a field it does not know. No save drops a field the build does not know. A record with a higher version is refused with its version, record and writing build named. The list of strict reads only shrinks.
