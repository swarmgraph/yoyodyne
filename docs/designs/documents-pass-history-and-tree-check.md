---
id: documents-pass-history-and-tree-check
kind: design
title: 'Documents pass, the history folder and the tree check: what is never edited, where a landing ends, and what the tree check holds'
supports:
    - v1-goals
covers:
    - internal/doctree
checked_at: c1f2f3331011bb54f7e51e09438b20a4cb3939af
built: built
parent: documents-pass
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-28T22:53:13.875123Z
    reason: 'The reviewer reported (report-2a75e7baab8db575732dc69d291bbe12) that this section says a run is handed only the closest part description, which stops being true when yoyodyne-p0bo6 lands. Corrected from that change''s ForPaths in internal/doccoverage/doccoverage.go, read at 9d046cc5. Three more sentences are corrected from internal/doctree/doctree.go on main at 8d2ddd7c: a parent missing a child link is reported only, yoyo artifact check does not fail on a file covered twice, and three kinds of child are not held to their parent''s covers. No rule changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-28T22:53:13.875123Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7607, for document-7607.1 under the automatic approval policy
---
# Documents pass, the history folder and the tree check

Part of: overview > documents > documents-pass

This design holds decisions 13 and 14 of [the documents pass](documents-pass.md), under the same numbers. They move here on December 25, 2026, because the ruling below on where a landing ends would have brought the documents pass over the 60 KB limit for its level. A citation of decision 13 or 14 of the documents pass means this design. Every other decision number and build piece number named here is the documents pass's.

It serves the same goals as the documents pass: the plain-language goal and the traceable chain in [the v1 goals](../product/goals/v1-goals.md). A frozen record that can be quietly rewritten breaks the chain, and a check that fails on the target for good stops every change behind it, which costs the owner's attention.

## 13. History sits outside the tree and is never edited

`docs/history/` holds what was true at a time: accounts of past failures, experiments, retired decisions and replaced designs. A change may add a file there and never edit or delete one; a correction is a new file naming the one it corrects. Release notes are not kept there, for the reason in decision 9.

- **Retiring a document.** The owner retires a governed document with a retire action of the document write, which moves the file to `docs/history/` under the folder of its kind, clears its `covers` and `parent`, and records the reason in its `changed` line. Its id still resolves, so agreement notes, approvals and items that name it still find it; it is never handed to a run, checked after a landing or revised again. A retire is refused while any file outside `docs/history` links to the document, and the refusal lists those files, so the owner points them at the replacement first.
- **Links.** Links inside `docs/history` are not checked, because a frozen file cannot be mended and rightly points at what was there.
- **What enforces it.** The tree check compares every file ever added under `docs/history` with what the landing that added it put there: a file whose content differs, or that is gone, fails the check, as does an uncommitted change to one. It judges what the folder holds, not each commit, so an edit later put back exactly passes. On a shallow clone lacking an adding commit, the check says it could not tell and passes over that file; the merge queue's checks run with the whole history, so they enforce it on every landing.
- **Where a landing ends.** Where the merge queue lands a run with a merge commit, the commit on the target's first-parent line that added a history file is that merge, and the run's own commits that finished the file are behind it, so the file is judged against the finished copy. A project that lands work locally, by moving its target branch forward onto the run's own commits ([integrating to a local branch](integrating-to-a-local-branch.md)), puts each of the run's commits on the first-parent line. A file the run added in one commit and finished in the next then reads as edited after its adding commit, and the check fails on the target for every later change, which no role can mend. So a landing is read as the adding commit together with the commits straight after it on the first-parent line whose message carries the same `Run:` line, the run identifier the harness writes into the body of every commit it makes for a run, a developer's or a document's. The file is judged against what the last of those commits holds. A commit with no `Run:` line, such as one a person made, is a landing of its own, and a commit naming another run ends the landing.
- **No file is exempt, a folder's README included.** The diagnoses folder's README, `docs/history/diagnoses/README.md`, was added on December 16, 2026, with a list of the accounts then in the folder (the documents epic's last piece, yoyodyne-vkvfn). It is held to the rule like every other file: it is a record of what the folder held that day, and it is not kept up to date. An account added later, such as the one on the Slack reading server for intake (yoyodyne-ifd.435.112), is not added to it. To see every account, list the folder.

Rejected: an index file inside the folder, because adding to it is editing it; the folder listing is the index. Also rejected: failing on any commit that touched the folder, as this decision first said, because one edit put back exactly would then fail the check on main for every later change, and no role can rewrite history. Also rejected, on December 22, 2026, when the reviewer reported that the rule stops the diagnoses README's list growing: exempting that README from the check. An exempt file inside the folder is one a change may rewrite, so the folder would then promise less than "never edited", and the tree check would need a list of exemptions to keep. A list kept by hand also falls behind whenever an account's change forgets it, which is the same staleness it was meant to cure. The folder listing is never behind. Also rejected: moving the list to a guide outside the folder, because a guide's list would need a line in every account's change and would fall behind the same way. When the reviewer asked again on December 24, 2026, the answer stayed the same, for the same reasons.

Rejected, on December 24, 2026, for where a landing ends: reading the merge queue's records of each landing, because a project that lands locally without the queue keeps none, and the check runs under `make test` with no harness records to read. Also rejected: counting every following commit into the landing until one naming a different run, because a person's commit in between would then be counted as the run's and could edit a frozen file unseen. Also rejected: judging a file only against the newest copy any commit gave it, because that is no rule at all.

## 14. The tree check

A new check runs in `make test` and calls no model. It checks:

- every document in the tree but the overview names one parent that exists and is in the tree;
- no loops, and every document reachable from the overview;
- each parent links to each of its children;
- each document within its level's limit;
- each child's covers inside its parent's covers, apart from three kinds of child: a child of the overview, which covers nothing; a guide; and a document directly under a part description that is not itself one, such as a design, whose decisions may bind code in two parts;
- no file covered by two part descriptions, read by the rule on the most specific entry below;
- nothing under `docs/history` edited or deleted (decision 13);
- every link in `docs/` outside `docs/history` resolves, as the link check already does;
- each `Part of` line matches its parent chain.

**When it refuses.** While any document in the tree has no parent, the check reports what it found and fails nothing new, so placing documents can go on one landing at a time. From the landing that places the last one, every rule above fails `make test`, with three exceptions that stay reported only:

- Code no part covers stays a reported count until the parts reach it.
- A `Part of` line that no longer matches is mended by the harness, as described below.
- A parent missing its link down to a child is reported, because a new document and that link land separately ([the document tree for every project](document-tree-for-every-project.md), decision 4).

The history rule and the link rule refuse from the start, as links do today. `yoyo artifact check`, the check a document landing runs, also reports a file covered by two part descriptions without failing on it, because a code change can cause that and would then hold up an unrelated document (decision 2 of the same design).

A document over its level's limit is never placed (decision 4), so the last placement cannot come before every document is within its limit, and the strict rules cannot switch on by surprise. Everything the check reports has to be settled before that landing, in this order: the covers of the part descriptions first, then the documents over the limit, then the last placements.

**A covers entry may name files by a pattern, and the most specific entry wins.** A covers entry is a folder, a file, or a pattern: a folder followed by a file name holding `*`, matched against the names of the files directly in that folder and not in folders below it, as Go's `path.Match` matches, such as `internal/orchestrator/mergequeue*.go`. Where entries in two part descriptions both match a file, the more specific one covers it: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one. Two entries equally specific that match the same file fail the rule. The same reading decides which one part a file belongs to everywhere the harness asks: in the upkeep map, in `yoyo document covers`, and in the documents handed to a run.

**A run and a review are handed the parts above as well.** Besides the part description closest to a file, they are handed each part description above it in the tree that covers the same file, because a file is held to the rules of every part it sits under. The closest ones come first, so where there is no room for all of them a closest one is never left out for a part above. A part above that does not cover the file is not handed over. This does not change which part the file belongs to: that is the closest one alone, and it is the one `yoyo document covers` names.

The document write refuses a pattern that cannot be read or that matches no file directly in its folder. A plain path that names nothing is not refused by the write: the header check run by `make test` (`yoyo artifact check`) refuses it.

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

## Build pieces

Read at 84a8baf3 on main. Pieces 5 and 18 of the documents pass, which built decision 14 and the history rule, are on main in `internal/doctree` and `internal/doccoverage`. Piece 19 is on main too, landed at b378f0bcc by the work on finding where a landing ends when the target branch is moved forward (yoyodyne-7ia7v):

19. **Where a landing ends (built).** Decision 13's reading of a landing as the adding commit and the commits straight after it on the first-parent line that carry the same `Run:` line. `FirstParentRuns` in `internal/doccoverage/git.go` lists the first-parent line with the run each commit's `Run:` line names, and `landings.end` in `internal/doctree/history.go` ends a landing at a commit naming no run or another run. Its tests are in `internal/doctree/doctree_test.go`: a run of two commits moved straight onto the target, the second finishing a history file the first added, passes; the same with a commit carrying no `Run:` line between them fails, naming the file; a landing made by a merge commit is judged as before.

## Who owns it, restarts, and what anyone can see

Piece 19 is an ordinary developer run. The rule reads only Git, so a restart changes nothing, and `make test` and `make doccheck` show the result on every change.

## What a reviewer can check

- After piece 5, an edit or deletion under `docs/history` fails `make test` from the start, and a document with two parents or a loop fails it once every document is placed. `yoyo document tree` prints the tree.
- After piece 19, a history file added and finished by two commits of one run, moved straight onto main with no merge commit, passes the tree check; a file edited by a later commit with no `Run:` line, or with another run's, fails it, naming the file and the adding commit.
