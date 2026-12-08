---
id: epic-mode-whole-check
kind: design
title: 'Epic mode: checking the whole epic, and review comments after it'
supports:
    - v1-goals
    - operations-goals
covers:
    - internal/epiccheck
    - internal/cli/epiccheck.go
    - internal/orchestrator/epicmergedfeedback.go
checked_at: 9cd35a7dc19d49014b1c24d86eab5114c5d7278e
built: built
parent: epic-mode
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-08T05:45:47.272012Z
    reason: 'Splitting the over-limit epic-mode design (yoyodyne-7428): the opening still said the rules on what may join an epic are moving to their own design and until then sit in the second part. They landed on December 7 as Epic mode: what may join an epic without the operator. The previous revision''s log said this was fixed, but it changed only text further down, so the opening is resent whole. Only that sentence changes, and it now links to the joining design.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-08T05:45:47.272012Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5594, for document-5594.1 under the automatic approval policy
---
# Epic mode: checking the whole epic, and review comments after it

Part of: epic-mode

Epic mode (yoyodyne-9k1y) lets the operator name the epics the factory works on, and starts nothing outside them. This design covers two pieces of it: piece 10, the check of the whole epic once every member is done, and piece 11, what happens to review comments on a member's change and to questions about scope. Both serve the autonomy goal, because the operator's one act of naming is enough to see an epic through.

The text below was moved on December 7, 2026 from [the epic-mode second part](epic-mode-second-part.md), to bring that document under the size limit for a document. It is the text the second part held at main cdeb8e9e. The only changes are to references: where the text named another part of that document, it now says so. The second part still holds the progress record (piece 7), where an epic stands (piece 8), what an epic costs (piece 12), when each role runs (pieces 13 and 14), the order of the pieces, what was rejected, and the reviewer's list for every piece. The rules on what may join an epic (piece 9), which this design calls the joining rule, are in a design of their own, [Epic mode: what may join an epic without the operator](epic-mode-joining.md). What the second part says it rests on applies here too.

Everything ruled here is built. The last ruling, on a pass in the run of an item the operator took out of the epic, landed for yoyodyne-uqte.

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

#### An environment's test, such as the browser test

Ruled on December 7, 2026, for the dashboard epic's final check (yoyodyne-3wks), from the code at main d2c49886. Widened the same day for yoyodyne-uqte: a pass in the run of an item the operator took out of the epic counts the same as a member's.

The configured checks run above include the full test suite, because the setting that narrows tests to changed packages is empty outside a developer run. What they do not include is a test a project declares for an environment, such as the dashboard's browser test. Today the check gives such a test only from a member's run, and only where nothing the test lists as covered differs between the commit it ran on and the commit the check reads (`stands` in `internal/epiccheck/given.go`). A pass on an earlier commit that does not count leaves the session with no result, so the check answers cannot be told for what that test shows.

In what follows, the epic's runs are a member's run, the run of an item the operator took out of the epic, and a child run either of them holds. A pass in the run of an item the operator took out is treated exactly as a member's pass: it counts by the same rule, and where it does not count it still tells the harness that the epic used that environment.

1. **When it runs.** For each environment whose test passed in any of the epic's runs, where no such pass counts for the commit read, the harness runs that environment's test itself on that commit before the session starts. An environment whose test none of the epic's runs passed is not run: nothing in the epic used it. Where a pass from the epic's runs counts, it is given as now and nothing is run.
2. **How it runs.** In a checkout of its own at that commit, the same way a developer run runs it: the environment's install steps first, then its test, under the test's time limit and the limit of one such test at a time on the machine. Where changes were handed over and the session reads approved heads, the same is done for each head.
3. **Recorded before it starts.** It is reserved in the epic's progress entry beside the configured checks before it starts, and looked up there before it is started again after a restart, so a restart runs it once. It is charged to the epic and made even past the epic's budget, as the configured checks are.
4. **Results.** A pass is given to the session as a pass on that commit. A failure is given as it is, plainly, as what the epic lacks, and starts no repair. An install step or a test that could not run is run once more if the machine ended it; otherwise, or ended again, the session is told it could not run and why, and what rests on it is answered cannot be told.
5. **Cost.** At most one run of each environment's test for each commit a check reads, and only where no pass from the epic's runs counts.

Rejected: running the browser test on main every day, because it would spend whether or not any epic needed it, and a daily result would still not be for the commit the check reads; widening what counts as a pass to a commit where covered files changed, because such a pass says nothing about the commit read; counting only a member's pass, because the work on the dashboard epic's own browser test ran as an item the operator had taken out, and its check could then answer only cannot be told; asking the Lead Product Manager for the evidence, because the harness can make it, and asking for it routes work to a role that would only start the same test.

A reviewer can check: an environment whose pass from the epic's runs counts for the commit read is not run again; one whose pass does not count is run once on that commit, after its install steps, under its time limit and the one-at-a-time limit, and its result given to the session; one none of the epic's runs passed is not run; the pass of an item the operator took out is treated the same as a member's, both where it counts and where it only shows the environment was used; a restart after the run is reserved does not start it twice; a failure starts no repair and is named to the session; the run is charged to the epic and made past its budget.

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
3. A text that differs from every text judged inside makes a new judgment only once that handling is recorded, and only for an edit seen after the handling's time. An edit seen before it makes no call, and the piece waits. Where the answer is that the epic can be delivered without the piece, the piece waits, and status says that only the operator can take it out, as piece 8 in the second part says.
4. Each new judgment of outside, or cannot tell, files a new question, so each answer is to one judged text.
5. **Whether the operator is asked.** Ruled on November 27, 2026, for piece 11d (yoyodyne-9k1y.13.4), from the question its developer raised in run run-23984d35df689a3c64e637df2455836c. Her handling decides only whether the operator is asked: it names him, for the reason of lifting a hold he placed, or it does not. The harness reads nothing from her words to choose a command. Where she does not name him, the development manager acts on what her handling says: a piece rewritten is judged again under point 3, and a piece she leaves out stays outside and starts nothing.
6. **What the harness asks him.** Where she names him, the harness writes the one question itself, building each command from the identifiers, and gives her words beside it as her reason. Every question offers two answers to one decision, yes and no. What each answer does depends only on where the piece stands:
   - a piece that never joined is offered `yoyo epic add <epic> <piece>`, which puts it in, or `yoyo epic remove <epic> <piece> --words <text>`, which keeps it out, records his words as his answer, and takes the question off every list; `yoyo epic add` can still put it in later. While he has not acted, it stays outside and starts nothing;
   - a piece that joined, whose edited text was judged outside, is offered `yoyo epic add <epic> <piece>`, which keeps it as it now reads, because an item the operator added is never compared again, as the joining rule for an edited piece says; or `yoyo epic remove <epic> <piece> --words <text>`, which lets the epic be delivered without it. While he has not acted, the piece waits.

   One piece gets one question. Its identifier is written in the piece's judgment entry before it is sent, so a restart sends nothing twice. The other members carry on meanwhile. Where piece 11 says the question carries the command that adds the piece, this point says what it carries.
7. **What was built for piece 10d.** A joined piece whose answer is that the epic can be delivered without it is the second case of point 6. Its question now offers the add as well as the remove, so the operator may keep the piece; nothing else of what was built changes.
8. **A piece kept out.** Built for yoyodyne-ye2x. `yoyo epic remove` accepts an item that never joined only where the harness asked the operator whether it belongs in the epic, under point 6 or under point 6 of the joining rule for a finding admitted while epic mode is on; any other item not in the epic is still refused. The removal is recorded in the epic's list of removed items, marked as kept out, with his words and the time, and with no time or act of being put in, because it never was. It makes no earlier check of the whole epic out of date, because it took nothing out of what was checked. Once he has answered either way, the question leaves `yoyo status` and every list.

Rejected: a separate command or record for the answer, because the handling of a report already records the decision and its time; reading the answer from a note, because any role can write a note; choosing which command to offer from her words, because the harness decides nothing by reading words; giving her wording to the operator as the question, because the command would then be whatever she wrote; offering only the remove for a joined piece, because the operator may want the edited piece kept, and only his add keeps it; offering only the add for a piece that never joined, because nothing then recorded his no, and the question stayed on every list for good.

A reviewer can check: a handling that does not name the operator sends him nothing; one that names him for a piece that never joined sends one question offering the add and the remove as two answers, built from the identifiers; one for a joined piece judged outside after an edit offers the add and the remove as two answers to one question; the add of such a piece stops it being compared; the remove of a piece that never joined records it as kept out, leaves an earlier check of the whole epic standing, and takes the question off every list; the remove of an item not in the epic that the operator was never asked about is refused; a restart after the question's identifier is written sends no second question; with no epic named, nothing here runs.

### What a reviewer checks in piece 10

Beside the list for piece 10 at the end of the second part: where a result for every configured check on the commit exists, no check is run; where one is missing, the checks run on that commit before the session starts, are charged to the epic, and run past its budget; a failing check is given to the session and starts no repair; a check that cannot run is named to the session; a restart between reserving the checks and their result starts them once. A piece created naming a check for which a correction is owed joins only after its judgment, and its link is in the progress entry; the same action naming a check with no owed correction, or a second piece for one, is refused; a note of the fixed form with no matching entry makes nothing join. An edited piece judged outside makes no call before the handling of its question is recorded, and makes one for the first edit after it.

## Review comments and questions about scope: piece 11 (yoyodyne-9k1y.13)

Piece 11 waits for piece 10 as well as piece 9, because adding to a delivered epic needs a delivered epic.

- A change request on a member's open pull request is judged before its repair starts. The harness records the forge's identifier of the comment first, then reserves the judgment. The reviewer session of the joining rule is given the copied description, the member and the comment. Judged to ask only for what they already ask, it goes through the repair from pull request feedback that exists, on the same pull request, once. Otherwise no repair starts and it is a question about scope. Whose comments are accepted is as the existing repair decides.
- Feedback after a member closed, while the epic is open, becomes a new visible piece naming the comment and the member, written by the development manager. It joins only by the joining rule.
- Feedback after the epic was delivered becomes a visible item that starts nothing. It is put to the Lead Product Manager, who asks the operator whether to add it. Adding it with `yoyo epic add` opens the epic again. While any epic is open, such feedback starts a pass of that role. With none open it waits: status shows it beside the delivered epic, and it is put in front of that role's next turn of any kind, including one the operator's own message starts.
- A request for something new is a question about scope, however it was worded. The harness decides nothing by reading words.

The Lead Product Manager answers a question about scope first. The answer may be that the epic can be delivered without the piece, or that the piece should be rewritten to fit. The development manager then rewrites it and it is judged again. Adding what the description does not cover is the operator's. Naming an epic is a hold the operator placed on everything else, and adding an item lifts it for that item, so the reason is lifting a hold the operator placed, and the closed list does not change. For a question about scope that comes from review, as in the bullets above, the operator is asked only where the epic cannot be delivered without the piece, or where a person asked for it in review. One question is asked for one piece, with the command that adds it, and the operator may ask about it before answering. The other members carry on meanwhile. Anything else is a suggestion.

Two other cases put a question to the operator directly, without asking the Lead Product Manager first, because she wrote the item being judged: a finding admitted while epic mode is on, and a build piece a member's design names. Where either is judged outside, or the reviewer cannot tell, or twelve pieces have already joined, or it reaches an open item outside the epic, the harness writes one question to him as point 6 of each of those two cases says, in the subsections "A finding admitted while epic mode is on" and "A build piece a member's design names" of [Epic mode: what may join an epic without the operator](epic-mode-joining.md). Nothing here changes either rule.

### Which pull requests are read, and for how long

Ruled on November 27, 2026, for yoyodyne-9k1y.13, from the question its developer raised in run run-2bec8524f8d5898eb3e9556f99361af5. Every reader of pull request feedback today skips a pull request that is no longer open, so without this nothing would find feedback after a member's change merged.

1. **Open pull requests.** Piece 11 adds no reader for an open pull request. A change request is judged under the first bullet above only where the existing repair from pull request feedback would act on it, which today means a pull request waiting for a person to merge it. A comment the existing repair does not act on, such as one on a merge queue candidate, is left as it is today.
2. **Merged pull requests.** While a naming is open, the harness also reads the comments on each member's merged pull request: the one whose merge commit the harness recorded for that member, as the second part's subsection on when a member is done says. It reads them on the same schedule as the existing reader of open pull requests, with the same rule for whose comments are accepted and which count as feedback, and only comments made after the merge the harness recorded. A pull request closed unmerged is not read, because piece 8 already gives it to the Lead Product Manager. A member done with no pull request has nothing to read.
3. **For how long.** Until the operator ends the naming, whether or not the epic was delivered, because a delivered epic keeps its items until it is ended. With no epic named, or once a naming has ended, no merged pull request is read and every reader works as today.
4. **Which bullet applies.** It is decided when the comment is read, from where the epic stands then. A comment on an open pull request is the first bullet. A comment on a merged pull request while the epic is not delivered is the second. A comment on a merged pull request once the epic is delivered, integrated or handed over, is the third.
5. **Once only.** The comment's identifier is written into the epic's progress entry before anything is done with it, as for every comment. A comment read twice, or read again after a restart, is acted on once.

### A change request while the epic is handed over

Ruled the same day for the same item. A change request on a member's pull request that is still open is the first bullet, also when every member is approved and the epic shows Delivered, handed over. The person asking is reviewing work the operator named, so it is judged and, judged inside, repaired once on the same pull request by the existing repair. While the repair is under way the epic is Working and status names the repair. When the repaired change is approved, the check of the whole epic is made again on the new approved heads before the epic is shown as delivered again. That check is not a round of correction. Judged outside, or where the reviewer cannot tell, no repair starts and it is a question about scope, as above.

Rejected: treating such a change request as feedback after delivery, because the change has not merged, and the person's review would then wait on the Lead Product Manager and the operator for work the description already asks; reading merged pull requests for a fixed time after each merge, because a delivered epic's members stay its own until the operator ends it, and a fixed time would drop feedback the operator still expects to be seen; reading merged pull requests with no epic named, because that would change every project that names none.

The readers of pull request feedback in internal/orchestrator were not read for this ruling; it rests on the developer's account of them. A builder who finds that the harness keeps no merge commit for a member's merged pull request stops and asks the architect.

A reviewer can check: a comment made after a member's pull request merged, while the epic is open and not delivered, becomes one piece naming the comment and the member; the same comment after delivery becomes one item that starts nothing; a comment made before the merge is not read again; a pull request closed unmerged is not read; after the operator ends the naming, and with no epic named, no merged pull request is read; a change request on an open pull request of a handed over epic is judged, repaired once on the same pull request, and the check of the whole epic is made again before the epic is shown as delivered again; a restart acts on no comment twice.
