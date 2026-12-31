---
id: reading-every-factory
kind: guide
title: 'Reading every factory on this machine: director status and director waiting'
covers:
    - internal/director
    - internal/cli/director.go
    - internal/cli/directorwatch.go
checked_at: 11af8a890a220656a00ea8b11ecd9c9855364edb
built: built
parent: reading-where-things-stand
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-22T22:26:25.997613Z
    reason: The guide to reading where things stand is 62,563 bytes at commit 11af8a89, over its 61,440-byte limit, and every further piece of the director (yoyodyne-47vxq) adds a command to it. This moves its two sections on the director, 'Every factory on this machine' and 'Every decision waiting on you', into a guide of their own, word for word. The only change is that 'standing_brief above' now links to the section of the parent guide that describes it, and there is a new opening paragraph. The parent guide's revision that drops the two sections and links down to this one follows once this lands. Later director pieces add their commands here instead.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-22T22:26:25.997613Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6633, for document-6633.1 under the automatic approval policy
---
# Reading every factory on this machine: director status and director waiting

Part of: overview > status-and-factory-health > reading-where-things-stand

This guide is for an operator who runs several factories on one machine and wants to see them as a set. It answers what `yoyo director status` shows for each factory, what the director's watch tells you and when, what `yoyo director waiting` lists of the decisions waiting on you across them, what `yoyo director documents` shows of each one's document tree, how `yoyo director update` moves every factory onto its newest build, what `yoyo director changes` shows of a change that spans products, and how `yoyo director chat` talks to the AI director that coordinates such a change, and what it spends. What one factory's own `yoyo status` says is in [reading where things stand](reading-where-things-stand.md).

## Every factory on this machine: `yoyo director status`

Where one machine runs several factories, `yoyo director status` shows each
project `yoyo project list` names, less any `director/config.yaml` in the
machine home leaves out under `leave_out:`. It reads each through its own
`yoyo status --json`, run with the binary and configuration its launch agent
names, or with this binary where it has none, and never opens a factory's
state or tracker. Each factory is in one state, judged in this order: Not
readable (its read failed, took over five minutes, or its launch agent names
a missing binary or no configuration), Stopped, Paused, Stuck, then Working or
Idle. A factory's read is allowed five minutes because a healthy factory with
a long history can take well over a minute to answer. While one is slow, the
command says on standard error every 30 seconds which factories are still
being read and for how long, such as
`Still being read: calc (for 1m30s).`, and reads the others meanwhile. Its block gives the state, when it was read, why, and its four lines in
brief as it printed them (`standing_brief`, described in [what the JSON carries beside the four lines](reading-where-things-stand.md#what-the-json-carries-beside-the-four-lines)). The first line says
whether the director's watch is running. A project still kept in the
earlier home, under `products/`, is read from the repository its worktrees
belong to; where nothing names one, it is shown as Kept in the earlier home,
not Not readable, with `yoyo home migrate`.

`yoyo director start` starts the watch, kept running by the launch agent
`com.yoyodyne.director` on macOS, and the [one dashboard](#one-dashboard-for-every-factory-yoyo-director-dashboard)
beside it. One watch runs per machine. Run again while its launch agent runs
it, `yoyo director start` moves it onto the build the command is run from,
naming the process it replaced, rather than starting a second; a watch running
any other way, such as `--foreground` in a terminal, or any watch where there
is no launchd, is refused naming its process. `yoyo director stop` stops it
and removes its launch agent, so it does not start again at the next login,
and says that nothing starts it again until `yoyo director start` is run,
which installs the launch agent again. The watch reads each factory five
minutes after its last reading ended, so each factory's own tracker is not
kept busy answering it; where a reading first finds a factory Not readable,
Stopped, Paused or Stuck after Working or Idle, it reads it again one minute
later instead. A reading waits 30 seconds for the factories' answers and goes
on without a factory whose read is still running. That read goes on, up to
its five minutes, and no second read of the factory starts while it runs.
Until a factory is read again it keeps the state it was last judged in, so
you are told nothing about it meanwhile, and it is Not readable only once a
read's five minutes run out. The watch tells you in one line, such as
`calc is Stopped since 2026-12-21 06:03 PST. More: yoyo director status`,
when one is Not readable, Stopped, Paused or Stuck for two readings in a row,
so about a minute after it is first seen that way, again when it is Working
or Idle, and every four hours at most while it stays that way. A factory
that stops can go up to five minutes before the watch first sees it.
`yoyo director status` and the other commands you run still read every
factory afresh. Each factory's `yoyo status` records its tracker calls as
made for whoever asked: the director sets `YOYO_ON_BEHALF_OF` to "the
director's watch" for the watch, or to the command's name, such as
"yoyo director status", and a `yoyo status` run with nothing set records
them as "yoyo status, with no caller named". Factories paused on their provider together share one message. A
factory shown as Kept in the earlier home is told once, never reminded. It
is a desktop notification, also posted to the Slack webhook
`slack_webhook:` gives, which is never shown. Reading the factories and
telling you asks no AI provider anything, so you are still told when every
factory's provider login has lapsed; the one thing the watch does that asks a
provider is wake the AI director for an open change, below. `yoyo director
help` says more.

## One dashboard for every factory: `yoyo director dashboard`

On macOS `yoyo director start` also starts the one dashboard, one page at
`http://127.0.0.1:8760/` for every factory the director covers, kept running
by a launch agent of its own, `com.yoyodyne.director.dashboard`, logging to
`director/dashboard.log` in the machine home. It goes in this order: first
the watch is moved onto the build the command is run from, then the one
dashboard is installed from that same binary, so the two always run one
build. It moves onto a new build as the watch does: when its binary is
written over, it stops and its launch agent starts it again from the new one.
Started this way it prints no token into its log; `yoyo director dashboard
token` prints it. Run again while the one dashboard is running,
`yoyo director start` restarts it, so the process left running has read
`director/config.yaml` as it is now; a restarted one dashboard has a new
token, which each open page asks for once. The watch does not depend on it: you are told when a
factory stops whether or not the one dashboard runs. `yoyo director stop`
stops the one dashboard and removes its launch agent, along with stopping
the watch. Elsewhere than macOS nothing starts it, and `yoyo director
dashboard` is run by hand; `yoyo director help` gives its options.

While its launch agent is installed for this machine home, every factory here
whose configuration does not state `services.dashboard.serve` serves the one
dashboard alone, with no address of its own, and its supervisor moves it onto
that when the one dashboard starts and back onto its own page when
`yoyo director stop` removes it. A factory that states `serve: own` keeps its
own page, for example while its build is older than the one dashboard.
`yoyo doctor` in a factory says which it uses, and why
([serving the one dashboard](running-the-dashboard.md#serving-the-one-dashboard)).

A person's own token is what lets the page approve, decline, answer a
role's question, ask and judge a passage in a factory in that person's name; the token `yoyo director dashboard token`
prints reads every page and acts on none. For now only you may be bound.
Binding yourself takes three steps:

1. Run `yoyo director start` on the one dashboard's build first. A watch
   still on a build from before `dashboard.people` existed refuses the whole
   file, because it refuses keys it does not know, and so fails to start,
   and you stop being told when a factory stops; running
   `yoyo director start` first moves the watch onto a build that reads it.
2. Store the token, at least 64 characters, in one of two files, each readable
   only by you. For `keychain`, the file
   `services/secrets/yoyo-director-dashboard.<name>` under the machine home:
   `(umask 077 && mkdir -p <home>/services/secrets && cat > <that file>)`,
   which waits for the token to be pasted; an entry an earlier build kept in
   the login keychain is moved there as the one dashboard starts. Or in the file
   `person.<name>.token` in `services/director-dashboard/` under the machine
   home, readable only by you:
   `(umask 077 && openssl rand -hex 32 > <that file>)`.
3. Name yourself and the store in `director/config.yaml`, never the token:

   ```yaml
   dashboard:
     people:
       <name>:
         token: keychain   # or: file
   ```

The one dashboard reads `dashboard.people` again every ten seconds while it
runs, so the entry and the token take effect without a restart, in whichever
order you write them. `yoyo director start` also restarts it and says whose
own token it now accepts, such as
`the one dashboard accepts mason's own token`, or, on standard error, why it
does not, with the command that stores the token. The one dashboard's log,
`director/dashboard.log`, says the same each time what it accepts changes.
To use it, give the page your own token when it asks for one. It asks
whenever the token it holds is refused, as the shared token is after a
restart; where it still holds a token that works, clear this address's site
data in the browser so it asks again.

## Every decision waiting on you: `yoyo director waiting`

`yoyo director waiting` lists, factory by factory, the entries its own status
puts under `standing.needs_human` that wait on you: what each is, why it is
yours in the factory's own words, and the command that takes it in that
factory. Each factory's block opens with how many decisions wait on you
there, and says in one line how many of its other entries are not yours,
such as `87 other entries are not yours; yoyo director waiting --all lists
them`. `--all` lists those too, after yours, each with which role it waits
on. `--json` carries every entry, each marked by `yours`, with each
factory's counts under `yours` and `others`. A factory whose list could not
be read says so. The director takes no decision itself. When the decisions a
factory lists as yours grow, the watch tells you once, such as
`calc: 3 decisions are waiting on you, up from 1. More: yoyo director waiting`;
entries that are not yours never count toward it.

## Every factory's document tree: `yoyo director documents`

`yoyo director documents` shows, factory by factory, the document tree each
covered factory's own `yoyo document tree` prints, byte for byte, under the
factory's name, when it was read, and the directory it was read from. Each
factory is reached the same way `yoyo director status` reaches it: with the
binary and configuration its launch agent names, or with this binary where it
has none, at most four at once. Each tree read may take five minutes, the same
as a status read, because the tree check reads the history folder from Git;
while one is slow, the command says on standard error which factories are
still being read, as `yoyo director status` does.

A factory whose tree cannot be read is shown with the reason in plain words,
and the others still show: its command failed, gave no answer in five minutes,
printed nothing, or, in the `--json` form, printed something that is not
JSON. A factory on a build from before `yoyo document tree` existed is said
to be. A factory bound to no repository is shown as having no documents to
show, and one still kept in the earlier home is shown with
`yoyo home migrate`; neither is an error. `--json` carries, for each factory,
its name, when it was read, the binary it was read with, and its whole
`yoyo document tree --json` answer under `tree`, or the reason under
`unread`.

The command only shows the trees. It changes no document and no factory, and
copies nothing from one factory into another.

## Moving every factory onto its newest build: `yoyo director update`

`yoyo director update` asks every covered factory at the same time, through
its own `yoyo update --json`, to take up the newest build installed for it,
and then asks each one again every 15 seconds while it is still moving. Each
factory is reached the same way `yoyo director status` reaches it. Each
factory moves exactly as it does when a build is installed over it
([starting and stopping](starting-and-stopping.md)): its scheduler starts
nothing new, lets the runs it has in flight finish within its own limit, and
moves itself, and its supervisor moves the other parts and then itself. The
factories wind down on their own clocks, so none waits for another.

Each answer is printed as it changes, with the time, such as
`09:14:30 PST calc: Moving: moving onto build 3d3d367a1b2c: the scheduler is on build 9f8e7d6c5b4a: winding down`.
When every factory has finished, the command prints where each ended: On the
newest build; Refused, for a factory cutting a release, with its own words,
which is asked nothing more while the others go on moving; Cannot move, such
as a factory that is not running; Not asked, for one that cannot be reached,
one on a build from before `yoyo update` existed, or one whose command failed
three times in a row; or Still moving, for one still moving when `--follow`
(an hour by default) ran out, with its last answer. It exits with status 1
unless every factory is on its newest build. `--json` prints the same once at
the end, with each answer as it changes on standard error.

The director only asks. It stops and signals no process, and builds or
installs nothing for a factory: for a factory that builds its own binary, the
newest build is the one it built itself. Nothing it read is kept.

## A change that spans products: `yoyo director changes`

The director keeps one record for each change that spans several products, as
a file in `director/changes/` in the machine home. It holds the purpose, the
interface the products agreed (at most 8 KiB), one part per factory, named by
its project id, with what that part must do, which parts must be done before
it starts, the item the factory admitted for it or why it was declined, and
when and why the record changed. It keeps no copy of how a part is getting
on, and no path, binary, configuration or process of any factory: those are
read from the factory each time.

The director asks a factory for its part through that factory's own
`yoyo part ask`, which files the request as a report for its Lead Product
Manager. The request says it comes from the director and carries the purpose,
this factory's part, the interface it needs and the parts that come first. It
is at most 4 KiB; a longer one is refused before anything is run in the
factory. She admits an item or declines, as she handles any report, and
records which with the request's `admitted` or `declined`.

`yoyo director changes` lists every open change. For each part it reads her
answer back with the factory's own `yoyo reports --json` and records it, and
shows the part's state as the factory's `yoyo item live` says it: not landed,
landed and not live, live, or the check failed. Once every part an admitted
item comes after has an item of its own, it reads the item with
`yoyo item show --json`, and where the item's description lacks a
`waits-on-factory: <factory>:<item>` line for one of them, it files one more
report in that factory naming the lines to add. `--json` carries each change
record with the parts' states.

The AI director, below, opens a change and asks for each part; nothing else
does from the command line.

## Talking to the AI director: `yoyo director chat`

`yoyo director chat --message "..."` puts what you say to the AI director and
prints what it says back, then how many provider calls the turn made, on which
model, and what they cost. `--json` carries what it said and the turn's
record. The turn runs in the command itself, and waits for any turn already
running, so two never run at once.

While your `yoyo pause` stands, no turn makes a provider call: the command
says the pause stands and that `yoyo resume` lifts it, and a pause placed
during a turn stops its next call. A turn the watch wakes waits the same way,
and keeps its events for the first turn after the pause is lifted.

It runs on the model `model:` in `director/config.yaml` names, and on
`claude-opus-5-5` where it names none, through the Claude Code adapter every
factory uses, on this machine's own provider account. Each provider call is a
fresh session with no tools of the provider's own, started in an empty folder
under `director/sessions/` that is removed when it ends. A turn starts from
the factories it covers, the open change records and the conversation's last
30 entries, kept in `director/conversation.jsonl`, and may make up to four
calls: one, and one more each time it asks for tools and is handed their
results. The factories it covers are the ones `yoyo director status` shows,
read the same way once at the start of each turn: each by name with its state
and why, such as `garden: Not readable` with the error for one that cannot be
read, and the projects `leave_out:` names listed apart as not its to cover.
Asked which factories it covers, it answers from that list. A turn therefore
waits for those reads first, up to five minutes for a slow factory, as
`yoyo director status` does.

What it can do is a fixed list, and nothing in `director/config.yaml` changes
it: a file naming tools is refused when it is read.

- read a factory's state and four status lines, an item, or a report and what
  became of it, through that factory's own `yoyo status --json`,
  `yoyo item show --json` and `yoyo reports --json`. Reading a factory's
  state also says what it is working on, from the same status answer: each
  run in progress, with its step, and each run paused, and each approved
  change waiting to land, in the merge queue or as a pull request waiting for
  a person to merge it, each by its item's title with the item's id, or
  "none". Asked what a factory is working on, it names them that way;
- read the open change records, open one, or close one saying why;
- ask a factory for its part through its own `yoyo part ask`, and follow each
  part, which records what its Lead Product Manager made of the request and
  files the further report where an admitted item lacks its
  `waits-on-factory` lines;
- say something to you in the conversation.

It has no way to approve anything, change a document or goal, run an epic
command, deploy, start or stop a factory, or write a factory's tracker. Asked
to, it is told there is no such tool, and the turn records what it asked for.
When a factory declines its part, it tells you which factory and why, and
leaves whether the change goes on without it to you.

The watch wakes it too, and only for a change that is open: when a part is
admitted, declined, landed, live, or its live check failed, and when a factory
holding a part is alerted on or recovers. Whatever happens within ten minutes
of the first of these is put to it in one turn. With no change open, only your
message wakes it. What the watch last saw of each part is held in its memory,
so after the watch restarts it wakes on what changes from then on.

`yoyo director status` ends with what the AI director has spent: how many
turns it has taken and their cost in all, then each of the latest ten, with
when, what woke it, its model, its provider calls and their cost, and any
problem, such as an account out of usage or your pause. Each turn's line is
kept in `director/turns.jsonl`, and `--json` carries them under
`ai_director`. Each provider call also has a line of its own in
`director/calls.jsonl`, written as soon as the call returns: its turn, the
provider, the account it was charged to, the model asked for and the model
the provider said it served, its cost and whether the provider priced it,
and which version of `director/config.yaml` it was made under.
