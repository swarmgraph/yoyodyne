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
    - internal/cli/document.go
    - internal/readmodel
    - internal/dashboard
    - internal/orchestrator/headerlanding.go
    - internal/staleness
    - internal/doctree
checked_at: d161436b9ff58cdc4f50f8d9cc3756e30310aaa7
built: partly built
parent: documents
status: active
revision: 34
changed:
    action: amended
    by: architect
    at: 2026-12-25T08:53:02.466932Z
    reason: 'Reviewer report 418d23fd: where the target branch is moved straight onto a run''s commits, the history rule reads a file finished over several of the run''s commits as edited. Rules that a landing runs through the following commits naming the same run, with the rejected options and the build piece. Also records that the Dec 25 developer report on the diagnoses README is answered by the existing no-exemption rule.'
approved:
    policy: approvals.designs
    revision: 34
    by: harness
    at: 2026-12-25T08:53:02.466932Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6991, for document-6991.1 under the automatic approval policy
---
# One pass over the whole document set

Part of: overview > documents

## What this is for

On December 6, 2026, at about 09:40 PST, the operator named the documents epic (yoyodyne-lssw) after his assistant reviewed all 301 documents on main and found ten things wrong. At about 10:45 PST the same day he added a document tree: one overview at the top, every other document under exactly one parent, so that a person can find the document for any subject by walking down from the top. At about 11:00 PST he asked that a document needing work that no open epic covers be labelled as held. This design settles each question the epic and the tree ask and names the build pieces in order, the guide check and the path check first.

It serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md): a reader finds the one document that answers their question, short enough to read, and true of the code. It serves the measure of useful work per hour of the owner's attention, because a guide that is wrong, or a subject spread over five documents, costs him time on every look. It must not break the traceable chain: every change here keeps each document's link to what it supports and keeps every past revision readable.

It builds on [design document upkeep](design-document-upkeep.md), whose map, check after each landing, quick check, list of documents due and weekly budget all stand. This design widens what they reach, adds the tree, and changes the header they read.

## What the code holds today

Read at commit 2d065b38ee on main:

1. **A link check over every Markdown file already runs.** `internal/doclink` resolves every inline link and heading anchor in every Markdown file in the repository, and every heading a Go, YAML or shell file cites, and `TestThisRepositoryOwnDocumentationLinksResolve` runs it under `make test`. What it does not check is a path written in code formatting.
2. **The upkeep map reads only governed documents.** `doccoverage.Documents` lists the active artifact set and the active invariants. A guide carries no header, so the map never lists one.
3. **Each document stands in one of three states:** needs update, needs review, or current (`internal/doccoverage/due.go`). A quick check on the lightest model already runs after a landing.
4. **A header holds every revision and every approval.** The revision count is what an agreement note and an approval name.
5. **Status says nothing about whether a design is built.**
6. **`yoyo document due` already marks a due document outside the open epics** (`internal/cli/document.go`), and `yoyo document update <name>` already lets the operator have one worked. The Design Documents page has no epic input, and status gives no count.
7. **There are 17 part descriptions**, from 7 KB to 17 KB with their headers. No part description covers 739 of the 1,436 Go files under internal/ that are not tests.
8. **`docs/configuration.md` is cited from code.** `internal/config/scaffold.go` writes `docs/configuration.md#checks` into every configuration `yoyo init` generates.

## Decisions

### 1. Guides come under the document check

A **guide** is a document written for a person using or running the product: setup, running, recovery, configuration and reading status. It becomes a governed kind, `guide`, filed in `docs/guides`, with subfolders allowed. Its header carries `id`, `kind`, `title`, `parent`, `covers`, `checked_at`, `built` and the short change line of decision 4. It supports nothing, because a guide describes the product as built rather than serving a goal.

- **Who writes one.** A developer whose change makes a guide untrue corrects it in the same change, as for a part description. The reviewer is handed the guides covering the paths the change touches. A guide that is due is written by the architect's scheduled upkeep run. The architect is the owner, so any other role proposes an amendment.
- **What runs are handed.** The guides covering the code an item touches, after the part descriptions and before designs, under the same limit.
- **What stays outside.** `README.md` stays at the repository root with no header, because the forge shows it first; its links are checked. `docs/configuration.md` and `docs/operations.md` stay as short indexes with no header, for the reason in decision 6. Examples and the Slack setup files are not guides.
- **When a guide comes under the check.** On the landing that moves it into `docs/guides` with its header. Until then it is checked for links only.

Rejected: giving the guides a header where they stand, because a kind has one home. Also rejected: one index file listing each guide's covered code, because it is a second place to go out of date.

### 2. Paths in code formatting are checked

In a guide, a part description, the overview or `README.md`, a span in code formatting that is a repository path must name a file or folder that exists. A span counts as a path only when it contains a slash, its first segment is a folder at the repository root, and it contains no space, `<`, `*` or `$`, so a placeholder or a pattern is passed over. Designs, decisions and everything under `docs/history` are not held to this, because they rightly name paths that have since moved. A broken path fails `make test` like a broken link.

A span whose first segment is one of the folders the link check already skips when it walks the repository (`.git`, `.dolt`, `dist` and `node_modules`) is passed over too, whatever that folder looks like in the checkout at hand. Git tracks nothing under them, so no checkout can show whether such a path names something, and their shape differs between checkouts: in a developer's worktree `.git` is a file, so the check passed such a path over, while in the forge's fresh clone it is a folder, so the same path failed there and only there. The check must give the same answer in every checkout of the same commit.

Rejected: always checking paths under `.git`, because a worktree would then fail on paths that are fine. Also rejected: judging existence against the files Git tracks, because it makes the check run Git for a case no document has needed yet.

### 3. A built field beside status

Every design, specification, decision, part description and guide carries `built`, with one of three values:

- **proposed**: nothing it describes is built yet;
- **partly built**: some of it is built, and the document says which part is not;
- **built**: the code does what it says.

The owner sets it as a field of the document write, as with `covers`; a revision that leaves it out keeps it. A document missing it is put on the list of documents due as needs review, so the upkeep run fills it in. The Design Documents page and `yoyo document` show `built` first.

**The documents that have no built value yet.** When the piece that shortens headers lands, about a hundred existing documents have no `built` value and all become due at once. Two rules keep them from taking the upkeep budget away from documents that may have stopped being true:

- **They come last.** Within needs review, a document due only because `built` is missing comes after every document due for any other reason, such as commits to its covered code or a check that found it wrong. Among themselves they go oldest last change first. Today the upkeep run counts a document due since no known moment as waiting longest (`DueInOrder` in `internal/doccheck/upkeep.go`), which would put all of them at the front; that rule stays for every other reason a document is due.
- **The value goes in the weekly header landing.** When the upkeep turn on such a document finds nothing to change but the missing value, it records the value with the check, as it records a document found still true, and writes no revision. The weekly header landing (`internal/orchestrator/headerlanding.go`) then writes `built` into that header beside moving `checked_at`. That landing may now change exactly those two lines in each file it names: `checked_at`, to the commit named for that file, and `built`, from absent to the recorded value. The check before the landing's own checks, and the instruction to its reviewer, refuse anything else, including a `built` line that was already present. Where the turn finds anything else to change, it writes a revision as before, carrying `built` in it.

This turns about a hundred reviewed runs into one landing a week, and costs one upkeep turn per document within the weekly budget, as any other review does. It is about 150 to 250 lines with tests, in the ordering of documents due, the check record, the header landing and its review instruction. It follows the piece that shortens headers, or is combined with it if that piece has not yet landed; the development manager decides which.

Rejected: the architect setting the values for all of them in one landing, because she would be stating whether code is built without reading it, which is the judgment the upkeep turn exists to make. Rejected: the harness guessing the value from whether covered paths exist, because a path existing says nothing about whether the code does what the document says.

A document that is no longer a guide to the code is not given a fourth value: it is retired into the history folder (decision 13). Two decision records are history now and are retired by the architect now that the history folder is built: the one recording that v1 runs only on Claude (claude-only-v1-execution), and the one recording the self-hosting milestone that was reached (self-hosting-threshold).

Rejected: reading built from the check after each landing, because that check says whether a document is true, and a design that truthfully says it is not built is true.

### 4. Revision histories leave headers

The header keeps:

- `revision`: how many revisions the document has had, counting from zero, so agreement notes and approvals still name a revision by number;
- `changed`: the latest revision that said something, with who made it, when, the reason and, for the brief and goals, the intent. A revision that only gives a goals document's goals their identifiers raises `revision` but does not replace `changed`, because it is not the record that somebody read what changed upstream;
- `amended`: the latest amendment, supersession or retirement, with who, when, the reason and the intent, written only when it is not the revision `changed` names and left out when the document has never had one;
- `approved`: the latest approval only, with its revision number, and `since`: how many revisions after that one changed what the document says without being delegated to the Lead Product Manager, counted as `RevisionsSinceApproval` counts them today.

The store works these out when it records a revision, from the header it replaces and the new revision, as it writes the header today. Nothing else computes them.

The earlier entries stay in git: each landing that recorded a revision changed these lines, so `git log -p` on the file shows every revision and approval with its reason. The loader's report of a revision recorded by a role that does not own the document checks the `changed` line. The upkeep map reads the time and the first word of its reason, as it reads the last revision today.

**What `yoyo stale` reads.** It compares the same two moments it compares today, now read from the header:

- when a document last said something is the time on its `changed` line;
- what changed upstream is, for each document upstream, its `amended` line, or its `changed` line where that is an amendment, a supersession or a retirement.

So a document is reported stale exactly when it would be today. What is lost is the reason for an older amendment: where an upstream document changed more than once since a downstream document last said something, the report gives the latest change with its reason, says how many revisions the upstream document has had in all, and names `git log -p` on its path as where the earlier ones are. The work item report reads the same lines against each item's admission time and says the same.

The count is of revisions in all, not of revisions since the downstream document last said something, because a short header cannot say how many came after a given moment: that needs the time of every amendment, which is the history this decision takes out of the header. Rejected: adding the latest amendment's revision number to the header, which would give the revisions since that amendment, a different count that answers no question the reader of the report is asking.

The approval state reads `approved` and `since`: approved when `since` is zero, amended when it is not. Whether a document stood approved before a rewording is read the same way.

Rejected: having `yoyo stale` and the approval state read git history. Documents are loaded from files in places where the full history is not there, such as a shallow clone of someone else's project, or not yet there, such as a document edited by hand. Reading it would also put a git call behind every load of the document set. The stale report's own rule is that it compares what the documents record, and these lines keep that rule true. Also rejected: saying nothing and letting the report go quiet, because a document missing from the stale report reads exactly like one nothing upstream has moved.

Every write from the landing of this piece writes the short header. A header in the long form still reads, and the next write of that document shortens it, writing `amended` and `since` from the history it replaces, so nothing the stale report or the approval state shows changes on the day a document's header is shortened.

The reading of these lines in `internal/staleness` and in the approval state is part of the piece that shortens headers, about 100 to 150 lines more with tests. A test there shows that a document whose latest revision only gave goals identifiers still reports the amendment before it, and is not read as never revised.

Rejected: one change rewriting every header at once, because a document landing carries one file. Also rejected: keeping the history in a second file beside each document, which doubles the files for a record git already keeps.

#### Placing the existing documents in one pass

The operator decided on December 6, 2026 at about 16:50 PST that the existing documents are placed in one concentrated pass rather than one per upkeep turn over the weeks, so that the tree page and `yoyo document tree` show the whole set from the start rather than a short list beside a pile of unplaced documents.

**A placement says nothing new, and is recorded so.** A placement is a revision by the document's owner, through the ordinary route, that names `parent` and changes no text below the header. The same write shortens the header. Where the owner has read enough of the document to say how much of it is built, it also sets `built`; otherwise it leaves `built` out, and the upkeep run fills it in as decision 3 says.

The store records such a revision as a placement, which it treats as it treats a revision that only gives goals their identifiers: it raises `revision`, does not replace `changed` or `amended`, and does not count in `since`. The store decides this itself: a revision is a placement when the text below the header is exactly what it was apart from the `Part of` line, and the header differs only in `parent`, `built` and its form. Without this, the code that shortens headers records every placement as an amendment, so on the day of the pass about a hundred documents would read as amended, and the stale report and the work item report would flag everything that names them, though nothing they say changed. This is a piece of its own, about 150 lines with tests in `internal/artifact` and `internal/staleness`, which follows the piece that shortens headers and comes before the pass. A test there shows that a placed design leaves a part description that supports it, and a work item admitted against it, not stale.

**Sending a document again unchanged is not a placement.** A placement also needs `parent` or `built` to differ from what the header held. A revision that changes nothing at all, below the header or in `parent` and `built`, is an ordinary revision, recorded as it was before placements existed: it replaces `changed`, and so it is how an owner records that they read what changed upstream and found nothing in their document to change, which clears the document from the stale report. Rejected: recording it as a placement, which would leave such a document in the stale report until its owner made a change it does not need. This rule is a follow-up of about 50 lines with a test in `internal/artifact`, after the build of the placement record (yoyodyne-ill2) lands as admitted; until then an unchanged revision is recorded as a placement and does not clear the stale report, which costs little because the placement pass starts only once that build lands.

**The `Part of` line is kept by the harness, not the owner.** The weekly header landing (`internal/orchestrator/headerlanding.go`) rewrites a `Part of` line that no longer matches the chain of parents, beside `checked_at` and `built`, with no revision, and its check before landing refuses any other change to the text. So a document placed under a part description before that part names the overview is brought up to date by the harness when the part is placed, and its owner does not write it again. This replaces, for that one case, putting the document on the list of documents due as needs update (decision 14). It is about 100 lines with tests, and goes with the piece that writes `built` in the header landing (decision 3) if that has not landed.

**Order.**

1. As soon as the placement piece lands, the architect places every decision record, design and specification she owns that is within its level's limit, each under the part description it is about. Decision records go first, then designs, then the guides already in `docs/guides` that have no parent. The designs that decision 5 merges go last, because they are retired once their merged design lands, and a pass stopped by its spending limit should leave those, not the ones that stay.
2. The part descriptions are placed, each naming the overview, once the overview's first version is approved (decision 11). Each is revised in the same write to link down to its children with one line each, so that write is an ordinary revision, not a placement.
3. The Lead Product Manager places the product home, under the work she carries for it.

Each placement is its own write and its own reviewed landing, because a document landing carries one file. The pass stops and reports where the spending limit on its work item is reached.

**What is left unplaced.** A document whose text below the header is over its level's limit stays without a parent. It is placed in the write that splits it, or for a design that decision 5 merges, in the merged design that replaces it. Under decision 14 the strict tree rules switch on by themselves when the last one is placed. By file size about eight designs are over 60 KB today; the pass measures each below its header and places any that are within the limit.

**Guides.** A guide that a developer change moves into `docs/guides` takes its parent in that change where the change can name one: pieces 11 to 13 for the long guides, with piece 13 taking every guide over 60 KB, not only those over 100 KB, because 60 KB is the level 2 limit; and piece 17 for the guides already within the limit, each with every link to it repointed. Most guides moved so far carry no parent: on main at db8b0f6508, seven of the guides in `docs/guides` name one. The architect owns the guides, so she places those without one in this pass, after the designs, as step 1 says; a placement of a guide is recorded like any other placement. A guide moved later without a parent is placed by her in the same way.

What is not a guide is not placed. Experiments move to `docs/history/experiments` under piece 14, as decision 10 says, and everything under `docs/history` sits outside the tree. The release notes stay in `docs/releases`, outside the tree, as decision 9 says. `docs/examples` and `docs/slack` stay where they are, outside the tree and checked for links only, as decisions 1 and 10 say. The register of terms (`docs/terms.md`) and `docs/vocabulary-inventory.md`, which the word check's code reads by path, stay where they are and sit outside the tree like the directory indexes.

Rejected: one developer change rewriting every header, because a role would be writing documents it does not own, and a document landing carries one file. Rejected: placing the documents as ordinary revisions, because each would read as an amendment, for the reason above. Rejected for now: the weekly header landing writing every `parent` line from a list the architect keeps, which would cost one review instead of one per document. It moves the owner's choice of parent into a new record that the harness keeps and reads, which needs its own ruling and a larger build before the pass could start. It is the change to make if the pass's spending limit stops it before the documents that stay are placed.

### 5. One design per subject

Where several designs cover one subject, the architect writes one design for it that states the decisions that still apply and what is built, pointing to the part description for how the code works. The older designs are retired into the history folder, each naming the design that replaced it. The new design is under 60 KB. The subjects, in order, with the designs each merges as a first reading suggests; the architect confirms the list when she writes each one:

1. Epic mode: epic-mode-first-part, epic-mode-second-part, managing-work-as-epics, naming-an-epic-again.
2. Stopped runs: stopped-run-recovery, fresh-factory-health-and-preserved-run-recovery, recoverable-and-terminal-failures, stopping-what-a-run-started, clearing-leftovers-of-finished-work.
3. The merge queue: integration-through-a-merge-queue, merge-queue-pace, approved-changes-that-no-longer-merge, landing-code-changes-together, document-landing-route.
4. Checks: choosing-checks-by-change, repeated-checks, heavy-check-capacity, checks-on-ci, main-checks-from-the-forge.
5. The dashboard: observability-and-dashboard, dashboard-page-design-pass, dashboard-browser-tests, blocked-list-groups.
6. Ownership: ownership-and-the-operator, one-owner-for-each-guarantee.

Each merged design takes the part it is about as its parent. Each merge waits until no revision of its designs is waiting in the merge queue.

### 6. The guides are split by reader

No guide is over 60 KB, the level 2 limit of decision 12. Each opens with one paragraph saying who it is for and what it answers.

- **Configuration.** The seven files under `docs/configuration/` move to `docs/guides/configuration/`. `docs/configuration.md` becomes an index under 8 KB: one line per file saying what it configures, and every heading a file in this repository cites, such as Checks, kept as a heading whose text links to the section that now holds it. The link check already fails a citation of a heading that is gone, so no heading that generated configurations cite can be lost.
- **operations.md** is split by what the reader is doing: starting, stopping and setting up; choosing what the factory works on; steps only the operator can take; waiting out a provider or a network; recovering interrupted runs; reading where things stand; the dashboard and following a run. Any of those still over 60 KB is split again by section. `docs/operations.md` becomes a short index like the configuration one.
- **conversation, work, reporting, run-stops, developing-yoyo and slack/setup** each move to `docs/guides` and are trimmed or split to under 60 KB, keeping epic-mode.md, mcp.md and multi-account-quickstart.md as the models: one reader, the task first, the background after.

### 7. docs-map.md is deleted

`docs/docs-map.md` is deleted. The overview (decision 11) does its job, and `README.md` links to the overview first. The comment in `internal/contextbundle/product.go` that names docs-map.md names the overview.

### 8. Running text in guides

In a guide or the overview, running text names no work item identifier, no date and no time in UTC. A section is headed by its subject, not by the item or date that added it. Sample output uses Pacific time with the zone named and placeholders for identifiers. Designs and decisions keep identifiers, because they are the chain from work to intent, but name each item by what it is first. This is checked by the reviewer, not by a test: a test cannot tell an identifier a reader needs from one they do not.

### 9. Accounts of past failures, and where release notes stay

Every account in `docs/diagnoses` moves to `docs/history/diagnoses`. The Go comments that cite an account are repointed in the same change. Nothing is deleted.

Release notes stay in `docs/releases`, outside the tree, checked for links only. Under [the alpha releases design](alpha-releases.md) a version's alphas share one notes file, named for the final version, which is written into again as each alpha is cut, so a note is still being written until its final version is tagged; nothing under `docs/history` may be edited (decision 13), so the history folder cannot hold it. The release scripts, the release cut and the releases guide all read the notes in `docs/releases`, and they stay as they are. Release notes from now on open with a summary under 20 KB, with the full list after it.

Rejected: moving the release notes under `docs/history`, as this decision first said, because the shared alpha notes file would then have to be edited inside a folder whose files are never edited. Also rejected: moving each note into the history folder once its final version is tagged, because it costs a change on every release and a reader gains nothing from it.

This replaces the earlier decision to delete the accounts that nothing names: the history folder keeps them, outside the tree, where they cost a reader nothing.

### 10. The small things

Experiments are records of what was found at one time, not guides: the word check's code already treats `docs/experiments` as not a guide, and decision 8 keeps dates and item identifiers out of guides. They move to `docs/history/experiments`, each renamed by its subject in the same change, because nothing under `docs/history` is renamed or edited afterwards. Every link and Go comment that names one is repointed in that change, including the comment in `internal/backend/claudecode/backend.go`, and the word check's list of folders that are not guides, in `internal/terms/terms.go`, names the new folder. This is piece 14's work, and it needs piece 5, which makes the history folder and its rule.

`docs/examples` and `docs/slack` stay where they are, outside the tree, checked for links only, as decision 1 already says. The examples are configuration files that cannot carry a header. The Slack pictures are loaded by web address from `.yoyodyne/config.yaml` on main, so moving them would break the picture Slack shows for each role. Piece 17 moves neither folder and no experiment.

The team-mode coordination stub is folded into the team-mode scope guide. The product README's missing goals documents are in the product home, which is the Lead Product Manager's to change.

Decided on December 7, 2026, approving the developer's proposed change raised while moving the guides already within the limit (yoyodyne-61d9).

### 11. The document tree

The documents form one tree. Every document in it but the top names exactly one parent, in a `parent` line in its header beside `supports`, `covers` and `built`, giving the parent's id.

- **Level 0, the overview.** `docs/overview.md`, a new kind, `overview`, with exactly one document of it. It says what Yoyodyne is, who it serves, its main goals, and every part in a paragraph or two, each linking down. The architect writes it and owns it. `README.md` links to it first.
- **Level 1.** The part descriptions in `docs/parts`, each with the overview as parent, and the product home: the brief with the overview as parent, and every other product document with the brief as parent. The product home stays the Lead Product Manager's, and she adds its parent lines. There were 17 part descriptions when this was decided; the architect adds one where code no part description covers, or a guide no part description fits, needs a home, as the supervisor part below does.
- **Level 2.** Designs, decisions and guides, each under the part description it is about. A design that spans two parts takes the one holding most of its covered code and links sideways to the other. A guide is placed by what its reader came to do, not by where the code it describes lives: every guide in `docs/guides/configuration` sits under the configuration part description, because its reader is changing `.yoyodyne/config.yaml` and walks down from the overview through configuration to find the setting.
- **Level 3 and below.** Detail split out of a level 2 document that outgrew its size, with that document as parent. A guide split from a longer guide takes that guide as parent; where the longer guide is replaced whole by its pieces, each piece takes the longer guide's parent instead.
- **Outside the tree.** Invariants, because each binds the whole repository by the paths it names rather than one part; the overview links to their index. Directory indexes, `README.md`, the two guide indexes of decision 6, the release notes in `docs/releases` (decision 9), and everything under `docs/history`.

A parent links to each child with one line saying what the child covers. Under each title the harness writes a line, `Part of: overview > merge-queue`, naming the chain of parents by id, and rewrites it on every write of that document. Sideways links carry no rule.

**Who approves the overview.** The overview states no intent of its own: it restates the brief and the goals and describes the parts. So:

- Its first version waits on the operator's approval, once, because it is the first page anyone reads about the product and he decided the tree it heads.
- Every later revision follows the approval setting for designs, like any document the architect owns. A revision cannot change what the product is for, because the overview holds no intent to change; sending each one to the operator would put routine approval in front of him, which the autonomy standing goal rules out.
- Where the overview and the brief or a goals document disagree, the overview is wrong. The contradiction check of decision 15 marks the overview as needs update in that case, never the product document, although the product home sits below it in the tree.

In code: the `overview` kind is owned by the architect, and its approval follows the design kind's setting, except that a write creating `docs/overview.md` when none exists waits on the operator whatever that setting says.

Rejected: the operator approving every revision, as this decision first said, because it routes routine approval to him for a page that adds no intent. Also rejected: no operator approval at all, because the first version sets how the whole product is described to every reader, and he has asked to see that shape.

**Covered code follows the tree.** Every file Git tracks outside `docs/`, except tests and anything in a folder named testdata, is covered by exactly one part description. A part description placed under another part description covers only code inside that part's covers, and so does a document split out of a longer document that is its parent. A design, decision or specification placed directly under a part description may cover code outside that part, for the reason in the next paragraph. Until the parts take on the code no part covers today, the uncovered count is reported. `yoyo document covers <file>` also prints the chain from the covering document up to the overview.

**A guide's covers, and those of a design or decision under a part, may reach past the parent's.** A guide's covers do a different job from a part description's. They say which guides the check after each landing reads again and which guides a run touching that code is handed, so a guide lists all the code whose behaviour it tells a reader about. The configuration guide on runs, for one, describes settings loaded in `internal/config` that change what the checks, the scheduler, the developer seats and the provider sessions do, and it is wrong the day any of that code changes. Cutting its covers down to `internal/config` would stop the check asking about it when it goes out of date, which is the failure decision 1 exists to end. So the rule that a child covers only code inside its parent's covers does not apply to a guide, and the tree check of decision 14 skips that rule for any document of kind `guide`. A design, decision or specification directly under a part description is in the same position: its covers say which code its decisions bind, so that the check reads it again when that code changes, and the level 2 rule above already places a design that spans two parts under one of them. On main at 3cac36c2 most designs and decision records cover code outside their part; this design itself covers `internal/dashboard` and `internal/readmodel`, which the dashboard part holds. So the tree check skips the rule for those documents too. A guide, design or decision never decides which part description a file belongs to: `yoyo document covers` and the rule that each file has exactly one covering part description read part descriptions only, as they already do.

Rejected: placing each configuration guide under the part that holds most of its code, such as the runs guide under the checks part, because it scatters the configuration guides across the tree and a reader looking for a setting would have to know which part carries it out. Rejected: widening the configuration part description's covers to take in the code its guides describe, because that code belongs to other parts and the same file would then be covered by two part descriptions. Rejected: cutting each guide's covers to its parent's, for the reason above. Rejected: leaving the configuration guides without a parent, because then the tree's strict rules, which switch on only when every document is placed, never switch on. Rejected, for designs and decisions: cutting each one's covers to its part's, for the same reason, and because it would take about ninety revisions written one at a time before the last placement could land. Rejected: keeping the rule reported only until no code file is left uncovered, because once it switched on it would still be wrong for a design that spans two parts.

The change to the tree check is in `internal/doctree`. The covers rule in `Check` skips a node whose kind is `guide`, and a node whose parent is a part description unless the node is itself a part description. A test shows a design and a decision under a part covering code outside it raise no finding, while a part under a part and a design under a design doing the same still do. The second skip was built by the fix to the tree check (yoyodyne-mhnp), together with reading links a paragraph at a time. The last placement waited for it: on December 12 the placement of the v1 harness design under the overview, the last document without a parent, did not land, because it switched the strict rules on while dozens of designs and decisions broke this rule. It is sent once that fix has landed. The one document that broke the rule as it now reads, the work item references design, which covers `internal/workref`, moved on December 12 from under the observability and dashboard design to the dashboard part.

The configuration part description links down to each configuration guide with one line, in a revision the architect makes after this one, so that the configuration part links to every guide that names it as parent, as the tree check requires, whether the guide was placed by the architect or by the developer change that split it.

**The guides for running the product sit under a part of their own.** Three guides split from the operations guide are for someone running the product rather than changing its configuration or reading one part's behaviour: setting up and checking the installation (`setting-up`), starting and stopping the product (`starting-and-stopping`), and the supervisor's maintenance pass and its checks (`supervisor-passes`). No part description fits their reader, and no part description covers the code they describe most: the supervisor in `internal/supervise`, the maintenance pass in `internal/maintain`, the launch agent in `internal/launchd`, the retired maintenance job's clean-up in `internal/maintenancejob`, `yoyo doctor` in `internal/doctor`, and the machine home in `internal/home`. So a new part description with the id `supervisor`, titled for the supervisor, setup and the maintenance pass, with the overview as parent, covers that code, and the three guides name it as parent. It also links down to each of them with one line.

The architect writes it from the code, read at a named commit, in the shape every part description has; it claims only the folders it was written from, and says which it has not read yet. The order is fixed: the part description lands first, and each guide's placement follows it, because a guide naming a parent that does not exist is refused by the tree check. Until it lands, the three guides stay without a parent and are counted in the branch not placed yet, which is expected. Which files the part covers beyond those folders, such as `internal/cli/product.go`, `internal/cli/setup.go` and `internal/cli/doctor.go`, is settled when it is written, by the rule above that every file has exactly one covering part description.

Rejected: placing the three guides under the status and factory health part, because that part covers only `internal/health`, and a reader starting the product or reading what a maintenance pass did would not look under status for it. Rejected: placing them under the configuration part, because their reader is not changing `.yoyodyne/config.yaml`; the guide to the services section already sits there and links across. Rejected: splitting them by the code each step touches, such as the release cut under the releases part and the main branch check under the checks part, because the maintenance pass guide is read as one pass from start to end, and splitting it scatters one reader's question across three branches.

Rejected: letting a document have several parents, because the operator decided one, and because a reader walking down would meet the same document under two branches. Also rejected: writing the parent chain in the line by title, because a title can change and the id cannot.

### 12. Size limits by level, told up front

| Level | Limit |
| --- | --- |
| 0, the overview | 12 KB |
| 1, part descriptions and the product home | 16 KB |
| 2 and below | 60 KB |

Size is the text below the header, so the move to short headers is not needed before the limit means something.

Every document handed to anyone about to edit it, whether a role's conversation, a developer run, the upkeep run or a reviewer, comes with its level, its size against its limit, the room left, the chain above it, and, when less than a tenth of the limit is left, the words: split rather than add.

### 13. History sits outside the tree and is never edited

`docs/history/` holds what was true at a time: accounts of past failures, experiments, retired decisions and replaced designs. A change may add a file there and never edit or delete one; a correction is a new file naming the one it corrects. Release notes are not kept there, for the reason in decision 9.

- **Retiring a document.** The owner retires a governed document with a retire action of the document write, which moves the file to `docs/history/` under the folder of its kind, clears its `covers` and `parent`, and records the reason in its `changed` line. Its id still resolves, so agreement notes, approvals and items that name it still find it; it is never handed to a run, checked after a landing or revised again. A retire is refused while any file outside `docs/history` links to the document, and the refusal lists those files, so the owner points them at the replacement first.
- **Links.** Links inside `docs/history` are not checked, because a frozen file cannot be mended and rightly points at what was there.
- **What enforces it.** The tree check compares every file ever added under `docs/history` with what the commit that added it put there: a file whose content differs, or that is gone, fails the check, as does an uncommitted change to one. It judges what the folder holds, not each commit, so an edit later put back exactly passes. On a shallow clone lacking an adding commit, the check says it could not tell and passes over that file; the merge queue's checks run with the whole history, so they enforce it on every landing.
- **Where a landing ends, when the target branch is moved forward without a merge commit.** A project that lands work locally moves its target branch straight onto the run's own commits (`fastForward` in `internal/gitworktree/manager.go`), so the target's first-parent line holds each of the run's commits, not one merge commit. On that line, a history file a run added in one commit and finished in a later one looks edited, and the check fails on the target for every change after it. So the commit that added a file is taken together with the commits that follow it directly on the first-parent line and name the same run in their `Run:` line, up to the first commit that names another run or none. The file is judged against what the last of those commits put there. A commit with no `Run:` line, such as one a person made, is a landing of its own. A project that lands through merge commits is unchanged, because each landing is then one commit on that line. Ruled on December 25, 2026, from the reviewer's report on the history folder check fix (yoyodyne-ifd.437.94), read at main d161436b in `internal/doctree/history.go`, which today judges a file against its first adding commit only. Rejected: squashing the run's commits into one before moving the target, because that changes how every landing is recorded, code included, and loses the commits the run record names; judging a file against its newest commit, because any later edit would then pass; reading where a landing ends from the harness's run records, because the check must work from Git alone, in a clone that holds no run records. Building it is one piece of about 200 changed lines in `internal/doctree/history.go` and `internal/doccoverage/git.go` with their tests: a history file added and finished over two commits naming one run passes, one later changed by a commit naming another run fails, one changed by a commit with no `Run:` line fails, and every commit a run lands without a merge commit carries its `Run:` line.
- **No file is exempt, a folder's README included.** The diagnoses folder's README, `docs/history/diagnoses/README.md`, was added on December 16, 2026, with a list of the accounts then in the folder (the documents epic's last piece, yoyodyne-vkvfn). It is held to the rule like every other file: it is a record of what the folder held that day, and it is not kept up to date. An account added later, such as the one on the Slack reading server for intake (yoyodyne-ifd.435.112), is not added to it. To see every account, list the folder.

Rejected: an index file inside the folder, because adding to it is editing it; the folder listing is the index. Also rejected: failing on any commit that touched the folder, as this decision first said, because one edit put back exactly would then fail the check on main for every later change, and no role can rewrite history. Also rejected, on December 22, 2026, when the reviewer reported that the rule stops the diagnoses README's list growing: exempting that README from the check. An exempt file inside the folder is one a change may rewrite, so the folder would then promise less than "never edited", and the tree check would need a list of exemptions to keep. A list kept by hand also falls behind whenever an account's change forgets it, which is the same staleness it was meant to cure. The folder listing is never behind. Also rejected: moving the list to a guide outside the folder, because a guide's list would need a line in every account's change and would fall behind the same way. The same answer was given again on December 25, 2026, to the developer's report that a new account cannot be added to the README's list.

### 14. The tree check

A new check runs in `make test` and calls no model. It checks:

- every document in the tree but the overview names one parent that exists and is in the tree;
- no loops, and every document reachable from the overview;
- each parent links to each of its children;
- each document within its level's limit;
- each child's covers inside its parent's covers;
- no file covered by two part descriptions, read by the rule on the most specific entry below;
- nothing under `docs/history` edited or deleted (decision 13);
- every link in `docs/` outside `docs/history` resolves, as the link check already does;
- each `Part of` line matches its parent chain.

**When it refuses.** While any document in the tree has no parent, the check reports what it found and fails nothing new, so placing documents can go on one landing at a time. From the landing that places the last one, every rule above fails `make test`, with two exceptions that stay reported only. Code no part covers stays a reported count until the parts reach it. The history rule and the link rule refuse from the start, as links do today.

A document over its level's limit is never placed (decision 4), so the last placement cannot come before every document is within its limit, and the strict rules cannot switch on by surprise. Everything the check reports has to be settled before that landing, in this order: the covers of the part descriptions first, then the documents over the limit, then the last placements.

**A covers entry may name files by a pattern, and the most specific entry wins.** A covers entry is a folder, a file, or a pattern: a folder followed by a file name holding `*`, matched against the names of the files directly in that folder and not in folders below it, as Go's `path.Match` matches, such as `internal/orchestrator/mergequeue*.go`. Where entries in two part descriptions both match a file, the more specific one covers it: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one. Two entries equally specific that match the same file fail the rule. The same reading decides which part covers a file everywhere the harness asks, in the upkeep map, `yoyo document covers` and the documents handed to a run, so every place names the same part. The document write refuses a pattern that cannot be read or that matches no file directly in its folder. A plain path that names nothing is not refused by the write: the header check run by `make test` (`yoyo artifact check`) refuses it.

Rejected: moving the merge queue's code out of `internal/orchestrator` into a folder of its own, which would change about a hundred files to satisfy a check about documents. Rejected: listing each file by path, because a covers list takes at most 50 paths and the merge queue alone has more files than that. Rejected: letting a folder be covered twice, because then a change there would be checked against two descriptions that need not agree, which is what the rule exists to stop.

This is build piece 18, about 200 lines with tests, in `internal/doccoverage` and the document write's covers check in `internal/artifact`. Needs piece 5.

**Which part covers the code shared today.** The tree check found four overlaps on main at ba79c42f. Each is settled by an ordinary revision of the part descriptions concerned, written by the architect before the last placement:

- `internal/developerslot` is covered by the backlog order and scheduler part, which says how slots are chosen; the developer runs part drops it and links sideways.
- `internal/maystart` is covered by the epic mode part, because most of its rules are the check of what lies inside an open epic; the backlog order and scheduler part drops it and links sideways.
- `internal/orchestrator` stays with the developer runs part. The merge queue part replaces its folder entry with `internal/orchestrator/mergequeue*.go` and the few queue files not so named, which it names one by one. This waits for piece 18.
- `internal/runstate/stopclass.go` stays with the stopped runs part, and the merge queue part keeps `internal/runstate`; under piece 18 the file entry is the more specific and covers it. Until piece 18 lands this stays reported.

**The documents over their limit.** Six were over 60 KB on main at ba79c42f. Four are designs that decision 5 merges: epic-mode-second-part, integration-through-a-merge-queue, observability-and-dashboard and stopped-run-recovery, each placed only as part of its merged design. The configuration guide on agents (`docs/guides/configuration/agents.md`, about 132 KB) is split under piece 11, as decision 6 already requires of every configuration file. The v1 harness design (v1-harness-design) is split by the architect: it keeps, under 60 KB, every section that another file links to by heading, among them the design invariants, artifact ownership and what is deferred beyond v1, and a level 3 design with it as parent takes the rest. Rejected: retiring it, because the goals documents link into it and a retire is refused while any file links to the document.

**A `Part of` line that no longer matches.** This is reported, never refused, and the harness mends it: the weekly header landing rewrites the line to the current chain of parents, with no revision, as decision 4 says (build piece 16). The document is not put on the list of documents due for it, because its owner has nothing to decide: the parent is already chosen and recorded, and only the line the harness writes from it is out of date. The rule stays reported only because moving a document that has children leaves its descendants' lines wrong until the next weekly landing, and a document landing carries one file. Until piece 16 lands, the check reports the mismatch and nothing mends it, which costs a reader a wrong line under a title and nothing else.

Rejected: putting such a document on the list of documents due for it as needs update, as this decision first said, because it would spend one upkeep turn and one reviewed landing per descendant on a line no role chooses.

`yoyo document tree [id]` prints the tree from any document down, each with its level, size against its limit, built value and state.

### 15 to 17. What is shown: contradictions, held documents and the tree page

[Documents pass, what is shown](documents-pass-what-is-shown.md) holds decisions 15, 16 and 17, under the same numbers and in the same words: a contradiction between a document and its parent or children is counted and never refused (15); a document needing work that no open epic covers is labelled held until epic mode ends (16); and the Design Documents page shows the tree, whose shape and counts the read model works out (17). They moved there on December 8, 2026, so that this design stays under the 60 KB limit for its level. A citation of decision 15, 16 or 17 of the documents pass means that design.

## Size of the moving pieces

The operator's rule counts a work item's size as lines added plus lines deleted, and splits anything expected over about 1,200. The moving pieces are sized by that rule as it stands, counted as Git counts a change: a file moved whole counts only the lines changed in it, while text moved within a file or from one file to another counts once added and once deleted.

- **Configuration.** One piece per configuration file: it moves the file into `docs/guides/configuration` with its header and deletes its copy from `docs/configuration.md`. Where that deletion would bring the piece over about 1,200 changed lines, the piece is split by section. The last leaves the index.
- **operations.md.** One piece per new guide, each moving at most about 600 lines out of `operations.md`, so each counts about 1,200. This makes about 19 items.
- **The other long guides.** Each move of a whole file counts only its trims; a trim or split over about 1,200 changed lines is split by section.

Whether text that is only moved or deleted should count the same as new writing is a question for the operating rule, which is the Lead Product Manager's; this design does not decide it.

## Build pieces

Read at cdef496c on main. Every piece, 1 to 18, is on main. The numbers below stay as they were when the pieces were first named, so items and other sections that cite them still find them; pieces 15 to 17 were added for the placement pass of decision 4, and piece 18 by decision 14.

1. **Guides under the document check (about 550 lines, Go).** The `guide` kind and its home; the loader and the upkeep map reading guides; the check after each landing and the upkeep run including them; a developer's change allowed to edit a guide; the reviewer and runs handed covering guides; tests. It moves no guide. On main.
2. **Checking paths written in code formatting (about 300 lines, Go).** Decision 2 in `internal/doclink`, under `make test`, with the broken paths it finds on main mended in the same change. On main.
3. **Short headers, the built field and the parent line (about 600 lines, Go; the piece that shortens headers, yoyodyne-qrsk, reshaped).** Decisions 3 and 4, the `parent` field of the document write and the `Part of` line the harness writes under each title, in the artifact loader, the write action, the upkeep map, the page and `yoyo document`, with tests. A revision of [the artifact contract](artifact-contract.md) follows it. On main.
4. **The overview kind, the history folder and retiring (about 450 lines, Go).** The `overview` kind at `docs/overview.md`, owned by the architect with the operator's approval; the loader reading `docs/history` so retired ids resolve; the retire action of the document write with its refusal while links remain; tests. On main.
5. **The tree check and yoyo document tree (about 600 lines, Go).** Decision 14 under `make test`, reporting until every document is placed, the history rule and the chain printed by `yoyo document covers`. Needs piece 4. On main, in `internal/doctree` and `internal/cli/documenttree.go`.
6. **Moving history (about 300 lines; the docs README piece, yoyodyne-ouh4, reshaped).** Decisions 7 and 9: delete the old documents map, link the overview first from `README.md`, move the accounts of past failures under `docs/history`, repoint the Go comments that cite an account, name the overview in `internal/contextbundle/product.go`. `docs/releases`, the release scripts and the release cut are not changed. The moved files count only their changed lines. Needs piece 5. On main: every account is in `docs/history/diagnoses`, the old documents map is deleted, `README.md` links the overview first, and the list of shipped documentation in `internal/contextbundle/product.go` names `docs/overview.md`.
7. **Size told up front (about 300 lines, Go).** Decision 12's line handed with every document to every editor, with a test for each kind of editor. Needs piece 3. On main: `internal/artifact/size.go` words the line, and `internal/contextbundle` hands it with each document.
8. **Contradictions counted (about 600 lines, Go).** Decision 15, in [Documents pass, what is shown](documents-pass-what-is-shown.md): the added question in the quick check, the finding on the upkeep record, and the count in every turn, developer runs, status, the dashboard summary and the page. Needs piece 5. On main.
9. **The tree page (about 550 lines, Go and the page).** Decision 17 there, with its browser tests. Needs piece 5. On main.
10. **Held until epic mode ends (about 300 lines, Go).** Decision 16 there, on the tree page, `yoyo document due`, status and the turn's count, with the page's switch and the held counts. Needs pieces 8 and 9. On main: `internal/doccoverage/held.go` holds the label and the reason, and the tree page, `yoyo document`, the read model and the count each turn starts with all say how many documents are held until epic mode ends.
11. **The configuration moves,** one item per file, split further as the section on size says. Each moved file names its parent. Needs piece 1. On main: every file has moved into `docs/guides/configuration`, `docs/configuration.md` is an index, and no guide there is over 60 KB; the artifacts configuration guide, the last one over, was split and is now about 43 KB.
12. **The operations.md split,** about 19 items as the section on size says. Each new guide names its parent. Needs piece 1. On main: every section of `docs/operations.md` is a guide of its own, among them setting up, starting and stopping, the supervisor's passes, waiting out a provider or a network, recovering interrupted runs, reading where things stand, the dashboard, and following a run, and `docs/operations.md` is a short index of those guides, like the configuration one.
13. **The other long guides,** one item per guide over 60 KB, the level 2 limit, split further where a trim passes about 1,200 changed lines. Each guide names its parent in the change that moves it. Needs piece 1. On main: the conversation, work, reporting, run-stop, developing-yoyo and Slack guides are in `docs/guides`, each under 60 KB, and the guides to artifacts, goals and invariants, to the authority inventory and to waiting out a provider or a network were each split into guides under 60 KB that name their parents, with every link to a moved heading repointed in the same change.
14. **The small things (about 200 lines),** decision 10, including moving the files in `docs/experiments` to `docs/history/experiments`, each renamed by its subject in the same move. Needs piece 5 for the move of the experiments. On main since December 14, 2026 (yoyodyne-lssw.2): the five experiments are in `docs/history/experiments`, and the team-mode coordination note is folded into [the team-mode scope guide](../guides/team-mode/team-mode-scope.md), its old file deleted.
15. **Placements recorded as saying nothing new (about 150 lines, Go).** Decision 4's placement record in `internal/artifact` and `internal/staleness`: a revision whose text below the header is unchanged apart from the `Part of` line, and whose header differs only in `parent`, `built` and its form, raises `revision` and does not replace `changed` or `amended` or count in `since`. A test shows that a placed design leaves a part description that supports it, and a work item admitted against it, not stale. On main.
16. **The weekly header landing writes built and the Part of line (about 250 to 350 lines, Go).** Decision 3's carrying of a recorded `built` value into a header that has none, the ordering that puts documents due only for a missing `built` last within needs review, and decision 4's rewriting of a `Part of` line that no longer matches the chain of parents, in `internal/orchestrator/headerlanding.go`, the check record, `internal/doccheck` and the landing's check and review instruction, which refuse any other change to the file. On main.
17. **The guides already within the limit (about 300 lines).** Moved into `docs/guides` every guide not moved by pieces 11 to 13, such as `epic-mode.md`, `mcp.md`, `multi-account-quickstart.md`, `team-mode-scope.md` and `delivery-pipeline-baseline.md`, each with its header and parent, and repointed every link to them. `docs/examples` and `docs/slack` stay where they are, as decision 10 says, and the experiments move under piece 14. `docs/terms.md` and `docs/vocabulary-inventory.md` stay where they are. On main.
18. **Covers patterns and the most specific entry (about 200 lines, Go).** Decision 14's pattern entries and the rule that the most specific entry covers a file, in `internal/doccoverage` and the document write's covers check in `internal/artifact/covers.go`. Needs piece 5. On main.

The architect's own items, not build pieces: the placement pass of decision 4, under way since piece 15 landed; placing the part descriptions under the overview, which landed on December 11, 2026; the part descriptions taking on the code no part covers, one part per write; the six merged designs of decision 5, in order (yoyodyne-lssw.3); and retiring the two ended decisions of decision 3, one per write, now that piece 4 is on main and no link to either remains. The Lead Product Manager places the product home.

## Who owns it, restarts, and what anyone can see

Each piece is a developer run or a document write through the ordinary route, so a restart leaves it where the route leaves any run or write. Since piece 5 landed, `yoyo document tree` shows what is placed and what is not. Pieces 8 and 9 show the count of contradictions to every role, status, the dashboard and the page, and piece 10 shows the count of held documents in the same places; the list of build pieces above says which of them are on main.

## What is enforced in code, and what is left to roles

Enforced in code: the guide and overview kinds and their homes; links, anchors and paths in code formatting; the short header, the parent line and the built values; the tree rules of decision 14 once every document is placed; that nothing in the history folder is edited or deleted; and the size line handed to every editor. Left to roles: whether a document is true and whether two contradict (the checks ask; the reviewer and the upkeep run judge), where in the tree a document belongs, the split by reader, the merged designs, and the plain running text of decision 8.

## What a reviewer can check

- After piece 1, `yoyo document` lists a guide moved into `docs/guides` with its covered code.
- After piece 2, a guide naming a path in code formatting that does not exist fails `make test`.
- After piece 3, a new write produces a header with `revision`, `changed`, `approved`, `built` and `parent`, no list of revisions, and a `Part of` line under the title.
- After piece 5, a document with two parents, a loop, or an edit under `docs/history` fails `make test` once every document is placed, and `yoyo document tree` prints the tree.
- After piece 6, `docs/docs-map.md` is gone, `README.md` links the overview first, no file under `docs/diagnoses` remains, and `docs/releases` and the release scripts are unchanged.
- After pieces 8 to 10, what [Documents pass, what is shown](documents-pass-what-is-shown.md#what-a-reviewer-can-check) lists for them holds.
- After pieces 11 to 13, no file in `docs/guides` is over 60 KB, no guide over 60 KB is left in `docs/`, and `docs/configuration.md` is under 8 KB and still carries every heading a source file cites.
- After piece 14, no file is left in `docs/experiments`, and `docs/team-mode-coordination.md` is gone with its text in the team-mode scope guide.