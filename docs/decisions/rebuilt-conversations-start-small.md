---
id: rebuilt-conversations-start-small
kind: decision
title: A rebuilt conversation starts from the briefing a recurring pass starts from, not the whole product briefing
covers:
    - internal/chat/rebuild.go
checked_at: 069bf68f140ad87455bed3d22b073f79bab99b12
built: partly built
parent: conversations
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T22:09:34.721071Z
    reason: 'yoyodyne-hczrn: corrects document-176.1, which the reviewer refused. Only the first round of a recurring pass is never rebuilt; later rounds can be. Checking that against main 069bf68f1 found that a rebuilt later round can carry no briefing at all, so the decision now rules what such a round starts from, names it as the one build piece, and is marked partly built. It also says exactly which rebuilds record the briefing''s sizes, and gives the order in which parts give way as the code follows it.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T22:09:34.721071Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 179, for document-179.1 under the automatic approval policy
---
# A rebuilt conversation starts from the briefing a recurring pass starts from

Part of: overview > conversations

## The question

When a conversation's provider session is lost, the harness rebuilds the conversation for the next turn: the briefing, then what has been said, then the turn. When this was decided, the rebuild carried the whole product briefing the conversation was opened with (`workingBriefing` in the chat code), and shortened it only when the turn would pass the 4 MiB limit on one turn's input (`fitRebuild` in `internal/chat/rebuild.go`). For the architect that briefing was about 3.66 MB, 1.4 MB of it shipped documentation, so every rebuilt turn paid for about 3.6 MB of input and sat about 250 KB from being shortened on every rebuild. A recurring pass already started from a far smaller briefing, about 89 KB, made by `contextbundle.PassContext`. The question, raised on the item that found why the architect's rebuilt conversation reached 6.5 MB (yoyodyne-4hxb), was whether a rebuild should start from that smaller briefing too.

## The decision

1. A rebuild starts from what a recurring pass starts from: `contextbundle.RebuildContext` applied to the working briefing. It keeps what `contextbundle.PassContext` keeps, the product intent, the directory indexes, the work items and the list of stopped work whole, and says so in words written for a rebuild. Every other document is left out and listed with how to read it. Where the turn's own message already carries the whole briefing, the rebuild does not repeat it.
2. The first round of a recurring pass, one started by an event of a named epic included, starts in a session of its own and is never rebuilt. The rounds after it continue that session, and can be rebuilt for the reasons any other turn can: the session grew past its budget, the provider refused to continue it, or the turn moved to another provider. A later round that is rebuilt starts from the rest of the briefing its own pass's first round opened with, then what has been said. The first part of that briefing, which holds the product intent, already goes with the role's instructions on such a round, so the rebuild does not carry it again. A pass started by an epic's event is therefore given no more of the queue by a rebuild than it was at its start. This point is not built yet; see below.
3. The list of documents left out is part of the rebuild, so the role knows what exists and how to read any of it, by a repository read or in its checkout.
4. Where even that briefing does not fit beside the turn within the 4 MiB limit, the product intent and the directory indexes give way first, section by section, and are listed with the rest. Only where the parts of the briefing that never give way still do not fit is what has been said cut, oldest first. A document holding the standing goals never gives way. A turn that still does not fit is refused with the size of each part named.
5. Where the provider serving the turn accepts less than that limit, the ordinary fitting to that provider follows, and there the order is the other way round: the oldest of what has been said goes first, then the briefing. It shortens the briefing the rebuild carried, never the whole one, so nothing a rebuild left out comes back.
6. The whole briefing's size, the size kept and which sections gave way are recorded in two cases: when the harness compacted the session and the rebuild carries the briefing, and when the briefing itself was shortened to fit the provider. A rebuild that lost only earlier messages to fit the provider records the size of the request before and after and the provider's limit, and not those three. Any other rebuild, such as one made because the provider refused to continue the session, does not record them.
7. Only the rebuilt request changes. The conversation's record, and every write, proposal and question waiting on it, stay as they are.
8. A conversation's first turn is not changed by this decision. It is paid once, and later turns continue its provider session; a rebuild is paid again every time a session is lost. Whether a first turn should also start from the smaller briefing is a separate question, left open here.

A test shows it: a conversation someone is typing to, rebuilt after its session is lost, is sent a rebuild that carries the product intent and what has been said, and in which the designs and the shipped documentation appear only as listed entries.

## What was rejected

- Keeping the whole briefing and shortening only past the limit, as before. Every rebuilt turn paid for the whole briefing, and the conversation stayed one modest growth of the documentation away from being shortened on every rebuild, which is how the architect's conversation grew to 6.5 MB.
- Shortening to a fixed smaller size. Any figure is arbitrary, and the order in which sections give way cuts by kind of document, not by what the turn needs.
- Raising the limit. The 4 MiB limit on one turn's input is set by what the provider takes, not by the harness.
- Cutting what has been said before the product intent, at the 4 MiB limit. The first writing of this record said that. What has been said is already held to a much smaller size of its own, so cutting it frees little and costs the role the thread of its conversation, while every document of product intent can be read again on demand.
- Leaving a pass's later rounds to start from the same rebuild as any other turn. That is what the code does today. It sends the product intent twice, hands a pass started by an epic's event the queue its first round was not given, and in one case described below carries no briefing at all.

## What decided it

A rebuild exists to give the role back the thread of its conversation, and the thread is what has been said, not the documents it was briefed with. Every document left out stays readable on demand, as it already is for every recurring pass. The operations goal that spend follows the work asks that what a turn costs be chosen for the turn; a rebuilt turn needs the intent and the thread, and paying for 3.6 MB more on every lost session is spend the turn does not need. For a pass, the briefing it opened with was already chosen for its work, so a rebuild gives that back and nothing else.

## Where it is built

Every point but point 2 was built on December 16, 2026, with the item that raised the question (yoyodyne-4hxb). This section was checked by reading the code on main at 069bf68f1 on December 30, 2026; no test was run for it.

- The smaller briefing is made by `RebuildContext` in `internal/contextbundle/fit.go`. The rebuild is put together by `rebuiltPrompt` and shortened by `fitRebuild`, both in `internal/chat/rebuild.go`.
- Fitting to the provider serving the turn is `fitRequest` in `internal/chat/requestsize.go`, and a compacted session is recorded by `compact` in `internal/chat/compact.go`.
- The test described above is `TestARebuiltConversationStartsFromTheIntentAndKeepsRecentMessages` in `internal/chat/briefingfit_test.go`. The order at the 4 MiB limit, the refusal that names each size, and the sizes a compacted session records are held by the tests in `internal/chat/rebuildfit_test.go`.

## Not built

Of point 2, the code keeps the first round of a pass from being rebuilt. What a later round starts from is not built. At 069bf68f1 a later round uses the same rebuild as any other turn, with three results:

- Where the pass's first round carried a newer briefing that the conversation itself is still owed, `workingBriefing` takes the round's own message to be carrying it and returns nothing. The message of a later round carries no briefing, so the role loses the work items, the list of stopped work and the list of documents it can read. It keeps the product intent, which goes with its instructions.
- Otherwise the rebuild carries the product intent a second time, beside the copy that goes with the instructions.
- A pass started by an epic's event is then also given the work items and the list of stopped work, which its first round leaves out and tells it to read by name.

## Build pieces

1. **A pass's later round is rebuilt from its own pass's briefing.** While a pass is running, a rebuild carries the second part of the briefing the pass's first round opened with, as that round was sent it, in place of what `workingBriefing` returns. It is shortened by the same rules where it does not fit. Turns outside a pass are unchanged. Three tests show it, each rebuilding a second round: one whose first round carried a newer briefing still owed to the conversation, which must still carry the work items and the list of documents left out; one of an ordinary pass, in which the product intent appears once in the whole request; and one of a pass started by an epic's event, in which the work items and the list of stopped work do not appear. Expected size: about 150 to 250 changed lines with its tests. It is below the usual range because nothing else named here touches the same code.

The revision of December 30, 2026 corrected what the first writing said and the code does not do. It said what has been said gives way before the product intent; point 4 now gives the order the code follows, and the rejected choice above says why that order is better. It said every rebuild records the briefing's sizes; point 6 now says which do, and no further work is asked for on that, because it changes nothing a role is sent. It named a separate briefing for the rebuild of a pass started by an epic's event, which was never built; point 2 replaces that with one rule for every pass.