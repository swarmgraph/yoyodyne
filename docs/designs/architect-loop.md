---
id: architect-loop
kind: design
title: 'The architect loop: a windowed pass over what landed, reconciling decisions against documents first'
supports:
    - v1-goals
covers:
    - internal/orchestrator/conversationlanding.go
    - internal/orchestrator/standingrulings.go
    - internal/amendment
checked_at: 927ec92bf1bc94df35e3bef250c3bc9ec96b79ae
built: partly built
parent: conversations
status: active
revision: 10
changed:
    action: amended
    by: architect
    at: 2026-12-22T04:05:42.26434Z
    reason: 'yoyodyne-ifd.430.102 landed in 0dab1434: the ''decided, not landed'' list is now built, but nothing writes the record that takes an approved change off it, so the entry is marked partly built, says what is and is not built at main 927ec92b, and rules how approvals carried before these records existed are mended.'
approved:
    policy: approvals.designs
    revision: 10
    by: harness
    at: 2026-12-22T04:05:42.26434Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6590, for document-6590.1 under the automatic approval policy
---
# The architect loop: a windowed pass over what landed, reconciling decisions against documents first

Part of: overview > conversations

## What this is for

The roles that work one item at a time cannot see drift that lives in the accumulation: a decision made and never landed, a pattern repeated across items that wants a shared home, a design a run quietly moved past, an invariant eroding one correct change at a time. The architect's recurring pass looks for exactly that and nothing else, and serves the chain goal directly: a decision that never reaches its document is a broken link in the chain, and nine such links cost weeks in 2026-09 before anything noticed.

## What a pass is

A recurring task on the architect's own conversation, on the schedule the project configures, under every rule the recurring-task design in [configurable-workflows](configurable-workflows.md) states: the same authority as a turn the operator opens, the spending pause holding it back like any other task, and a durable pass record. A pass runs in its own conversation beside the scheduler's pull, never inside it, so a long pass holds up no developer run and no other role's pass. One conversation runs one pass at a time; passes of different conversations run at the same time, up to a bound the harness sets on how many run at once.

What a pass may change is what any architect turn may change, and nothing in it is put to the operator for approval:

- a revision of an architect document is written whole as a typed document write, confirmed under that kind's approval policy, and landed through a reviewed run that changes only that file;
- a new invariant, or a change to one, is written the same way, as a typed document write of kind `invariant`, confirmed under the same approval setting as the architect's designs and landed through its own reviewed run; retiring one is still `yoyo invariant retire`;
- a proposed change to an architect document is decided by the architect, approved or declined with its reason, and the operator is told afterwards; an approval is followed by the revision that carries it;
- work is put to the Lead Product Manager as a report she handles;
- a change to a product document is an amendment proposal to its owner.

A pass with nothing to say files no report, per the communication rule.

## What a pass starts from

Each pass starts a fresh provider session from: the role contract, persona and remit; the architect's memory; the previous pass's account; the pass message; and the product intent whole. The architect's own documents are read when the pass needs them, at a recorded commit. What a pass starts from is bounded to a third of the provider's context, and the bound is never met by leaving out the contract, the intent, or the memory: a start that would pass it is refused before the provider is called and recorded as a missed pass naming the size. Memory holds the architect's judgment and the pass record holds the account of what the pass did. A compaction during a pass is recorded on the pass record, and a pass compacted twice is recorded as partial. Turns the operator opens are unchanged by this.

## The four constraints, binding

1. **Windowed.** A pass reads what landed since the previous pass — the runs integrated, the documents revised, the amendments decided — and never the whole body of documents. The window is decided as the pass record's own marker of where the previous pass stopped, over the run records and the artifact revision logs, the two the freshness measurement already reads. Not all of that is built yet:
   - Built: before a scheduled pass starts, the harness compares what the pass would be handed — the head of the target branch, the role's work items, its reports, proposed changes, messages, documents and follow up items — with what the last completed pass recorded, and starts no pass where nothing moved. A full pass is still taken at least once in every interval the project configures.
   - Built: a pass starts from a bounded briefing, as the section above says, and reads the architect's documents and the code on demand at a recorded commit, so it never starts from the whole body of documents.
   - Not yet built: the marker itself, handed to the pass so it reads only what landed since. Until it is, a pass takes its window from the previous pass's account and the architect's memory, and says in its account which commit it read at.
2. **Instances, not impressions.** Every finding names the concrete records it generalizes from: two files, two items, two revisions. A finding that names one instance is an observation and is left in the pass record; a finding that names none is not filed.
3. **Through the usual routes.** A design revision is a typed document write; work is a report to the Lead Product Manager naming the goal it would serve; a product-document change is an amendment proposal; an invariant change is the architect's own act, sent as a typed document write in the same pass that decides it, never held in the pass record and never sent to the operator to approve. The pass admits nothing and directs nothing.
4. **Silent when empty.** A pass that reconciled nothing and found nothing says so in its record and posts nothing.

## The first shipment: decided against landed

Before any drift review, a pass reconciles the architect's own decisions against the governed documents, because that gap is cheap to check and has already cost the most. Three derivations are supplied by the harness rather than reconstructed by the role. The first two were checked against the code at main 5d6a53979369 and are built, with the rule for how an item names a document checked against the change for yoyodyne-ifd.428.162. The third was checked at main 927ec92b, after the change that lists approved changes not yet written (yoyodyne-ifd.430.102) landed, and is partly built.

- **Ruled, not landed: built.** At every pull the harness reads each open item carried by a role's conversation, where that role owns some kind of document; an item the development manager's conversation carries is never read for one. It closes the item once each document the item's own text names, and that the role owns, carries a revision by that role whose reason opens with the item's identifier as a whole word. The item's text names a document in one of three ways: by its repository path, such as `docs/designs/artifact-contract.md`; by its file name as a whole word, such as `artifact-contract.md`; or by its identifier as a whole word, only where the identifier is three or more words joined by hyphens, or two or more such words with a digit among them, such as `v1-harness-design` or `portable-agent-configuration`. An identifier of one word, such as `brief` or `dashboard`, or of two words with no digit, such as `follow-ups` or `epic-mode`, names nothing when written alone, because it is as often the ordinary word in a sentence, and an item counted as naming it would wait on a revision nobody meant to write. Identifiers are matched as written, so `artifact-contract-notes` does not name `artifact-contract`. Only the item's title, description, design and acceptance criteria are read for those names, never its notes. A revision opening with the identifier in a document the item does not name is written onto the item's notes as related, once, and leaves it open. An item that names no document the role owns closes on its first such revision, and the close says no named document was checked. The close reason names every revision it rests on. Three things keep an item open whatever has landed: a parked item is never closed, and the harness names it so the Lead Product Manager closes, retires or releases it, after which the next pull closes it on that revision; an item waiting on unfinished work closes at the first pull after that work closes; and a close the tracker refuses is reported and leaves the item in the queue. The revision an item is closed on is recorded on the item before the close, so an item somebody reopens stays open until a later revision opening with its identifier lands. An invariant revision closes no item, because the closing reads the role's governed documents and not the invariants directory: the pass names such an item to the Lead Product Manager to close once the invariant lands.
- **Rulings that stand are left out: built.** A pass is not handed an item whose newest note is the architect's ruling on it, leaving out only the harness's notes about her passes and her recorded agreements, where the item's text, notes, status, priority, labels, the documents it cites, and the reports naming it are all as they were when her last completed pass dealt with it. Anything that cannot be read counts as a change, and the item is handed to her. The pass's message names the items left out and what puts one back, and the pass record names them too. Every other open item the conversation carries is handed to the pass; for each it writes the revision or says what still blocks it.
- **Decided, not landed: partly built.** Every change proposed to an architect document that was approved and that no landed revision is recorded as carrying. Whether a revision carries one is never worked out from the document and the time of a revision: it is the record the ownership design asks for under [what the record of a proposal keeps](ownership-and-the-operator.md#what-the-record-of-a-proposal-keeps), written when a revision whose typed write names the proposal lands. For each change listed, the pass writes the revision that carries it and names the proposal in that write, or, where an earlier revision already carries it in other words, says so in its account and names that revision.
  - Built: the harness reads the amendment log for approved proposals with no record of a landing that carries them, oldest approval first, and puts each owner's list into that role's recurring pass under "Approved changes not yet written into your documents", at most ten and 16 KiB, counting the rest. `yoyo amendment list` shows the same list after the undecided proposals, `--json` carries it under `unlanded`, and `yoyo amendment show` says whether an approved change is written and, where it is, the revision, run and commit that carry it. The record of a landing, and the check that refuses one for a proposal that is not approved, is against another document, or has already landed, are in `internal/amendment/landing.go` and the amendment store.
  - Not yet built: anything that writes that record. At main 927ec92b the typed document write has no way to name the approved proposals it carries, and no landing of a document records one, so an approved change stays on the list after the revision that carries it lands. Until this is built the list holds every approval ever made, and the architect reads it against her memory and the documents rather than taking it as what she owes.
  - Not yet built: mending the approvals already carried. Approvals made before these records existed were carried, where they were, by revisions whose reason names the proposal's full identifier. Once landings are recorded, the harness runs one repair per product: for each approved proposal whose full identifier appears in the reason of a revision of that same document recorded after the approval, as the document's Git history on the target branch holds it, it records the landing, naming that revision, the commit that brought it, and the run where that commit's message names one, and saying the run is not known where none does. The repair records that it ran and is not run again. It is the one place the words of a reason are read, because nothing else records those approvals; every later approval leaves the list only by a landing recorded when its revision lands.

Rejected: taking an approved change off the list when any later revision of its document lands, because that revision usually carries something else, which is how two approvals were once shown as written when the commit named carried neither; and reading revision reasons for proposal identifiers from now on, because a reason that discusses a proposal without carrying it would take it off, where a typed write naming it is checked against the proposal's document and its approval.

The list is derived by the harness from the amendment log and delivered into the pass; the pass never computes it from prose, per `surfaces-project-one-read-model`.

## The drift review, after that

Over the window and only the window: each landed run's item and the design it built against, read for an implementation decision the design does not carry; each reviewer finding that named a delivered invariant, read for a pattern across runs; each new package or file whose name repeats one that exists, read as a candidate for the entanglement question asked continuously. A finding names its instances and goes through the route for its kind. The loop reaches the code only through the repository read at a recorded commit, bounded as every such read is.

## What this deliberately is not

A refactoring engine, a second reviewer, or a check a change must pass. Nothing a pass says stops a run, holds a merge, or reorders the backlog, and a pass is never a reason to skip the ruling a design question deserves in the conversation it was asked in.
