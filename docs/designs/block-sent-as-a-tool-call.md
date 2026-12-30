---
id: block-sent-as-a-tool-call
kind: design
title: A block a role sent as a tool call is kept until the role writes it or drops it
supports:
    - v1-goals
covers:
    - internal/chat/blockcalls.go
    - internal/chat/unsentcalls.go
    - internal/backend/toolcalls.go
    - internal/tooluse/tooluse.go
checked_at: 1ffa263dcdb3ab09ccf0ae714e0af1d7f04d09a2
built: partly built
parent: conversations
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T18:13:35.149595Z
    reason: 'Corrects the mark, which was proposed though two pieces landed on December 23, 2026 (yoyodyne-hczrn), and answers the reviewer''s two findings on the last revision. The mark is partly built: the design said a call lost because the process died is reported as critical and that this could happen only during one save, and neither is true of the code. Says what happens today, adds rule 10 and a third build piece that saves the call before it is handed back, and puts the passages about the old behaviour in the past tense. Read against main at 1ffa263dc.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T18:13:35.149595Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 124, for document-124.1 under the automatic approval policy
---
# A block a role sent as a tool call is kept until the role writes it or drops it

Part of: overview > conversations

## What this is for

A management role asks the harness for things by writing fenced blocks as text at the end of its reply. Sometimes the role's session calls a tool instead, named after the block (`yoyodyne-artifact`) or after the grant the block carries (`artifact.design.mutate`). The harness applies nothing from such a call, because only a block written as text passes the checks on what the role may write. That part is right and stays.

What went wrong before this design was what happened next. The harness handed the call's content back to the role in a further round of the same message, and writes were still lost in two ways: the role's next reply ended without the block, or the turn failed after the call and the content was thrown away with it. The architect lost a document both ways, on December 8 at 21:37 PST and on December 12 at 00:53 PST. A third case lost nothing but was reported as a critical error. On December 16, at 00:57 and 02:28 PST, the architect called `artifact.design.mutate` and also wrote the block as text. The harness did not recognise a grant's name as a block, so each call was filed as a critical error and woke the Lead Product Manager's pass for no work. On December 18 the architect sent a document block as a tool call once more while writing this design.

This design serves the goal of keeping the chain from the brief to the code traceable: a document a role decided to write must reach the repository or be visibly withdrawn, never silently vanish. It also serves the goal of running development nearly autonomously, because a critical report about something already corrected spends a person's attention on nothing.

It answers the bug about writes lost this way (yoyodyne-xwkz).

## How much is built

Read on main at 1ffa263dc on December 30, 2026. Rules 1 to 9 and the wording change are built; both pieces landed on December 23, 2026. Rule 10 is not: a call being handed back is held only in the running process, so if that process dies during the further AI turn, the call is lost and nothing reports it. Piece 3 below builds it.

## The decision

**Both.** The role is asked once more in the same message. If the content still does not arrive as text, it is kept on the conversation's record and shown at the start of every later turn of that conversation, until the role writes it or drops it.

Rejected:

- **Asking again only, in the same message.** That was what the harness did before this design, and it is how the December 8 write was lost: the role was asked and still ended without the block. Asking a second or third time inside the same message spends turns and still loses the write when the message ends or a turn fails.
- **Keeping it only, with no ask in the same message.** That gives up the cheap case, where the role writes the block one round later and nothing waits at all.
- **Applying the call's content as if it had been written as text.** Refused outright. The checks on what a role may write, and the record that the role wrote it, are tied to the reply's text. A call is the provider's channel, not the reply, and treating it as one would open a second way in for every write.

The constraint that decided it: nothing is applied that the role did not write as text, so the only safe repair is to put the content back in front of the role until the role acts on it.

## Rules

1. **A grant's name is read as its block.** A tool call named after a tool the harness's catalog lists (`artifact.design.mutate`, `work-item.read`, `report.file`, and every other) is treated exactly as a call named after that tool's block. The name is compared in lower case, with underscores and hyphens in place of dots also matching, since a provider may change the dots. The table from grant to block lives beside the block name check in `internal/backend`, and a test in `internal/toolcatalog` holds every catalog entry's grant and block to that table, so the two cannot drift.
2. **The same message asks once.** A call the reply did not also write as text is handed back in the next round of the same message. A call whose block the same reply also wrote as text is not handed back.
3. **What is kept.** A call is kept on the conversation's record when any of these happens: the round that was handed it ended without the block; the turn that made it failed; the message ended, or its budget allowed no further turn, before it could be handed back. What is kept is the call's content as the harness already holds it (redacted, at most 64 KiB), the block it belongs to, the turn and time it was made, and a short identifier for the kept call.
4. **At most four kept calls per conversation.** A fifth replaces the oldest. The one replaced is lost, and that is reported as critical, naming the block, the turn it was made in, and its first line.
5. **Shown at every turn until settled.** Every turn of the conversation, recurring or typed, opens with a section saying which writes the role sent as tool calls and has not written yet, each with its identifier, when it was made, and its content whole. It goes where results not yet delivered already go, and like them it never gives way when a turn is fitted to its size. A recurring pass starting in a provider session of its own is shown it too, because it lives on the conversation's record and not in the session.
6. **Settled by writing it.** A kept call is settled when a later reply of that conversation writes it as text and the harness reads it, even if what the block asked for is then refused for its own reasons. For a document block, writing it means writing a document with the same id as the kept content names. For every other block, any block of that kind in a turn where the kept call was shown counts, because the role has seen the content and chosen what to send.
7. **Settled by dropping it.** A role drops a kept call with one tracker action, `{"action":"drop-unsent","unsent":"identifier","reason":"why"}`, held by every role whose conversation hands calls back. The reason is required and recorded. Dropping applies nothing and changes nothing in the tracker.
8. **What is reported, and how loudly.** Nothing here wakes a pass unless something was really lost:
   - a call whose block the same reply also wrote as text, or that the role wrote one round later: a warning, saying it was corrected and nothing was lost;
   - a call kept for a later turn: a warning, saying it is kept and that nothing is lost yet;
   - a kept call written or dropped later: no new report; the conversation's log records which, with the turn and, for a drop, the reason;
   - a kept call replaced past the limit, or one the harness could not save to the record: critical, because that write is gone.
9. **The conversation's log says what happened in plain words.** Beside the existing records of a call handed back and settled, the log records a call kept, a kept call written, a kept call dropped with its reason, and a kept call replaced. Each record names the block and the turn.
10. **Saved before it is handed back. Not built.** Before the further AI turn starts, each call it is about to be handed is saved on the conversation's record, marked as being handed back. When that turn settles, a call the role wrote is taken off the record and any other loses the mark and is kept, with the same reports as rule 8. When the harness opens a conversation holding a call still marked, the process that was handing it back died. The call then loses the mark, is shown like any kept call, and is reported as one kept for a later turn, at warning. A marked call does not count toward the limit of rule 4 until it loses the mark, so asking once never pushes out an older call the role would still have been shown. At most four calls are saved this way at once; any more in the same turn are handed back unsaved, as every call is today.

## Why roles make these calls, and the wording change

When this was written, the evidence was six calls, all by the architect, all with a document block: four named after the block and two after the grant. The likely cause was the section of every role's instructions generated from the tool catalog. It listed each tool under a heading that opened with the grant's name, such as `artifact.design.mutate (makes a change)`, which reads like the name of something to call. This design does not treat that as proven. It changed the wording, and counts what follows:

- each entry in that section opens with what it does and the block it is written in, and names the grant after it, for example: Writing a document you own, with the yoyodyne-artifact block (grant: artifact.design.mutate);
- the section opens with one sentence saying none of these is a tool to call, and each is a block written as text at the end of a reply.

The warnings in rule 8 are the count. If such calls go on after the wording lands, that is a finding for the architect, not a reason to apply calls.

## Restarts and failures

The conversation's record is the only owner of a kept call. A process that dies after keeping one leaves it there, and the next process to open the conversation shows it.

A process that dies before keeping one loses it. Today that can happen at any time from the moment the role makes the call until the further AI turn it is handed back in has ended, and nothing reports it: the report on a call is filed only once the call is settled, and at most the log says that a call was handed back, without its content. Once rule 10 is built, what is left is the AI turn that makes the call and the one save after it. A process that dies then loses that turn's whole reply, not only the call, and nothing here claims to report it.

The mark in rule 10 is a new field on the conversation's record. It is added as [records shared across builds](../decisions/records-shared-across-builds.md) says, so a build from before it can still open the conversation.

Nothing is mended after the fact: the past calls were reported, and those that lost a write were rewritten or are owed by their role through its own record.

## Build pieces

1. **Keeping, showing and settling. Built** (yoyodyne-xwkz.1). Rules 2 to 9: the kept calls on the conversation record, keeping them on the three paths in rule 3, the section that opens each turn, settling by writing, the drop action, the warnings and the log records. Keeping, showing, settling and dropping are in `internal/chat/unsentcalls.go`, and handing a call back is in `internal/chat/blockcalls.go`. Tests cover: a reply that calls a block as a tool, is handed it back, and ends without writing it, after which the next turn shows it and a write settles it; a turn that fails after such a call, after which the next turn shows it; a drop with its reason; and a fifth kept call replacing the oldest with a critical report.
2. **Recognising a grant's name, and the wording. Built** (yoyodyne-xwkz.2). Rule 1 and the wording change. Tests cover: a reply that calls `artifact.design.mutate` and also writes the document block as text is reported as a corrected mistake at warning and never as critical; the table test against the catalog; and the generated section's new headings.
3. **Saved before it is handed back. Not built.** Rule 10, in `internal/chat/blockcalls.go`, `internal/chat/unsentcalls.go` and the conversation's record. About 250 changed lines with tests. It is under the usual range because nothing else in this code is waiting to be built beside it. Tests cover: a session dropped during the further turn, after which a new session on the same record shows the call and files one warning; a call written in the further turn leaves nothing kept; and with four calls already kept, one handed back and then written replaces none of them.

## How to tell it is done

- A role that sends a document block as a tool call and never writes it is shown the content at every later turn, until a document with that id is written or the role drops it with a reason.
- No report about a block sent as a tool call is critical unless a write was really lost.
- A call named after a grant is handled exactly as one named after its block.
- Nothing from a tool call is ever applied.
- Once piece 3 is built, stopping the process while a call is being handed back does not lose the call.
