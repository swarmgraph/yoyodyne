---
id: tree-and-link-checks
kind: part
title: 'The tree check and the link check: every document in its place, every link to something that is there'
supports:
    - documents-pass
    - document-tree-for-every-project
covers:
    - internal/doctree
    - internal/doclink
    - internal/cli/documenttree.go
    - internal/cli/artifact_check_tree.go
    - internal/cli/document_tree_repository_test.go
checked_at: 8cb82b73fb7ff5b239b45af9e8136e4688b8cadc
built: built
parent: overview
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-13T09:41:42.131538Z
    reason: Splitting the documents part description (yoyodyne-hqe8), step 2 of 3. Step 1 landed on main at 8cb82b73, taking the tree check out of the documents part. This new part description covers the tree check and the link check, which no part description covered after step 1, and describes both from the code at 8cb82b73. The overview's link down to it is step 3, written once this lands.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-13T09:41:42.131538Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5949, for document-5949.1 under the automatic approval policy
---
# The tree check and the link check: every document in its place, every link to something that is there

Part of: overview

## What the part does

Two checks hold the documentation together. Both work from the files, their headers and Git, and neither calls a model.

The tree check holds every governed document to one tree under the overview, as decisions 12 to 14 of [the documents pass design](../designs/documents-pass.md) set out and [a document tree for every project](../designs/document-tree-for-every-project.md) carries to other projects. It reads the set of documents the documents part loads, leaves out invariants and everything in docs/history, and holds each remaining document to nine rules:

- it names exactly one parent that exists, and the overview names none;
- parents never run in a loop;
- it can be reached from the overview;
- its parent links to it;
- the text below its header is within its level's limit;
- it covers only code inside what its parent covers, unless its parent is the overview, it is a guide, or its parent is a part description and it is not one, since those covers choose what is read again after a landing rather than which part a file belongs to;
- no code file is covered by two part descriptions, where of the entries matching a file a file beats a pattern, a pattern beats a folder and a deeper folder beats a shallower one;
- every file ever added to docs/history still holds what the landing that added it put there, read along the target branch's line of landings, and has no uncommitted change; a landing is the adding commit with the commits straight after it on that line whose message carries the same `Run:` line, judged at the last of them, so a run whose commits the target was moved straight onto may finish a file over several of them; a file the change in hand adds is not judged, and an edit later put back exactly passes;
- its `Part of:` line matches its chain of parents.

It also counts the code files no part description covers. `yoyo document tree` prints the tree from the overview, or from the document named, with each document's level, size against its limit, built value and state, then the documents not placed yet and what the check found. `yoyo artifact check`, which a document landing runs, runs the same check for any project.

The link check resolves every link the repository's Markdown makes to itself: a relative link has to name a file that is there, and a link to a heading has to name a heading that file carries. A link to this repository's own forge home is resolved against the checkout; any other address outside the repository is left alone, so the check never needs the network. Go, YAML and shell files are read for the headings they cite. In the README, the docs folder's README, the part descriptions and the guides, a repository path written in code formatting must name something Git tracks. Links inside docs/history are not checked, because those files are never edited, but their headings are still read for links into them. The same check is run on one document before it is written, so a role's document with a broken link is refused when it is written rather than when it lands.

## Rules that must hold

1. The tree check fails only on what is ready to hold. The history rule fails from the start. Every other tree rule is reported and fails nothing while the overview is missing or any document names no parent, and fails from the landing that places the last one.
2. Three findings stay reported only even then: a parent missing its link down to a child, because a new document and that link land separately; a `Part of:` line that does not match its chain, which the harness mends itself; and the count of uncovered code files. `yoyo artifact check` also only reports a code file covered by two part descriptions, because a code change can break that rule and a document landing must not fail over it; this repository's own test fails on it.
3. A level comes from the kind first, then the depth. The overview is level 0, with 12 KiB; a part description and the brief, goals, non-goals and rules are level 1, with 16 KiB, wherever they sit; any other document is its depth under the overview, at least 2, with 60 KiB.
4. Every checkout of one commit gives the same answer. Where the project's configuration cannot be read, the link check uses the default document homes rather than none, so the same broken link is never failed in one checkout and passed in another.
5. A broken link is failed where the change in hand can mend it and sent to the document's owner where it cannot: a link in a document no developer's change may edit goes to that document's owning role. The one exception is a link to a file this change moved or deleted, which fails the change wherever the link is written, because failing it is the only point at which the move can be stopped from landing with the link left behind.
6. A document the link walk cannot read fails the whole check rather than being passed as one with no links; a source file that cannot be read is skipped.

## What it connects to

- The documents part, whose loaded set of documents the tree check reads, and whose retiring refuses while any file outside docs/history links to the document, using this part's list of linking files.
- Writing a document, whose check of a body before it is written calls this part's link check (`internal/documentcheck/documentcheck.go`).
- Confirming a document, which holds the confirmed document to this part's tree check as the tree would read once it lands, and hands it back to its writer naming each rule its landing would newly break, before a run is opened for it (`CheckTree` in `internal/documentcheck/documentcheck.go`, called from `confirmDocument` in `internal/chat`).
- The dashboard's page for one document and its tree, whose problems with where a document sits (no parent, a parent the tree does not hold, a parent missing its link down) are this check's findings, run over the texts the dashboard read from Git at its reading's commit (`FromSources` in `internal/doctree/sources.go`, called from `readTree` in `internal/readmodel/documenttree.go`). A parent whose text could not be read is not said to miss a link, and a missing link names its child, so the page says it on both documents.
- The report on problems in the governed documents, in `internal/governeddoc`, which decides whether a broken link fails the change or goes to the owning role.
- Git, read through `internal/doccoverage`, for the files the tree check counts as code and for every change made under docs/history.
- The document check `make test` runs, and the release conformance check in `internal/conformance/conformance.go`, both of which run the link check.
- The follow-ups for missing child links, which read the tree as one commit holds it and the links its parents are missing there (`AtCommit` and `Tree.MissingLinks` in `internal/doctree/atcommit.go`), when a document run lands, when a watch session starts, and in the check that ends each one (`internal/orchestrator/childlinks.go`, `internal/followup/checkrun/childlinked.go`). A file there whose header this build cannot read is left out of the tree and named (`Tree.Unread`), so it stops nothing said of the other documents and is never taken for a document that is gone. Each parent missing a link is then somebody's work, as [a parent's missing child links reach its owner](../designs/missing-child-links-reach-their-owner.md) designs it; the rule itself still only reports.
- The guide for an operator: [keeping documents true of the code](../guides/documents/keeping-documents-true.md), which explains the tree check.

## Where its code is

- The tree check is in `internal/doctree`: building the tree from the set, each document's level and limit, the nine rules and which of them fail (`internal/doctree/doctree.go`, where `Failing` is this repository's test and `FailingDocuments` is `yoyo artifact check`), and what one document landing would newly break (`Tree.WithDocument`, which puts a confirmed document in place of its earlier copy, and `Introduced`, the failures one reading has that another did not), the tree built from texts a reader already holds rather than the files under a root (`internal/doctree/sources.go`), the tree read from Git at one commit, every file in the document folders read by one Git process, and the links its parents are missing (`internal/doctree/atcommit.go`), and the history rule read from Git (`internal/doctree/history.go`, with the Git readings it uses in `internal/doccoverage/git.go`).
- The commands are in `internal/cli`: `yoyo document tree` (`internal/cli/documenttree.go`), the tree findings of `yoyo artifact check`, each naming the role that fixes it (`internal/cli/artifact_check_tree.go`), and the tree check over this repository (`internal/cli/document_tree_repository_test.go`).
- The link check is in `internal/doclink`: walking the repository, resolving links and cited headings, paths in code formatting, and the links one document makes before it is written (`internal/doclink/doclink.go`); the same for a document read at a given commit (`internal/doclink/atcommit.go`); and the run over this repository, with the routing of each broken link (`internal/doclink/repository_links_test.go`). `LinkTargets` gives the tree check the documents a parent links to, reading a paragraph at a time so a link wrapped across lines is still found; `LinkingDocuments` gives retiring the files that link to a document.

## How to test it

Run the project's Go tests for `internal/doctree` and `internal/doclink`. The tree check over this repository's own documents is `internal/cli/document_tree_repository_test.go`, and the link check over them is `TestThisRepositoryOwnDocumentationLinksResolve` in `internal/doclink/repository_links_test.go`; `make test` runs both. A change that moves or deletes a file is tested by the link check failing while anything still links to the old place. A change to what a confirmed document is held to needs a test that a document breaking each failing tree rule is found and one keeping the tree whole is not (`TestIntroducedNamesWhatAConfirmedDocumentWouldBreak` in `internal/doctree`, and `TestAConfirmedDocumentThatBreaksTheDocumentTreeGoesBackToItsWriterWithNoRun` in `internal/chat`).

## Known traps

- **The history rule cannot always tell.** On a checkout made without its whole history, a file whose adding commit is the oldest the checkout holds may have been added earlier, so the check names it as one it could not tell about and passes over it; uncommitted edits are still read.
- **A landing ends where the `Run:` line changes.** A commit on the line of landings whose message has no `Run:` line, such as a person's, is a landing of its own, and a commit naming another run ends the landing; a merge landing is one commit on the line, so it is judged as before. A file a landing added and removed again is held to what its adding commit put there.
- **The change in hand is read from its merge base.** The base is the merge base of HEAD with `origin/HEAD`, `origin/main` or `main`, the first that gives one. A file added by a commit on HEAD's first-parent line after that base is the change's own and is not judged, so a run may commit a file more than once; where no base is found, every file is judged against its adding commit. The merge queue's checks run with the whole history, so they hold the rule on every landing.
- **A header naming two parents is refused by the loader**, so the document is not in the set; the tree check names that file anyway, so the reason is visible.
- **A confirmed document answers only for what it breaks.** A failure the tree already had without it is left out of what it is handed back for, so a code change that left two part descriptions covering one file does not stop an unrelated document; a document over its size limit is one finding whatever its size, so growing a document already over does not count as new.
- **The limit leaves the header out.** Size is the text below the header, trimmed, so a long revision record never pushes a document over.
- **A link inside a code block or a code span is not a link**, and a blank line ends a paragraph, so text cannot wrap a link across it.
- **A link to a file moved by an earlier change is not the next change's failure.** Only the change that moved the file is failed for it; after that, the link goes to its document's owner like any other broken link, or every later change would fail over a document none of them may edit.
- **Fixtures written to be broken are not walked**: testdata, the release output, installed packages and the databases a checkout carries beside it are skipped.