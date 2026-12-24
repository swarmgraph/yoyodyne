---
id: director-changes-and-ai
kind: part
title: The director's changes that span products, and the AI director that follows them
supports:
    - director
covers:
    - internal/director/changes.go
    - internal/director/changes_test.go
    - internal/director/parts.go
    - internal/director/ai.go
    - internal/director/ai_test.go
    - internal/director/aiwake.go
checked_at: 37953b9445b4631656b595ccb076b5646df02149
built: built
parent: director-and-watch
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-23T20:06:48.38043Z
    reason: Splits the changes that span products and the AI director out of the director part, which is near its size limit. This resends the handed-back part, this time listing only files inside internal/director so it does not clash with the parent's entries for the command files, and with the section on what it connects to that the first resend lacked. It was checked against main at 37953b94.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-23T20:06:48.38043Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6826, for document-6826.1 under the automatic approval policy
---
Part of: overview > director-and-watch

## What the part does

This part keeps the record of a change that spans several products, asks each factory for its part of it, and runs the AI director, which follows those changes for the operator. It sits under [the director part](director-and-watch.md), which reads every factory and runs the watch, and it serves [the director goals](../product/director-goals.md). [Section 9 of the director design](../designs/director.md) says how the AI director is meant to work.

It does three things:

- A change that spans products is one file in `director/changes/`, written under `changes.lock`. It holds the purpose, the agreed interface (at most 8 KiB), one part for each factory by name with the item admitted or why it was declined, the order the parts land in, and when and why the record changed. It never holds a part's progress, a path or a process id.
- A request for a part is filed through the factory's own `yoyo part ask` as a report for its Lead Product Manager, at most 4 KiB, the report store's own limit; a request that would be larger is refused, saying to shorten or split the part. Reading back reads her handling with `yoyo reports --json` and each item's state with `yoyo item live --json`. Once every earlier part has an item, it reads the item with `yoyo item show --json` and files one more report where the item's `waits-on-factory` lines are missing.
- The AI director takes one turn at a time, on the model `config.yaml` names (default `claude-opus-5-5`). `yoyo director chat` starts a turn for the operator's message. The watch starts one ten minutes after the first event it noticed, an event being a part's state changing or a factory holding a part of an open change starting or stopping an alert. Events in those ten minutes make one turn. With no open change, the AI director is never woken.

## Rules that must hold

1. The AI director's tools are exactly the nine in `Tools` in `ai.go`: read a factory's status, an item or a report; read, open or close a change record; ask a factory for a part; read back a change and file its follow-up; and say something to the operator. The list is fixed in the code, and nothing in the configuration reaches it. A request for any other tool is refused with the list. None of them approves anything, changes a document or a goal, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker.
2. Every tool that touches a factory runs that factory's own command through `Reach` and `Command`, as the director part's first rule requires.
3. A turn makes at most four provider calls, with at most eight tools asked for in one reply, and each tool's result is cut to 6 KiB. The operator's pause on spending is read before every call; a turn it stops ends before its next call, and the watch keeps the events for the turn after the pause is lifted.
4. A turn starts from the change records and the last 30 entries of `conversation.jsonl`, never from a provider session, so a turn cut off loses nothing a record holds. `conversation.jsonl`, `turns.jsonl` and `calls.jsonl` are only ever appended to. Each provider call is written to `calls.jsonl` as soon as it returns, with its backend, account, the model asked for and the model served, the revision of `config.yaml` it ran under, and its cost.
5. What the watch last saw of each part is held in its memory only. A restarted watch sees every part afresh and wakes only on what changes after that, so nothing is owed through a file.
6. Starting or running a turn never holds up a watch reading, as the director part's rule 8 requires.

## What it connects to

- Each factory's own commands, reached through `Reach` and `Command` in [the director part](director-and-watch.md): `yoyo part ask`, `yoyo reports --json`, `yoyo item live --json`, `yoyo item show --json` and `yoyo status --json`.
- The watch, which calls the waker after each reading with what it last told the operator.
- The provider adapter, the budget and the cost reading every factory's calls use, which `yoyo director chat` and the watch supply as the one way a turn makes a provider call, and the operator's pause on spending.
- The report store's limit on a message, which bounds a request for a part.

## Where its code is

- `internal/director/changes.go` holds the change records and their limits.
- `internal/director/parts.go` asks a factory for a part and reads the answer back.
- `internal/director/ai.go` is the AI director's turn, its tools and what each call and turn records.
- `internal/director/work.go` reads, from the factory's own status answer and nothing else, what the `factory_status` tool says a factory is working on: each run in progress or paused, and each approved change waiting to land in the merge queue or as a pull request waiting for a person, by title with its item's id.
- `internal/director/aiwake.go` notices events after each reading and starts turns.

The commands are in the director part: `yoyo part ask` in `internal/cli/partask.go`, `yoyo director changes` in `internal/cli/directorchanges.go`, and `yoyo director chat` in `internal/cli/directorchat.go`.

## How to test it

Run `go test ./internal/director/...`. A change to change records needs the tests in `changes_test.go`: a record written and read, one holding no path or process id, an interface or a request too large, and a handling read back both ways. A change to the AI director needs a test in `ai_test.go` that a tool outside the list is refused, that a turn stops at its limit of calls, and that a pause ends a turn before its next call. A change to what the `factory_status` tool says a factory is working on needs the tests in `work_test.go`: a factory with runs in progress, one with an approved change waiting to land, one with nothing running, and an answer that cannot be read never said as nothing running.

## Known traps

- **The request limit is the report store's.** `MaxRequestBytes` must equal the report store's limit on a message, and a test holds the two together; change them together or a request the director accepts is refused by the factory.