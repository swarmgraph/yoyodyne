---
id: architect-loop
kind: design
title: 'The architect loop: a windowed pass over what landed, reconciling decisions against documents first'
supports:
    - v1-goals
covers:
    - internal/orchestrator/conversationlanding.go
    - internal/orchestrator/standingrulings.go
checked_at: 5d6a5397936996b589c0b497f09f2d346fd005f5
status: active
revisions:
    - action: created
      by: architect
      at: 2026-09-25T10:00:00Z
      reason: yoyodyne-ifd.339 - the architect's recurring pass designed on the operator's four shaping constraints; decided-versus-landed reconciliation as the first shipment, the pass windowed to landings since the last, findings naming instances, proposals through existing gates, and the one derivation the harness supplies so the pass reads rather than reconstructs
    - action: amended
      by: architect
      at: 2026-10-14T10:23:39.213147Z
      reason: 'Part of renaming the product manager role to Lead Product Manager where a person reads it (yoyodyne-ifd.437.10): two places in ''What a pass is'' and the third binding constraint. Nothing else changes; the stale ''daily'' cadence is left to its own item, yoyodyne-ifd.434.18.'
    - action: amended
      by: architect
      at: 2026-10-19T03:54:46.918009Z
      reason: 'Approved amendments 72766a9d and 2f99afd2: a pass runs in its own conversation beside the scheduler''s pull, one at a time in a conversation and several conversations at once up to a bound, replacing ''at most one firing per scheduler pull''. The schedule is the project''s, no longer ''daily''. Revisions and decisions on proposed changes are the architect''s own, confirmed under the kind''s approval policy, never recorded by the operator, which the autonomy goal requires. Invariant changes are held in the pass record until the architect can submit them. Adds what a pass starts from, as ruled on October 5 for bounded pass context (yoyodyne-ifd.430.47).'
    - action: amended
      by: architect
      at: 2026-11-19T10:05:19.554207Z
      reason: 'Carries approved amendment-0d2fe158: an architect item counts as landed only when each document it names by path or identifier has a revision opening with its identifier, now that the closing fix (yoyodyne-ifd.437.47) has landed; records that an invariant revision closes no item. Answers reviewer report-e7be3aa6: invariant changes are now sent as typed writes (yoyodyne-0bj landed Nov 5), so the pass no longer holds them. amendment-34e202fb was already carried.'
    - action: amended
      by: architect
      at: 2026-11-19T16:34:42.199687Z
      reason: 'Replaces the retired word for a required check in four places with ordinary words, under the operator''s November 8 rule, as part of replacing retired words in the architect''s documents (yoyodyne-ifd.437.21): the spending pause holding a pass back, the third constraint now ''Through the usual routes'', a finding going through the route for its kind, and ''a check a change must pass''. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-11-22T21:24:30.446026Z
      reason: 'Design review against the code at main 7120a8560: the list of approved changes not yet written into their documents, and the unlanded field, are not built, so the section now says so and says how the architect covers the gap until they are; the closing of ruled items is built and is described as built. Build work reported to the Lead Product Manager.'
    - action: amended
      by: architect
      at: 2026-11-22T22:45:44.570844Z
      reason: 'Part of checking every design against the code at main 7120a8560: the window over what landed is not built as this section said. What is built is the check that skips a scheduled pass when nothing it would be handed has moved, plus the bounded start with reads on demand. The section now says which parts are built, keeps the marker as the decided design, and says how a pass takes its window until the marker exists.'
    - action: amended
      by: architect
      at: 2026-12-03T17:32:23.673311Z
      reason: 'Coverage header and check against the code at main 5d6a53979369, for the coverage headers work (yoyodyne-ihd7.8). The closing of ruled items is built as described; the section now adds what the code also does: a parked item is never closed, an item waiting on unfinished work closes after it, a reopened item stays open, and only the item''s own text is read for document names. It adds that a pass is no longer handed an item whose ruling stands, replacing the sentence saying every open item is handed. The opening''s first sentence is reworded in plain words.'
approvals:
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-10-14T10:23:39.213147Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 924, for document-924.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-10-19T03:54:46.918009Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1250, for document-1250.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-11-19T10:05:19.554207Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3066, for document-3066.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-11-19T16:34:42.199687Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3100, for document-3100.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-11-22T21:24:30.446026Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3575, for document-3575.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-11-22T22:45:44.570844Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3577, for document-3577.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-12-03T17:32:23.673311Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4690, for document-4690.1 under the automatic approval policy
---
# The architect loop: a windowed pass over what landed, reconciling decisions against documents first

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

Before any drift review, a pass reconciles the architect's own decisions against the governed documents, because that gap is cheap to check and has already cost the most. Three derivations are meant to be supplied by the harness rather than reconstructed by the role. The first two were checked against the code at main 5d6a53979369 and are built; the third was checked at main 7120a8560 and is not.

- **Ruled, not landed: built.** At every pull the harness reads each open item carried by a role's conversation, where that role owns some kind of document; an item the development manager's conversation carries is never read for one. It closes the item once each document the item's own text names, by path or by identifier as a whole word, and that the role owns, carries a revision by that role whose reason opens with the item's identifier as a whole word. Only the item's title, description, design and acceptance criteria are read for those names, never its notes. A revision opening with the identifier in a document the item does not name is written onto the item's notes as related, once, and leaves it open. An item that names no document the role owns closes on its first such revision, and the close says no named document was checked. The close reason names every revision it rests on. Three things keep an item open whatever has landed: a parked item is never closed, and the harness names it so the Lead Product Manager closes, retires or releases it, after which the next pull closes it on that revision; an item waiting on unfinished work closes at the first pull after that work closes; and a close the tracker refuses is reported and leaves the item in the queue. The revision an item is closed on is recorded on the item before the close, so an item somebody reopens stays open until a later revision opening with its identifier lands. An invariant revision closes no item, because the closing reads the role's governed documents and not the invariants directory: the pass names such an item to the Lead Product Manager to close once the invariant lands.
- **Rulings that stand are left out: built.** A pass is not handed an item whose newest note is the architect's ruling on it, leaving out only the harness's notes about her passes and her recorded agreements, where the item's text, notes, status, priority, labels, the documents it cites, and the reports naming it are all as they were when her last completed pass dealt with it. Anything that cannot be read counts as a change, and the item is handed to her. The pass's message names the items left out and what puts one back, and the pass record names them too. Every other open item the conversation carries is handed to the pass; for each it writes the revision or says what still blocks it.
- **Decided, not landed: not yet built.** Every amendment against an architect document decided as approved whose identifier appears in no later reason in that document's revision log. The pass writes the revision that carries it, or names the revision that already carries it under another wording. At main 7120a8560 the amendment log is read only for undecided proposals and the owner's recommendations on them, `yoyo amendment list --json` carries proposals and their decisions and no `unlanded` field, and no pass is handed this list. Until it is built, the architect keeps each approved change it still owes in its own memory, by the amendment's full identifier, and writes it when the document it names can carry it. That memory is the gap this derivation exists to close, and building it is work put to the Lead Product Manager.

Once built, the third is derived by the harness from the amendment log, the revision logs, and the tracker, delivered into the pass as a list, and carried in `yoyo amendment list --json` under `unlanded` so an operator can read the same answer without a turn. The pass never computes it from prose, per `surfaces-project-one-read-model`.

## The drift review, after that

Over the window and only the window: each landed run's item and the design it built against, read for an implementation decision the design does not carry; each reviewer finding that named a delivered invariant, read for a pattern across runs; each new package or file whose name repeats one that exists, read as a candidate for the entanglement question asked continuously. A finding names its instances and goes through the route for its kind. The loop reaches the code only through the repository read at a recorded commit, bounded as every such read is.

## What this deliberately is not

A refactoring engine, a second reviewer, or a check a change must pass. Nothing a pass says stops a run, holds a merge, or reorders the backlog, and a pass is never a reason to skip the ruling a design question deserves in the conversation it was asked in.
