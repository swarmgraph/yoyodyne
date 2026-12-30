---
id: rebuilt-conversations-start-small
kind: decision
title: A rebuilt conversation starts from the briefing a recurring pass starts from, not the whole product briefing
covers:
    - internal/chat/rebuild.go
checked_at: 069bf68f140ad87455bed3d22b073f79bab99b12
built: built
parent: conversations
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T22:03:23.421318Z
    reason: 'yoyodyne-hczrn: the header said proposed, but a rebuild has started from the smaller briefing since December 16 (yoyodyne-4hxb). Checked against main 069bf68f1 and marked built. Corrects three statements the code does not follow: the order in which parts give way at the 4 MiB limit, the separate briefing for passes an epic''s event started, which are never rebuilt, and which rebuilds record their sizes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T22:03:23.421318Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 176, for document-176.1 under the automatic approval policy
---
# A rebuilt conversation starts from the briefing a recurring pass starts from

Part of: overview > conversations

## The question

When a conversation's provider session is lost, the harness rebuilds the conversation for the next turn: the briefing, then what has been said, then the turn. When this was decided, the rebuild carried the whole product briefing the conversation was opened with (`workingBriefing` in the chat code), and shortened it only when the turn would pass the 4 MiB limit on one turn's input (`fitRebuild` in `internal/chat/rebuild.go`). For the architect that briefing was about 3.66 MB, 1.4 MB of it shipped documentation, so every rebuilt turn paid for about 3.6 MB of input and sat about 250 KB from being shortened on every rebuild. A recurring pass already started from a far smaller briefing, about 89 KB, made by `contextbundle.PassContext`. The question, raised on the item that found why the architect's rebuilt conversation reached 6.5 MB (yoyodyne-4hxb), was whether a rebuild should start from that smaller briefing too.

## The decision

1. A rebuild starts from what a recurring pass starts from: `contextbundle.RebuildContext` applied to the working briefing. It keeps what `contextbundle.PassContext` keeps, the product intent, the directory indexes, the work items and the list of stopped work whole, and says so in words written for a rebuild. Every other document is left out and listed with how to read it. A recurring pass, one started by an event of a named epic included, starts in a session of its own and is never rebuilt, so this decision does not reach it.
2. The list of documents left out is part of the rebuild, so the role knows what exists and how to read any of it, by a repository read or in its checkout.
3. Where even that briefing does not fit beside the turn within the 4 MiB limit, the product intent and the directory indexes give way first, section by section, and are listed with the rest. Only where the parts of the briefing that never give way still do not fit is what has been said cut, oldest first. A document holding the standing goals never gives way. A turn that still does not fit is refused with the size of each part named.
4. Where the provider serving the turn accepts less than that limit, the ordinary fitting to that provider follows, and there the order is the other way round: the oldest of what has been said goes first, then the briefing. It shortens the briefing the rebuild carried, never the whole one, so nothing a rebuild left out comes back.
5. A rebuild made because the harness compacted the session, and one shortened to fit the provider, record the whole briefing's size, the size kept and which sections gave way. A rebuild made for another reason, such as a session the provider refused to continue or a turn moved to another provider, does not record those sizes.
6. Only the rebuilt request changes. The conversation's record, and every write, proposal and question waiting on it, stay as they are.
7. A conversation's first turn is not changed by this decision. It is paid once, and later turns continue its provider session; a rebuild is paid again every time a session is lost. Whether a first turn should also start from the smaller briefing is a separate question, left open here.

A test shows it: a conversation someone is typing to, rebuilt after its session is lost, is sent a rebuild that carries the product intent and what has been said, and in which the designs and the shipped documentation appear only as listed entries.

## What was rejected

- Keeping the whole briefing and shortening only past the limit, as before. Every rebuilt turn paid for the whole briefing, and the conversation stayed one modest growth of the documentation away from being shortened on every rebuild, which is how the architect's conversation grew to 6.5 MB.
- Shortening to a fixed smaller size. Any figure is arbitrary, and the order in which sections give way cuts by kind of document, not by what the turn needs.
- Raising the limit. The 4 MiB limit on one turn's input is set by what the provider takes, not by the harness.
- Cutting what has been said before the product intent, at the 4 MiB limit. The first writing of this record said that. What has been said is already held to a much smaller size of its own, so cutting it frees little and costs the role the thread of its conversation, while every document of product intent can be read again on demand.

## What decided it

A rebuild exists to give the role back the thread of its conversation, and the thread is what has been said, not the documents it was briefed with. Every document left out stays readable on demand, as it already is for every recurring pass. The operations goal that spend follows the work asks that what a turn costs be chosen for the turn; a rebuilt turn needs the intent and the thread, and paying for 3.6 MB more on every lost session is spend the turn does not need.

## Where it is built

It was built on December 16, 2026, with the item that raised the question (yoyodyne-4hxb). This section was checked by reading the code on main at 069bf68f1 on December 30, 2026; no test was run for it.

- The smaller briefing is made by `RebuildContext` in `internal/contextbundle/fit.go`. The rebuild is put together by `rebuiltPrompt` and shortened by `fitRebuild`, both in `internal/chat/rebuild.go`.
- Fitting to the provider serving the turn is `fitRequest` in `internal/chat/requestsize.go`, and a compacted session is recorded by `compact` in `internal/chat/compact.go`.
- The test described above is `TestARebuiltConversationStartsFromTheIntentAndKeepsRecentMessages` in `internal/chat/briefingfit_test.go`. The order at the 4 MiB limit, the refusal that names each size, and the sizes a compacted session records are held by the tests in `internal/chat/rebuildfit_test.go`.

The revision of December 30, 2026 corrected three things the first writing said and the code does not do. It said what has been said gives way before the product intent; point 3 now gives the order the code follows, and the rejected choice above says why that order is better. It named a separate briefing for passes started by an epic's event, which are never rebuilt. It said every rebuild records the two sizes; point 5 now says which do. No further work is asked for on the last, because it changes nothing a role is sent.
