---
id: director-and-watch
kind: part
title: 'The director: reading every factory on this machine, listing what waits on the operator, and the watch that tells him when one stops'
supports:
    - director
covers:
    - internal/director
    - internal/cli/director.go
    - internal/cli/directorwatch.go
    - internal/cli/director_test.go
    - internal/cli/partask.go
    - internal/cli/partask_test.go
    - internal/cli/directorchanges.go
checked_at: 6cecdb594a4b884712041a010a130ee4a0dc781f
built: built
parent: overview
passages:
    - id: p7.1
      at: rules-that-must-hold/1
      words: The director acts on a factory only through
      changed: 7
    - id: p7.2
      at: rules-that-must-hold/2
      words: A factory is never shown as healthy, or
      changed: 7
    - id: p7.3
      at: rules-that-must-hold/3
      words: A factory kept in the earlier home, whose
      changed: 7
    - id: p7.4
      at: rules-that-must-hold/4
      words: The watch alerts on a state only once
      changed: 7
    - id: p7.5
      at: rules-that-must-hold/5
      words: A factory still in a state the operator
      changed: 7
    - id: p7.6
      at: rules-that-must-hold/6
      words: A message the watch could not deliver anywhere
      changed: 7
    - id: p7.7
      at: rules-that-must-hold/7
      words: alerts.json records only what the operator has already
      changed: 7
    - id: p7.8
      at: rules-that-must-hold/8
      words: No watch reading or reading command asks an
      changed: 7
    - id: p7.9
      at: rules-that-must-hold/9
      words: The director takes no decision for a factory.
      changed: 7
    - id: p7.10
      at: rules-that-must-hold/10
      words: The Slack webhook address is the operator's credential.
      changed: 7
    - id: p7.11
      at: rules-that-must-hold/11
      words: A second yoyo director start never starts a
      changed: 7
evidence:
    - name: second start moves the watch
      passage: p7.11
      kind: judgment
      names: TestDirectorStartMovesAnOlderWatchOntoItsBuildBeforeTheOneDashboard and TestASecondDirectorWatchIsRefusedNamingTheProcessHoldingIt, with directorStart in internal/cli/directorwatch.go
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:06:51.967047Z
    reason: Rule 11 said a second start is always refused, which contradicted the guide to setting up the director. At 6cecdb594a4b, directorStart moves a watch whose job launchd holds, and the one dashboard, onto the new build, and refuses otherwise. Rules 2 and 9 are only shortened, to stay within the size limit.
    outcomes:
        - passage: p7.2
          outcome: wording-only
        - passage: p7.9
          outcome: wording-only
        - passage: p7.11
          outcome: already-true
          names: second start moves the watch
    impact:
        passages:
            - passage: p7.11
              answers:
                - item: yoyodyne-47vxq
                  why: The rule now says what the code already does and what the guide to setting up the director says, so the director work loses nothing, no goal admits or refuses anything different, and no running work changes.
        follows:
            - 'Nothing to build: the code and the guide to setting up the director already do and say this.'
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-31T06:06:51.967047Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 163, for document-163.1 under the automatic approval policy
---
Part of: overview

## What the part does

This part reads every factory on the machine, each a Yoyodyne harness working on its own product, and says in one place how each stands and which decisions wait on the operator in each. It serves [the director goals](../product/director-goals.md), and [the director design](../designs/director.md) says how the whole of it is meant to work.

Today it does eight things:

- `yoyo director status` lists every project the machine home names, reads each factory through that factory's own `yoyo status --json`, and shows each in one state: not readable, kept in the earlier home, stopped, paused, stuck, working or idle, judged in that order. It shows what each state was judged from and the factory's four status lines as the factory printed them. `--json` gives the same as JSON. Each status read may take five minutes before the factory is shown as not readable, because a healthy factory with a long history can take well over a minute to answer; while one is slow, the command says on standard error every 30 seconds which factories are still being read, and reads the others meanwhile.
- `yoyo director waiting` reads every factory the same way and lists each one's entries that its own status says wait on the operator. For each it shows what it is, why it is his, and the command that takes it in that factory and the directory to type it in. Each factory's other entries, which wait on a role, are counted in one line; `--all` lists them too, each with who has to act on it, and `--json` carries every entry, each marked as his or not. It takes none of them.
- `yoyo director documents` reaches every factory the same way and shows each one's document tree byte for byte as that factory's own `yoyo document tree` prints it, with a five-minute limit for each read, the same as a status read. A factory whose tree cannot be read is shown with the reason in plain words and the others still show; one bound to no repository says it has no documents to show. `--json` carries each factory's whole `yoyo document tree --json` answer. It changes no document and copies nothing between factories.
- `yoyo director update` asks every factory at the same time, through that factory's own `yoyo update --json`, to take up its newest installed build, and asks again every 15 seconds while one is still moving, until each says it is on the newest build, refuses because it is cutting a release, or cannot move, or until `--follow` (an hour) runs out. It prints each answer as it changes and where each factory ended. A factory that cannot be reached, is on a build without `yoyo update`, or whose command fails three times in a row is shown as not asked. Each factory moves itself as it always does; `yoyo update`, in the supervisor part, only reads the supervisor's record and says how far that move has got. The director signals no process and builds or installs nothing.
- The watch, which `yoyo director start` starts in the background (or in the terminal with `--foreground`) and `yoyo director stop` ends, reads each factory five minutes after its last reading ended, or one minute after one first finding it out of Working or Idle. On macOS `start` also installs the one dashboard's own launch agent from the same binary, after moving a watch its launch agent already runs onto that binary, restarting a running one, and `stop` removes it. A reading waits 30 seconds for answers; a read still running is not cut short but runs on, up to five minutes, and a later reading takes its answer. No factory has two reads at once. A factory still being read or not yet due is left out: its entry in `alerts.json` is carried forward, so it keeps its last state and nothing is told about it, and it is Not readable only once its read passes five minutes. It tells the operator when a factory stops, pauses, gets stuck or cannot be read, when it starts working again, and when the count of decisions waiting on him in a factory grows, counting only his. It tells him by a desktop notification on macOS and by posting to a Slack incoming webhook where `config.yaml` gives one.
- A factory's own pick holds an item whose description carries a `waits-on-factory: <factory>:<item>` line until the factory named answers `yoyo item live --json` with live. The pick asks through `Reach` and `Command`, at most once a minute for each item, with 30 seconds to answer, beside its pulls rather than in them, so an item without the line is never kept waiting. Anything but live, a factory that cannot be read or is too slow, and a name carrying a machine name all leave the item held, and the reason is recorded as one more reason a pick passes ready work over, waiting on an item in another factory.
- A change that spans products is one file in `director/changes/`, holding its purpose, the agreed interface (at most 8 KiB), one part per factory by name with the item admitted or why it was declined, the order, and when and why it changed; never a part's progress or any path or process id. `Ask` files a request of at most 4 KiB through the factory's `yoyo part ask`, a report for its Lead Product Manager. `yoyo director changes` reads her handling back with `yoyo reports --json`, records it, reads each item's state with `yoyo item live --json`, and, once every earlier part has an item, reads the item with `yoyo item show --json` and files one more report where its `waits-on-factory` lines are missing.
- The AI director, on `config.yaml`'s `model` (default `claude-opus-5-5`), takes a turn that `yoyo director chat` runs for a message, or the watch starts ten minutes after a part's state changes or a factory holding one alerts or recovers. Its tools are fixed; `yoyo director status` shows spend.

The director's own files sit in `director/` at the top of the machine home: `config.yaml` (projects to leave out, the Slack webhook, and under `dashboard.people` the person bound to a token of their own for the one dashboard, which `internal/machinedash` reads and this part does not), `changes/` (the change records, with `changes.lock`), `alerts.json` (what the watch last told the operator about each factory), `watch.lease` (the one watch on the machine), `watch.log` (what the watch did), `conversation.jsonl`, `turns.jsonl`, `calls.jsonl` and `turn.lease` (one turn at a time).

## Rules that must hold

1. The director acts on a factory only through that factory's own commands. It lists factories with `yoyo project list --json`, reads each one's state with `yoyo status --json`, reads each one's document tree with `yoyo document tree` (with `--json` where its own output is JSON), and asks each to take up its newest build with `yoyo update --json`, after which the factory moves itself and the director only reports how far that move has got. For a change that spans products it files a request for a factory's part with `yoyo part ask`, reads what that factory's Lead Product Manager made of it with `yoyo reports --json`, reads the admitted item with `yoyo item show --json`, and reads whether an item is live with `yoyo item live --json`. Every command it runs in a factory is run through the one way of reaching a factory in `internal/director/reach.go`, from the binary the factory's launch agent names, with the configuration that agent names. No code here opens a factory's state directory, its tracker store, its tracker server or its documents.
2. A factory is never shown as healthy, or as having nothing waiting, on a reading that did not say so. A status command that fails, runs past five minutes, answers something that cannot be read, or answers with no standing shows the factory as not readable, with the error. A read that is slow but within its five minutes does not make the factory not readable, and no other state is shown for it: a command a person runs says on standard error which factories are still being read, and the watch keeps the state it last judged, as [section 12 of the director design](../designs/director.md) rules. A launch agent naming a binary that is not there, or no configuration, is not readable too; the factory is never read some other way instead. A document tree that cannot be read, or not within five minutes, is shown with the reason while the others still show; a factory bound to no repository says it has no documents to show. Neither is ever shown as an empty tree.
3. A factory kept in the earlier home, whose repository nothing names, is shown as that and not as a fault, with `yoyo home migrate` as what moves it. The watch tells the operator about it once and never again.
4. The watch alerts on a state only once a factory has been in it for two readings in a row, so a factory moving onto a new build is not reported as stopped. The one exception: when one factory is reported paused because its provider is not logged in, cannot be reached, or is out of usage, every other factory paused the same way on that reading is named in the same message, even on its first reading.
5. A factory still in a state the operator was told about is reminded at most every four hours. A factory that recovers is told once.
6. A message the watch could not deliver anywhere is not recorded as told, so the next reading tries again. A reading that could not read a factory's list of decisions keeps the last count it did read, so a good reading after it is not reported as growth.
7. `alerts.json` records only what the operator has already been told. Nothing waits on it and nothing is owed through it; losing it costs at most one repeated message, because every factory is read again before anything is told. The watch, holding the one lease on the machine, is its only writer, and writes it whole so an interrupted write leaves the earlier copy.
8. No watch reading or reading command asks an AI provider anything or waits on an AI director turn, so the operator is still told when every factory's provider login has lapsed.
9. The director takes no decision for a factory. It shows the factory's own words and the factory's own command for each entry, and changes no document and copies nothing between factories. The only thing it writes in a factory is a request filed through that factory's own `yoyo part ask`, a report for its Lead Product Manager. A request names another factory's item only by that factory's name and the item's identifier, and never carries that item's progress.
10. The Slack webhook address is the operator's credential. It is kept only in `config.yaml`, never shown, never written to the log, and no error the director reports quotes it.
11. A second `yoyo director start` never starts a second watch. It is refused, naming the watch's process, unless launchd holds the watch's job and `--foreground` is not given; then it moves the watch, then the one dashboard, onto the binary it was run from.

## What it connects to

- The machine home and `yoyo project list --json`: the projects on the machine and where each is bound.
- Each factory's `yoyo status --json`, read model and `yoyo document tree`, the source of every fact shown; the ownership package says who acts on each entry.
- Each factory's launch agent, naming its binary and configuration.
- The process runner, which ends a timed-out factory command's process group, and the confined writer of `alerts.json`.
- [Reading every factory](../guides/reading-every-factory.md): the director commands.
- [Changes across products and the AI director](director-changes-and-ai.md).
- [Setting up the director](../guides/setting-up-the-director.md).

## Where its code is

- `internal/director/director.go` lists the factories, reads each one's status, and holds the states and the configuration.
- `internal/director/reach.go` is the one way a factory is reached: `Reach` works out the binary, configuration and directory a factory's commands run with, from its launch agent or the director's own binary, and `Command` runs one of them under the time limit it is given, naming who it is for in `YOYO_ON_BEHALF_OF`.
- `internal/director/documents.go` reads and prints every factory's document tree.
- `internal/director/update.go` asks every factory to take up its newest build and follows each; the factory's own `yoyo update` is `internal/cli/update.go`, judged by `internal/supervise/update.go`.
- `internal/director/judge.go` decides a factory's state from its status answer.
- `internal/director/waiting.go` reads and prints the list of decisions waiting on the operator.
- `internal/director/alerts.go` decides what the watch tells and keeps `alerts.json`; `tell.go` sends each message; `watch.go` is one reading.
- `internal/director/name.go` reads and writes a factory's name, its project id with room for `@` and a machine name, which it refuses until a build reaches other machines.
- `internal/director/waitsonfactory.go` reads the `waits-on-factory` line from a description and asks another factory whether its item is live (`AskLive`); `internal/orchestrator/otherfactory.go` keeps each pick's checks, in the scheduler's memory only, and holds the item.
- `internal/director/changes.go` holds the change records; `parts.go` asks for a part and reads the answer back; `internal/cli/partask.go` is `yoyo part ask`, `directorchanges.go` is `yoyo director changes`, and `yoyo item show` is in `internal/cli/itemlive.go`.
- `internal/director/ai.go` is the AI director's turn and tools, `aiwake.go` its waking and spend; `internal/cli/directorchat.go` is `yoyo director chat`.
- `internal/director/process.go` starts a command through the process runner and finds a factory's launch agent.
- `internal/cli/director.go` and `directorwatch.go` are the commands; `onedashboard.go` installs and removes the one dashboard's launch agent beside the watch's.

## How to test it

Run `go test ./internal/director/... ./internal/cli/ -run Director`; `make check` runs both. A change to how a state is judged needs a test that an unreadable answer is still not readable. A change that runs a new command in a factory goes through `Command`: a test parses this package's source and fails if any other code runs a command directly, and another holds status and documents to reaching a factory the same way. A change to how long a read may take needs a test that a slow factory within the limit is read in full while the others are read meanwhile, for status and documents alike, and that one past the limit is not readable. A change to updating together needs a test that several factories are asked at once, so one waiting on the others' first asks is still answered, that one refusing is shown with its refusal while the others go on moving, and that the only command run in a factory is `yoyo update --json`. A change to the watch needs a test that one bad reading tells nobody, that a factory whose read is still running tells nobody and keeps its entry, that a provider pause names every factory paused that way in one message, and that an undelivered message is tried again. A change to change records needs the tests in `internal/director/changes_test.go`: a record written and read, one holding no path or process id, a request too large, and a handling read back both ways. A change to holding an item behind another factory needs the tests in `internal/director/waitsonfactory_test.go` and `internal/orchestrator/otherfactory_test.go` (`-run 'AnItemHeldBehind|AnItemWithoutTheMarker'`): held, released on live, held while unreadable, slow or on another machine, and an item without the line started while another item's check is still running.

## Known traps

- **The factory may run another build.** A status answer is read by field name and leniently; a field this build does not know is ignored. Do not make an unknown value an error, or a factory a build ahead is shown as not readable.
- **The migrate command is written out twice.** The director names `yoyo home migrate` without importing the home package, and a test holds the two to the same words.
- **A slow read outlives the reading that started it.** The watch holds each factory's read still running in its own memory only, and `Watch.Stop` ends those reads; the watch calls it before it stops or moves onto a new build, so no factory command is left behind. Keep that call on every way the watch ends.
- **Only the features above exist.** The director design has the later ones.