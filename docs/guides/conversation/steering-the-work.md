---
id: steering-the-work
kind: guide
title: Steering the work, and directives
covers:
    - internal/chat
    - internal/directive
    - internal/intake
    - internal/backlog
checked_at: 05873d5efb9b8eb2d99bc251f31bb0408c57d626
built: built
parent: conversations
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-06T23:30:00Z
    reason: moved from docs/conversation.md into the guides folder and split by reader, so no file is over about 60 KB
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:43:19.815068Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5675, for document-5675.1 under the automatic approval policy
---

# Steering the work, and directives

Part of: overview > conversations

For an operator steering work from inside `yoyo chat`. It answers what each
slash command does, how a run started or stopped from the conversation behaves,
and how a directive you record pauses the work it touches until it is settled.

## Steering the work from the conversation

A line that begins with a slash is a command the harness carries out for you;
everything else is said to the Lead Product Manager:

```text
/status                  what is in flight, claimed, blocked, available, and done, with prices
/backlog                 the admitted work in order, and what would be pulled next
/show <id>               one bounded work item read, and what each run for it cost
/diff [id]               what a run changed, from the run's own record
/reports                 what agents reported without it stopping their work
/refresh                 re-read the repository and tracker into this conversation
/work <beads-id>         run one work item now, while you keep talking
/wait                    wait for the run this conversation started and report it
/stop [beads-id] [reason]  stop one item's run wherever it is running, and settle what it left
/hold [reason]           stop the harness starting anything more on its own; running work carries on
/release                 let the harness start work on its own again
/intake                  whether the harness may start work on its own, and why not
/stop-everything [reason]  hold intake and stop every run in flight, settling what each left
/redirect <id> <what to do differently>
/directives              what you have directed, and what still applies
/directive <what you have decided>
/directive ambiguous <what is unresolved> | <what you said>
/directive artifact <artifact> <what is unresolved> | <what changes>
/resolve <directive-id> <how it was settled>
/withdraw <directive-id> <why you no longer mean it>
/landed <document> <commit>  record a document you landed by hand as that commit, after the harness finds it there
/drop <document> <reason>    stop offering a document, whatever it waits for, and tell its author why
/terminal-setup          set this terminal up so shift-return adds a new line
/help                    the list
/exit                    end the conversation, stopping anything it is running
```

On a terminal you do not have to remember these. A slash typed on an empty
prompt lists every command under the line you are typing, each with the line
`/help` gives it, and the list is read from `/help` itself, so the two always
name the same commands. Typing more of the name narrows the list to the commands
that begin with it; up and down move the marker; Tab puts the marked name in the
line, followed by a space where the command needs something typed after it; and
return does the same for a name you have not finished, and sends one you have.
Esc puts the list away and leaves what you typed as it was, and the list stays
away until the line is empty again. A slash anywhere else in a message, or a
command brought back with up, opens nothing. On a stream that is not a terminal
there is no list, and a line is read exactly as it always was.

A slash means the same thing in `yoyo chat --message`: the harness carries the
command out and the Lead Product Manager is never asked, because it cannot carry out
a command and a turn spent trying is a turn you paid for. The four that only
mean something inside a conversation — `/work`, `/wait`, a bare `/stop`, and `/exit` with its alias `/quit`,
each of which starts or acts on a run the conversation's own process owns — are
refused there and say what to reach for instead, rather than being half carried
out by a process that is about to exit. `/stop <beads-id>` is not one of them: it
reads durable state and asks whichever process holds the run, so it means exactly
the same thing in a single message. With `--json` what the command printed
is a field of its own, so nothing reads as something the Lead Product Manager said.

`/work`, the stops, `/directive`, and your answers approving or declining what a
role proposed or wrote are each recorded as one of your hand steps, so how many
each merged change cost you can be counted; see
[counting your hand steps](../steps-only-you-can-take.md#counting-your-hand-steps).

`/backlog` shows the ordering the Lead Product Manager set, which is the one thing a
development manager pulls from: the admitted work that is not finished, in
priority order, each unready item saying what is holding it, and the item that
would be pulled next named at the end. Like `/status` it is a report rather than
an export — the first twenty entries are listed and the rest are counted, so a
long backlog says how much of itself you are not looking at, and the item that
would be pulled next is named even when it falls outside the listed part. It is
assembled from the same tracker `/status` reads rather than stored anywhere, so
it cannot drift from the priorities the Lead Product Manager actually set.

`/work` runs exactly what `yoyo run` would run — the same worktree, developer,
checks, reviewer, and integration policy — in the background, so the
conversation stays a conversation. One run at a time. `/status` reads durable
run state and the tracker, so a run another process is executing is as visible
as one started here. Every run it lists says why that item was chosen, in the
words whoever chose it recorded when the run started, and a run that recorded
nothing is named as one nothing accounts for rather than shown with the line
missing — an item running for no visible reason is the thing you most need to
see, and it is indistinguishable from work happening behind your back. A run that
is owed a continuation rather than working —
one waiting out a provider usage limit, one whose provider was stopped on time,
or one [paused for an unresolved directive](#directives-and-the-work-they-pause)
— is named as such rather than reported as progress. On a terminal a
finished run reports itself the moment it finishes, above whatever you are
typing, and rings the bell and renames the terminal window as it does, because a
conversation left in a background tab is exactly where a run finishing goes
unnoticed; the window's name is put back when the conversation ends, so it never
outlives the work it was announcing. Where the conversation is a redirected
stream there is no such moment, so it is reported at the next line, or when you
ask for `/status` or `/wait` for it.

`/stop` cancels the run, records why on the work item, and then settles what the
cancelled run left behind exactly as `yoyo reconcile` would: integrated work is
finished, and anything else becomes a durable blocker naming the branch and
worktree that were preserved. Two cases are exceptions, and both are reported as
what they are. A run that does not give up within the stop grace is reported as
still in flight rather than described as stopped. A run that reached its own
conclusion before the cancellation reached it — integrated under an automatic
policy, or finished with its worktree preserved under a `human` one, since a
successful run then promotes nothing — is reported as having finished on its
own: nothing is recorded on the item and nothing is settled, because nothing was
stopped. What separates the two is whether the harness reported a failure, not
whether anything was integrated. A run that had paused itself is not one of
these — whether it was waiting out a usage limit, had its provider stopped on
time, or stopped short for an unresolved directive — because it is owed a
continuation rather than finished, so the stop is
recorded against it, and the report says the run is preserved and continues only
if you start it again. Ending the conversation stops its run the same way,
because the process that owns the run is the one that is exiting.

`/stop <beads-id>` stops that item's run wherever it is running, including in a
process this conversation has nothing to do with, which is what stopping has to
mean once work starts without you asking for it item by item. The difference is
only in who does the cancelling. A run this process owns is cancelled here. A run
somewhere else is *asked*: the request is written beside the run, the process
working on it reads that at the run's next step and ends the run there, and
this waits for the run's own record to say so before reporting anything. So the
report is about the run rather than about the request. A run that gives up is
reported as stopped and what it left is settled exactly as above. A run that
reached its own conclusion first is reported as having finished before the stop
arrived, with nothing recorded on the item and nothing settled. And a run that
has not given up by the time the grace runs out is reported as still in flight,
stopping at its next step, with nothing it had thrown away. A step already under
way — a developer attempt or the checks — is let finish if it can within ten
minutes of the stop being asked for, because that work is already paid for and
throwing it away would leave the run needing it again; past ten minutes it is
cut short, and what the developer had written is kept on the run's branch. A run
whose checks have already passed on its change when the stop reaches it is not
cancelled at all: the change goes on to its review, and the run says the stop
arrived late. Until it takes effect, `yoyo status` shows the stop with who asked
for it and when, in your local time with the zone named, and `/status` here says
that a stop has been asked for on the run.

`/hold` is the narrower verb and the one with no equivalent before now: it stops
the harness *choosing* new work, and lets everything already running finish. It
is what you reach for when the queue looks wrong but nothing is on fire. It holds
nothing you name yourself — `/work <beads-id>` still runs an item under it, since
you placed the hold and naming something is you deciding it is the exception,
and a run you named goes on once GitHub's checks have decided —
and `/release` lets the harness choose again — as does `yoyo release` at a
terminal, which lifts the same record, for when no conversation is open. A hold
the failure-storm brake placed overnight does not need either: the brake
summons the development manager to decide it and probes the line itself if she
does not, and only a hold she escalated
[waits on you](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it). A held intake
leads `/status` with its own banner saying when it was placed, who placed it,
and why, beneath the PAUSED banner if both are active. Who placed it is on the
record rather than assumed: the harness's own failure-storm brake
([`blocked_runs_before_intake_hold`](../configuration/watching-and-waiting.md#watching-instead-of-draining))
places the same hold, and a banner that called that one yours would send you
looking for a decision you never made. Who lifted a hold is recorded too, so the
channel can say so when it announces the release. It is recorded per product, unlike
[`yoyo pause`](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it), because what a development
manager may pull is a fact about one backlog.

`/stop-everything` is the third and bluntest: it holds intake so nothing more
starts, and then stops every run in flight, settling what each leaves. The order
matters — holding first is what stops it becoming a race against the next item
being started while the last one is being stopped. It reports what became of each
run rather than what was asked of it, and one run that could not be stopped never
hides the others.

`/show` prints a bounded reading of one work item — its status, priority, parent,
dependencies, description, design, acceptance criteria, and notes — through the
same tracker capability the Lead Product Manager reads items with. What you see is
what the agent discussing it could see, which is the point: the two of you are
reading the same item rather than two accounts of it. Beneath the item it prints
what the item cost, broken down by the runs it took.

## Directives, and the work they pause

A redirection is about one item. A directive is about the product: it is
recorded for the product rather than for the agent you happened to say it to, so
it reaches every run of every item, in this process and in any other. That is
what `yoyo directive`, `/directive`, and a reply in a work item's
[Slack thread](../reporting/reporting-into-slack.md#reporting-into-slack) write, and it is the same
record every run reads before it starts, before it resumes, and before it puts a
change through the step that would integrate it. Which of the three it arrived
through changes nothing about it downstream.

Most directives are operational. They take effect from the moment they are
recorded, and nothing waits for them:

```text
/directive prefer smaller pull requests
```

Two kinds pause the work they affect, because that work would otherwise be
written and promoted against intent that is being rewritten or was never
settled. One changes a governed artifact — the brief, a goal, a design — and the
work derived from it waits until the change is decided. The other is one nobody
can act on without deciding something you did not, and the work waits until you
answer:

```text
/directive artifact docs/product/goals/v1-goals.md whether autonomy is still the goal | the autonomy goal is being rewritten
/directive ambiguous which of the two publishing behaviours I meant | do publishing differently
```

You state which kind it is rather than the harness guessing. Pausing every run
because something classified a sentence would be a worse failure than pausing
none, so the kind is yours to say, and a directive that pauses work is refused
unless it names what is unresolved: a pause nobody can name a reason for is a
pause nobody can lift.

A pause is not a cancellation. Work already under way keeps its claim, its
branch, its worktree, and its developer session, and stops before its next step —
the point before its change could be checked, judged, or promoted. Work that has
not started does not start. `yoyo reconcile` reports such a run as resumable and
leaves it exactly where it is, so nothing settles it out from under you, and the
item itself records which directive stopped it and what about that directive is
unresolved.

`/resolve <id> <how it was settled>` lifts the pause. The release is the record
changing rather than anything done to a run: the next time the item is started,
in whichever process, the same run continues from the step it stopped at.
`/directives` lists what is recorded, the active ones first and the ones that
no longer apply after them. An identifier may be shortened to any prefix that
names exactly one directive.

An operational directive has nothing to resolve — it applied from the
moment it was recorded and held nothing up — so what settles one is somebody
carrying it out. Where that means admitting work, the Lead Product Manager names the
directive as it admits the item: the item's notes record which directive it
answers and in your words, and the directive's own record is told which item it
became. `/directives` then shows it as carried out, with the identifier of the
work, so what came of a directive is readable from the record rather than from
whoever remembers. A directive you gave in a
[Slack thread](../reporting/reporting-into-slack.md#reporting-into-slack) is answered in that thread at
the same moment, tagging you, which is how a reply that turned into a work item
tells you which one.

Carrying one out does not withdraw it. A standing instruction like "prefer
smaller pull requests" is still the instruction after the work it prompted is
admitted, so it still applies and stays in the listing, now with an account of
what it produced under it.

What ends a directive is you withdrawing it, or the Lead Product Manager ending
it from her conversation, as described below.
`/withdraw <id> <why you no longer mean it>` takes it out of force: nothing is enforced against it from then on, no
run is held by it, and `/directives` stops listing it among what still applies.
It and the Lead Product Manager's two endings are the only things that end an
operational directive, which otherwise stands from the moment it is recorded
and never lapses — including one that was never an
instruction, like a question the harness read as a directive, which would
otherwise be listed as live direction and met by every run forever.

From the command line the same records are reachable, which is how a directive
you gave to an agent other than the Lead Product Manager gets written down:

```text
./bin/yoyo directive list
./bin/yoyo directive record --kind ambiguous \
  --unresolved "which of the two publishing behaviours was meant" \
  --received-by reviewer \
  "do publishing differently"
./bin/yoyo directive resolve --resolution "the second one" directive-3f2a
./bin/yoyo directive withdraw --by "Mason, at a terminal" \
  --reason "recorded in error: that was a question" directive-05d6
```

**The Lead Product Manager can end a directive too**, from her own tracker block,
so a directive she has carried into a document or a question that was recorded
as one does not wait on you to type a command. The `directive` action names the
directive by its identifier or any prefix that names exactly one, says which
ending it is, and says why:

```text
{"action":"directive","directive":"directive-e824","decision":"resolve","became":"docs/product/operating-rules.md","reason":"written into the operating rules as a standing rule"}
{"action":"directive","directive":"directive-05d6","decision":"withdraw","reason":"a question, not a direction"}
```

Apart from ending one, only you reach any of this. The Lead Product Manager owns what the queue says and the
order it is in; running, stopping, and redirecting the work itself stays yours,
so nothing it writes starts or stops anything — a reply that contains `/work` is
prose. What it does get is an account of what you had the harness do, carried
into its next turn as evidence, so the conversation keeps discussing the product
as it now is rather than as it was when the conversation opened.

A conversation is durable. It is recorded outside the repository under the
operating system's state directory, so leaving and running `yoyo chat` again
resumes the same conversation; `--new` starts a fresh one instead, which
[takes over what the recorded one had not finished](how-fresh-the-picture-is.md).
