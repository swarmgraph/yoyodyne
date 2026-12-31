---
id: documents-in-epic-mode
kind: design
title: 'Documents in epic mode: every document is checked, and only documents inside the open epics are written'
supports:
    - v1-goals
covers:
    - internal/doccheck
checked_at: 0b0e602bbfd82415eab77f5156c65ff38c778e20
built: partly built
parent: design-document-upkeep
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-31T19:48:28.745099Z
    reason: 'yoyodyne-k6p43: read again at main 0b0e602bb. The section did not name the daily pass''s reading of how much of a document is built, which starts as a check does for every document, inside the open epics or outside. It now does, and says that a document naming no code can be due for that reading, that the weekly header landing also writes how much is built, and that the operator''s pause stops these checks whatever epic mode says. No decision changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-31T19:48:28.745099Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 447, for document-447.1 under the automatic approval policy
---
# Documents in epic mode

Part of: overview > documents > design-document-upkeep

This design holds what used to be section 7 of [the document upkeep design](design-document-upkeep.md), together with the correction the operator ruled on December 25, 2026. Section 7 is moved here because the corrected section made the upkeep design larger than its level allows. Where the upkeep design's section 7 still says anything different, this design is the one that holds. Section numbers below, such as section 4, are sections of the upkeep design.

It serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification: a document nobody checks while epic mode is on drifts away from the code without anyone being told. It is held to the goal that spend is visible and to the standing goals of plain language and near autonomy.

## What is built and what is not

Read against main at 767137f0 on December 28, 2026.

Built: checking every document, inside the open epics or outside them; the separate entries for a check and for a writing turn in the decision on what may start; refusing a write outside the epics; letting through a revision that only adds links to a document's children; showing a document kept waiting, waking its writer and asking the operator; `tie`; and carrying out the operator's answer.

Not built, each with an open work item:

- Asking once which code a document describes, where its header names none (yoyodyne-wk3ma.4). The section Documents that name no code describes it.
- `yoyo epic allow`, and the line in the refusal that names it (yoyodyne-qt3ml). The section Letting in a document the operator asked for describes it.
- The last sentence of the entry in the two architect persona files (yoyodyne-atol4). The section What the architect's instructions say gives it.

## The operator's ruling of December 25

In their words: "Docs should be checked both in and out of epic mode." Until then, while epic mode was on, the quick check after a landing, the questions about contradictions, and the daily pass's checking were made only for documents inside the open epics, and the daily pass's clock did not start at all. A document outside fell further behind the code at every landing, and nobody was asked about it. On December 25, about 835 of roughly 1,015 owed checks had never been asked. The ruling covers checking only. Writing a document outside the open epics stays refused, as below.

The same day, the Lead Product Manager added a finding from the operator's assistant: a document whose header names no covered code is never checked after a landing in either mode. That is settled below too, under Documents that name no code.

## Inside and outside

While epic mode is on, one test decides who may write a document: whether it is inside an open epic. A document is inside when it answers an open epic or a member of one, or when it covers code a member of an open epic touches. The code a member touches is found as in section 3: from its description, notes and answering documents before it has a run, and from the paths its runs changed after that. A document answers an item through the `answers` field of the document write action, or through the first word of its latest revision's reason, as before. Both still count, and the instructions name only the field. A document kept waiting that the operator has let land (below) counts as inside for this test alone.

Checking is not decided by this test. Every document is checked, inside or outside.

## Checking every document

- **What is checked.** Every document is checked, inside or outside the open epics. That covers the quick check after a landing (section 4), the questions about contradictions a landing asks, a person's `yoyo document check` (section 8), and the daily pass's checking (section 5). They run under the same order, limits and weekly budget as when epic mode is off. [Document checks that keep up](document-checks-that-keep-up.md) sets that order and those limits, and they are the same in and out of epic mode.
- **Reading how much is built is a check too.** Where it is in question how much of a document is built, the daily pass reads the code and records the answer, by rulings 4 to 7 of [what is built and what is only wanted](what-is-built-and-what-is-wanted.md). The reading changes nothing in the document, so it starts as a check does, for every document, inside or outside. It has a limit of its own, 20 in one pass, and spends from the same weekly budget. A document that names no code can be due for this reading as well, and stays so after it has been asked which code it describes and answered that it describes none: that answer settles which code to check it against, not how much of it is built.
- **The daily pass runs in epic mode.** Its clock starts whether or not epic mode is on. While epic mode is on, it checks every document due and starts writing turns only for documents inside, as below.
- **What is recorded.** Each answer is recorded against its commit, as section 4 says. A document outside found still true is current. One found untrue is needs update, with the check's reason. One whose check cannot tell is needs review. While epic mode is on, neither of the last two is rewritten when it is outside, and status counts each among the documents due like any other.
- **The weekly header landing** moves the checked commit in the header of every document checked, inside or outside, and writes how much of a document is built where a recorded answer differs from its header. It carries answers already recorded and changes nothing else a document says. It is a document landing, as section 5 says, and takes no code's turn.
- **When a document outside is written.** A document outside that a check finds untrue waits at needs update until one of three things happens: epic mode ends, an epic covering its code is named or extended, or a person runs `yoyo document update` for it. It is then rewritten from the check already recorded. Section 5 takes such a document to a writing turn without a second check when its covered code has not changed since. Where that finding put in question how much of it is built, the reading above is made first, without waiting for any of the three, and its answer is handed to the writing turn.
- **When epic mode ends,** nothing is made up all at once, because epic mode held back no check.
- **Asked like any other start.** The harness asks its one decision on what may start for each kind of upkeep work, as it does for everything else it starts, so the tests that hold every way of starting work to that decision hold here too. The list of things that may start (`internal/maystart/paths.go`) has one entry for a document check and another for the daily pass's writing turn. With epic mode on, a document check may start for every document. That decision refuses it only where the record of named epics cannot be read, and then nothing is checked and every document due stays listed. A writing turn may start only for a document inside, which `insideOf` in `internal/doccheck/doccheck.go` asks of each document before any turn starts. A person's own command (section 8) is not something the harness starts, and epic mode never refuses it.
- **The operator's pause is separate from epic mode.** While `yoyo pause` stands, no paid check, question, reading or writing turn starts, for a document inside or outside, and a person's own check or update is refused too. What the pause stopped is recorded as neither an answer nor a failure, and is made once the pause lifts.

## Documents that name no code

Not built (yoyodyne-wk3ma.4).

Section 1 says a document that describes code names it in `covers`, and that a document describing no code, such as a decision about process, leaves the field out and is never listed as behind. Nothing catches a document that describes code but names none, so a landing can never make it untrue on the record, in either mode.

Ruling: not every document is made to name code. A decision about process, a guide to a person's command, and the product intent documents describe no code a landing changes, and inventing covers for them would send them checks that can only cost money. Instead, each document that could cover code but names none is asked once which code it describes.

- **Which documents.** A design, specification, decision, part description or guide (the kinds that may carry `covers`) whose header names no `covers`, and whose record of checks holds no answer to the question below since its latest revision. The brief, the goals and the overview are left out, because they describe intent and the parts, not code.
- **The question.** On the daily pass, in the same order and under the same limits and weekly budget as any check, the lightest configured model is handed the document whole and the listing of the repository's folders. It is asked one thing: does the document describe code in this repository, and if so, which folders or files? It answers that the document describes none, or it names at most ten paths that exist at that commit, with at most three sentences saying why. A path that does not exist is dropped from the answer. A document over 64 KiB is asked section by section, as section 4 cuts it.
- **Describes none.** Recorded as current with that answer. It is not asked again until it is revised.
- **Names code.** Recorded as needs update, with the paths and the reason. Its writing turn, inside the open epics or with epic mode off, writes `covers` into the header through the ordinary route, and from then on landings check it like any other. Outside the open epics it waits as above.
- **Cannot tell.** Recorded as needs review. It is asked again only after it is revised, so an unclear document costs one call.

Rejected: requiring every document to name covered code, because many describe none, and a covers entry chosen only to satisfy a rule would send checks with nothing to find. Also rejected: checking a document with no covers against every landing, because nearly every landing would cost a call with nothing to compare.

## Writing a document while epic mode is on

- **Refused when written, not kept waiting.** A document write from any role, of any kind, that is not inside is refused when the harness receives the block. That happens before anything is recorded or confirmed and before any check runs. The refusal comes back in the same message, as a word check refusal does, so the text is still in the writer's reply and can be written again there with a member named. Nothing is kept for a refused write. Where the open epics cannot be read at that moment, the write is not refused and the role is told so; the decision on what may start still judges the document before its publishing run.
- **What the refusal lists.** The open epics, each by title and identifier, and up to 20 of their open members, each by title and identifier. The members waiting on the writer's role come first: for the architect, items carrying the needs-design label, and for any role, items whose executor is that role's conversation. The rest follow in backlog order. The refusal says how many members were left out, and that `answers` may name an epic itself. Where the document is owed links to its children, it also says why this revision was not let through as one that only adds them. Once `yoyo epic allow` is built, it ends with one line saying that where the operator asked for this document themselves, they can let it in with that command, naming the document and the role (below), and the role then writes it again.
- **`answers` is not made a required field.** A write whose `covers` reaches code a member touches is inside without it. The write's result names the member the covered code matched, so the link from the document to the member is still recorded.
- **Which covers are tested.** A revision that gives `covers` is tested against what it gives. A revision that leaves `covers` out is tested against the covers the document's header already names, because section 1 keeps those, and they are what the document will cover once it lands. A model never has to type a document's covers again for its revision to pass.
- **Told before drafting.** While epic mode is on, every turn of a role that writes documents opens with one line naming the open epics and how many open members each has, so the role does not spend drafting on a document it cannot land. The line also names the revision that only adds links to children, below.
- **Never refused.** A person's own command (section 8) or edit by hand. A write that `yoyo document update` makes for a person is that person's command. A write the operator let in with `yoyo epic allow` (below) is to be treated the same way. So is a revision that only adds links from a document down to its children, each asked for by an open follow-up the writing role owns; decision 4 of [the design on missing child links](missing-child-links-reach-their-owner.md) says exactly what such a revision may hold, and one that changes anything else is judged as any write is.
- **The scheduled run** checks every document due, as above. Before it starts any writing turn, it decides which of those documents are inside, by the same test the refusal uses. It starts no writing turn for a document outside, so nothing is spent drafting one; that document stays on the list with what its check found. Each writing turn it starts is handed the member that made its document inside. Its write names that member in `answers`, unless the document's covers already reach that member's code. If such a write is still refused, the document stays due with the refusal recorded as what was found and gets no second turn that day. The refusal is reported to the architect as a fault in this choosing, not left to wait until the code changes. The scheduled run never reads what the operator let in with `yoyo epic allow`: its choosing and its refusals are exactly as above.

### Letting in a document the operator asked for

Not built (yoyodyne-qt3ml). Ruled on December 24, 2026. On December 21 the operator asked the Lead Product Manager to draft the goals document for the director goal. That write was refused because it served none of the open epics, and the operator had no way to let it in. `yoyo epic land` takes only a confirmed write already kept waiting, and a refused write is never kept, so there was nothing for it to name. The only exception, a person's own `yoyo document update`, runs through the architect's document upkeep conversation and cannot carry a new document from another role.

- **The act.** `yoyo epic allow <document-id> --role <role> --words "why"`. It is a person's act. It is refused to every process the harness launched for a role or started itself, by the same check `yoyo epic add` and `yoyo epic land` use. The operator may run it themselves or have their own assistant run it for them, as for the other epic commands. It is refused while epic mode is off, for a role that owns no kind of document, and with `--words` empty. The document identifier may name a document that does not exist yet, because the refusal names the write by the identifier the role gave it, which is how a new document is let in.
- **What it lets in.** Every write of that one document by that one role, in any conversation of that role except the scheduled document run, is not refused for being outside the open epics. Its waiting record is marked as a person's write, using the mark `yoyo document update` already sets (`runstate.DocumentPublication.ForPerson`), so the decision on what may start does not hold its publishing run for the epics either. Nothing else about the write changes. It is still checked for who owns the kind, where it is filed, its shape, its words and its links. It is still confirmed under its kind's approval setting, so a goals document that adds a goal still waits for the operator's approval, and it lands through its own reviewed run. It lets in no other document, no other role's write of the same document, and no work item.
- **How long it stands.** Until a publishing run of a write it let in lands on the target branch, or until epic mode ends, whichever comes first. A revision written after a run was handed back is still let in, because the document has not landed. A second `yoyo epic allow` for the same document and role while one stands is refused, naming the first. After it has ended, the next write is judged as any role's is.
- **Where it is kept.** In a record of its own in the harness's state folder, `epic-scope-document-allowances.jsonl`, beside the record of named epics and the record of the operator's answers about kept documents. It holds one line per act, naming the document, the role, who gave it, from where, when, and their words. Lines are only ever added, by the same code that writes the record of answers, and each write publishes a new file holding the old bytes and one more line. It is not added to the record of answers or to the record of named epics, because older builds read both strictly and would refuse a line they do not know, which would stop every start while epic mode is on. An older build never reads this new record, so at worst it refuses a write the operator let in. That is the safe direction, and it lasts only until every part moves to the new build together. Its reader ignores a field it does not know and refuses only a schema version above its own, so a later field does not repeat that failure. Whether the allowance has ended is worked out from the run records' publications of that document, never written back onto the record.
- **What anyone can see.** `yoyo epic list` names each allowance that stands, with the document, the role, when it was given and the operator's words. The write's result in the role's conversation says it was let in by the operator's `yoyo epic allow`, and the operator is told afterwards, as for any write.
- **Restarts.** The record is read fresh on every write, so a restart changes nothing. A write the role sent before the act and that was refused is not recovered; the role writes it again, as the refusal line says.
- **Rejected.** Letting `yoyo epic land` take a refused write, because nothing is kept for a refused write, and keeping one would bring back the silent waiting this design ended. Letting in any write made in a turn the operator typed, because a role writes in those turns too and could write anything there. Letting a role record that the operator asked, because then a role's own words would open the way, which is what this design refuses. Putting the allowance on the record of answers, because older builds read that record strictly.

### What the architect's instructions say

The shipped architect persona, in its How to work list, carries this entry, exactly:

> While epic mode is on, every document you write names what it serves: put the open epic, or the member of one that it serves, in "answers", or list in "covers" code such a member changes. A document that does neither is refused when you write it, with the members you can name, so write it again in the same reply naming one of them. A document written before epic mode began and kept waiting since is tied to the member it serves with "tie", and then lands as written. One revision needs neither: one that only adds links from the document to its children, each asked for by an open follow-up you own, is let through, and is refused if it changes anything else.

The harness's own instructions for writing a document carry the same rule and the `tie` action in the same words. This repository's own architect persona, the persona file its configuration names for the architect, carries the same entry in the same place. That file is not one of the role definitions no run may write: a work item may grant it, and the item that added the entry (yoyodyne-vlzr) carried a grant for that one file.

The last sentence of the entry, beginning "One revision needs neither", is newer than the rest. The harness's instructions for writing a document carry it, and the two persona files do not yet; one work item adds it to both files, with a grant for this repository's own (yoyodyne-atol4).

## A document already confirmed and kept waiting

A document that is confirmed, is not inside, and is not one of those never refused is kept waiting until epic mode ends. Because a write outside the epics is refused when it is made, few documents come here. There are three ways one does:

- It was confirmed before epic mode began, or before refusal at writing was built.
- The open epics could not be read when it was written, so it was not refused then.
- It was inside when it was written, and the epic it served ended, or the member it served was taken out, before its publishing run started.

A revision that only adds links to a document's children is let through and is never kept here. The list empties as its documents land or are withdrawn.

Each one is:

- **Shown.** Status carries a line, Documents kept waiting for the epics, listing up to ten, each with its title, the role that wrote it, the day it was confirmed, and who has to act next; past ten it gives the count. Who has to act next is the role that wrote it, such as the architect, until that role's first pass after the wake below ends, and after that it reads waiting on you. Once the operator has answered keep it, the line reads kept until epic mode ends, by your answer, and names nobody to act. The Design Documents page shows the same list as its own group above needs update, every state a word. To do so the page reads the harness's record of waiting documents and its record of the operator's answers (below) beside the headers and main's history; it still changes nothing and spends nothing.
- **Its writer woken once.** The first time the harness finds a document kept waiting, it wakes the role that wrote it, naming the document by identifier and title and listing the members as the refusal does. The wake is recorded on the document's waiting record, so a restart never repeats it. The role then ties it, withdraws it, or leaves it.
- **Put to the operator once.** If the writer's first pass after the wake ends with the document still waiting, the operator is asked one question, put the way the epic mode design puts its question about an item that did not join: the title, who wrote it and when, that it serves none of the open epics, and whether to let it land now or keep it until epic mode ends. Epic mode is a hold the operator placed, so lifting it for one document is theirs; nothing else about the document is put to them.
- **Where the question appears.** The question waits on the operator and holds a document back, so it is never left in the durable record alone. In Slack it is posted to the channel as a message of its own, in a thread of its own for that document, because it names no work item, and it is sent to the operators directly once, as the other questions epic mode puts to them are. The same holds for every report the harness marks to be sent to the operators directly: being so marked means it is posted in the channel whether or not it names a work item, and the direct message goes with that post. A report that names no work item is never kept to the record for that reason alone. When the operator answers, the answer is said in the same thread. Rejected: leaving the question to status alone, which the operator reads only when they choose to look; and putting it in the Lead Product Manager's thread, which would have that role pass on a decision that is the operator's.

### Carrying out the operator's answer

The operator answers the way they answer the epic mode design's question about an item that did not join, through the same command and the same dashboard decision, with no second way to answer.

- **Recorded once, in a record of its own.** Each answer is kept in a record of the operator's answers about kept documents, in the harness's state folder beside its other records. That record is only ever added to, one line per answer, naming the document's write identifier, the answer, who gave it and when; for let it land, a later line says when its publishing run was started. It is never kept on the document's waiting record, which drops the document as soon as it may start, and never in the record of named epics, which parts of the product still on an older build read strictly and would refuse whole. Neither of those records changes when an answer is given. A restart reads this record, so it neither asks again nor acts twice, and a second answer to the same question is refused, naming the first.
- **Let it land.** The document counts as inside for the test above, for this document alone, because that test reads the record of answers; epic mode stays on for everything else. Its publishing run starts as after `tie`: the confirmed text exactly as written, no new revision, no new confirmation, no second word check, and nothing counted against the three returned runs. The start is recorded in the record of answers before the run is handed the document, so a restart between the two finds it already started. The writer's conversation is told, and the document leaves the list when its run starts.
- **Keep it.** Recorded, and the operator is asked no more about it. The document stays listed as above until epic mode ends, when it is sent as every waiting document then is. Its writer may still tie it or withdraw it.
- **No answer.** The document keeps waiting, and the operator is asked no more about it.

### Tying a waiting document to what it serves

The document block has a `tie` entry beside `list` and `withdraw`, for example `{"tie":[{"write":"document-12.1","answers":["item-id"],"reason":"why"}]}`.

- It takes only the writer's own documents that are confirmed and kept waiting because they are not inside.
- Each item it names must be an open epic or an open member of one; any other is refused by name, and nothing in that entry is carried out.
- It adds the items to the document's `answers`, at most 10 together, writes the document into each item's notes as `answers` does, and tests the document again. Once inside, its publishing run starts with the confirmed text exactly as written: no new revision, no new confirmation, no second word check, and nothing counted against the three returned runs.
- It is recorded on the waiting record and in the conversation, and the operator is told afterwards as for any write.

## Build pieces

Pieces 1 to 5 were named in the upkeep design's section 7 and are carried here unchanged. Four are built: refusing a write outside the epics and tying a waiting document (yoyodyne-72un); showing a waiting document, one wake and one question (yoyodyne-xi5w); the entry in both architect personas, without its last sentence (yoyodyne-vlzr); and carrying out the operator's answer (yoyodyne-p2cp). The fifth, `yoyo epic allow` (yoyodyne-qt3ml), is not. The operator's ruling of December 25 added two, under the epic for checked and current document trees (yoyodyne-wk3ma).

6. **Every document is checked in epic mode.** Built (yoyodyne-wk3ma.2): the separate entry for the writing turn, checks after a landing and questions about contradictions for every document, and the daily pass starting on its clock in epic mode and choosing writing turns only for documents inside.
7. **Documents that name no code are asked once.** Not built (yoyodyne-wk3ma.4). Choosing the documents, the question to the lightest configured model with its answer checked against paths that exist, recording each of the three answers, asking again only after a revision, and spending under the weekly budget. The code it changes is in `internal/doccheck` and in the upkeep's writing turn, which writes `covers` from a recorded answer. About 300 changed lines with tests. Piece 6, which it needed first, is on main.

## What a reviewer can check

- With epic mode on, a landing that changes code covered by a document outside the open epics starts a quick check of that document, recorded against its commit, and a document found untrue gets no writing turn.
- With epic mode on, the daily pass starts on its clock, checks documents inside and outside, and starts writing turns only for documents inside.
- The decision on what may start has separate entries for a document check and a writing turn, and a test shows one allowed and the other refused for the same document outside.
- Once piece 7 is built, a design with no `covers` is asked once; an answer naming code records needs update with only paths that exist, an answer of none records current, and neither is asked again until the document is revised.
- With epic mode on, a write answering no epic or member and covering no member's code is refused in the same message, nothing is recorded, and the refusal lists epics and at most 20 members, the writer's own first. A person's write and a revision that only adds links to the document's children are the exceptions, as the next lines say.
- With epic mode on, a revision that answers no epic and only adds lines linking to children, each named by an open follow-up the writing role owns, is recorded and its publishing run starts. The same revision with any other line changed, or with a header field changed, is refused, and the refusal says what else it did.
- A write naming a member in `answers`, or naming an epic, is accepted; so is one whose `covers` reaches a member's code, and its result names that member.
- A person's command is never refused.
- A document kept waiting appears on status and on the Design Documents page with who has to act next, its writer is woken exactly once across a restart, and the operator is asked once only after that role's next pass leaves it waiting.
- An answer to let a kept document land starts its publishing run exactly once, across a restart, with no new revision and no new confirmation, and leaves epic mode on for everything else; an answer to keep it is recorded and asks nothing more; a second answer is refused.
- `tie` on a kept document naming a member starts its publishing run with no new revision and no new confirmation; naming an item outside the epics is refused.

## Rejected

- **Checking only documents inside the open epics,** which is what the operator's ruling of December 25 ended: documents outside fell behind with nobody told.
- **Letting a document outside be rewritten once a check finds it untrue,** because the ruling covers checking only, and epic mode is a hold on new work the operator placed.
- **Keeping checks and writing turns under one entry of the decision on what may start,** because then they can only be allowed or refused together.
- **Treating a check as something other than a start,** because the epic mode design has one meaning of what may start and this would add a second.
- **Keeping documents outside the epics waiting silently,** which is the failure the operator's additions of December 2 fixed.
- **Making `answers` required,** because a correction found through covered code would have to name an item that does not describe it.
- **Applying the refusal only to the architect's kinds,** because any role's document can wait unseen the same way.
- **Letting the harness guess the member from the text,** because a wrong guess would publish a document silently.
- **Keeping the operator's answer on the document's waiting record or in the record of named epics,** because the first drops the document as soon as it may start, and older builds read the second strictly and would refuse it whole.