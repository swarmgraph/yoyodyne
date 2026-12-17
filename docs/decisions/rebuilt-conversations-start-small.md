---
id: rebuilt-conversations-start-small
kind: decision
title: A rebuilt conversation starts from the briefing a recurring pass starts from, not the whole product briefing
covers:
    - internal/chat/rebuild.go
checked_at: ede6a2ab81869028d3b0b30ff20bf3c3c946373c
built: proposed
parent: conversations
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-17T06:55:58.413097Z
    reason: 'Rules on the developer''s report for yoyodyne-4hxb: a rebuilt conversation should start from the smaller briefing recurring passes use, and the first turn is left as it is. Resent with an undefined word reworded.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-17T06:55:58.413097Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6314, for document-6314.1 under the automatic approval policy
---
# A rebuilt conversation starts from the briefing a recurring pass starts from

Part of: overview > conversations

## The question

When a conversation's provider session is lost, the harness rebuilds the conversation for the next turn: the briefing, then what has been said, then the turn. Today the rebuild carries the whole product briefing the conversation was opened with (`internal/chat/rebuild.go`, `workingBriefing`), and shortens it only when the turn would pass the 4 MiB limit on one turn's input (`fitRebuild`). For the architect that briefing is about 3.66 MB, 1.4 MB of it shipped documentation, so every rebuilt turn pays for about 3.6 MB of input and sits about 250 KB from being shortened on every rebuild. A recurring pass already starts from a far smaller briefing, about 89 KB, made by `contextbundle.PassContext`. The question, raised on the item that found why the architect's rebuilt conversation reached 6.5 MB (yoyodyne-4hxb), is whether a rebuild should start from that smaller briefing too.

## The decision

1. A rebuild starts from the briefing a recurring pass starts from: `contextbundle.PassContext` applied to the working briefing, or `contextbundle.EventPassContext` where the conversation's turns are passes an event of a named epic started. The product intent and the directory indexes stay whole; every other document is left out and listed with how to read it.
2. The list of documents left out is part of the rebuild, so the role knows what exists and how to read any of it, by a repository read or in its checkout.
3. Where even that briefing does not fit beside the turn, the shortening that exists stays as it is: what has been said gives way, oldest first, and a turn that still does not fit is refused with the size of each part named.
4. The rebuild's record says what it started from, the whole briefing's size and the size kept, as a shortened rebuild records it today.
5. Only the rebuilt request changes. The conversation's record, and every write, proposal and question waiting on it, stay as they are.
6. A conversation's first turn is not changed by this decision. It is paid once, and later turns continue its provider session; a rebuild is paid again every time a session is lost. Whether a first turn should also start from the smaller briefing is a separate question, left open here.

A test shows it: a conversation someone is typing to, with a briefing of several megabytes, rebuilt after its session is lost, sends a rebuild no larger than that briefing's pass form plus what has been said, and the shipped documentation appears in it only as listed entries.

## What was rejected

- Keeping the whole briefing and shortening only past the limit, as today. Every rebuilt turn pays for the whole briefing, and the conversation stays one modest growth of the documentation away from being shortened on every rebuild, which is how the architect's conversation grew to 6.5 MB.
- Shortening to a fixed smaller size. Any figure is arbitrary, and the order in which sections give way cuts by kind of document, not by what the turn needs.
- Raising the limit. The 4 MiB limit on one turn's input is set by what the provider takes, not by the harness.

## What decided it

A rebuild exists to give the role back the thread of its conversation, and the thread is what has been said, not the documents it was briefed with. Every document left out stays readable on demand, as it already is for every recurring pass. The operations goal that spend follows the work asks that what a turn costs be chosen for the turn; a rebuilt turn needs the intent and the thread, and paying for 3.6 MB more on every lost session is spend the turn does not need.
