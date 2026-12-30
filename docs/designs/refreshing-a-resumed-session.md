---
id: refreshing-a-resumed-session
kind: design
title: 'Refreshing a resumed session: a pass''s picture stays its own, a session too far behind is rebuilt, and a rebuild records what it carried'
supports:
    - operations-goals
covers:
    - internal/chat/compact.go
    - internal/chat/refresh.go
    - internal/chat/rebuild.go
    - internal/chat/chat.go
checked_at: 9ff2e71c266185dc339d84af0b391cfe816aad18
built: built
parent: conversations
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-30T19:11:47.685585Z
    reason: 'yoyodyne-hczrn: corrects the mark, which still said proposed. The work (yoyodyne-5rx4i) landed on December 17, 2026, and every decision and listed test was read against main at d08a969a6. The section now says it is all built, where each decision is in the code, and what was not looked up. No decision changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-30T19:11:47.685585Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 137, for document-137.1 under the automatic approval policy
---
# Refreshing a resumed session

Part of: overview > conversations

This design answers the cost fault in how a conversation records the picture of the repository and the tracker a role last received (yoyodyne-5rx4i). It serves the goal that spend follows the work: a turn should pay for what it needs to know, not for restating a picture its session already holds or never held.

## What was found

Read in main at commit 85e4812ac5f5.

- A conversation keeps the text of the picture its resumed session last received, and a refresh is sent as the changes against that text (`refreshPrompt` in `internal/chat/refresh.go`). Where the changes would be larger than the new picture, the refresh sends the whole picture instead.
- A recurring pass starts a provider session of its own, which is discarded when the pass ends. The conversation's own session is set aside for the pass and put back afterwards. So the pass's picture is deliberately not recorded as the conversation's (`internal/chat/chat.go`, where `delivered` requires that the turn is not a pass), and the guide on how fresh the picture is says the same.
- The architect works mostly in passes, so its resumed session still holds the picture of December 3. A refresh owed to it is about 2.8 MB of changes against a 3.66 MB picture. Those changes are correct: that session really holds the December 3 picture. What is wrong is that resuming a session that far behind costs more than starting afresh.
- Since the rebuild fix (yoyodyne-4hxb), a rebuild carries the picture as a recurring pass starts from it, with most documents left out and listed (`contextbundle.RebuildContext`). But after a rebuilt turn the conversation still records the whole refreshed picture as received, and a rebuild that carried no refresh records nothing new. In both cases the next refresh is measured against documents the rebuilt session only ever saw listed.

## Decisions

### 1. A pass's picture is not recorded against the conversation's session

This stays as it is. Recording it, as the item first asked, would make the next typed turn receive changes against a picture its session never held, which is wrong rather than cheap. A test pins it: after a pass delivers a newer picture, the conversation's record of what was last received is unchanged, and the refresh is still owed.

### 2. A typed turn that would send more than a rebuild is served in a fresh session

Before a typed turn that owes a refresh is sent, the harness compares two sizes. The first is what the resumed turn would really send: the changes, or the whole new picture where the changes would be larger than it, exactly as the refresh already chooses. The second is the picture a rebuild would start from: the new picture passed through `contextbundle.RebuildContext`.

Where the first is larger, the turn is not sent on the resumed session. It is compacted, exactly as a session over its size budget is, through `compactionDue` and `compact` in `internal/chat/compact.go`. The compaction gets a third reason beside the two that exist, recorded on the `session.compacted` event as the picture having moved further than a rebuild costs. Everything after that is the existing compaction: the memory save turn where the role keeps memory, the rebuild from the record, the shortening where it does not fit, and a fresh session afterwards.

Where the first is the same or smaller, the turn resumes as today and sends what the refresh chose. There is no third path. So a small picture with little to leave out is not rebuilt only because its changes are larger than the picture itself.

The comparison is between two sizes the harness already computes, so there is no threshold to configure.

### 3. A session keeps the form of the picture it holds

After a rebuilt turn succeeds, for any reason (a provider holding no session, a compaction, or decision 2), the conversation records as last received the picture text the rebuild actually carried: the text `RebuildContext` gave, or the shortened text where `fitRebuild` had to shorten it further. Beside it the record says which form that is: the whole picture, or the picture as a rebuild starts from it. This holds whether or not the turn carried a refresh.

A later refresh measures its changes in the same form. Where the record says the session holds the picture as a rebuild starts from it, the new picture is passed through `RebuildContext` before the two are compared, so the changes are those to the product intent, the directory indexes, the work items, the docket and the list of documents left out. An ordinary resumed turn that sends changes measured in that form records the new picture in that form too, so the session keeps the form until another rebuild records a new one. A first turn, and a resumed turn whose session holds the whole picture, record the whole picture, as today. A record written before this change, which names no form, is read as the whole picture.

## Alternatives rejected

- Recording the pass's picture as the conversation's. It saves bytes by sending changes the receiving session cannot apply.
- Always rebuilding the next typed turn after a pass that delivered a newer picture. That throws the session's thread away even where little moved and the changes are small.
- A fixed share, such as rebuilding when the changes are half the picture. It is an arbitrary figure where an exact comparison of the two costs is available.
- Comparing the raw changes rather than what the turn would send. Where the changes are larger than the whole picture, the refresh already sends the picture, so the raw changes overstate the cost and would rebuild sessions for nothing.
- Counting the rebuilt history in the comparison as well as the picture. The history is already held to its own bound, and leaving it out keeps the rule to two sizes the reader can check.

## What is built and what is not

All of it, on main since December 17, 2026, by the fix for the cost of a recurring pass's picture (yoyodyne-5rx4i). Each decision, each test named below and the revised guide were read against main at d08a969a6 on December 30, 2026.

- **Decision 1** is `deliveredPicture` in `internal/chat/refresh.go`, which keeps nothing for a pass, and the end of a turn in `internal/chat/chat.go`, where a refresh a pass carried is still owed.
- **Decision 2** is `refreshPrompt` in `internal/chat/refresh.go`, which compares the two sizes, and `compactionDue` in `internal/chat/compact.go`, whose third reason is `picture_moved`. The `session.compacted` event carries both sizes.
- **Decision 3** is `deliveredPicture` again. The form is `delivered_picture_form` on the conversation's record in `internal/runstate/conversation.go`: `rebuilt`, or absent for the whole picture.

The tests are in `internal/chat/refreshsession_test.go`. The guide is [how fresh the picture is](../guides/conversation/how-fresh-the-picture-is.md). The size of the architect's next refresh before and after the change, which the list below asks the run's summary for, was not looked up for this revision.

One case is handled more simply than decision 3 could be read to ask. The picture's text is saved just before the record that names its form. A process that stops between the two can leave text in the rebuilt form read as the whole picture. The next refresh then names the documents left out as new, which is larger than a rebuild, so that turn is served by a rebuild and the record is right again after it.

## How a reviewer tells it is done

- A test: a pass delivers a newer picture; the conversation's recorded picture and its owed refresh are unchanged.
- A test: a typed turn that would send more than the rebuild's picture is compacted with the new reason and sent without the old session. One that would send the same or less resumes and sends what the refresh chose. One whose raw changes are larger than the whole picture, but whose whole picture is no larger than the rebuild's, resumes and sends the whole picture.
- A test: after a rebuilt turn, the recorded picture is the text the rebuild carried and its form is recorded; the next refresh carries only the changes in that form, and the picture that resumed turn records keeps that form.
- The run's summary gives the size of the architect's next refresh before the change and after it, measured or reproduced.
- The guide on how fresh the picture is is revised in the same change where it describes what a refresh and a rebuild carry.
- make test passes.

## Restart and existing records

The record of what was last received is written before the record stops naming a picture as owed, as today, so a process interrupted between the two sends the picture again as changes against itself. The architect's December 3 record needs no mending by hand: its next typed turn meets decision 2 and is rebuilt, and decision 3 records what that rebuild carried.

The work is expected to be under about 300 changed lines.
