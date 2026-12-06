---
id: documents-pass
kind: design
title: 'One pass over the whole document set: guides under the check, short headers, a built field, one design per subject'
supports:
    - v1-goals
covers:
    - internal/doclink
    - internal/doccoverage
    - internal/doccheck
    - internal/artifact
    - internal/contextbundle/product.go
checked_at: 63c349084e40de40d7ecbf4eaa67a39b58b269a3
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-06T18:02:13.776277Z
      reason: 'yoyodyne-lssw.1: the design pass the operator''s documents epic asks for, checked against main at bd27c9c554. Guides become a governed kind in docs/guides with covers and the last check, developers still edit them; a check of paths in code formatting adds to the link check that already runs in make test; headers keep only the latest change and approval; a built field beside status; one design per subject; ten build pieces in order, the guide check and path check first. Resent with two phrases reworded after the word check refused the first copy.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-06T18:02:13.776277Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5222, for document-5222.1 under the automatic approval policy
---
# One pass over the whole document set

## What this is for

On December 6, 2026, at about 09:40 PST, the operator named the documents epic (yoyodyne-lssw), after his assistant reviewed all 301 documents on main and found ten things wrong, most important first. This design is that epic's first piece (yoyodyne-lssw.1). It settles each question the epic asks and names the build pieces in order, the guide check and the link check first.

It serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md): a reader finds the one document that answers their question, short enough to read, and true of the code. It serves the measure of useful work per hour of the owner's attention, because a guide that is wrong or twice as long as it needs to be costs him time on every look. It must not break the traceable chain: every change here keeps each document's link to what it supports and keeps every past revision readable.

It builds on [design document upkeep](design-document-upkeep.md), whose headers, map, check after each landing, list of documents due and weekly budget all stand. This design widens what they reach, and changes the header they read.

## What the code holds today

Read at commit bd27c9c554 on main:

1. **A link check over every Markdown file already runs.** `internal/doclink` resolves every inline link and heading anchor in every Markdown file in the repository, and every heading a Go, YAML or shell file cites, and `TestThisRepositoryOwnDocumentationLinksResolve` runs it under `make test`. The review's finding that no link check runs over docs/ is wrong. What it does not check is a path written in code formatting, such as `docs/configuration.md` in backticks, and that is the likely source of the broken links the review counted in docs/docs-map.md.
2. **The upkeep map reads only governed documents.** `doccoverage.Documents` lists the active artifact set and the active invariants. A guide carries no header, so the map never lists one, the check after each landing never asks about one, and no run is handed one.
3. **A header holds every revision and every approval.** The artifact loader reads the whole list. The revision count is what an agreement note and an approval name, the time of the last entry is what the upkeep map compares against, and the first word of the last reason is what the map reads as the item the document answers.
4. **Status says nothing about whether a design is built.** Every design and decision says `status: active`.
5. **`docs/configuration.md` is cited from code.** `internal/config/scaffold.go` writes `docs/configuration.md#checks` into every configuration `yoyo init` generates, and those files sit on disks this repository cannot rewrite.

## Decisions

### 1. Guides come under the document check

A **guide** is a document written for a person using or running the product: what the README links to for setup, running, recovery, configuration and reading status. It becomes a governed kind, `guide`, filed in `docs/guides`, with subfolders allowed. Its header carries `id`, `kind`, `title`, `covers`, `checked_at`, `built` and the short change line of decision 4, and nothing else. It supports nothing, because a guide describes the product as built rather than serving a goal.

- **Who writes one.** A developer whose change makes a guide untrue corrects it in the same change, as for a part description, and may change any section, because a guide records no design decision. The reviewer is handed the guides covering the paths the change touches, beside the part descriptions, and judges the correction with the rest of the change. A guide that is due is written by the architect's scheduled upkeep run, through the same route as any document it writes. The architect is the owner, so a role that is neither the developer of a change nor the architect proposes an amendment.
- **What runs are handed.** The guides covering the code an item touches, after the part descriptions and before designs, under the same limit.
- **What stays outside.** `README.md` stays at the repository root with no header, because the forge shows it first and renders a header as a table. Its links are checked, and every guide it sends a reader to is checked against the code, which is where its claims are kept. `docs/configuration.md` stays where it is as a short index with no header, for the reason in decision 6. `docs/README.md`, the table that replaces docs-map.md, stays without a header. Release notes, experiments, the accounts of past failures in `docs/diagnoses`, examples and the Slack setup files are not guides; release notes and those accounts record what was true at a time, and keeping them true of later code would rewrite history.
- **When a guide comes under the check.** On the landing that moves it into `docs/guides` with its header. Until then it is checked for links only, as today.

Rejected: giving the guides a header where they stand, because a kind has one home and the docs folder also holds the governed homes, so the loader would have to tell a guide from a design by its path. Also rejected: one index file listing each guide's covered code beside the guides, because it is a second place to go out of date and nothing would make a developer change it with the guide.

### 2. Paths in code formatting are checked

The link check gains one more rule. In a guide, a part description, `README.md` or `docs/README.md`, a span in code formatting that is a repository path is checked: it must name a file or folder that exists at the commit being checked. A span counts as a path only when it contains a slash, its first segment is a folder at the repository root, and it contains no space, `<`, `*` or `$`, so a placeholder or a pattern is passed over. Designs, decisions, release notes and accounts of past failures are not held to this, because they rightly name paths that have since moved. Broken paths fail `make test` like a broken link.

### 3. A built field beside status

Every design, specification, decision, part description and guide carries `built`, with one of four values:

- **proposed**: nothing it describes is built yet;
- **partly built**: some of it is built, and the document says which part is not;
- **built**: the code does what it says;
- **history**: kept as a record of what was decided at a time, and no longer a guide to the code.

The owner sets it as a field of the document write, as with `covers`; a revision that leaves it out keeps it. A document missing it is listed as built not stated and is put on the list of documents due as needs review, so the upkeep run fills it in. A document marked history has its `covers` removed in the same write, is not handed to runs and is not checked after landings. Its `status` stays active, because history is about the code, not about whether the decision still binds. The Design Documents page, the designs index and `yoyo document` show `built` first.

The two decisions that are history now are [claude-only-v1-execution](../decisions/claude-only-v1-execution.md) and [self-hosting-threshold](../decisions/self-hosting-threshold.md); the architect marks them when the field is built.

Rejected: reading built from the check after each landing, because that check says whether a document is true, and a design that says, truthfully, that it is not built is true.

### 4. Revision histories leave headers

The header keeps:

- `revision`: how many revisions the document has had, counting from zero, so agreement notes and approvals still name a revision by number;
- `changed`: the latest revision only, with who made it, when, the reason and, for the brief and goals, the intent;
- `approved`: the latest approval only, with its revision number, so a reader and the loader can tell whether the current text is approved.

The earlier entries stay in git: each landing that recorded a revision changed this line, so `git log -p` on the file shows every revision and approval with its reason. The loader's report of a revision recorded by a role that does not own the document checks the `changed` line. The upkeep map reads the time and the first word of its reason, as it reads the last revision today. An approval that names a revision older than the current one is reported as today.

Every write from the landing of this piece writes the short header. Existing documents are moved over by their owners through the ordinary route, the text below the header unchanged and the reason saying so: the architect's upkeep run takes the architect's documents as documents due, one per turn within the weekly budget, and the Lead Product Manager moves her own. The reviewer can tell from the diff that only the header changed.

Rejected: one change that rewrites every header at once, because no developer change may write inside a governed folder and a document landing carries one file. Also rejected: keeping the history in a second file beside each document, which doubles the files for a record git already keeps.

### 5. One design per subject

Where several designs cover one subject, the architect writes one design for it that states the decisions that still apply and what is built, pointing to the part description for how the code works. The older designs are marked history and say which design replaced them. Rejected options that no longer bear on anything are left in git. The new design aims at under 60 KB and must stay within what the check after a landing can cover, four parts of 64 KiB. The subjects, in order, with the designs each merges as the first reading suggests; the architect confirms the list when she writes each one:

1. Epic mode: epic-mode-first-part, epic-mode-second-part, managing-work-as-epics, naming-an-epic-again.
2. Stopped runs: stopped-run-recovery, fresh-factory-health-and-preserved-run-recovery, recoverable-and-terminal-failures, stopping-what-a-run-started, clearing-leftovers-of-finished-work.
3. The merge queue: integration-through-a-merge-queue, merge-queue-pace, approved-changes-that-no-longer-merge, landing-code-changes-together, document-landing-route.
4. Checks: choosing-checks-by-change, repeated-checks, heavy-check-capacity, checks-on-ci, main-checks-from-the-forge.
5. The dashboard: observability-and-dashboard, dashboard-page-design-pass, dashboard-browser-tests, blocked-list-groups.
6. Ownership: ownership-and-the-operator, one-owner-for-each-guarantee.

`docs/designs/README.md` becomes an index: one line per subject naming the design to read first, then the designs that stand alone, then those marked history. Each merge waits until no revision of its designs is waiting in the merge queue.

### 6. The guides are split by reader

No guide is over about 60 KB. Each opens with one paragraph saying who it is for and what it answers.

- **Configuration.** The seven files under `docs/configuration/` move to `docs/guides/configuration/`. `docs/configuration.md` becomes an index under 8 KB: one line per file saying what it configures, and every heading that a file in this repository cites, such as Checks, kept as a heading whose text is a link to the section that now holds it. The link check already fails a citation of a heading that is gone, so no heading that generated configurations cite can be lost. The README and every link to the single file are repointed.
- **operations.md** is split by what the reader is doing. A first reading of its headings gives: starting, stopping and setting up; choosing what the factory works on (pausing, epics, holding landing); steps only the operator can take and counting them; waiting out a provider or a network; recovering interrupted runs; reading where things stand (the summary, the four lines, why the scheduler has not started an item); and the dashboard and following a run. Any of those still over 60 KB is split again by section. `docs/operations.md` becomes a short index like the configuration one.
- **conversation, work, reporting, run-stops, developing-yoyo and slack/setup** each move to `docs/guides` and are trimmed or split to under 60 KB, keeping epic-mode.md, mcp.md and multi-account-quickstart.md as the models: one reader, the task first, the background after.

### 7. docs-map.md is replaced

`docs/docs-map.md` is deleted and `docs/README.md` takes its place: one table, one row per folder and per guide, saying who reads it and what it answers, linked from the README. The comment in `internal/contextbundle/product.go` that names docs-map.md names the new file.

### 8. Running text in guides

In a guide, running text names no work item identifier, no date and no time in UTC. A section is headed by its subject, not by the item or date that added it. Sample output uses Pacific time with the zone named and placeholders for identifiers. Designs and decisions keep identifiers, because they are the chain from work to intent, but name each item by what it is first, as every role already must. This is checked by the reviewer, not by a test: a test cannot tell an identifier a reader needs from one they do not.

### 9. Accounts of past failures

An account in `docs/diagnoses` that no other file names is deleted from main. `docs/diagnoses/README.md` lists each deleted one by its title and the commit it can be read at, so nothing is lost. The design review's findings files stay until the revisions they seed are worked. A Go comment that cites an account keeps citing it; nothing is renamed.

### 10. The small things

Experiments are renamed by subject, links repointed. The team-mode coordination stub is folded into the team-mode scope guide. Release notes from now on open with a summary under 20 KB, with the full list after it; existing notes stay as they are. The product README's missing goals documents and the overlapping slot rules in the operating rules are in the product home, which is the Lead Product Manager's to change.

## Size of the moving pieces

The work item size rule counts lines added plus lines deleted. Pieces 3, 4 and 5 below delete or move thousands of lines of text that already stands elsewhere or is moved word for word, which no split makes easier to review. Each is held to about 600 lines of new writing, links and code, and its moved and deleted text is named as such in the item so the reviewer is shown it as a move. A revision of [the work item size decision](../decisions/work-item-size.md) saying how moved text counts is owed and follows this design.

## Build pieces

1. **Guides under the document check (about 550 lines, Go).** The `guide` kind and its home; the loader and the upkeep map reading guides; the check after each landing and the upkeep run including them; a developer's change allowed to edit a guide; the reviewer and runs handed covering guides; tests. It moves no guide; the empty home is allowed.
2. **Checking paths written in code formatting (about 300 lines, Go).** Decision 2 in `internal/doclink`, run under `make test`, with the broken paths it finds on main mended in the same change.
3. **Finish the configuration split.** Move the seven files into `docs/guides/configuration` with headers and covered code, turn `docs/configuration.md` into the index, repoint every link. Needs piece 1.
4. **Split operations.md** into the guides decision 6 names, with headers, and the index. Needs piece 1; may be two items if the writing passes 600 lines.
5. **Move and trim the other long guides,** one item per guide over 100 KB. Needs piece 1.
6. **Short headers and the built field (about 500 lines, Go).** Decisions 3 and 4 in the artifact loader, the write action, the upkeep map, the page and `yoyo document`, with tests. A revision of [the artifact contract](artifact-contract.md) follows it.
7. **Moving existing headers over.** No code: the upkeep run and the Lead Product Manager work through decision 4's migration under the weekly budget. Needs piece 6.
8. **docs/README.md replaces docs-map.md (about 200 lines),** combined with piece 10's renames and stub.
9. **Accounts of past failures (about 150 lines of new text),** combined with piece 8 if both are small.
10. **The small things,** decision 10, combined as piece 8 says.

The architect's own items, not build pieces: the six merged designs of decision 5, in order, and marking the two decisions as history once piece 6 lands.

## Who owns it, restarts, and what anyone can see

Each piece is a developer run or an architect write through the ordinary route, so a restart leaves it where the route leaves any run or write. Once piece 1 lands, a guide that is behind shows on the list of documents due and on the Design Documents page like any other document. Once piece 6 lands, the page shows each document's built value first.

## What is enforced in code, and what is left to roles

Enforced in code: the guide kind and its home, the checks of links, anchors and paths in code formatting, the short header, the built values and that history clears `covers`. Left to roles: whether a guide is true (the check after each landing asks; the reviewer judges), the split by reader, the merged designs, and the plain running text of decision 8.

## What a reviewer can check

- After piece 1, `yoyo document` lists a guide moved into `docs/guides` with its covered code, and a change to covered code puts it through the check after the landing.
- After piece 2, a guide naming a path in code formatting that does not exist fails `make test`.
- After pieces 3 to 5, no file in `docs/guides` is over about 60 KB, and `docs/configuration.md` is under 8 KB and still carries every heading a source file cites.
- After piece 6, a new write produces a header with `revision`, `changed` and `approved` and no list of revisions, and `built` shows first on the Design Documents page.