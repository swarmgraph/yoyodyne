---
id: director-changes-across-products
kind: part
title: Changes that span products, holding an item behind another factory's item, and the AI director
supports:
    - director
covers:
    - internal/director/changes.go
    - internal/director/changes_test.go
    - internal/director/parts.go
    - internal/director/waitsonfactory.go
    - internal/director/waitsonfactory_test.go
    - internal/director/ai.go
    - internal/director/ai_test.go
    - internal/director/aiwake.go
    - internal/cli/partask.go
    - internal/cli/partask_test.go
    - internal/cli/directorchanges.go
    - internal/cli/directorchat.go
    - internal/cli/itemlive.go
checked_at: 75556846ddf78f18bb445b3f1c90a8dfcfec30db
built: built
parent: director-and-watch
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-23T19:42:54.601473Z
    reason: The director part description is at its size limit, so the line linking down to the new director setup guide (yoyodyne-0h8pb) does not fit. This split moves three features that belong together, changes that span products, holding an item behind another factory's item, and the AI director, into a child part, checked against the code on main at commit 75556846. The parent's revision dropping the moved text and adding its link-down lines is my next document.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-23T19:42:54.601473Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6820, for document-6820.1 under the automatic approval policy
---
Part of: overview > director-and-watch

## What the part does

This part is the director's work across products: a change whose parts land in several factories, an item one factory holds until another factory's item is live, and the AI director that keeps such changes moving. It sits under [the director part](director-and-watch.md), which reads every factory and runs the watch, and it serves [the director goals](../product/director-goals.md) as [the director design](../designs/director.md) describes. It was split out of that part when the part reached its size limit.

Today it does three things:

- A change that spans products is one file in `director/changes/` at the top of the machine home, holding its purpose, the agreed interface (at most 8 KiB), one part per factory by name with the item admitted or why it was declined, the order, and when and why it changed; never a part's progress or any path or process id. `changes.lock` keeps two writers apart. Asking for a part files a request of at most 4 KiB through the factory's own `yoyo part ask`, a report for its Lead Product Manager. `yoyo director changes` reads her handling back with `yoyo reports --json`, records it, reads each item's state with `yoyo item live --json`, and, once every earlier part has an item, reads the item with `yoyo item show --json` and files one more report where its `waits-on-factory` lines are missing.
- A factory's own pick holds an item whose description carries a `waits-on-factory: <factory>:<item>` line until the factory named answers `yoyo item live --json` with live. The pick asks at most once a minute for each item, with 30 seconds to answer, beside its pulls rather than in them, so an item without the line is never kept waiting. The reason is recorded as one more reason a pick passes ready work over: waiting on an item in another factory.
- The AI director, on the model `director/config.yaml` names (default `claude-opus-5-5`), takes a turn when `yoyo director chat` brings it a message, or when the watch starts one ten minutes after a part's state changes or a factory holding a part alerts or recovers. Its tools are exactly these: read a factory's status, one item and one report through that factory's own commands; read, open and close change records; ask a factory for its part; read back each part's handling and file the follow-up report; and say something to the operator. What it said is in `conversation.jsonl`, what each turn spent in `turns.jsonl`, and each provider call in `calls.jsonl`; `yoyo director status` shows the spend.

## Rules that must hold

1. Everything here reaches a factory only through the director's one way of reaching a factory, `Reach` and `Command` in `internal/director/reach.go`, as [the director part](director-and-watch.md) rules. No code here opens a factory's state directory, tracker store or documents.
2. The only thing this part writes in a factory is a request filed through that factory's own `yoyo part ask`, a report for its Lead Product Manager, who admits an item for the part or declines it. A request names another factory's item only by that factory's name and the item's identifier, and never carries that item's progress. A change record never holds a part's progress, a path or a process id.
3. An item with a `waits-on-factory` line stays held on any answer but live: a factory that cannot be read, one too slow to answer, and a name carrying a machine name all keep it held. An item without the line is never delayed by another item's check.
4. The AI director's tools are fixed in code, and a request for any other is refused and runs nothing. None of them approves anything, changes a document or a goal, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker, and no configuration adds one. Its provider session is started with no tools of the provider's own, and any the provider reports using is recorded as unexpected.
5. One turn makes at most four provider calls and asks for at most eight tools in one reply, and only one turn runs at a time on the machine, held by `turn.lease`. While the operator's pause stands no call is made, and the watch keeps the turn's events for the turn after the pause is lifted; where whether the pause stands cannot be read, no call is made either.
6. Each provider call is recorded in `calls.jsonl` as soon as it returns, with its backend, account, the model asked for and served, its cost as reported, and which revision of `director/config.yaml` it ran under, so a turn cut off later still leaves its calls recorded. The conversation, turn and call files are only ever added to.

## What it connects to

- [The director part](director-and-watch.md), whose one way of reaching a factory this part uses, and whose watch starts the AI director's turns.
- Each factory's `yoyo part ask`, `yoyo reports --json`, `yoyo item show --json` and `yoyo item live --json`.
- Each factory's scheduler, whose pick holds an item behind another factory's item; that check is in `internal/orchestrator/otherfactory.go`, kept in the scheduler's memory only.
- The provider adapters, which run the AI director's calls and report what each cost.

## Where its code is

- `internal/director/changes.go` holds the change records; `parts.go` asks for a part and reads the answer back.
- `internal/director/waitsonfactory.go` reads the `waits-on-factory` line from a description and asks another factory whether its item is live (`AskLive`).
- `internal/director/ai.go` is the AI director's turn and its tools; `aiwake.go` decides when the watch wakes it and adds up its spend.
- `internal/cli/partask.go` is `yoyo part ask`, `directorchanges.go` is `yoyo director changes`, `directorchat.go` is `yoyo director chat`, and `itemlive.go` holds `yoyo item live` and `yoyo item show`.

## How to test it

Run `go test ./internal/director/... ./internal/cli/ ./internal/orchestrator/ -run 'Change|Part|AI|Director|AnItemHeldBehind|AnItemWithoutTheMarker'`; `make check` runs them all. A change to change records needs the tests in `internal/director/changes_test.go`: a record written and read, one holding no path or process id, a request too large, and a handling read back both ways. A change to holding an item behind another factory needs the tests in `internal/director/waitsonfactory_test.go` and `internal/orchestrator/otherfactory_test.go`: held, released on live, held while unreadable, slow or on another machine, and an item without the line started while another item's check is still running. A change to the AI director needs a test in `internal/director/ai_test.go` that a tool not on the list is refused and runs nothing, and that no call is made while the pause stands.

## Known traps

- **The tool list is written in one place.** The refusal message names the tools from the same list the turn checks against; add a tool there or nowhere, and a new tool needs this part's rule 4 to still hold.
- **A turn's calls are recorded before the turn ends.** Keep each call's record written as the call returns, not at the end of the turn, or a turn cut off by a restart loses what it spent.