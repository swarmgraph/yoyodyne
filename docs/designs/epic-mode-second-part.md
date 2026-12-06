---
id: epic-mode-second-part
kind: design
title: 'Epic mode, second part: how an epic ends, what joins it, review comments, cost, and when each role runs'
supports:
    - v1-goals
    - operations-goals
covers:
    - internal/epicscope
    - internal/epicprogress
    - internal/epicjoin
    - internal/epiccheck
    - internal/epiccost
    - internal/epicwake
    - internal/maystart
    - internal/cli/epic.go
    - internal/cli/epicjoin.go
    - internal/cli/epiccheck.go
    - internal/cli/epicheld.go
    - internal/cli/epicmerged.go
    - internal/cli/epicwake.go
    - internal/cli/epicdocuments.go
    - internal/readmodel/epicstate.go
checked_at: 63c349084e40de40d7ecbf4eaa67a39b58b269a3
status: active
revisions:
    - action: created
      by: architect
      at: 2026-11-25T07:58:37.824799Z
      reason: 'yoyodyne-9k1y.1: sends document-3985.1 again with the reviewer''s three findings answered. Piece 8 builds yoyo epic remove, the operator''s act that takes one item out, kept in the operator''s own record; shared items are corrected to match what the commands already refuse; a critical report waiting on a program manager starts the Lead Product Manager''s pass; the list of events names the rewrite, later feedback and the judgment of a comment.'
    - action: amended
      by: architect
      at: 2026-11-25T19:16:46.277714Z
      reason: 'yoyodyne-9k1y.10: settles the three cases the developer of piece 8 reported: which state a mixed wait takes, how an item judged by its summary is recognised, and how an ended epic treats a question put to the operator whose record holds no time. It adds the reviewer''s checks for them. Read whole at main 529de40314b7.'
    - action: amended
      by: architect
      at: 2026-11-25T21:35:41.557476Z
      reason: 'yoyodyne-9k1y.12: adds the rule for a piece edited after it joined a named epic, answering report-dd30c959 and report-38f40667: it starts a developer only on text a reviewer session judged inside the epic. Piece 10 builds it. The rest of the section is copied unchanged from main 0f35eeff1e4a, read whole. An earlier send was refused for lack of room.'
    - action: amended
      by: architect
      at: 2026-11-26T11:06:05.815236Z
      reason: 'yoyodyne-9k1y.12: rules the three questions the development manager''s split of piece 10 left open (report-3245043b, report-3ad72097). The harness runs the configured checks on the commit the check reads where no result for it exists. A correcting piece joins by an owed correction in the progress record, linked by the action that creates it, never by a note''s words. The answer on scope is the Lead Product Manager''s recorded handling of a report the harness files. The rest of the section is copied unchanged from main deaa4fd73275, read whole.'
    - action: amended
      by: architect
      at: 2026-11-26T15:21:04.932043Z
      reason: 'Two reviewer notes on piece 10b (report-27a85a17a1883639a00ad95379887b60, report-ee8afe0e8d903a4dcea74ead97df0090): the first sentence of this section says status calls the check of the whole epic not built until piece 10 lands, which piece 10b makes untrue. It now says what status shows before and after that piece lands. The other two paragraphs are copied unchanged from main e8814efbc71c, read whole.'
    - action: amended
      by: architect
      at: 2026-11-26T16:09:49.149605Z
      reason: 'yoyodyne-9k1y.12.3: two developer reports (report-2db8e2cca12b151d744c55a1c21cb574, report-ef627770dde2315ea4f97f96e3124f3b) say the design never says what records the Lead Product Manager''s answer naming missing evidence. It is her recorded handling of a report the harness files, as for scope; a handling naming the operator''s reason waits on him. The rest of the section is copied unchanged from main add5a7c11521.'
    - action: amended
      by: architect
      at: 2026-11-26T17:19:49.569983Z
      reason: 'yoyodyne-9k1y.22: rules how a member counts as landed: a change recorded for it and contained in the target branch, however it was merged, and a closed parent whose children are all done, children never becoming members. Also rules a check of the whole epic that owes both an operator step and the Lead Product Manager''s question (report-168c3c902cb061995371714dbf92a03f). The rest is copied unchanged from main d9568699c97a, read whole.'
    - action: amended
      by: architect
      at: 2026-11-27T16:41:10.115665Z
      reason: 'yoyodyne-9k1y.23: rules that an open item outside the epic that holds up a member, as its child or by a dependency, is judged each scheduler pass and joins if judged inside, counting toward the twelve; otherwise one question about scope goes to the Lead Product Manager naming the member, the item and the add command, shown on status and sent once to the operator. Replaces the earlier ruling that such an item never joins. The subsection on edited pieces is copied unchanged from main e0cc684e66f9, read whole.'
    - action: amended
      by: architect
      at: 2026-11-27T17:24:27.204082Z
      reason: 'yoyodyne-9k1y.23: corrects the landed ruling to the operator''s wording of about 08:48 PST on November 27: an epic does not start, and an item is not added, while anything open outside it could block a member; a role''s link to an open outside item is refused when written; a blocker that appears anyway is one question to the Lead Product Manager and never joins on its own. Withdraws the judged join, which let work start the operator never named. The edited pieces subsection is copied unchanged from main 75cfaf65cdf9, read whole.'
    - action: amended
      by: architect
      at: 2026-11-27T20:12:53.809591Z
      reason: 'yoyodyne-9k1y.13: answers its developer''s two questions. While a naming is open the harness also reads comments made after the merge on each member''s merged pull request, until the operator ends the naming; which case applies is decided from where the epic stands when the comment is read. A change request on an open pull request of a handed over epic is judged and repaired once, and the whole epic is checked again before it is delivered again. The rest of the section is copied unchanged from main 01e13bfc2b72.'
    - action: amended
      by: architect
      at: 2026-11-27T22:32:49.138371Z
      reason: 'yoyodyne-9k1y.27: rules that a piece split from a member is judged against that member''s text, copied when the operator put it in, as well as the epic''s description, so carrying out part of a member joins and only work wider than both is a question about scope; pieces already judged outside with no answer are judged once more. The two subsections are copied unchanged from main a67892ffa5ea, read whole.'
    - action: amended
      by: architect
      at: 2026-11-28T05:13:53.334235Z
      reason: 'yoyodyne-9k1y.23: answers the reviewer''s report b5b78229. A proposal a role made to create an item under a parent or with dependencies is a write made for that role when it is carried out, whoever decided it, so the outside blocker check of point 4 applies; a refused one creates nothing and goes back to the role that made it. Point 6 names the operator''s own commands. The rest of the subsection is copied unchanged from main 13838732.'
    - action: amended
      by: architect
      at: 2026-11-28T09:01:45.370391Z
      reason: 'yoyodyne-9k1y.13.4: answers its developer''s question. Her handling decides only whether the operator is asked; the harness writes his one question from the identifiers, with her words beside it. A piece that never joined is offered the add; a joined piece whose edited text was judged outside is offered the add, which keeps it as it reads, or the remove, which delivers the epic without it. Points 1 to 4 and the first two rejections are copied unchanged from main 1e5512caec64.'
    - action: amended
      by: architect
      at: 2026-11-28T10:35:53.776742Z
      reason: 'yoyodyne-9k1y.23: answers the reviewer''s report 0f8d396e. Items the harness files for a failing target branch, which a member then waits on, start while epic mode is on, outside every epic; the harness''s link to them is not refused, they never join, do not count toward the twelve and file no question about scope. Only items the harness records as filed this way count. The rest of the section is copied unchanged from main 890a0f03cd35.'
    - action: amended
      by: architect
      at: 2026-11-28T13:49:20.603319Z
      reason: 'yoyodyne-9k1y.15: answers the reviewer''s report 9229e3c6 and the developer''s question on its run. Each of the six steps the list gave a role with no record now names the record that starts the pass and is a step status shows: a too large member is a stopped member; a due follow-up naming a member; an unknown paid call becomes a report to the development manager; an empty description; an undecided proposal against a document a member needs; a returned document that answered a member. Tests start from the record. The rest of the section is copied unchanged from main b8d9410acc65, read whole.'
    - action: amended
      by: architect
      at: 2026-11-28T15:09:44.88572Z
      reason: 'yoyodyne-9k1y.15: approves the developer''s proposal amendment-4f6a9dce6a9bab0a83769f9c3bfb1943. In step 3 a paid call made again after its unknown result is handled is made under the same reservation, renewed, keeping the earlier unknown result and its report, because callers find a result by its reservation''s identifier. Adds the rejected wording and a reviewer''s check. The rest of the subsection is copied unchanged from main da0ac3e5433f, read whole.'
    - action: amended
      by: architect
      at: 2026-11-30T02:17:56.240685Z
      reason: 'yoyodyne-q6wu: adds the fourth way a piece joins an epic, per the operator''s direction of about 17:55 PST on November 29: a finding the Lead Product Manager admits naming one open epic is judged by a reviewer that neither found nor wrote it, joins within the shared twelve, or else the operator is asked under Needs your decision with the add command. One epic per finding, no parent link. Build piece: yoyodyne-ihmf. The other three subsections are copied from main c4462354f068, read whole, with ''three acts'' read as ''the acts above''.'
    - action: amended
      by: architect
      at: 2026-12-03T13:46:55.291126Z
      reason: 'yoyodyne-ihd7.8: names the code this design describes, so it is checked against that code as it changes: the record of named epics, the progress record, joining, the check of the whole epic, epic cost, waking roles for epic events, the one decision, and the operator''s epic commands, each confirmed present on main at b9e0675fdbb8 by listing. The section is resent word for word; no wording changes. The approved pacing change (amendment-1a882a4bc85cacc96257df8e71c80220) is a separate later revision.'
    - action: amended
      by: architect
      at: 2026-12-03T14:38:57.130625Z
      reason: 'Writes the approved amendment-1a882a4bc85cacc96257df8e71c80220: a pass that ends at its turn limit having recorded a document for its events is followed in about ten minutes and does not count toward moving them up. Held until yoyodyne-c0wj closes, because main does not do this yet; answers the reviewer''s report on that item. The rest of the section is unchanged.'
    - action: amended
      by: architect
      at: 2026-12-04T03:49:32.029972Z
      reason: 'yoyodyne-ye2x, reviewer report 5735b9d5: a piece that never joined is now offered both answers, the add and the remove that keeps it out with the operator''s words; a new point 8 says what is recorded for it. Read from the change''s branch at 2bf08f0786; points 1 to 5 and 7 copied unchanged from main 18570f5b90.'
    - action: amended
      by: architect
      at: 2026-12-04T17:14:58.907013Z
      reason: 'yoyodyne-n5hn: adds a fifth way a new piece may join an open epic without the operator. The Lead Product Manager admits a build piece that a member''s landed design names, and a reviewer judges it against the member''s text and the epic''s description, never against the design alone. It also names the one build piece that builds it. Point 6 of the rule for a finding is unchanged here; its approved amendment is still owed. Read at main a567dc6983.'
    - action: amended
      by: architect
      at: 2026-12-04T19:00:22.609834Z
      reason: 'Design corrections item (yoyodyne-jaxl), point 3 (reviewer report a5321550): the piece 11 paragraph said the operator is asked only where the epic cannot be delivered without the piece or a person asked for it in review, which reads as excluding the two cases where the harness puts a question to him directly: a finding admitted while epic mode is on, and a build piece a member''s design names, each judged outside. That sentence now applies only to review comments, and the two direct cases are named with where each is ruled. The rest of the section is copied unchanged from main 7398b1fe.'
    - action: amended
      by: architect
      at: 2026-12-05T17:54:19.798557Z
      reason: 'yoyodyne-ifd.428.240: a closed ruling or design member counts as done when a document answering it has landed, under the first way to be done; the tie is the publishing run''s record of what it answers and the commit it landed as, or the conversation''s record of a document landed another way; the run index gains the items each document run answers so documents already landed are found. Also replaces the sentence saying the read model''s code was not read.'
    - action: amended
      by: architect
      at: 2026-12-05T19:59:41.858084Z
      reason: 'yoyodyne-ifd.428.240: approves the developer''s proposed change (amendment-2e99e654) so the section says what epic status does once the fix lands, and rules on the developer''s report about reading every conversation log: a follow-up piece keeps a short list of documents landed with no run on each conversation''s own record.'
    - action: amended
      by: architect
      at: 2026-12-06T17:42:53.488456Z
      reason: 'yoyodyne-nmcq: rules that an epic member whose work is only a check is finished by an approved run with no change (way 2), not by a fourth way; the fault was the reviewer''s evidence leaving out the recorded browser result, and the fix and mend are named here.'
    - action: amended
      by: architect
      at: 2026-12-06T18:17:12.539035Z
      reason: 'yoyodyne-hyax: records the ruling on the developer''s report (report-2bbdb2ff) that status recognises an operator command by matching a reply''s wording. Adds step 8: a role records that it asked the operator to run yoyo epic add or remove as a report addressed to no role, carrying the command in a field of its own, and status reads that instead of the reply text. The rest of the section is unchanged apart from one added rejected alternative and one added reviewer check.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-11-25T07:58:37.824799Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3992, for document-3992.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-11-25T19:16:46.277714Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4048, for document-4048.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-11-25T21:35:41.557476Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4067, for document-4067.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-11-26T11:06:05.815236Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4119, for document-4119.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-11-26T15:21:04.932043Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4137, for document-4137.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-11-26T16:09:49.149605Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4140, for document-4140.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-11-26T17:19:49.569983Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4145, for document-4145.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-11-27T16:41:10.115665Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4235, for document-4235.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 8
      by: harness
      at: 2026-11-27T17:24:27.204082Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4240, for document-4240.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 9
      by: harness
      at: 2026-11-27T20:12:53.809591Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4267, for document-4267.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 10
      by: harness
      at: 2026-11-27T22:32:49.138371Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4281, for document-4281.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 11
      by: harness
      at: 2026-11-28T05:13:53.334235Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4295, for document-4295.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 12
      by: harness
      at: 2026-11-28T09:01:45.370391Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4334, for document-4334.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 13
      by: harness
      at: 2026-11-28T10:35:53.776742Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4351, for document-4351.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 14
      by: harness
      at: 2026-11-28T13:49:20.603319Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4367, for document-4367.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 15
      by: harness
      at: 2026-11-28T15:09:44.88572Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4372, for document-4372.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 16
      by: harness
      at: 2026-11-30T02:17:56.240685Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4439, for document-4439.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 17
      by: harness
      at: 2026-12-03T13:46:55.291126Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4562, for document-4562.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 18
      by: harness
      at: 2026-12-03T14:38:57.130625Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4564, for document-4564.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 19
      by: harness
      at: 2026-12-04T03:49:32.029972Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5057, for document-5057.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 20
      by: harness
      at: 2026-12-04T17:14:58.907013Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5094, for document-5094.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 21
      by: harness
      at: 2026-12-04T19:00:22.609834Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5132, for document-5132.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 22
      by: harness
      at: 2026-12-05T17:54:19.798557Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5181, for document-5181.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 23
      by: harness
      at: 2026-12-05T19:59:41.858084Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5183, for document-5183.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 24
      by: harness
      at: 2026-12-06T17:42:53.488456Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5219, for document-5219.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 25
      by: harness
      at: 2026-12-06T18:17:12.539035Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5223, for document-5223.1 under the automatic approval policy
---
# Epic mode, second part

Epic mode (yoyodyne-9k1y) lets the operator name the epics the factory works on, and starts nothing outside them. The first part of the design covers naming an epic, the one decision asked before anything starts, and what status says is held out. It was not published when this was written; what it settled is built, and [the operations guide](../operations.md) describes it. This part covers the rest: what the harness remembers about an epic, how an epic ends, what may join it, how it is checked whole, what happens to review comments, what it costs, and when each role runs. It serves the autonomy goal, because the operator's one act of naming is enough to see an epic through, and the goal that spend follows the work.

The pieces are numbered from 7, after the six pieces of the first part, which are built. Nothing here is built when this is written.

## What it rests on

The record of the epics the operator named (`internal/epicscope`) and the operator's commands (`internal/cli/epic.go`) were read whole at commit 56a0190c2df1, and the one decision (`internal/maystart`) at commit 37ea054b6ee3. The code that splits an item, the repair from pull request feedback, the cost records and the code around recurring passes were not read. A builder who finds that code differing from this text stops and asks the architect.

## The progress record: piece 7 (yoyodyne-9k1y.9)

The record of what the operator named is written only by the operator's commands, and stays so. The harness keeps a second file beside it, `epic-progress.json`. It is written under a lock, whole, to a temporary file that replaces the old one. A file that cannot be read whole is never read as no file.

**One entry for each naming.** An entry is found by the work item and the time it was named, both as the operator's record holds them. An epic that ended and was named again starts with an empty entry. The old entry is kept, and nothing is carried over from it.

For each naming it holds:

- the pieces that joined under the joining rule, each with the member or check it came from, the judgment that let it join, and that judgment's session;
- review comments already acted on, by the forge's identifier, with what became of each;
- each check of the whole epic, with the commit it read and what it found;
- that the epic was delivered, when, and on what evidence;
- each start and each paid call reserved for the epic, what it is for, and its result once known. Where an existing durable record already holds that reservation, such as a run's record, the entry points to it and no second record is made.

### What shows that an entry once existed

Nothing outside the file in today's code can show it, so a third small file does. It lists the namings whose entry has been begun, and nothing else. Only the package that keeps the progress record writes it, under the same lock and in the same whole way.

1. Before the harness first acts on a naming under these pieces, it writes the empty entry, which notes whether the epic was named before this piece landed as far as the harness can tell, then lists the naming as begun, and only then acts. Each write is finished before the next.
2. A naming with neither an entry nor a place in the list has not been begun. It has no joined pieces and no reservations. The one decision judges it from the operator's record alone, and writes nothing.
3. An empty entry that is not in the list is what a stop between the two writes leaves. The harness lists it and goes on.
4. A naming in the list with no entry, or an entry that is not empty and is not in the list, is unreadable. That epic lets nothing start. Other open epics carry on.
5. Either file being there and not readable whole means the decision cannot be made, as with the operator's record. Nothing the decision is asked about starts until the file is mended. The operator's own conversation is still never held.
6. Both files missing together reads as not begun. What that loses is below.

Losing both files loses everything the harness remembered of every naming:

- joined pieces are outside their epic again, so they do not start, and another epic may take one;
- the count toward the limit of twelve and the rounds of correction start again;
- a review comment may be judged again, at the cost of a call. The existing repair keeps its own record of the comments it acted on, and that record is not in these files;
- a delivered epic owes its check of the whole again, and shows Working until it is made;
- a paid call that only these files held may be made twice.

This is accepted. The harness never removes either file, so it can happen only by a person removing both or restoring the folder without them. That person's reach already covers the operator's record beside them, whose loss turns epic mode off. Nothing starts because of it that the operator's record does not name, and every piece that joins afterwards is judged as before. Where the runs of a named epic are older than any entry for it, status says that its progress is missing, so the loss is seen.

Status names an unreadable epic and the file. `yoyo epic end` followed by `yoyo epic start` mends rule 4, because the new naming starts empty. Both commands work on an epic whose progress cannot be read, where the files themselves can be. While epic mode is off neither file is read to decide a start.

### What the decision and the commands read

The one decision reads all three files while epic mode is on. No block a role can write reaches any of them. A role's answer is evidence, and the harness writes the entry only where the rules allow it. The operator's commands never write the progress file or the list.

An item belongs to at most one epic that the operator has not ended, and an epic that was delivered keeps its items until the operator ends it. `yoyo epic start` and `yoyo epic add` already refuse an item that is a member of such an epic. With this piece they refuse one that joined it too, and name that epic. A prerequisite two epics share goes in whichever of them the operator puts it in. Once piece 8 lands it can be moved with `yoyo epic remove` and then `yoyo epic add`.

The check for that and the write that follows are made under one lock. The lock is the one the operator's record has. An operator's act takes it as now, and reads the progress file while holding it. A join takes it too, so that no act of the operator comes between, then the progress lock, always in that order. A join takes the lock without being able to write the operator's record: the record's package offers a function that holds the lock and gives only a reading.

The commands therefore leave no item in two open epics. A file changed or restored by a person could. An item found in two does not start, and status names it and both epics. Ending one of the two epics settles it, or, once piece 8 lands, taking the item out of one.

The files are read again at a restart. Each start and each paid call is reserved before it is made, and a reservation with no result is looked up before anything is sent again. Where the result cannot be known, the epic says so and the development manager decides, as for any run whose result is unknown.

A project that names no epic has none of the three files, and nothing here runs.

## Where an epic stands: piece 8 (yoyodyne-9k1y.10)

The read model works out one state from the records each time. The first that fits applies.

1. **Cancelled:** the operator ended it before it was delivered.
2. **Delivered, integrated:** every member's change is on the target branch, and the check of the whole epic passed.
3. **Delivered, handed over:** the same, for a project where a person merges. Each change is approved and its pull request is open, but at least one is not merged. It becomes integrated when they all are. Where a person closes one unmerged, the epic is open again and Working: the item goes back to the Lead Product Manager, parked, as [the publishing guide](../configuration/publishing.md) says, and that role decides whether to drop it, revise it or admit it again.
4. **Working:** any member is running or ready, the check of the whole epic is owed, or a role owes any step: a decision about a stopped member, a cancelled or given up member, a closed pull request, a question, missing evidence, a third failed check, or a piece to be written or rewritten. A member that is ready only because the budget refuses its start does not count as ready here.
5. **Out of budget:** nothing under way remains, and the next start is refused by the epic's budget.
6. **Waiting on the operator:** everything left waits on an answer or a step only the operator can give, for a reason on the closed list.
7. **Blocked outside the factory:** everything left waits, and at least one wait is on something other than the operator: a provider, the forge, another person, or an item outside the members. Where some of what is left waits on the operator as well, this is still the state, because the operator's answer alone would not let the epic finish. Status names every wait, the operator's included, so the answer owed is not hidden.

While it is Working, status names each step owed and the role that owes it. Here and below, a member is an item in the epic, whether the operator named it or it joined.

A check of the whole epic whose answers include both a step the description reserves for a person and a plain cannot be told owes both: the operator's step, and the Lead Product Manager's question about the missing evidence. Neither replaces the other. The epic is Working, because she owes a step, and status names the operator's step beside hers. Ruled on November 26, 2026, from the reviewer's note on piece 10c (yoyodyne-9k1y.12.3).

### When a member is done

Ruled on November 26, 2026, for yoyodyne-9k1y.22, and widened on December 5, 2026, for the fix to epic status for ruling and design members (yoyodyne-ifd.428.240). Only the two delivered states and cancelled finish an epic. A member is done in one of three ways, read from the records each time.

1. **Its change is on the target branch,** however it got there: through the merge queue, merged on the forge outside the queue, or merged by hand. What shows it is a commit the harness recorded for that member, contained in the target branch at the commit the read model reads: the approved head of the member's run, or the merge commit of its pull request as the harness recorded it when it confirmed the merge. The forge reporting a merge is not enough on its own, and neither is a commit on the branch that no record ties to the member. A member whose pull request the harness has not yet confirmed as merged is shown as waiting for that confirmation, not as closed without a change. The read model asks the forge nothing itself.

   **A member whose work is a design or a ruling has a document as its change,** and it is done this way when a revision of a document that answers it has landed. What ties the two is the run that published that revision. The harness records in that run, from the moment the document was written, each item the document answers: the items its owner named as answered, and the item its revision reason names by its first word. It also records the commit the document landed as. The run counts for the member where it names the member as answered and its landing commit, or another commit the harness recorded for it, is contained in the target branch at the commit the read model reads, by the same test as a member's own run. A document can also land with no run of its own: the harness found it already on the target branch, or the operator recorded it as landed by hand. Then the owning conversation's record of that landing, which names the document write and the commit, ties it to the items that write answers. Where the documents are kept in a companion intent repository the read model cannot read, the recorded landing stands, because the harness read the file at that commit when it recorded it. Status names the document and the commit, for example: done, its ruling, document blocked-list-groups, landed on main as commit 9b1967f8.

   Only answering counts. A document that names only the epic, or lists the member only as code it covers, does not finish the member. Neither does a revision written and not yet landed, and nothing is read from a document's text or an item's close reason. A closed member whose only document is written and not landed is put to the Lead Product Manager as any closed member without a landed change is, and status names the waiting document beside it, so she can see it is on its way.
2. **Its item is judged by its summary and the reviewer approved it.** Nothing in the tracker marks such an item. It is read from the item's run: the run ended complete, the reviewer approved it as that item's work, and it recorded no change and no pull request.

   **A member whose whole work is a check that changes no file is done this way and no other.** Ruled on December 6, 2026, for the bug that counted such a member as closed without a landed change (yoyodyne-nmcq). An example is the dashboard epic's piece that records a passing browser check on main (yoyodyne-9515.5): its run changed nothing and the harness recorded the browser suite passing 98 of 98. Such a member is done when its run ended complete with no change and the reviewer approved it, having been shown every environment test result the harness recorded for that run on the commit under review. A passing check is not a fourth way to be done. Checks passing says the commands passed, not that the item asked for nothing more, and only the reviewer judges that. A run the reviewer escalated does not count, even where a role later closed the item on that run's record, because nothing is read from a close reason.

   Where the reviewer was not shown a result the harness had recorded, the fault is in the reviewer's evidence and is mended there: the evidence for a run with no change shows each environment test result recorded on the commit the review is of, which for an empty change is the commit the run started from. Until it is mended, such a member is put to the Lead Product Manager as closed without a landed change, as any is. She admits it again, and the next run, approved, finishes it. A run that changes nothing costs a few minutes, and the operator is not asked.
3. **It is closed and every child it holds is done.** A member with child items in the tracker counts as done where it is closed, holds at least one child, and every child counts as done by these same three ways, at any depth. The children are not members because of this. They start nothing, join nothing, do not count toward the twelve, and membership is still never worked out from parent links: this rule says only when a member's own work is finished, never what may start. The check of the whole epic is given each child's landed change as part of that member's.

A member closed with none of these is not done, and status names it, with any child that is not done, as closed without a landed change. A member still open whose child is open is not done either. That child is outside the members and does not start, so status names it as the wait, as for a prerequisite outside the members, and the operator may add it.

An item the operator took out is no longer a member and is not waited for. A member cancelled or given up by a role, or with an unanswered question, leaves the epic open and is named. It is never shown as delivered.

**What the read model does.** The fix for ruling and design members (yoyodyne-ifd.428.240) is built. The run index keeps, for each document run, the items it answers, and its format moved on so the index was rebuilt from every run record; documents that landed before the fix, such as the ruling on grouping the Blocked list (yoyodyne-sg5o), are found that way. The run store lists the document runs that answer one item. Epic status (internal/readmodel/epicstate.go and internal/readmodel/epicdocuments.go) counts a closed member finished by its own runs first, then through those document runs, then through the conversations' records of documents landed with no run, and names the document and the commit that counted it. A member whose work is only a check needs nothing new in the read model: approvedSummary in internal/readmodel/epicstate.go already counts its approved run.

For the last of those, status today reads every conversation's event log, once per status reading and only when some closed member is not counted done another way. The reader passes over lines of other kinds without decoding them, but it still reads every byte, and the busiest logs are tens of megabytes while the dashboard reads status often. The answer is right; the cost is the problem. The piece below replaces it.

**Keeping the documents landed with no run,** one follow-up piece after yoyodyne-ifd.428.240, sized at about 250 to 400 changed lines with its tests:

- Each conversation's record (internal/runstate/conversation.go) gains a list of the documents that conversation recorded as landed with no run of its own. Each entry holds the write, the document, the branch, the commit, when it was recorded, and the items the write answers: the items its owner named as answered, the item its revision reason names by its first word, the items its publication record answers, and the items tied to it since. At most ten items per entry, as a write may answer at most ten. The record keeps the latest 64 entries. A member whose landing has fallen off that list is put to the Lead Product Manager as now.
- The conversation's session adds the entry where it records the landing today (settleLanded and MarkLanded in internal/chat/documentlanded.go), and the entry is saved in the same save that marks the write decided. It is the record's own writer through its own way of saving, so there is no second writer. If the process stops after the landing event is written and before that save, the write is still undecided when the session next opens, the landing is found again, and the entry is added then.
- A record written before this piece has no list and no mark saying it was filled. The session that opens such a record reads its own conversation's log once for the landings, drafts and ties the reader uses today, fills the list, sets the mark, and saves. Nothing else fills it.
- Epic status reads the list from the conversation records it already reads for waiting documents, and reads no event log to find a landing. A conversation whose record has not been filled yet contributes no landings until it next opens; a member that needed one stays named for the Lead Product Manager until then.
- Tests cover: a landing recorded by the harness and one recorded by the operator, each found by status from the record alone; a record written before this piece filled once from its log and not read again; the list kept to its latest 64; and status making no event log read for a member that is not done. make test passes.

This needs no ruling under [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md): it is a field added to an existing record, written only through that record's existing way of saving, and it holds no waiting work, only what already landed.

Rejected for the follow-up: keeping the log reading, because its cost grows with every log and falls on every status reading; a separate file of landings, because it would be a new record with a writer of its own beside each conversation's; a cache inside the reading process, because each process starts cold and the dashboard, the command line and the roles read status in different processes; and reading the landings from the documents' text on the branch, because only an answering record the harness wrote may finish a member.

A builder who finds that a conversation's record of a document landed with no run does not keep what the write answered stops and asks the architect, rather than reading it from the document's text.

**The fix for members whose work is only a check** (yoyodyne-nmcq) is one piece in the reviewer's evidence, not in epic status. The account of environment results given to the reviewer (describeEnvironmentEvidence in internal/orchestrator/environmenttests.go) shows only results recorded at the run's submitted commit. The piece makes a run with no change show the results recorded on the commit it started from, which is the commit under review, and shows a result recorded before the review began even where it arrived after the evidence was first gathered. Tests cover: a run with no change and a passing environment test shows that result to the reviewer; an approved such run counts its member done in epic status; a run with no change the reviewer escalated does not; and a member closed with no run, change or document is still named. make test passes. It is sized at about 150 to 300 changed lines with its tests. A builder who finds the result missing for another reason than the commit it was recorded on stops and asks the architect.

Rejected for members whose work is only a check: counting any run with passing checks and no change, because that finishes work nobody reviewed and the brief says nothing lands unreviewed; counting a run the reviewer escalated once a role closes the item on its record, because that reads the close reason or needs a mark a role sets; and a new record of such work, because the run already records everything needed and the rule on new records of waiting work would apply.

Rejected for the fix itself: a fourth way to be done, because a document is a ruling member's change and one test for a change on the branch is easier to check than two; reading the close reason or the document's text, because anyone who writes either could then finish a member; requiring a run of the member's own, because work done in a role's conversation never has one; and a mark a role sets on the item when it closes it, because that is a second record a role writes and can get wrong, where the harness already records what a document answers.

**A cancelled or given up member is the Lead Product Manager's to decide**, and so is one whose pull request a person closed. That role admits the item again, or has the development manager write a piece in its place, which joins by the joining rule as a split of that member. Such a member counts as done when that piece is. Where the epic should be delivered without the item, only the operator can take it out, because the operator named the epic and it holds everything else back until it ends. The operator is then asked, for the reason of lifting a hold the operator placed, with the command that does it.

### An epic the operator has ended

The state of an ended epic is worked out from what stood when the operator ended it. Nothing recorded later changes it.

A question to the operator is recorded without a time. The time is in the log of the conversation that put it, and the read model may look there while an ended epic with a delivered entry is shown, and at no other time. A question whose time cannot be found is left out, because nothing shows that it stood when the epic was ended. This applies to an ended epic only: an unanswered question counts in an open epic whether or not its time is known.

### Taking one item out

`yoyo epic remove <epic> <item> --words <text>` is the operator's act and is built in this piece. A new work item for it would be outside the named epic and could not start without the operator.

- **Who.** It is refused to a process the harness launched for a role or started itself, as the other acts are.
- **What it writes.** The epic's entry in the operator's record gains a list of removed items. Each has the item, when it was taken out, the words, and, where it was a member in that record, when and by which act it had been put in. A member in that record leaves its list of members in the same write. The words are required and bounded as the other words are, because the check of the whole epic is given them.
- **A piece that joined.** The command writes the removed list and not the progress file. A joined piece is in the epic unless it is in the removed list, and one that is there cannot join again. It still counts toward the twelve.
- **Putting one back.** `yoyo epic add` puts a removed item back as a member. The removed list keeps the earlier act as history, and the item is in the epic because it is a member.
- **What it refuses.** An epic never named or already ended, an item that is not in the epic, and empty words. Where the epic's progress cannot be read, a member in the operator's record can still be taken out, and any other item is refused with that reason.
- **What it changes.** The item may be taken by another epic. A run under way for it is treated as any run outside the named epics is: it waits with its work kept the next time it asks the one decision. What it already cost stays counted. Pieces that came from it stay, and the command prints each with the command that takes it out.
- **The state.** A check of the whole epic that did not pass before the removal is made again, and that one does not count as a round of correction. A delivered epic stays delivered.

A record without removals is written exactly as today. A build older than this piece refuses a record that has one, so it starts nothing, which is the safe side.

### The rest of piece 8

Until piece 10b (yoyodyne-9k1y.12.2) lands, an epic whose members are all done shows Working and says the check of the whole epic is not built yet. Once it lands, status names that check as owed or under way instead.

The delivered entry in the progress record is evidence, and the state is still worked out from all the records. An epic opens again when the operator adds a member after it was delivered, or when a person closes one of its pull requests unmerged. The old delivered entry is then kept as history and no longer counts.

A suggestion found during an epic is filed and admitted as today. It starts nothing, wakes nobody and is asked of nobody. Its record names the epic during which it was found, and `yoyo status` counts such items beside the work held out. A critical report still goes where it goes today. No second list is kept.

### What else a reviewer checks in piece 8

Beside the list for piece 8 at the end of this document: an epic with one wait on the operator and one outside is blocked outside the factory and both waits are named; a member closed with no landed change is done where its approved, complete run recorded no change and no pull request, and not otherwise; an ended epic keeps the state it had when it was ended, and a question whose time cannot be found does not change it.

For the ruling on when a member is done: a member whose pull request was merged on the forge outside the queue, with its merge commit recorded and on the target branch, is done; one whose merge the harness has not confirmed is shown as waiting for that confirmation and not as closed without a change; a closed parent whose children all landed, none of them members, is done, and its children start nothing and do not count toward the twelve; a closed parent with one child closed and nothing landed is not done and names that child; a member closed with no landed change, no approved run and no children is still named. A check whose answers include an operator's step and a plain cannot be told keeps both, and status names both.

## What may join an epic: piece 9 (yoyodyne-9k1y.11)

A new piece joins an open epic without asking the operator only when all of these hold.

1. It was made by one of five acts: the development manager splitting or replacing a member, a correction from the check of the whole epic, a correction asked for in review of a member's change, the Lead Product Manager admitting a finding while epic mode is on, as the subsection on a finding admitted while epic mode is on says, or the Lead Product Manager admitting a build piece that a member's landed design or ruling names, as the subsection on a build piece a member's design names says. The development manager writes the piece in the first three, and the Lead Product Manager in the fourth and fifth. Evidence the check lacked, and feedback on a closed member, are written as corrections of the second and third kind.
2. Its record names the member or the check it came from; for a finding, the report or finding it was admitted from and the epic its admission named; for a build piece of a member's design, the epic, the member, the document and the build piece.
3. A reviewer session that did not write the piece, and did not make the check, the review, the finding or the document it came from, was given the copied description, the removed items with the operator's words, the piece's text, and the text of what it came from, as the subsections on a piece split from a member, on a finding admitted while epic mode is on, and on a build piece a member's design names say. It answered that the piece asks only for what the description or what it came from already asks, and not for what the operator took out.
4. Fewer than twelve pieces have joined that naming.

Twelve is a limit in code, and no command or setting raises it. The operator may still put any further item in with `yoyo epic add`. That is the operator's own act, so it does not count toward the twelve.

An item that already exists never joins by a role's act or by a judgment. Only the operator's start or add puts it in. Anything else stays outside: an item attached under the epic, moved under it, or made by any other act, and while epic mode is on the link that would attach it is refused, as a later subsection says. Where the reviewer answers that a new piece is outside, or cannot tell, or twelve have joined, it does not join, starts nothing, and is a question about scope, except for a finding or a build piece of a member's design, whose question is put as its own subsection says.

The judgment is a paid call. It is reserved before it is made, and looked up before it is sent again. This piece builds the judgment, its limit, and the split that uses it. Pieces 10 and 11 use it for the second and third acts, yoyodyne-ihmf for the fourth, and the build piece named in the subsection on a build piece a member's design names for the fifth.

### A piece split from a member

Ruled on November 27, 2026, for yoyodyne-9k1y.27, after the operator asked that day that the questions this caused stop reaching him. Pieces split from members he had added to the factory health epic (yoyodyne-32of), such as the crash case of stopping a run's processes (yoyodyne-ifd.428.218.1), were judged outside, because the session was given only the description copied when the epic was named. A member the operator put in is inside the epic by his own act, whatever that description says, so a piece that carries out part of it is inside too. Building this is that item's work.

1. **What the session is given.** For a split or replacement of a member, the session is also given that member's text: its title, description and acceptance criteria, as point 2 says. For a split of a piece that joined, it is given that piece's text as last judged inside. For a correction from the check of the whole epic, it is given the check's answer naming what is missing. For a correction asked for in review, it is given the member and the comment, as piece 11 says.
2. **Which text of the member.** The operator's start and add copy each member's text into the operator's record beside the member, as the start already copies the epic's description. A member put in before this lands has no copy. The first time a piece of it is judged, the harness copies the member's text as it stands then into the epic's progress entry, marks it as copied late, and uses that copy from then on. A later edit of the member does not change what its pieces may ask.
3. **The answer.** Inside, where the piece asks only for what the description or that text asks, and for nothing the operator took out. A piece that asks for more than both is outside, and is a question about scope as before. A member the operator took out gives nothing: its text is not given, and a piece of it does not join.
4. **Every member alike.** A member named at the start and one added later are treated the same.
5. **Pieces already judged.** Once this lands, each piece that was judged outside, or cannot tell, whose question has no recorded handling and whose record names the member it came from, is judged once more with that member's text. The call is reserved like any judgment. Judged inside, it joins where fewer than twelve have, and the harness writes in the progress entry that its question was answered by that judgment; the Lead Product Manager's next pass is shown those reports, so she can record that nothing more is needed. Judged outside again, its question stands and no second one is filed. A piece whose question was already handled is judged again only under the rule for an edited piece.
6. **What does not change.** The limit of twelve, the rule for an edited piece, and the rule that an existing item never joins by a judgment.

The code that makes the judgment, built by piece 9, and the operator's start and add were not read for this ruling. A builder who finds them differing from it stops and asks the architect.

Rejected: judging against the description alone, as before, because every piece of a member the operator added would then ask him again about work he already chose; using the member's text as it stands at each judgment, because a role's edit of the member would then widen what joins without the operator; letting a piece join without a judgment because its record names a member, because a piece can ask for more than its member does.

A reviewer can check: a split piece of a member the operator added, asking for part of that member and for nothing in the description, joins; a piece asking for more than its member and the description is a question about scope; a piece of a member the operator took out does not join; an edit to a member after it was put in does not widen what its pieces may ask; a member put in before this landed is copied once, marked as copied late, and that copy is used afterwards; a piece judged outside before this landed, with its question unhandled, is judged once more, joins when judged inside, and its question is marked answered; a restart between reserving that call and its answer makes no second call.

### An item outside the epic that could block a member

Ruled on November 27, 2026, for yoyodyne-9k1y.23, to the operator's words of about 08:48 PST that day: for an epic to start, no item in it may be one that could be blocked by work that is not completed or inside that same epic. On November 25 and 26 the factory stood idle four times, once for about 16 hours with both developer slots empty, because a member waited on an open item outside its epic. This replaces the ruling of earlier the same day, in revision 7 of this document, that such an item joins after a judgment: that let work start that the operator never named. Building it is that item's work.

1. **What could block a member.** Start from every member, every piece that joined, and the epic's own item, which counts as inside the epic. From each, follow two kinds of link in the tracker: a dependency the item waits on, and a child it holds. Follow the same links from every item reached, at any depth. Stop at a closed item, because completed means closed, and at an item in the epic. Every open item reached that is not in the epic could block a member, except an item point 8 covers.
2. **Starting an epic.** `yoyo epic start` is refused while any item could block a member. The refusal names each such item in plain words: its identifier and title, the member it could block, and the link, as waits on or child of. It ends with one command that names the epic again with all of them added. A start naming them all succeeds once nothing open outside remains, followed again from the new members.
3. **Adding to a running epic.** `yoyo epic add` of an item is refused while that item reaches, by the same links, an open item outside the epic. The refusal names each one as point 2 does, with one add command listing the item and all of them. That command brings them in as one act of the operator's, and none of them counts toward the twelve.
4. **Linking while epic mode is on.** A write that would make a member, a joined piece or the epic's own item wait on an open item outside its epic, or hold one as a child, is refused when the link is made. This holds on every path by which the harness writes the tracker for a role: creating an item under a parent, adding a dependency, and moving an item under another. The refusal goes back to the role that asked for the write, names the member, the item and the link, and says what would bring the item in: the operator's add for an item that already exists. A new piece made by one of the acts above is one exception. It is created with its link, and it joins or does not in that same act, by the joining rule: judged inside it joins, and otherwise it starts nothing and is a question about scope, as above. The link the harness writes itself under point 8 is the other.

   A proposal a role made, to create an item under a parent or with dependencies, is such a write when it is carried out, whoever decided it, the operator included. Ruled on November 27, 2026, from the reviewer's report on yoyodyne-9k1y.23: deciding a proposal approves what the role wrote, and the links in it are that role's. The check is made when the proposal is carried out, against the links as they stand then. Where a link would be refused, the proposal is refused whole and nothing is created: the refusal is recorded on the proposal and sent to the role that made it, naming the member, the item, the link and the add command, as above.
5. **A blocker that appears anyway.** A link made before this rule landed, one a person wrote to the tracker directly, or a closed item opened again can still leave an open item outside the epic that could block a member. On every scheduler pass while epic mode is on, the harness follows the links of point 1 from every open epic. For each such item found, it files one question about scope as a report addressed to the Lead Product Manager, naming the epic, the member, the item, the link and the exact `yoyo epic add` command that would add it, which the harness builds from the identifiers. The report's identifier is written into the epic's progress entry before it is filed, so one item files one question for one naming. The same words appear on `yoyo status`, and the operator is sent them once in a direct message, as information. The item never joins on its own and starts nothing. Her answer is her recorded handling of the report: she has the work rewritten so the member no longer needs the item, or asks the operator whether to add it, for the reason of lifting a hold he placed, with that command.
6. **What is never done.** The harness never removes a link, and never refuses an act of the operator's own commands or a write a person makes outside the harness. The operator's own commands here are `yoyo epic start` and `yoyo epic add`; deciding a proposal is not one of them, as point 4 says. A link that already stands is reported by point 5, not undone.
7. **A restart, and a tracker that cannot be read.** Nothing here is held only in memory. Points 2 to 5 read the links from the tracker each time, and point 5 files a question only after its identifier is in the progress entry, so a restart files nothing twice. Where the links cannot be read, a start, an add, a link or a decided proposal is refused saying that the links could not be read, which is the safe side, and the scheduler pass files nothing and reads again on the next pass.
8. **Work the harness files for a failing target branch.** Ruled on November 28, 2026, from the reviewer's report on yoyodyne-9k1y.23. When a member's run finds the target branch failing, the harness files the failure as items of its own and makes the member wait on them. Those items start while epic mode is on, outside every epic, ahead of members, because every member needs a working target branch and the fix asks for nothing the operator did not already expect to stand. They never join an epic, do not count toward the twelve, are not refused by point 2 or point 3, and file no question about scope under point 5. The link the harness writes from the member to them is not refused by point 4. When they close, the member goes on. Only an item the harness records, when it files it, as filed for a failing target branch is covered. An item a role files or links to a member is judged by points 4 and 5 whatever it says about the target branch, because a role could otherwise start any work by describing it that way. Status names each such item under the members that wait on it.

What this keeps: nothing outside the named epics starts without the operator's act, except a new piece that the joining rule judged inside, and the harness's own items for a failing target branch under point 8.

Where piece 8 says that an open child, or an item a member waits on, outside the members is named as the wait and the operator may add it, that now applies only to an item found by point 5. While its question is unanswered, status names it as waiting on the Lead Product Manager.

The commands that start and add, and the code by which the harness writes links for a role, were not read for this ruling. The code that carries out a decided proposal, in internal/chat/chat.go, was not read either; the ruling on it rests on the reviewer's account. The code in the orchestrator that files a failing target branch's items, and the one decision, were not read for point 8; it rests on the reviewer's account that the harness files those items and links the member to them. A builder who finds them differing from it stops and asks the architect.

Rejected: letting such an item join after a judgment, the earlier ruling, because work the operator never named would then start; telling people only when a member is found waiting, without refusing the start, because that is how both slots stood idle on November 26; removing a link the harness finds, because it would undo a role's record of why a member waits; asking the operator at every refusal, because a refused start or add is answered in the same command, and a refused link is the role's to rework; treating a decided proposal as the operator's own act, because a role decides most proposals, and the operator approving one never wrote its link and may not have seen where it leads. For point 8: making the harness's items join the epic, because a failing target branch holds up every epic and every member alike, and joining one epic would count it toward that epic's twelve and keep it from another; sending them to the Lead Product Manager as a question about scope, because the member would stall until she answered, which is the stall the reviewer reported; covering any item whose words name the target branch, because the harness decides nothing by reading words.

A reviewer can check: a start is refused while a member waits on an open item outside, naming it and one command, and succeeds once it is added; a chain several links deep is followed to its end; an open child of the epic's own item refuses the start; a closed item refuses nothing; an add whose item reaches an outside blocker is refused naming every blocker, and the listed command adds them as one act; a role's dependency, child or move onto an open outside item is refused when written and the refusal names the member, the item and the link; a decided proposal whose parent or dependency would reach an open item outside the epic creates nothing, and its refusal is recorded on the proposal and sent to the role that made it, also where the operator decided it; a split piece is created with its link and joins only when judged inside; a link from before the rule, or an item opened again, files one question naming the add command, shown on status and sent once to the operator, and nothing joins; a restart files no second question; an unreadable tracker refuses the start, the add, the link and the decided proposal and files nothing; a member that finds the target branch failing waits on the harness's items, which start while epic mode is on, join nothing, file no question and are named on status, and the member goes on once they close; an item a role links to a member, saying it fixes the target branch, is still refused; with no epic named, nothing here runs.

### A piece edited after it joined

Built by piece 10 (yoyodyne-9k1y.12), so that the building of piece 9 is not disturbed. A piece that joined may start a developer only on text that a reviewer session has judged inside the epic. Without this, an edit made after the judgment could widen the work without the operator.

1. The text judged is the piece's title, description and acceptance criteria. Notes, priority and labels are not part of it. The judgment's entry in the progress record keeps a digest of that text.
2. The harness compares the digest before each developer session that is given the piece's text, the first and any later one. The code that starts the session compares it, from the same reading of the item that it gives to the developer. The one decision is not changed: it is given an item's identifier and reads no tracker.
3. Where the text differs from every text judged inside, no developer session starts. The new text is judged as rule 3 above says, and that call is reserved as any judgment is. Judged inside, its digest is added and the piece goes on. A run already under way waits with its work kept.
4. Where it is judged outside, or the reviewer cannot tell, the piece waits and is a question about scope. It is not judged again until the development manager has rewritten it after the Lead Product Manager's answer. An edit made in between starts no judgment.
5. One text is judged once for one naming. A piece put back to a text already judged inside goes on with no new call.
6. The piece keeps its one place among the twelve, however often it is judged.
7. An item the operator named or added is not compared, because the operator's own act put it in. A joined piece the operator then adds with `yoyo epic add` is such an item.
8. A piece that joined before this rule landed has no digest. Its text as it stands is judged once, before its next developer session.
9. Where the item cannot be read, no session starts, and the reading is tried again as any tracker reading is.

Status names a piece that waits for such a judgment, and one that was judged outside. The code that starts a developer session and the change that builds piece 9 were not read for this rule. A builder who finds either differing from it stops and asks the architect.

A reviewer can check: a piece edited after joining starts no developer until it is judged; judged inside it goes on, and judged outside it is a question about scope and a further edit makes no call; a piece put back to a judged text makes no call; a change to its notes or priority makes none; an edit during a run holds the next session and keeps the work; an item the operator added is never compared; a restart between the reservation and the answer makes no second call before looking the first one up.

### A finding admitted while epic mode is on

Ruled on November 29, 2026, for yoyodyne-q6wu, to the operator's words of about 17:55 PST that day: when a finding that may belong to an open epic is admitted, a reviewer that did not find it judges whether the epic already asks for it; if it does, it joins and may start; if not, the operator is asked under "Needs your decision"; joins of this kind stop at twelve for each epic, and the operator can always add more. Building it is the work of yoyodyne-ihmf.

1. **What is judged.** An item the Lead Product Manager creates while epic mode is on, in the act that admits a report or something a role found, where that act names one open epic the finding may belong to. The action that creates an item gains one optional field naming that epic, as it gained one naming the check a correction answers. The harness refuses the field, and says why, where epic mode is off or the epic it names is not open. An admission that names no epic is handled as a suggestion is today: it starts nothing and nobody is asked.
2. **Against one epic.** The finding is judged against the epic its admission names and no other.
3. **Who judges.** A reviewer session of the joining rule. It is not the session of the role whose report or finding it came from, and not the Lead Product Manager's, which wrote the item. It is given the epic's description as copied when the operator named it, each member's text as copied under the subsection on a piece split from a member, the items the operator took out with his words, the finding's title, description and acceptance criteria, and the report or finding it was admitted from.
4. **The answer.** Inside, where the finding asks only for what the description or a member's text already asks, and for nothing the operator took out. Otherwise outside, or cannot tell. Every answer carries the reviewer's reason in plain words.
5. **Joining.** Judged inside, it joins that naming where fewer than twelve pieces have joined it, under the same two locks as any join, and the digest of its judged text is kept as for any joined piece. It is then in the epic and may start under the one decision. The twelve are the same twelve as for the other acts, counted for each naming, and the operator's adds do not count toward them.
6. **Not joining.** Judged outside, or cannot tell, or twelve already joined, or where the finding reaches by the links of point 1 of the subsection on an item outside the epic an open item outside it: it does not join and starts nothing. The harness writes one question to the operator itself, shown on `yoyo status` under "Needs your decision" and sent to him once, naming the epic, the finding, what it came from, and the reviewer's reason, the limit, or the blocking items. It offers `yoyo epic add <epic> <item>`, built from the identifiers, with any blocking items listed in it as point 3 of that subsection builds the command. The reason is lifting a hold he placed. The question's identifier is written in the progress entry before it is sent. Nothing waits on his answer, and the epic carries on.
7. **Only a new item.** Only the item that the admitting act creates is judged, and only in that act. An item that existed before it never joins by this judgment, and a later edit of an item names no epic.
8. **No parent link.** A joined finding is not put under the epic's own item, and the tracker's refusal of new children under that item stays as it is. Membership is in the progress entry, as for every joined piece, and is never worked out from parent links, so the harness writes no such link.
9. **After it joins.** It is a joined piece like any other. The rule for an edited piece applies to it, a piece split from it is judged against its text as last judged inside, the operator can take it out with `yoyo epic remove`, and it still counts toward the twelve once taken out.
10. **What is recorded and shown.** The progress entry records the join with the act that made it, the report or finding it came from, the reviewer's reason, the session and the time. `yoyo status` shows for each epic which items joined without the operator, by any of the five acts, what each came from, the reviewer's reason, and how many of the twelve are used.
11. **A restart.** The judgment is reserved before it is made and looked up before it is sent again, and the question's identifier is in the progress entry before it is sent, so a restart makes no second call and sends no second question.
12. **With no epic named, or epic mode off,** nothing here runs.

One build piece is needed: yoyodyne-ihmf, which adds the field on the creating action, the judgment for a finding, its join, the operator's question and what status shows, with tests for each case. It is expected inside 300 to 600 changed lines; the development manager splits it only if it grows past about 1,200.

The action that creates items, the Lead Product Manager's admission, the judgment built by piece 9 and the code that lists what needs the operator's decision were not read for this ruling. A builder who finds any of them differing from it stops and asks the architect.

Rejected: judging a finding against every open epic, because each finding would then cost one paid call for each open epic, and two epics could both answer inside for an item that belongs to at most one, while the Lead Product Manager, who already reads the finding to admit it, names the likely epic for nothing; sending a finding judged outside to the Lead Product Manager as a question about scope first, because the operator asked to be asked, and her admission already named the epic; creating the finding under the epic's own item, because the tracker refuses that today and membership never follows parent links; judging an existing item when a role later names an epic on it, because a role could then bring any open item into an epic.

A reviewer can check: a finding admitted naming an open epic and judged inside joins, may start, and its join, source and reason show on status with the count of twelve; one judged outside, or cannot tell, starts nothing and sends one question under "Needs your decision" with the add command built from the identifiers; a thirteenth join of any act sends the question instead; a finding that waits on an open item outside the epic does not join and its add command lists that item; the judging session is neither the finder's nor the Lead Product Manager's; an admission naming no epic is a suggestion and makes no call; the field naming a closed epic, or used with epic mode off, is refused; an existing item is never judged; a joined finding has no parent link to the epic's item; a restart makes no second call and sends no second question; with no epic named, nothing here runs.

### A build piece a member's design names

Ruled on December 4, 2026, for yoyodyne-n5hn, after the operator asked that day why only the development manager could add work to a started epic. The dashboard page design pass landed at 12:17 AM PST that day and named four fixes. None of them was admitted until 7:27 AM PST, and both developer slots stood empty in between. The wake for landed designs (yoyodyne-8qkv) tells the Lead Product Manager that a member's design has landed. This rule lets what she admits from it join without the operator, provided it asks for nothing the operator has not already named.

1. **The fifth act.** While epic mode is on, the Lead Product Manager creates an item that carries out one build piece that a member's landed design or ruling names. The action that creates an item gains one optional field for it, naming four things: the open epic, the member, the document by its identifier, and the build piece by its name as the document writes it. The item is created on its own, with no parent link, as point 8 of the subsection on a finding says.
2. **What the harness refuses, and says why.** The field is refused where epic mode is off; where the epic is not open; where the member is neither a member nor a joined piece of that epic, or the operator took it out; where the document is not on the target branch when the item is created; where it comes with the field naming a finding or the field naming a check; and where an item already names the same naming, document and build piece, so one build piece is admitted once. The harness reads which build pieces were admitted from the epic's progress entry, and writes the new one there before the judgment is reserved, so a restart admits nothing twice. Only the Lead Product Manager's create action takes the field. The development manager reaches the same piece by splitting the member, the first act.
3. **Who judges, and what it is given.** A reviewer session of the joining rule. It is not the Lead Product Manager's session, which wrote the item, and not the session of the role that wrote the document. It is given the epic's description as copied when the operator named it, the member's text as copied under the subsection on a piece split from a member, the items the operator took out with his words, the item's title, description and acceptance criteria, and the document's text at the commit of the target branch the harness read when the item was created. That commit is recorded with the item in the progress entry.
4. **The answer.** Inside only where both of these hold: the item asks for what the named build piece asks and no more, and what it asks is already asked by the epic's description or the member's text and is nothing the operator took out. A role writes the document, so the document says which piece this is and never widens what the epic asks: a build piece that asks for more than the member and the description is outside, however plainly the design names it. Otherwise the answer is outside, or cannot tell. Every answer carries the reviewer's reason in plain words.
5. **Joining.** Judged inside, it joins that naming as point 5 of the subsection on a finding says: where fewer than twelve pieces have joined, under the same two locks, with the digest of its judged text kept. It may then start under the one decision.
6. **Not joining.** Judged outside, or cannot tell, or twelve already joined, or where it reaches an open item outside the epic by the links of point 1 of the subsection on an item outside the epic: it does not join and starts nothing. The harness puts one question to the operator, as for a finding, naming the epic, the member, the document, the build piece, and the reviewer's reason, the limit or the blocking items, with the add command built from the identifiers. Nothing waits on his answer, and the epic carries on.
7. **Links between pieces.** The item may be created waiting on a member or a joined piece of the same epic, such as another build piece of the same design that joined first. The Lead Product Manager admits a design's build pieces in the order the design gives, so that what one waits on has joined first. A piece that waits on one judged outside reaches an open item outside the epic and does not join, by point 6.
8. **After it joins.** It is a joined piece like any other, as point 9 of the subsection on a finding says.
9. **What is recorded and shown.** The progress entry records the join with the act that made it, the member, the document, the commit read, the build piece, the reviewer's reason, the session and the time. `yoyo status` shows it among the items joined without the operator.
10. **A restart.** As point 11 of the subsection on a finding: no second call and no second question.
11. **With no epic named, or epic mode off,** nothing here runs, and an admission without the field is handled as it is today.

What this does not change: an item that already exists never joins by a judgment; the limit of twelve, shared by all five acts; the rule for an edited piece; and the refusal of new children under the epic's own item. The new entries in the progress record and the operator's question are the ones this ruling names, as the invariant that a new waiting record carries the architect's ruling requires.

One build piece is needed: **admitting a build piece a member's design names**. It adds the field on the create action and its refusals, the judgment's inputs, the join, the operator's question and what status shows, with tests for each case. It is expected inside 300 to 600 changed lines. The development manager writes it as a split of yoyodyne-n5hn, the first act, so it joins under the rule as it already stands.

The action that creates items, the judgment built by piece 9, the code built for a finding by yoyodyne-ihmf, and the code that lists what needs the operator's decision were not read for this ruling. A builder who finds any of them differing from it stops and asks the architect.

Rejected: letting the Lead Product Manager create items under the epic's own item, because membership never follows parent links and point 4 of the subsection on an item outside the epic refuses that link; judging the item against the design alone, because a role writes the design and could then widen the epic without the operator; leaving every such piece to the development manager to split, because the Lead Product Manager is the role woken when a design lands, and passing the work to a second role keeps the slots empty longer; sending a piece judged outside back to the Lead Product Manager as a question about scope, because she wrote it, and the operator asked on November 29 to be asked himself about work outside what he named; letting it join with no judgment because a design names it, for the same reason as judging against the design alone.

A reviewer can check: a build piece a member's landed design names, asking for part of that member, joins, may start, and shows on status with its member, document and build piece; one asking for more than the member and the description starts nothing and sends one question to the operator with the add command; the field is refused with epic mode off, for a closed epic, for an item not in the epic or taken out, for a document not on the target branch, and for a second item naming the same build piece; the judging session is not the Lead Product Manager's; the judgment is given the document at the commit recorded; a piece waiting on another of the same design's pieces that joined may join, and one waiting on a piece judged outside does not; a thirteenth join sends the question instead; a restart makes no second call and sends no second question; with no epic named, nothing here runs.

## The check of the whole epic: piece 10 (yoyodyne-9k1y.12)

When every member is done, the harness starts one reviewer session that did none of the work. It is given the epic's description as it was copied when the operator named it; the items the operator took out, with the words; each member's landed change and review; the target branch at one recorded commit, or the approved heads where changes were handed over; and the results of the project's declared checks on that commit, as the first subsection below says.

It answers for each thing the description asks: met, with where it looked; taken out by the operator, naming the removal; not met, with what is missing; or cannot be told, with why. Taken out is an answer only for what a removed item would have given, and it does not keep the epic from being delivered.

- **All met or taken out:** the epic is delivered, and what was taken out is shown beside it.
- **Not met:** the development manager writes one correcting piece for what is missing, as the second subsection below says. It joins under the joining rule, judged by a different session. The check is made again when it lands.
- **Cannot be told:** where the description itself reserves the step for a person, the epic waits on the operator for that step. Otherwise the Lead Product Manager says what evidence is missing, and the development manager writes the piece that gives it.

After two rounds of correction, a third answer of not met goes to the Lead Product Manager, who decides on one more round or asks the operator about scope.

`yoyo epic start` refuses an epic whose description is empty, and says so. It refuses no other description, because no code can tell whether words ask for something that can be checked. A description that asks for nothing checkable shows itself as cannot be told, and the Lead Product Manager then says what evidence would settle it.

### Check results for the commit it reads

Ruled on November 26, 2026, for piece 10b (yoyodyne-9k1y.12.2).

The session is never started without results for the commit it reads. Before it starts, the harness looks for results of the project's configured checks, run whole, on that exact commit and recorded with the digest of the check set: from a merge queue candidate that landed as that commit, or from the scheduled check of the target branch on it. Where every configured check has such a result, those are given. Where any has none, the harness first runs the configured checks whole on that commit, in a checkout of its own, under the same limits on how many checks run at once and how long one may take as any other check. Where changes were handed over and the session reads approved heads, the same is done for each head.

- A check that fails is a result, given to the session as it is. It does not stop the check of the whole epic and starts no repair.
- A check ended by the machine running it is run once more. Ended again, or unable to start, the session is told that it could not run and why, and whatever the description asks that rests on it is answered cannot be told.
- Running them is part of the check of the whole epic. It is reserved in the epic's progress before it starts and looked up before it is started again after a restart, it is judged by the same rule as that session in [the first part](epic-mode-first-part.md), it is charged to the epic, and it is made even past the epic's budget.
- A project that declares no checks gives none, and the session is told so.

Rejected: answering without results, because most of what a description asks is shown only by running the code, so the check would answer cannot be told and the Lead Product Manager would be asked for evidence the harness could have made; giving the last results of each member's own change, because those ran on other commits and say nothing about the members together.

### How a correcting piece names the check it came from

Ruled on November 26, 2026, for piece 10c (yoyodyne-9k1y.12.3). The joining code reads the progress record, never the words of a note.

1. When a check answers not met, the harness writes in the epic's progress entry, beside that check, that one correction is owed for it, naming what is missing. When a check answers cannot be told and the description does not reserve the step for a person, the harness asks the Lead Product Manager for the missing evidence as point 2 says, and writes the owed correction only once her answer is recorded.
2. The question is a report addressed to the Lead Product Manager, filed by the harness, naming the epic, the check, its commit and what could not be told. Before it is filed, its identifier is written beside the check in the progress entry, as for a question about scope. Her answer is her recorded handling of that report, and nothing else counts, whatever a note or the item says. Where the handling records that only the operator can act, for a reason on the closed list, the epic waits on the operator for that step and no correction is owed. Otherwise the harness writes the owed correction beside the check, naming the evidence as her handling's reason states it and when the handling was recorded. Until the handling is recorded, or while it cannot be read, nothing is owed, and the epic is Working with that step named as hers. One check files one such report.
3. The development manager writes the piece with the action that creates an item under a parent, naming the epic as the parent and the check the piece corrects. The action gains one optional field for that. The harness refuses it, and says why, where no correction is owed for that check or one has already been written for it.
4. On creating the piece, the harness writes its identifier into the owed correction in the progress entry first, and then writes on the item a note of one fixed form naming the epic, the check and its commit, as it writes the split note. A stop between the two writes leaves the entry naming the piece and no note, and the note is written at the next reading.
5. The joining code treats a piece as a correction only where an owed correction in the progress entry names it. The note is for people to read. A note that no entry matches makes nothing join.
6. A correction asked for in review of a member's change, in piece 11, works the same way: the owed correction names the member and the forge's identifier of the comment, and the action's field names the comment.

The action that creates items and the code that writes the split note were not read for this ruling. A builder who finds either differing from it stops and asks the architect.

A reviewer can also check: a check that cannot be told, with no step reserved for a person, files one report to the Lead Product Manager and owes nothing until its handling is recorded; a handling that names the operator's reason makes the epic wait on the operator and owes nothing; any other handling owes one correction naming its reason, and the development manager's piece for it joins only after its judgment.

Rejected: reading the check from the item's words, because anyone who can write an item could then make it join; the harness writing the piece itself, because the development manager writes every piece, as the joining rule says; a command for the Lead Product Manager to name the evidence, because her handling of a report already records a decision and its time.

### What records the answer on scope

Ruled on November 26, 2026, for piece 10d (yoyodyne-9k1y.12.4), and used by piece 11.

1. A question about scope is put to the Lead Product Manager as a report addressed to that role, filed by the harness, naming the epic, the piece and the digest of the text judged. The report's identifier is written into the piece's judgment entry in the progress record.
2. The answer is that role's recorded handling of the report: what was decided, and when it was recorded. Nothing else counts as the answer, whatever a note or the item says.
3. A text that differs from every text judged inside makes a new judgment only once that handling is recorded, and only for an edit seen after the handling's time. An edit seen before it makes no call, and the piece waits. Where the answer is that the epic can be delivered without the piece, the piece waits, and status says that only the operator can take it out, as piece 8 says.
4. Each new judgment of outside, or cannot tell, files a new question, so each answer is to one judged text.
5. **Whether the operator is asked.** Ruled on November 27, 2026, for piece 11d (yoyodyne-9k1y.13.4), from the question its developer raised in run run-23984d35df689a3c64e637df2455836c. Her handling decides only whether the operator is asked: it names him, for the reason of lifting a hold he placed, or it does not. The harness reads nothing from her words to choose a command. Where she does not name him, the development manager acts on what her handling says: a piece rewritten is judged again under point 3, and a piece she leaves out stays outside and starts nothing.
6. **What the harness asks him.** Where she names him, the harness writes the one question itself, building each command from the identifiers, and gives her words beside it as her reason. Every question offers two answers to one decision, yes and no. What each answer does depends only on where the piece stands:
   - a piece that never joined is offered `yoyo epic add <epic> <piece>`, which puts it in, or `yoyo epic remove <epic> <piece> --words <text>`, which keeps it out, records his words as his answer, and takes the question off every list; `yoyo epic add` can still put it in later. While he has not acted, it stays outside and starts nothing;
   - a piece that joined, whose edited text was judged outside, is offered `yoyo epic add <epic> <piece>`, which keeps it as it now reads, because an item the operator added is never compared again, as the rule for an edited piece says; or `yoyo epic remove <epic> <piece> --words <text>`, which lets the epic be delivered without it. While he has not acted, the piece waits.

   One piece gets one question. Its identifier is written in the piece's judgment entry before it is sent, so a restart sends nothing twice. The other members carry on meanwhile. Where piece 11 says the question carries the command that adds the piece, this point says what it carries.
7. **What was built for piece 10d.** A joined piece whose answer is that the epic can be delivered without it is the second case of point 6. Its question now offers the add as well as the remove, so the operator may keep the piece; nothing else of what was built changes.
8. **A piece kept out.** Built for yoyodyne-ye2x. `yoyo epic remove` accepts an item that never joined only where the harness asked the operator whether it belongs in the epic, under point 6 or under point 6 of the subsection on a finding admitted while epic mode is on; any other item not in the epic is still refused. The removal is recorded in the epic's list of removed items, marked as kept out, with his words and the time, and with no time or act of being put in, because it never was. It makes no earlier check of the whole epic out of date, because it took nothing out of what was checked. Once he has answered either way, the question leaves `yoyo status` and every list.

Rejected: a separate command or record for the answer, because the handling of a report already records the decision and its time; reading the answer from a note, because any role can write a note; choosing which command to offer from her words, because the harness decides nothing by reading words; giving her wording to the operator as the question, because the command would then be whatever she wrote; offering only the remove for a joined piece, because the operator may want the edited piece kept, and only his add keeps it; offering only the add for a piece that never joined, because nothing then recorded his no, and the question stayed on every list for good.

A reviewer can check: a handling that does not name the operator sends him nothing; one that names him for a piece that never joined sends one question offering the add and the remove as two answers, built from the identifiers; one for a joined piece judged outside after an edit offers the add and the remove as two answers to one question; the add of such a piece stops it being compared; the remove of a piece that never joined records it as kept out, leaves an earlier check of the whole epic standing, and takes the question off every list; the remove of an item not in the epic that the operator was never asked about is refused; a restart after the question's identifier is written sends no second question; with no epic named, nothing here runs.

### What a reviewer checks in piece 10

Beside the list for piece 10 at the end of this document: where a result for every configured check on the commit exists, no check is run; where one is missing, the checks run on that commit before the session starts, are charged to the epic, and run past its budget; a failing check is given to the session and starts no repair; a check that cannot run is named to the session; a restart between reserving the checks and their result starts them once. A piece created naming a check for which a correction is owed joins only after its judgment, and its link is in the progress entry; the same action naming a check with no owed correction, or a second piece for one, is refused; a note of the fixed form with no matching entry makes nothing join. An edited piece judged outside makes no call before the handling of its question is recorded, and makes one for the first edit after it.

## Review comments and questions about scope: piece 11 (yoyodyne-9k1y.13)

Piece 11 waits for piece 10 as well as piece 9, because adding to a delivered epic needs a delivered epic.

- A change request on a member's open pull request is judged before its repair starts. The harness records the forge's identifier of the comment first, then reserves the judgment. The reviewer session of the joining rule is given the copied description, the member and the comment. Judged to ask only for what they already ask, it goes through the repair from pull request feedback that exists, on the same pull request, once. Otherwise no repair starts and it is a question about scope. Whose comments are accepted is as the existing repair decides.
- Feedback after a member closed, while the epic is open, becomes a new visible piece naming the comment and the member, written by the development manager. It joins only by the joining rule.
- Feedback after the epic was delivered becomes a visible item that starts nothing. It is put to the Lead Product Manager, who asks the operator whether to add it. Adding it with `yoyo epic add` opens the epic again. While any epic is open, such feedback starts a pass of that role. With none open it waits: status shows it beside the delivered epic, and it is put in front of that role's next turn of any kind, including one the operator's own message starts.
- A request for something new is a question about scope, however it was worded. The harness decides nothing by reading words.

The Lead Product Manager answers a question about scope first. The answer may be that the epic can be delivered without the piece, or that the piece should be rewritten to fit. The development manager then rewrites it and it is judged again. Adding what the description does not cover is the operator's. Naming an epic is a hold the operator placed on everything else, and adding an item lifts it for that item, so the reason is lifting a hold the operator placed, and the closed list does not change. For a question about scope that comes from review, as in the bullets above, the operator is asked only where the epic cannot be delivered without the piece, or where a person asked for it in review. One question is asked for one piece, with the command that adds it, and the operator may ask about it before answering. The other members carry on meanwhile. Anything else is a suggestion.

Two other cases put a question to the operator directly, without asking the Lead Product Manager first, because she wrote the item being judged: a finding admitted while epic mode is on, and a build piece a member's design names. Where either is judged outside, or the reviewer cannot tell, or twelve pieces have already joined, or it reaches an open item outside the epic, the harness writes one question to him as point 6 of [the subsection on a finding admitted while epic mode is on](#a-finding-admitted-while-epic-mode-is-on) and point 6 of [the subsection on a build piece a member's design names](#a-build-piece-a-members-design-names) say. Nothing here changes either rule.

### Which pull requests are read, and for how long

Ruled on November 27, 2026, for yoyodyne-9k1y.13, from the question its developer raised in run run-2bec8524f8d5898eb3e9556f99361af5. Every reader of pull request feedback today skips a pull request that is no longer open, so without this nothing would find feedback after a member's change merged.

1. **Open pull requests.** Piece 11 adds no reader for an open pull request. A change request is judged under the first bullet above only where the existing repair from pull request feedback would act on it, which today means a pull request waiting for a person to merge it. A comment the existing repair does not act on, such as one on a merge queue candidate, is left as it is today.
2. **Merged pull requests.** While a naming is open, the harness also reads the comments on each member's merged pull request: the one whose merge commit the harness recorded for that member, as the subsection on when a member is done says. It reads them on the same schedule as the existing reader of open pull requests, with the same rule for whose comments are accepted and which count as feedback, and only comments made after the merge the harness recorded. A pull request closed unmerged is not read, because piece 8 already gives it to the Lead Product Manager. A member done with no pull request has nothing to read.
3. **For how long.** Until the operator ends the naming, whether or not the epic was delivered, because a delivered epic keeps its items until it is ended. With no epic named, or once a naming has ended, no merged pull request is read and every reader works as today.
4. **Which bullet applies.** It is decided when the comment is read, from where the epic stands then. A comment on an open pull request is the first bullet. A comment on a merged pull request while the epic is not delivered is the second. A comment on a merged pull request once the epic is delivered, integrated or handed over, is the third.
5. **Once only.** The comment's identifier is written into the epic's progress entry before anything is done with it, as for every comment. A comment read twice, or read again after a restart, is acted on once.

### A change request while the epic is handed over

Ruled the same day for the same item. A change request on a member's pull request that is still open is the first bullet, also when every member is approved and the epic shows Delivered, handed over. The person asking is reviewing work the operator named, so it is judged and, judged inside, repaired once on the same pull request by the existing repair. While the repair is under way the epic is Working and status names the repair. When the repaired change is approved, the check of the whole epic is made again on the new approved heads before the epic is shown as delivered again. That check is not a round of correction. Judged outside, or where the reviewer cannot tell, no repair starts and it is a question about scope, as above.

Rejected: treating such a change request as feedback after delivery, because the change has not merged, and the person's review would then wait on the Lead Product Manager and the operator for work the description already asks; reading merged pull requests for a fixed time after each merge, because a delivered epic's members stay its own until the operator ends it, and a fixed time would drop feedback the operator still expects to be seen; reading merged pull requests with no epic named, because that would change every project that names none.

The readers of pull request feedback in internal/orchestrator were not read for this ruling; it rests on the developer's account of them. A builder who finds that the harness keeps no merge commit for a member's merged pull request stops and asks the architect.

A reviewer can check: a comment made after a member's pull request merged, while the epic is open and not delivered, becomes one piece naming the comment and the member; the same comment after delivery becomes one item that starts nothing; a comment made before the merge is not read again; a pull request closed unmerged is not read; after the operator ends the naming, and with no epic named, no merged pull request is read; a change request on an open pull request of a handed over epic is judged, repaired once on the same pull request, and the check of the whole epic is made again before the epic is shown as delivered again; a restart acts on no comment twice.

## What an epic costs: piece 12 (yoyodyne-9k1y.14)

An epic's cost is the sum of what is attributed to it: every provider call of its members' runs and reviews, its checks and joining judgments, and each role pass it woke. A pass woken for two epics is shared equally between them. Calls whose cost is unknown are counted and shown as unknown, never as nothing. Nothing is counted twice.

`yoyo epic budget <epic> <amount>` sets a limit, and there is none unless it is set. It is kept in the record only the operator's commands write. It is measured in provider reported cost, which status names. Calls with unknown cost are shown beside it and do not count toward it. The limit stops new starts only. Work already started finishes its repairs, its review and its landing, and a check of the whole epic that is owed is made. The epic may therefore end above its limit, and status shows by how much. At four fifths of the limit status says so. Raising it is the operator's command.

Role passes are counted once piece 13 lands, and checks and joining judgments once pieces 10 and 9 land. The tests for those costs belong to those pieces.

## When each role runs: piece 13 (yoyodyne-9k1y.15)

Today, while epic mode is on, the one decision lets a pass of the Lead Product Manager, the development manager or the architect start whenever any epic is open, so the clock still starts them. It refuses those passes when no epic is open, and refuses a program manager's pass always. This narrows the first case only, and that rule applies as it is until this piece lands. With this piece, a role's pass is not started by the clock. It is started by an event of an open epic that the role owes something for.

- **Lead Product Manager:** a question about scope; a check of the whole epic that could not tell, where the evidence is that role's to name; a third failed check; a cancelled or given up member; a member's pull request closed unmerged by a person; feedback on a delivered epic, while any epic is open; a member with no description to build from.
- **Development manager:** a stopped member, including one whose change was too large to review as one change; a piece to write, whether a correction, the missing evidence, a replacement, or the piece for feedback on a closed member; a piece to rewrite after the Lead Product Manager's answer on scope; a paid call or a start whose result cannot be known; a follow-up of a member that fell due; an automatic hold on new work, whatever caused it.
- **Architect:** a member held for design or carried in the architect's conversation; a change proposed to a design a member needs; a document that answers a member and that a run handed back.
- **Each of those three:** a report or a question waiting on that role that names a member, an operator's answer to something that role asked about the epic, and a member's ordinary comment where an existing rule gives it to that role.
- **Reviewer:** a candidate, a check of the whole epic, a joining judgment, or the judgment of a review comment, as each comes.
- **Program managers:** none.

Every step these pieces give a role is in this list. A builder who finds one that is not stops and asks the architect, because nothing else would start that step.

While any epic is open, a critical report that waits on one of the first three roles starts a pass of that role even when it names no member, because waiting could cost more than the pass. One that waits on a program manager starts a pass of the Lead Product Manager instead, who may handle any report. A report that names a member and waits on a program manager goes the same way, whatever its severity. Any other report waiting on a program manager stays on that list.

Events are gathered for ten minutes, so several at once cost one pass. An event is settled when its cause is: the stop decided, the design landed, the question answered. A pass that ends without settling one is started again after an hour. After two such passes the event goes to the next role up, and from the Lead Product Manager to status as a problem.

One exception, ruled on December 3, 2026 for yoyodyne-c0wj. A pass that ends at its turn limit having published or recorded at least one document for the events that woke it is moving that work forward, though it did not finish. The next pass for those events then starts about ten minutes after it ends, not an hour, and it does not count toward the two passes after which an event moves to the next role up or to status. A pass that records no document for them keeps the hourly rule and counts as before. Rejected: counting every pass alike, because a role working through many documents one at a time would be sent up and then to status while it was making progress.

When every open epic waits on the operator or on something outside, no event is owed and nobody runs. A critical report or an automatic hold still starts its pass then. An answer, a landed change or the cleared cause is the event that wakes the roles. With no open epic nothing is started, the review of unmet goals included; what waits is shown in status. The harness's own detection of stops, waits and unhealthy services uses no model and runs as always. The operator's own conversation is never held.

A reviewer can check: a pass that ends at its turn limit having recorded a document for its events is followed after about ten minutes and leaves those events with the same role; a pass that recorded none is followed after an hour and counts toward moving them up.

### Where each step is recorded

Ruled on November 28, 2026, for yoyodyne-9k1y.15, from the reviewer's report on its first run and the question its developer raised. Step 3 was corrected the same day from the developer's proposal on that run. Today the code turns into events only the steps status names as owed, and six steps in the list above had no record status reads. An event is built only from a record, never from the words of an item or a note. Each event below is also a step status names as owed by its role, so what wakes a role is what status shows. The code that works out the steps status names, and the records of follow-ups, proposals and returned documents, were not read for this ruling; it rests on the reviewer's and the developer's account. A builder who finds a record below missing, or differing from what is said here, stops and asks the architect.

1. **A member too large for one change.** This is not a step of its own. A member whose change is too large to review as one change has its run stopped with that reason, and is a stopped member, which the development manager decides as any other, splitting it where that is her decision. An expected size written in an item's text is words, and wakes nobody.
2. **A follow-up of a member that fell due.** The record is a follow-up that names a member, whose due time has passed, and that is not settled. Each scheduler pass compares each such follow-up's due time with the time of the pass. That is the record's own time and not a pass started by the clock: with no follow-up due, no pass starts. It is settled when the follow-up is recorded as done or withdrawn. A follow-up that names no item names no member and wakes nobody while epic mode is on.
3. **A paid call or a start whose result cannot be known.** A start whose reservation points to a run record is that run, and a run whose result cannot be known is a stopped member, settled by the decision that settles any stopped run. A paid call held only in the epic's progress entry, which is a joining judgment, the check of the whole epic and the checks run for it, or the judgment of a review comment, is handled this way. When the lookup made before sending it again cannot find its result, the harness writes beside the reservation that its result is unknown. It then writes the identifier of a report beside it, and files that report addressed to the development manager, naming the epic, the member or check, and what the call was for. Her recorded handling of the report settles it. Once it is recorded, the harness makes the call once more under the same reservation, renewed: before anything is sent, it writes into the reservation that a second attempt is being made, and keeps in it the earlier unknown result and the identifier of the report about it. The callers find a call's result by its reservation's identifier, so the result of the second attempt is where they look, and one call keeps one record. A restart after the renewal looks the reservation up before sending again, as for any reservation. Where the second attempt's result cannot be known either, a report goes to the Lead Product Manager in the same way, and nothing more is sent until her handling is recorded. The harness reads nothing from either handling's words.
4. **A member with no description to build from.** The record is a member whose description and acceptance criteria are both empty as the tracker holds them, read on each scheduler pass. Only emptiness is read: whether a description is enough is not judged by code, and a developer who finds it too thin to build from stops the run, which is a stopped member. It is settled when either is no longer empty.
5. **A change proposed to a design a member needs.** The record is an undecided proposal against a document the architect owns, where a member needs that document. A member needs it where the member carries the needs-design label, or where the member's text names the document's path, found as the harness already finds which open items cite an unpublished document by its file. A path is matched as an identifier is; its meaning is not judged. It is settled when the proposal is decided. A proposal no member needs this way wakes nobody while epic mode is on, and is put to the architect's first pass after it ends.
6. **A document that answers a member and that a run handed back.** The record is a document write whose list of items it answers named a member when it was written, and whose publishing run handed it back. The record a returned run leaves keeps that list; where it does not today, building this keeps it. It is settled when the architect writes a new revision of the document or withdraws it. A returned document that answers no member wakes nobody while epic mode is on.
7. **How each is tested.** For each event in the list above, the test starts from the record that causes it, such as a stopped member's run, a due follow-up, an unknown reservation, an empty member, an undecided proposal or a returned document, and shows through the code that works out the steps status names that the right role's pass starts. A test that builds the wait by hand does not show this.
8. **A step only the operator can take, asked for by a role.** Ruled on December 6, 2026, from the developer's report on how status tells that a role asked the operator to run a command, filed while fixing status naming a role after it had answered (yoyodyne-hyax). Where a role's answer about an epic is that the operator run `yoyo epic add` or `yoyo epic remove`, the record is a report that role files addressed to no role, naming the epic, with the exact command it asks him to run in a field of its own, apart from the message. The harness checks that the field holds one of those two commands naming that epic, and refuses the report otherwise. Status reads the latest such report from that role about that epic and names the step as the operator's, showing the command, and no longer names that role as the one the epic waits on. It is settled when the operator runs the command the report names, when the same role files a newer such report about that epic, or when the Lead Product Manager records what became of the report. A reply that only quotes a command, with no such report, moves nothing to the operator. This uses the report record that already exists, so it adds no new kind of waiting record. Until it is built, the fix for yoyodyne-hyax recognises the command from the reply's wording; the change that builds this step removes that matching, and its test starts from a filed report as point 7 says.

Rejected: reading an item's words to tell whether it is too large or which designs it needs, because the harness decides nothing by reading words; waking the architect for every undecided proposal while epic mode is on, because spend follows the work and a proposal no member needs loses nothing by waiting; sending an unknown paid call again with nobody told, because it may be paid twice; making that call again under a new reservation, as this subsection first said, because the callers find a call's result by its reservation's identifier and a new one would leave the result where none of them looks; leaving a step with no record to be found as a problem on status after a time, because nothing would have woken the role first; recognising an operator command by matching a reply's wording, because a reply that quotes a command it is not asking for would move the step to the operator by mistake; a new kind of record for an ask of the operator, because a report addressed to no role already reaches him and is already handled by the Lead Product Manager.

A reviewer can check: each of the six records above starts its role's pass and is named on status as that role's step; a member whose run stopped for being too large wakes the development manager as a stopped member; no follow-up due starts no pass; an unknown paid call files one report, is made once more after its handling under the same reservation, which keeps the earlier unknown result and its report, and a second unknown goes to the Lead Product Manager; a restart after the renewal sends nothing before looking the reservation up; a member with an empty description wakes the Lead Product Manager and one with any description does not; an undecided proposal against a document a member names by its path wakes the architect, and one against a document no member needs does not; a returned document that answers a member wakes the architect; a report carrying an epic add or remove command moves that epic's step to the operator with the command shown, a reply that only quotes the command moves nothing, and running the command settles the step; every event test begins from its record.

## What a woken role is sent: piece 14 (yoyodyne-9k1y.16)

A provider's cached context lapses soon after a turn, so a role woken rarely pays the full price for everything it is sent. Continuing a long conversation would then be the most expensive choice, and a turn sent only to keep the cache would be spending with no work in it. So an event's pass starts in a session of its own, as a recurring pass does now. It is given the role's instructions and memory, the account of the role's previous pass, the product intent whole, the epic's description, the event, the members it concerns, and the reports that are the event. It is not given the rest of the queue or the list of shipped documentation, which it can read by name. The saving is measured by the epic's cost record. No figure is claimed before that.

## Order

Piece 8 waits for piece 7. Pieces 9 and 12 follow 7 and 8 as their items say. Piece 10 waits for 8 and 9. Piece 11 waits for 9 and 10. Piece 13 waits for 8, 10 and 11, and piece 14 for 13.

## Rejected

- **Marking in the operator's record that progress has begun.** It would give the harness a way to write the record that only the operator's commands write.
- **No proof at all, reading a missing entry as empty.** A lost entry would let a paid call or a repair be made again without anyone being told.
- **Protecting against losing both files together.** It needs a third place for the same fact, which the same removal could also take. What is lost is listed under piece 7: limits and rounds start again, joined pieces fall out and calls may be repeated, and status shows the loss.
- **Progress kept for each epic and not each naming.** An epic named again would inherit joined pieces the operator did not see.
- **Ending and naming the epic again as the only way to take an item out.** The new naming lists only unfinished items, so the check of the whole would lose the finished members, the joined pieces and the rounds already made.
- **Taking an item out by writing the progress file.** The operator's word would then be in a file the harness writes.
- **Raising the limit of twelve by command.** Adding an item is already the operator's act, and a second command would authorize pieces nobody has seen.
- **The checking reviewer writing the correction.** The session that found a thing missing would then be setting the work that it judges.
- **A cancelled member counted as done by a role's word.** The operator named it, and an epic would be shown as delivered without something the operator asked for.
- **Asking the operator about every closed pull request or cancelled member.** Admitting the work again or replacing it is a role's decision.
- **Feedback on a delivered epic starting a pass while no epic is open.** With nothing named the operator has asked for nothing to run, and the feedback loses nothing by waiting where it is seen.
- **A cost limit that stops work under way.** It would leave paid work unfinished.

## How a reviewer checks it

- Piece 7: a test for each of the six rules on what shows an entry existed, including a stop between the two writes; status says progress is missing after both files are removed; a listing of every writer of each file; a test that a naming ended and made again has a new empty entry and the old one unchanged; a test that a join and an operator's add of the same item at once put it in one epic only; an item written into two open epics by hand does not start and both are named.
- Piece 8: records for every state, in the order in which they apply; one cancelled member or one open question is never shown as delivered; an epic with only a cancelled member left, or only a pull request closed unmerged, is Working and names the Lead Product Manager; adding a member after delivery opens the epic again.
- Piece 8, taking one item out: refused to a role's process, without words, and for an item not in the epic; a removed member and a removed joined piece no longer start, with the progress file unchanged; a removed item cannot join again and can be added; it can then be added to another epic; an epic whose only unfinished member was cancelled owes its check once that member is taken out; a record without removals is written byte for byte as before.
- Piece 9: a thirteenth piece does not join, and a removed piece still counts; an item the operator adds is not counted; the judging session wrote nothing it judges and gets the copied description and the removed items.
- Piece 10: each answer and what follows; only met and taken out together deliver; taken out with no removal to name is refused; an empty description is refused and no other is.
- Piece 11: the same comment read twice starts one judgment and at most one repair; one judged outside starts none; a piece to be rewritten is judged again; feedback on a delivered epic with none open starts nothing and is in status.
- Piece 12: past its limit an epic starts no member, and a run under way still lands; unknown cost is never nothing; a removed item's earlier cost stays.
- Piece 13: no pass starts by the clock; one test for each listed event shows the pass it starts; a critical report that names no member starts one pass; one that waits on a program manager starts the Lead Product Manager's and no program manager's; a day with every epic waiting and no such report starts none.
- Piece 14: the pass is sent what the list says and nothing else.
- Every piece: with no epic named, every existing test passes unchanged.
