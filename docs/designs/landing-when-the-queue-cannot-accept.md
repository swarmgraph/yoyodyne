---
id: landing-when-the-queue-cannot-accept
kind: design
title: Landing one approved change when the merge queue cannot accept it
supports:
    - v1-goals
    - milestone-goals
built: proposed
parent: merge-queue
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-19T04:44:14.435475Z
    reason: 'yoyodyne-ifd.429.310: sends document-4088.1, written November 25 and never sent, unchanged except that its link to the retired integration-through-a-merge-queue design now points at merge-queue-design, which replaced it. Checked against main 981b735c.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-19T04:44:14.435475Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6388, for document-6388.1 under the automatic approval policy
---
# Purpose

Part of: overview > merge-queue

When the merge queue itself is broken, the change that mends it cannot join the queue, and no role can have it merged. On November 25, 2026 the queue's record reached its size limit, and the larger limit (yoyodyne-32of.5) needed a person to merge it. This design lets the harness land that one change itself (yoyodyne-ifd.429.310). It serves the goals that the harness publishes work without any agent pushing or merging, that development runs nearly autonomously, and that the owner's attention is kept for what only the owner can do ([v1 goals](../product/goals/v1-goals.md), [milestone goals](../product/milestone-goals.md)).

It adds one exception to [the merge queue design](merge-queue-design.md) and changes nothing else there. Nothing here is built.

# Decision

## Who asks, and who lands it

The development manager asks, naming one run and giving a reason. She already decides what becomes of a stopped run, and the run the queue refused is on her list. No other role holds the act, and it is granted in code, never by configuration. The harness does all of it: it proves the refusal, builds the candidate, and asks the forge to merge. Asking grants no approval, and no agent pushes or merges.

## What proves the queue cannot accept the change

The development manager's word is not proof. All of these must hold, and the harness checks each:

1. The run's record already holds a refusal of admission for a cause on the list below.
2. When asked, the harness tries to admit the same run and the same approved head again, by the ordinary admission. If it is accepted, the change is in the queue, the request ends there, and she is told so.
3. That attempt is refused for the same cause.

The list is held in code and has two causes, both about the queue's own record:

- the record cannot be read or understood;
- the record cannot be written because it would pass its size limit.

Every other refusal, and every failure that may pass by itself, such as a busy lock, a full disk, a forge that cannot be reached, a hold, or a pause, is not proof. Nor is a refusal about the change, such as a missing approval. A cause the harness does not recognise is not proof. A queue that accepts the entry and then does not land it is outside this design, because that entry is already the queue's to settle.

## What may land

The run must be one whose change an independent reviewer approved, in a project that integrates automatically, through a pull request, with the merge queue switched on. Where integration is human, the request is refused, because a person merges there already.

The change goes through the landing the harness uses with the merge queue switched off, for this one run. The switch itself does not change, and nothing else is let through:

1. If the target has moved past the base the change was approved and checked on, the change is replayed onto the target as it stands. It then earns the configured checks and an independent review again. No repair is charged for the move. If the replay conflicts, the request ends, and the run returns to the development manager's list with the conflict.
2. The checks may be those the forge ran, under the same conditions under which the merge queue design lets them stand as its full check. They count only for the exact commit to be merged.
3. The pull request stays a draft until the approval and every required check stand for that exact commit.
4. The harness then takes the promotion lease. Holding it, the harness reads the target again and confirms it is still the recorded base. It reads the holds, pauses, directives, dependencies, epic mode, and acceptances of protected paths that any landing must meet. It marks the pull request ready and asks the forge to merge that exact commit, with merging when ready never turned on. If the target has moved, the lease is released and step 1 starts again.
5. Any other commit on the pull request is refused, as is a run whose approval was withdrawn.

So [one promotion per target branch](../decisions/invariants/one-promotion-per-target-branch.md) and [integration requires revision-bound evidence](../decisions/invariants/integration-requires-revision-bound-evidence.md) hold unchanged. A candidate of the queue that was already on the forge sees the target move, and is withdrawn and rebuilt as the merge queue design says.

## Why it cannot become a way round the queue

One change at a time may land this way on each target. A second request is refused while the first is unfinished. After one lands, a further request is refused until the running build contains that landing; then the proof is made afresh. If the queue accepts the change by then, the request ends with the change in the queue. The other changes the queue refused wait for it to be mended.

The harness cannot prove that a change mends the queue, and does not try. The proof and the limit bound what can happen: at most one change, approved and checked as any other, lands for each new build while the queue is broken.

## Records, restarts and what a person sees

The run's record, not the queue's, holds the request: who asked, the reason, both refusals with their times, the base, the commit, the checks, the review, and the merge. Each step is recorded before it is taken. After a restart the harness first asks the forge whether that commit merged, and asks for a merge only if it did not. A forge outage is waited out as any other landing waits it out.

After the merge the harness confirms that the merge commit's first parent is the recorded base and that its files are the candidate's, and files a critical report if not. It then follows the target locally, closes the item as a queue landing would, and cleans up the run. The item's notes say the change landed outside the queue, who asked, and why. Later admission of that run is refused as already landed. The harness files a warning report to the Lead Product Manager for each use. yoyo status shows a request under way and what it waits on. Nothing is asked of the operator.

No earlier record needs mending. A change a person merged outside the queue is confirmed as it is now.

# Alternatives rejected

- **The Lead Product Manager holds it.** She sets the order of work; the stopped run and its landing are on the development manager's list.
- **The harness does it by itself on a refusal.** Every approved change would then go round a queue whose record is broken, not only the one that mends it.
- **The development manager's word as proof.** It would make the act available whenever the queue is slow.
- **Switching the merge queue off for a while.** It is a change to the configuration, which cannot land either, and it lets everything through.
- **Merging the approved head without replay when the target has moved.** It lands a combination nobody checked.
- **Keeping it with a person.** A missing capability is an engineering problem, and the safety here comes from the evidence and the lease, which stay.

# Build work

Two pieces, each built and checked on its own, in this order:

1. Admission records its refusal on the run with one of the two causes or as another cause, and the landing with the queue switched off can be used for one named run while the queue is on, under the rules above, with its records, restart and confirmation. Nothing can ask for it yet.
2. The development manager's act, its proof and its limit of one, the report, the notes, and yoyo status.

Piece 1 starts by reading whether the landing with the queue switched off still asks the forge directly under the promotion lease. If it does not, it is made to for this use, and for this use only. If either piece finds the code cannot meet a rule here, it stops and asks.

# What a reviewer can check

- a run the queue accepts on the second attempt is in the queue and is not merged outside it;
- a refusal for any cause outside the two, or an unrecognised one, refuses the request and says why;
- without an earlier recorded refusal the request is refused;
- a head that is not the approved one, a missing or failed required check, or a hold refuses the merge;
- a target that moved leads to a replay with new checks and a new review, and charges no repair;
- the merge is asked for under the promotion lease, after a read of the target, naming the commit;
- a second request is refused while one is unfinished, and until the running build contains the last landing;
- a harness stopped after asking for the merge does not ask twice;
- the item closes, its notes say how it landed, and one warning report is filed;
- no role but the development manager can ask, whatever the configuration says.
