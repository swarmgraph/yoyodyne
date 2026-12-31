---
id: what-agents-report
kind: guide
title: What agents report, and what they propose changing
covers:
    - internal/report
    - internal/amendment
checked_at: e69185dce540cc004e0de6c034d4d66672fefd06
built: built
parent: reports-and-asks
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T10:20:07.296742Z
    reason: The guide said a digest is filed at warning where it carries an objection or a blocker of the instance's own. The code (internal/report/digest.go) accepts only note or warning, refuses a digest with an objection at note, and has no blocker case; reports-and-asks says the same. The sentence now says what the code does.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T10:20:07.296742Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 112, for document-112.1 under the automatic approval policy
---
# What agents report, and what they propose changing

Part of: overview > reports-and-asks

For an operator, or a role, asking what the agents noticed while their work
succeeded and what became of it: the report pile, whom each report is for,
which build filed it, how the Lead Product Manager and the other roles handle
it, how you can tell whether the pile is draining, and how an agent proposes a
change to a document it does not own. The other reporting guides are listed in
[what comes back to you](README.md).

## What agents report, and where it reaches you

The review summary records whether the item's criteria were met and names each
standing goal the reviewer checked beside the item's own goal, with any
limitation in the evidence. A change that breaks a standing goal is refused as
a major finding naming the goal and the place it is broken, even when its own
criteria are met. That finding returns to the developer for repair within the
item's grant; it is part of the verdict, separate from the reports below.

An agent used to be able to reach you only by failing. A spent repair budget
becomes a durable blocker, a failed run is reported where you are already
looking — and everything an agent noticed while its work *succeeded* survived
only as prose in a run summary copied into an item's notes, where nothing
surfaces it. Two real examples from a single session reached the operator only
because a person happened to be reading: a reviewer's observation that the
built-in bundle's declared version had gone inert, and a developer's report that
`bd lint` could not run in its sandbox.

Every role can say such a thing without stopping: the developer, the
reviewer, and the Lead Product Manager each end what they say with one small block,
and the harness collects it. `/reports` shows you the pile, newest last, with
the twenty most recent listed and the rest counted.

`yoyo reports` shows the same pile without opening a conversation, which is what
a run finishing overnight needs: it says it reported something, and reading it
must not cost an interactive conversation with a provider behind it. It prints
the whole pile rather than the most recent twenty, because a command's output
can be paged and piped where a listing beside a conversation cannot, and
`--json` hands a script the collected records themselves. Both listings are
read-only, and both say which reports somebody has already decided about: a
report is written once and never revised, and neither of them retires one,
handles one, or decides anything at all.

```sh
./bin/yoyo reports                 # the whole pile, oldest first
./bin/yoyo reports --json          # the collected records, for triage or a script
```

A report is deliberately not a blocker, and nothing about it behaves like one.
The run carries on exactly as it would have: an approving verdict that mentions
something still approves, a developer that reports something still finishes, and
a report the harness cannot read or cannot store costs its run nothing at all —
it is named on the outcome instead, because a report nobody kept would otherwise
be silence. That is the property worth relying on, since a channel that could
cost an agent its run is one agents learn not to use.

Each collected report carries the role and the configured agent that made it,
the run or conversation it came from, the work item where there is one, a
severity — `critical`, `warning`, or `note` — and the text. That is enough
structure to filter the pile later without deciding now how it should be
filtered; an agent that judges which of its own observations are worth your
attention is a later question, and nothing here does it. The severities are
deliberately not the reviewer's `blocker`/`major`/`minor`: a finding decides
whether a change is repaired, and a report decides nothing.

### A report that says again what a standing one says

Runs in a project nobody triages tend to file the same fact again and again. So
a report a run files is kept as a repeat of a standing report, rather than as a
new one, when all of these hold:

- the standing report is in the same project and nobody has handled it;
- both name the same role, or both name none;
- the new report is no more severe than the standing one, so a critical report
  is never hidden in a count;
- the run named the standing report as the one it repeats, or the two messages
  are equal once both are lower-cased, every run of whitespace is one space, and
  each harness identifier (beginning `report-`, `run-`, `mqe-` or `exchange-`),
  hexadecimal string of 7 to 40 characters, date, time and other number is one
  marker.

The work item and the role that filed it are not compared. Every developer and
reviewer run is handed at its start the unhandled reports standing in its
project — at most ten, the most repeated first and then the newest, each with
its identifier, the role it is for, its severity and the first 160 bytes of its
message, in at most 2 KiB, saying how many more stand — and a report of its own
may name one of them with `"repeats"`. A name that was not on that list, or that
fails one of the conditions above, files the report as a new one, and the run's
closing lines say why.

A repeat is its own record, in `report-repeats.jsonl` beside the reports and the
handlings. It keeps everything the report would have — the run, item, role,
agent, build, severity, time and the whole message — and the standing report is
never edited. Reports, repeats and handlings are written under one lock, and the
check that the standing report is unhandled is made again under it, so a
handling recorded in between sends the report in as a new one. A repeat a
restart cut short is dropped when read.

`yoyo reports`, `/reports`, and a role's pass show the standing report once,
with a line under it such as `repeated 16 times, the latest by run run-… on
<item-id> at 14:02 PST on Nov 27`, in your local time; `yoyo reports
--json` carries the repeat records under the report, as `repeats`. A run's
closing lines say it repeated that report and give the new count. A handling of
the standing report covers its repeats. Reports filed before repeats were kept
are not folded together.

### A report that says again what a handled one says

A report a run files on a work item is also compared with the reports already
handled about that item: those filed on it, and those whose handling named it,
as the item answering one of the report's requests or in the handling's reason.
Only a report for the same role, or both for none, in the same project is
compared, and a report filed with no work item, such as a branch review's, is
compared with none.

- **The same thing again**, equal in plain form as above, or naming the handled
  report from the list the run was handed, at the same severity or lower, is
  kept as a repeat of the handled report, marked as filed after it was handled
  (`answered` in `yoyo reports --json`). It is not offered to any role as a new
  report. The run's closing lines say which report it repeated and what answers
  it: `answered by <item-id>, handled by the Lead Product Manager at 14:02 PST
  on Nov 27, 2026: …`, or, where the handling named no item, the start of its
  reason. The next developer or reviewer invocation on the same item by the
  same role is handed, at its start, the handled reports its earlier copies
  said again, at most five, each with what answers it, and is told not to file
  them again. The listings count such a repeat on the handled report, with
  `after it was handled` in the line under it.
- **The same thing and more**, a message whose plain form holds the handled
  one's whole and adds to it, or the same thing at a higher severity, is filed
  as a new report naming the handled one (`earlier` in `--json`). Every listing,
  and the Lead Product Manager's pass, shows under it `adds to report-…,
  already answered by <item-id>, …`, so whoever handles it reads what was
  decided before.
- **Anything else** about the item is filed as a new report, as it always was.

A report matching a report still waiting is a repeat of that one, as above;
only where none matches is it compared with the handled ones.

### Whom a report is for

A report may also name the role it is for, with `"for"` in its block: the Lead
Product Manager, the architect, the development manager, or the program
manager. That is the role whose move it asks for, and the report is that
role's whatever its severity. It is listed under that role on `yoyo status` and
the dashboard as a `report for a role` entry (`addressed-report` in `--json`,
with the report whole under `report`), and the role's next scheduled pass lists
it under `Reports addressed to you` — for the program manager, every instance's
next pass. A report that names no role is the Lead
Product Manager's, since she handles the pile; a critical one is listed under
her by name as well as reaching her pass at once. Either way it leaves the list
when a handling of it is recorded.

### A step only you can take in a named epic

An item joins or leaves an epic you named only by `yoyo epic add` or
`yoyo epic remove`, which only you, or your assistant, run. A role that owes a
step for a member and has decided that one of those commands is what is left
files a report naming no role, with `"epic"` naming the epic and
`"epic_command"` holding the whole command, such as
`yoyo epic remove <epic> <item> --words "why"` with every part written out. The
harness refuses that entry where the command is not an add or remove, names
another epic, still carries a placeholder such as `<text>`, or the report names
a role. `yoyo status` and the dashboard then show the member as waiting on you,
quoting the command, when it was asked and the report, and no further pass of
that role starts for it. It goes back to the role when you run the command, when
the role files a newer such report about the epic that does not name the member,
or when the Lead Product Manager records what became of the report. A reply
that only quotes the command moves nothing.

Where more than ten wait on a role, its pass lists the ones its passes have been
shown least often first, so a new report is not kept off the list by old ones.
Where a report names a work item the pass lists as waiting in the role's
conversation, or a work item the architect's needs-design pass lists, it is
shown again under that item. Every pass records which of these reports it was
shown, and its closing account says for each one what it decided (`"decision"`) or why it left it for now
(`"left"`), under `"reports"`. A pass whose account says neither about a report
it was shown has that written on its record, which `yoyo sweeps` shows. Once
three of the role's passes have done that, the report's entry on `yoyo status`
and the dashboard says so, with when the latest of those passes started in your
local time (`passed_over` in `--json`):

> report-…, a warning report from the Lead Product Manager about
> <item-id>: … — 3 of the architect's passes were shown it and
> recorded neither a decision about it nor that they left it, the latest
> starting <date> 18:07 PST

The architect, the development manager, or a program manager, when a report
is addressed to its role, records that handling itself once it has acted on the
report or decided nothing is to be done, with the same `handle` action the Lead
Product Manager uses and the same mapping of each request to
the item that covers it, an admission, or a reason it is declined. The handling
names the role that recorded it, and the report is then offered neither to that
role nor to the Lead Product Manager again. A program manager records its own
handlings as the development manager and the architect do: any instance may
handle a report addressed to the program manager role, whichever lane the item
it names is in, because a report is addressed to the role and not to a lane,
and the handling also names the instance that recorded it. A role other than
hers may handle only a report addressed to it by name: one addressed to another
role, or to none, is refused and nothing is recorded.

A report is never addressed to you, and a critical report is never shown to you
as needing your hand. A critical one still reaches the channel, so you see it,
and it says whose it is:

> :rotating_light: Critical — Noticed while watching the line, about
> <item-id>: Four ready P0 fixes have no run. Next: the development manager's — the report is addressed to the
> development manager and is with that role, not the operator; a handling of
> the report records what became of it.

Only a handling of a report can make it yours — the Lead Product Manager's of
any report, or the architect's or the development manager's of one addressed to
it — and only for a reason on your closed list: see
[a finding that needs your hand](slack-messages-that-need-you.md#a-finding-that-needs-your-hand).

### Which build a report is about

A report is a claim about the build that filed it, not about the tree as it is
when you read it. So each one also carries the harness revision its invocation
executed: a run's report carries the build that run's record pins — the same one
`yoyo status <id>` prints on the run's `ran under ... harness ...` line — a
conversation's report carries the build holding the conversation, a branch
review's the build that made the review, and an exchange's escalation the build
its latest round ran under. Without it a report about a defect fixed since reads
exactly like one about a live defect, and a defect already fixed gets admitted
as fresh work, costing a run to find the fix already on main.

Every listing prints the build beside the run, and says how far it is behind the
target branch's tip:

```text
  !  report-… [warning] <time> from the developer on <item-1> (No run's invariant delivery names the invariants README as an unreadable invariant) (run-…, build 0123456789ab, 31 change(s) behind the target branch)
     report-… [note] <time> from the reviewer on <item-2> (A docket entry names the open publication and how to arm it, …) (run-…, build fedcba987654, the target branch's tip)
     report-… [note] <time> from the developer on <item-3> (The invariant loader skips the directory README, as everything else already documents) (run-…, no build recorded)
```

`yoyo reports` and `/reports` print it that way, each item
[with its priority, labels, and title](names-and-wording.md#every-work-item-with-its-priority-labels-and-title), and the reports carried into
the Lead Product Manager's turn are printed the same way, with the instruction to
check whether a fix has landed before admitting work from a report whose build
is behind. A build behind the tip is not a verdict. It says the fix may already
be there and is worth checking, and the report's own run is where to start. The
count is the one the channel uses for a watch session's build: the commits the
product's checkout holds past the build, counted by Git (`rev-list --count
<build>..HEAD`), where HEAD is the target branch every run is written against.
`yoyo reports --json` carries it as data, under `builds`, keyed by the build.

Reports filed before reports carried a build have none, and neither does one
filed by a binary that recorded no revision of its own. Both say `no build
recorded` rather than being read as current. A build the product's repository
does not hold is not counted either: the builds are the harness's own revisions,
so the count means something only where the product is the harness's own source,
and nothing assumes that. Such a report says its build was `not counted against
the target branch`, and the listing says why once, under the reports.

The severity is the one recorded signal of importance, so every surface that
shows you a report renders it rather than merely printing the word. In a listing
it is a mark in the column before the identifier — `!!` for critical, `!` for
warning, nothing for a note — and a colour where the terminal permits one, red
and bold for critical and orange for warning. The mark is the part that always
holds: piped to a file, read under `NO_COLOR`, or shown on a terminal that says
it is `dumb`, a critical report still does not read like a note. `--json` carries
none of it, because there the severity is a field.

A run's closing lines carry the same signal without listing the pile. Instead of
"reported 3 thing(s)" they say how many of what and mark themselves by the worst
of them — `!! reported 3 thing(s) without stopping the run (critical 1, note 2)`
— which is the difference between a line an operator can skip and one they
cannot. What became of a report is printed under it undressed, whatever it was
filed at: a plain line beneath a loud one is what says somebody has already dealt
with that one.

Volume is the risk this design has, and the answer to it is in the role
contracts rather than in a filter. Every contract says what merits a report — a
risk worked around, an assumption that may not hold, a defect or a stale
document outside the assigned work, something in the environment that stopped a
check being run — and says plainly that most replies should carry none, because
a channel full of routine observations is worse than nothing: it looks like
coverage. That guidance is in Go, alongside the rest of each contract, so no
persona can loosen it.

The pile lives outside the repository under the operating system's state
directory, beside the run and conversation records rather than among them. It
outlives them: a run is settled and its worktree and branch are removed, and
what it reported is still there for you to read.

One entry in the pile is filed by the harness rather than by an agent: an
[inter-role ask exchange](../conversation/the-other-agents.md#roles-asking-each-other-things) that reached the
round limit it was opened with closes as unresolved and escalates itself here, at
`warning` severity, naming the two roles, the question, the rounds it spent, and
what it cost. It is a report rather than a blocker for the same reason everything
else here is — nothing was stopped, and two roles simply did not settle something
one of them needed — and it is filed at all because an exchange that ended in a
silent limit is exactly the failure nobody would otherwise see.


### Who reads them, and what became of each one

A report that only you can read is a report that reaches triage when you happen
to be reading. That was the whole of it until recently — you read the channel,
noticed something, and repeated it to the Lead Product Manager yourself — which routes
an agent's escalation through you rather than through the role the goals put in
front of it. The Lead Product Manager could not have read the pile if it wanted to:
its evidence is the specifications, Beads state, and the documentation of what
ships, and the pile is none of those.

So the reports nobody has decided about are carried into its conversation, the
way changes proposed to its documents already are. Each names itself, the role
and agent that filed it, the work item where there was one, the run or
conversation it came out of, and
[the build that filed it and how far that build is behind](#which-build-a-report-is-about).
That is enough to act on without going and fetching anything, including
checking whether a fix has already landed before work is admitted.

They arrive as a walk through the pile rather than as its worst slice. The
conversation carries a durable position in the order the pile was filed; a turn
is offered what that position has not passed, oldest first, and the position
advances over what was actually shown, so the next turn resumes rather than
starting over. Anything filed at `critical` jumps the walk, because something
already costing somebody has to be read today rather than when the walk reaches
it.

**A critical report does not wait for a turn to come round.** The pull after it
is filed — within a minute on a watching session — the harness wakes the Lead
Product Manager for it as a turn of its own: a firing of her report task out of
its cadence, ahead of anything else her own cadence has due, with the critical
report in the message rather than somewhere in the pile. It holds her
conversation and nobody else's, so other roles' passes are taken beside it; and
where every firing a session takes at once is in flight, a pass that fell due
before the report was filed goes first — a missed pass reported at critical
cannot wake her into the place of the pass it was about. Each critical is
delivered that way once, and the pass records which it carried. From then on the
pass holds her to it: an account that says the pass is complete while any
critical it was shown — in that message, or carried into a turn ahead of the
walk — stands unhandled is refused as complete, naming the reports, and she is
asked for another turn; a pass that spends every turn without handling it is
recorded as partial. A critical is ended the way every report is, by a
handling, and one that has already resolved is handled by saying so. Her own
critical reports are not delivered back to her this way, because she filed them
in the conversation it would go into. It needs a task that wakes her — the one
[working the pile on a cadence](#whether-the-pile-is-draining) is — and a
project with none delivers a critical to her only in the next conversation
somebody opens, as it did before.

Without that, a critical report shown at the head of a pass's slice could be
passed over while the pass handled other reports, and wait for hours.

A program manager's warnings and notes have a softer version of the same
guarantee. One that has stood unhandled through two of her passes is named on
the next pass's message under **Overdue reports**, with how many passes it has
stood through, so a report about a whole lane cannot sit behind a pass that
keeps choosing others.

The overdue list previews at most 240 bytes of each message after joining
whitespace. Every cut is declared beside the preview, with the full message's
size in bytes. A role can read that report, or a report cited inside another
report, in the same turn through its existing tracker block:

```yoyodyne-tracker
{"actions":[{"action":"read","report":"report-00000000000000000000000000000001"}]}
```

On a report read, `report` replaces the work item's `id`; the two cannot be
given together. The harness reads the existing report store, records the
request and its result like other reads, and returns the whole message before
the role finishes answering. Messages are limited to 4 KiB when filed, and the
result uses the same 8 KiB bound as an item read: the message is kept whole,
with any cut to its attribution declared. The existing action-count and round
limits still apply. A handled report remains readable, and an identifier the
store does not hold is refused with that reason. Reading changes no report's
handling and no work item's state.

That ordering is the difference between a bound and a bottleneck, and this
project learned it the expensive way. Delivering the worst ten of a worst-first
listing takes the same ten every turn until somebody decides about one of them,
so everything filed behind them is invisible however long it waits: 564 of 1313
reports sat unhandled with the oldest three weeks old, while every turn showed a
full listing and a reviewer's report of a real defect aged in the pile with it.

The bound itself is still a bound — a pile nobody has worked through must not
become the whole of a turn — but it scales with the pile. A turn carries ten
while the pile is shallow and forty while it is deeper than fifty, and either
way it is cut to a fixed number of bytes, so what a turn actually holds is
limited by size rather than by a count. Whatever is not carried is counted, and
the count is of the whole unhandled pile: a role told the pile is five hundred
deep works at it differently from one told it is twelve.

Deciding what becomes of one is a product decision and it is the Lead Product
Manager's: work to admit, a proposal to put to you, a concern to raise, or
nothing at all — a report that asks for nothing is handled by saying so. It
records the decision with a `handle` action, the same bounded, recorded mechanism
it acts on the queue through, and that record is the only thing that takes a
report out of the pile. A report it read and did not handle is not listed again
on that conversation's ordinary turns; it comes back at the start of the
conversation's next recurring pass, and to any new conversation. Each turn's
closing lines count the reports the conversation has not been shown yet apart
from those it was shown and left undecided, and name the second kind, so a
pass is told it has more only when its next turn will carry some. The architect,
the development manager, and the program manager have the action too, but only
for the reports addressed to them by name (see
[whom a report is for](#whom-a-report-is-for)); none of them is shown the pile.

What is recorded is a second file beside the pile rather than a change to it. The
report stays exactly as its author wrote it — that is what makes the pile evidence
rather than a worklist somebody has been editing — and the handling beside it
carries who decided, when, in which conversation, and why. Deciding twice is two
records and the later one is what is read. There is no vocabulary of outcomes:
"admitted as <item-id>", "already fixed", "not worth doing" are the same fact to
everything that reads this, and the reason says which.

The one structure a handling does carry is for a report handled as covered by
work. A report can ask for two things, and a reason naming one covering item
answers for both whether that item covers both or not, so the half the item
does not cover lapses silently. So such a handling lists the report's
requests in `requests`, and gives each exactly one answer: `covered_by` names the
item that already covers it, `admitted` names a creation earlier in the same
block that admits it, and `declined` says why nothing is being done. A request
with no answer refuses that handling, and the refusal quotes the request; so
does a reason that says "covered by" an item with no mapping beside it, and an
`admitted` naming a title no earlier creation in the block carries. The rest of
the block is carried out. An
admission the block asked for that did not happen fails the handling, and the
report stays in the pile. The harness notes on every item that answers a request
which of the report's requests it answers, and records the mapping on the
handling — with each admission by the identifier it was assigned — so the
development manager or a program manager can check later that each covering item
actually covered what it was said to.

One handling is not a closing. A report whose answer is a change only you can
make by hand — a file the harness may not write, a credential, a workspace
setting — is handled with `"needs": "operator"`, `"operator_reason"` naming
which reason on your closed list it is, and a reason saying what you have to
do. The closed list has seven reasons, and the harness accepts no other:

- `fundamental-intent`: a change to what the goals admit or refuse;
- `credential`: a credential or account only a person holds;
- `repository-setting`: a forge or repository setting the harness's token
  cannot change;
- `protected-file`: a file beyond every grant, such as Claude Code's settings
  files or a role definition in the `roles` folder under `.yoyodyne`;
- `human-gate`: a step the work item reserves for a person;
- `own-hold`: lifting a hold or pause you placed yourself, or, while epic mode
  is on, an act only your epic command makes, such as adding work to an epic you
  named;
- `diverged-history`: saying which history is right when a target branch has
  diverged from the forge.

A handling that names you for anything else is refused, records nothing, and
names the rung to use instead: a report whose remedy is a role's stays that
role's, whatever its severity, and an acknowledgement is not a reason. A
handling under `credential` also says which with `"credential"`:
`{"needs": "secret" or "account", "what": "..."}`, naming the password, token,
key, or account only you hold; one that says nothing is refused, because the
harness cannot tell that from access a role merely lacks. A check that needs
only to read an outside system — a ticket tracker, a service that switches features on and off,
another repository — is never yours: a role could do it with read access, so
the Lead Product Manager handles it with
`"missing_capability": {"role": "...", "system": "..."}` instead, which records
it as a capability the harness lacks, keeps it off your list, and leaves it
with her as a defect to admit. The architect and the development manager may
not record one, because a report they handle is not offered to her; they file a
report addressed to her about it instead. A handling that does name you is [a finding that needs your hand](slack-messages-that-need-you.md#a-finding-that-needs-your-hand):
said to you once, directly, and named on `yoyo status` until a later handling of
the same report records the change made. A report whose answer is the
handling role's own decision that only your keyboard can carry out — a
configuration value it decided for `.yoyodyne/config.yaml` — is handled with
`"hand": "operational-configuration"` instead: it is said to you the same way,
but it stays that role's, listed under **A role's decision that needs your hand**
rather than as yours to decide. It is a field the harness reads rather
than a sentence in the reason, because a sentence is what six such reports were
for a month. A report filed at `critical` is the same kind of finding on its
own, until somebody handles it. A report handled as yours counts as handled and
is not offered to any role again. So the Lead Product Manager's turns list every
finding handed to you, each with its identifier, until it is recorded done, and
the architect's and the development manager's turns list the ones that role
recorded itself. Tell her, or the role that recorded it, when the change is
made, and that role handles the same report once more, without `needs`.

For a [repeatedly failing product pass](../supervisor-passes.md#the-supervisors-maintenance-pass),
the handling also requires `person_only` with a closed reason, a specific
target, and the exact physical step. For example:

```json
{"action":"handle","report":"report-id","needs":"operator","reason":"a provider-refused settings file needs changing","person_only":{"reason":"protected-file","target":".claude/settings.json","step":"add the notes-writer hook to .claude/settings.json by hand"}}
```

The reasons `person_only` permits are `credential`, `repository-setting`,
and `protected-file`. Name the credential or login (and give `"credential"`
beside it, as for any handling under that reason), the setting only a person can
change, or the file; a protected file must be a provider-refused settings file
or in the `roles` folder under `.yoyodyne`. An ordinary repair or delegated decision has no
person-only reason. The ownership resolver validates this account before
naming the operator, and the report retains the exact step. Handling the
report does not clear a product-pass finding; the affected pass must succeed.

Where the decision is work, the admission can name the report it came from, and
the item then records it. That citation is not bookkeeping: it is what a later
admission citing the same report is checked against, and where one is found
nothing is created and the result names the item that report already produced.
Without it, one report can be admitted twice, the second after the first has
landed, and cost a run that cannot succeed — see [the conversation](../conversation/the-conversation.md) for what else
a creation is refused for.

That is what `/reports` and `yoyo reports` are showing you when they count the
unhandled ones and print what was decided under the rest, with each mapped
request and what answered it on a line of its own. It is also the honest
limit of it: the harness carries reports to the role that decides, and nothing
here judges whether it decided well.

### A program manager's digest

A [program manager](../../designs/program-manager.md) files nothing per finding.
Everything one of its passes has to say outside its lane goes to the Lead
Product Manager as **one digest per pass**. It is an ordinary report in the same
pile: it arrives in her walk of the pile beside every other report, and she
decides it with the same `handle` action. What makes it a digest is its fixed
shape, so a run of them reads alike:

- the lane and the pass, which the harness stamps rather than the instance;
- the items the pass admitted in its lane;
- each request outside the lane: the work, the goal it would serve, the
  recommended priority, and why;
- each objection to a new admission: the item and the concern;
- one line for each repeated stop cause the pass counted, naming the report that
  already stands for it, where the pass counted any;
- the instance's open requests from earlier passes, restated by id rather than
  repeated.

The instance writes it as one entry of its report block, with a `digest` in
place of the message:

```text
{"reports":[{"severity":"warning","digest":{"admissions":["<item-1>"],
 "requests":[{"work":"a check on the build cache","goal":"Run development nearly autonomously.","priority":1,"why":"three runs stopped on it"}],
 "objections":[{"item":"<item-2>","concern":"it repeats <item-3>"}],
 "stop_causes":["check-time-limit/bound/checking: 4 stops, report report-…"],
 "open_requests":["report-…"]}}]}
```

The pile shows it as text, so `yoyo reports`, `/reports`, and the walk read it
without knowing it is a digest:

```text
  !  report-… [warning] <time> from the factory-flow (program-manager) (…)
      Digest of the lane "factory-flow", from pass factory-flow#12.
      Admitted in the lane this pass: <item-1>.
      Requests outside the lane:
      - a check on the build cache — would serve: Run development nearly autonomously.; recommended priority 1; why: three runs stopped on it
      Objections to new admissions:
      - <item-2>: it repeats <item-3>
      Repeated stop causes:
      - check-time-limit/bound/checking: 4 stops, report report-…
      Open requests from earlier passes: report-….
```

`yoyo reports --json` carries the shape itself under `digest`.

A digest is filed at `note`, or at `warning` where it carries an objection; one
that carries an objection is refused at `note`. It is never `critical`, because
something already costing somebody is a report of its own. A pass with nothing
to say files no digest, and a digest with nothing in it is refused. So is a reply
carrying two, a second digest in a pass that already filed one, a digest from a
turn no pass woke, and a digest that does not hold to the shape. Each list holds
at most 20 entries. A refused digest is not filed; anything else in the same
report block still is. The reason is written on the pass's record, which `yoyo
sweeps` reads, and the instance is told on its next turn.

Only a program manager may file one. A digest in any other role's report block
is refused as that report is collected.

### Whether the pile is draining

Neither the walk nor the bound is worth anything if nobody talks to the Lead Product
Manager, and nothing in the harness talks to it on your behalf unless you have
said it should. **The pile is worked on a cadence only once you configure a
recurring task to do it**, the way the development manager's sweep is
configured; the harness ships the task as a commented example in the file `yoyo
init` writes and enables nothing by itself, because which roles are woken and
how often is a project's judgement rather than a release's.
[Working the report pile on a cadence](../configuration/recurring-tasks.md#working-the-report-pile-on-a-cadence)
is the entry and what it should say. A project that has not added it works the
pile only when somebody opens a conversation with the Lead Product Manager, which for
a pile of hundreds is not often enough — that is the state this project was in
when 564 of 1313 reports were unhandled with the oldest three weeks old.

Once the task is configured, nothing about the turns it takes is special — the
same persona, the same authority, the same `handle` action — and what each pass
decided is on the record twice over, as a handling beside each report and as the
pass's own durable account in `yoyo sweeps`.

**A finding has to leave a trace outside the pass's account.** The account in
`yoyo sweeps` is read by a person; the role never reads it back, and its
conversation is compacted. So a pass of any role that reports findings has to
leave, on the same pass, at least one of four traces: a memory written, its lane
report changed where it keeps one, a report filed, or work admitted. Every sweep
and pass message says so. After each pass the harness reads whether the account
reported findings of the role's own — the forge's open pull requests the harness
lists on a development manager's pass are not hers — and whether any of the four
happened. A pass that found something and left none is recorded as untraced:
`yoyo sweeps` marks it `UNTRACED`, and `--json` carries `untraced` beside the
traces it counted, `saved`, `reports_filed`, and `admitted`. The task's next pass
that takes a turn is told which findings they were, so the role can leave the
trace then, and until that pass the untraced pass is an entry on the attention
line with the role as the one to move, under `Waiting on the development
manager` or whichever role's pass it was. It asks nothing of a person. The
dashboard's [problems section](../reading-the-dashboard-page.md#what-the-page-presents) shows it as a
broken entry with the role as the one to move.

**The Lead Product Manager's sweep report carries its audit of closed work.**
Her sweep checks the work closed since its last pass against the standing goals
([the guide on reading what the recurring tasks found](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)
says what it is handed and how it corrects a violation), and its durable report
says what the audit found, item by item. `yoyo sweeps` shows how many closed
items the pass audited, then one line for each — `BROKEN` or `MET`, the item,
and the standing goals it was checked against — with where a broken goal is
broken under it, and the correction admitted for it (`corrected by …`) or that
it is deferred to a later pass because this one had already admitted its three.
`--json` carries the same under `audits` on the pass's account, each with its
`item`, `goals`, `finding`, `detail`, and `correction` or `deferred`. A
correction the audit admitted is also among the pass's `admitted` work, which is
the trace the finding leaves outside the account. A program manager instance
whose lane is a standing goal reports its own audits the same way on its passes,
and those are the audits her sweep is handed rather than repeating.

**A factory stall is reported by the harness itself.** When no work has been
pulled and no recurring pass has succeeded for longer than
`execution.factory_stall_after`, the supervisor files a critical report in the
harness's own voice, naming how long, the last success, and what each pass
failed on; it files it once per stall, and files a note when a pull or a
successful pass ends it. While the stall stands it is an entry on the attention
line with the harness as the one to move. It is read by the supervisor rather
than by any role's pass because the roles that would notice are the ones
failing — see [saying when the factory has
stalled](../configuration/configuration-services.md#saying-when-the-factory-has-stalled). The
dashboard's problems section shows it too, as a stalled entry.

Whether it is keeping up, or whether there is no cadence at all, is a question
about a week rather than about a moment, so every listing of the pile leads with
the two numbers that answer it:

```text
reports: 564 of 1313 collected report(s) are unhandled, the oldest filed 22d ago, 3 of them critical
```

Where any unhandled report was filed at `critical`, the line counts them in
place of naming the worst severity, because each one is somebody having to act
and "worst critical" reads the same for one as for five. Every number on it
comes from one derivation, so the terminal and the channel cannot disagree
about them. While any report stands unhandled, `yoyo status` and the dashboard
also show the count for each addressee (described below), whether or not the
pile is draining. Once the oldest undecided report has been waiting more
than a week the pile is named on `yoyo status`'s "needs a human" line as the
Lead Product Manager's, and reports that no pass reads at all are named there
at once (see [a report always reaches a
reader](#a-report-always-reaches-a-reader-and-none-is-lost-to-a-refusal)). That line is what
catches both failures a single reading cannot tell apart: a cadence that has
stopped keeping up, and no cadence configured at all. The queue of proposed
amendments has the same line as a sibling, on the same threshold and for the
same reason — see [working the amendment queue on a
cadence](../configuration/recurring-tasks.md#working-the-amendment-queue-on-a-cadence).

**`yoyo status` counts the unhandled reports for each addressee, and says
which no pass reads.** Whenever any report stands unhandled, it prints one line
under the four, in every project:

```text
reports: 34 unhandled (development manager 27, Lead Product Manager 4, no role named 3); no pass reads them; read them with yoyo reports
```

The total, and the number critical where any is, come from the same count as
the opening line of `yoyo reports`, so the two cannot disagree. A report that
named no role is counted under "no role named" rather than in the Lead Product
Manager's figure, so the figures match what the runs filed. A pass reads an
addressee's reports when an enabled recurring task in the project's
configuration is for the role that handles them; the Lead Product Manager
handles the reports naming no role and the reports for a program manager. Where
no addressee's reports are read the line says "no pass reads them", where only
some are not it names those ("no pass reads those for the Lead Product Manager
or those naming no role"), and where all are read that part is left out. With
nothing unhandled there is no line. `yoyo status --json` carries the count for
each addressee under `standing.reports.addressees`, each with `role` (absent
for no role named), `unhandled`, `critical`, and `read`, and the line itself as
`standing.reports_says`; the dashboard shows the same line and figures in its
section of reports not yet handled ([design](../../designs/reports-nobody-reads.md)).

### A report always reaches a reader, and none is lost to a refusal

A report is accepted whether or not any pass will read it, and the role it
names is kept as written. Who reads it is worked out from the configuration
each time reports are listed, and nothing about it is written on the report,
so enabling a pass later sends the reports already waiting to it.

- **Where the Lead Product Manager's pass runs**, a report for a role no pass
  reads here is shown to her with the others, with the line `Addressed to the
  development manager, a role no pass reads here, so it is yours to handle as
  you handle a report naming no role.` She handles it as she handles a report
  naming no role.
- **Where no pass runs at all, hers included**, the line of things needing a
  person on `yoyo status` names these reports at once, without waiting for the
  oldest to be a week old:

  ```text
  3 unhandled report(s) that no pass reads here, the Lead Product Manager's included (development manager 2, no role named 1); read them with yoyo reports
  ```

  `--json` marks that entry with `unread_reports`, and each addressee under
  `standing.reports.addressees` with `reaches_no_pass`. The run that filed each
  such report prints it whole when it ends, with its severity and the role it
  is for, and writes the same text into the work item's notes.

A report is refused only for what the harness cannot accept as written: a
message past the 4096-byte limit, a severity not on the list, a `"for"` that
is not one of the roles above, or an `"epic_command"` the section above does
not accept. One entry refused no longer costs the entries
beside it in a developer's or reviewer's block. Each refusal is said in the
run's closing lines, with what was wrong and that what it said is kept, and the
message is copied, cut to 4096 bytes with the cut said, into what the run
prints when it ends and into the work item's notes:

```text
a developer report was refused: for "operator" must be one of [product-manager architect development-manager program-manager]; a report is never addressed to the operator; what it said is kept in this run's summary and in the work item's notes
Reports this run filed that no pass reads here, the Lead Product Manager's included; nobody but a person will read them:
- warning report report-…, for the development manager, which no pass reads here: the test server is left running after the suite
Reports this run gave that were refused, kept here so what they said is not lost:
- refused note report from the developer, for "operator": the temporary folder is refused
```

`yoyo run`, `yoyo review`, and a run reported in a conversation print that
block after the outcome, the reports no pass reads first and the refused
messages after them; `--json` carries them as `unread_reports` and
`refused_reports`. A conversation's own report block is still refused whole
when any entry in it is refused.

## What agents propose changing, and who decides

The canonical documents each belong to one role, and that boundary is enforced
rather than asked for. A role that meets it and has nothing else to say has two
moves left, both bad: build against intent it believes is wrong, or edit the
document anyway. So it has a third — it proposes the change, in one small block
like the report block, and the harness carries it to the role that owns the
document, which decides it, and tells you. A developer proposes from a run, being
the role that meets the boundary while implementing against a document. The Lead
Product Manager and a program manager propose from a conversation, which is also
how an edit you ask her for to a document that is not hers reaches its owner. The
reviewer says what is wrong with a change as a finding instead.

```sh
yoyo amendment list                       # what is waiting to be decided, and approved changes not yet written
yoyo amendment show <id>                  # one proposal and what became of it
yoyo amendment approve <id> --reason ...  # record the change as authorized
yoyo amendment decline <id> --reason ...  # turn it down, keeping why
```

Who is being asked follows from the document rather than from anything the agent
says: the harness resolves the artifact it names to its kind, and the kind to its
owner. A proposal about a document nobody records is refused, because there is
nobody to decide it, and a proposal from the role that owns the document is
refused too — that role amends it.

**A proposal is never a deferred edit.** It carries what should become true and
why, not replacement prose, and nothing in one ever reaches the document —
approved or not. Approving records that the owner's authority came down in
favour of the change; the change is then made by the owner, in the document, in
a revision recorded under that role. That is what keeps this from becoming the
slow path by which a downstream role redefines upstream intent: the only thing a
proposal can produce on its own is a decision.

Like a report, it costs the run nothing. The run integrates exactly as it would
have, and a proposal the harness cannot read or cannot keep is named on the
outcome rather than failing the attempt it arrived with. It is durable in the
same place and for the same reason: the run that argued the design was wrong is
long finished before anybody decides what to do about it. A developer that makes
the same argument again on a repair attempt raises one proposal rather than one
per attempt.

That naming reaches the agent as well as you **when the same role is invoked
again on the same run**, and reaches you alone when it is not. A refusal used to
reach you alone in every case, which is how a developer whose proposal named a
document nobody records went on to write into a checked-in file that it had
raised one — a false claim durable in prose, which only `yoyo amendment list`
disproved. So, in a run, the refusal is carried on the run's own state, tagged with the role
that proposed it, and that role's next invocation on the run — a repair attempt,
a continuation triage granted, the re-ask an interim reply earns — opens with it
in the harness's own words: nothing was recorded, nobody was asked, do not
describe it as raised, take the claim back out of anything already written, and
propose it again if it is still worth proposing. That role's next reply spends
it, so a refusal is carried once and no further, and it is never shown to a role
that did not earn it. The developer is the only role whose run reply is read for
the block, so in a run it is the only one this happens to.

**A role proposing from a conversation is told there.** A proposal refused, or
joined to one already waiting, is said to the role in the same message, up to
twice in one message and at the start of its next turn after that. One recorded
is said with its identifier, in the same message where the harness is already
answering the role and otherwise at the start of its next turn; a block that
could not be read at all is said at the same point. You see each of them in the
conversation as it happens. A proposal that asks for what one of the
same role's own undecided proposals already asks for joins that one instead of
adding a second; [proposing a change to a document you do not
own](../configuration/protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own)
says how the two are compared, and how the role keeps both where they differ.

The condition on a run matters because the ordinary run fails it: a developer invoked
once, whose only reply carried the refused block, is asked nothing afterwards and
is never told. The harness cannot read the block before the reply that carries
it, and there is no later invocation to open with the refusal. What covers that
run is the contract rather than the carry-back — every developer is told in
advance that writing the block is not the proposal being recorded, that the
harness can only answer after the reply, and that nothing it writes may therefore
claim a proposal has been raised. The carry-back repairs a claim the contract did
not stop; the contract is what stops it where nothing can carry anything back.

**What could not be kept is on the run's record, not only on the outcome.** A
proposal the harness could not read or record, and a report it could not read or
collect, are each written onto the run's state in the harness's own words —
`amendment_problem` and `report_problem`, the same two fields the outcome carries
— and `yoyo status <beads-id>` prints them under the run as `proposal not kept:`
and `report not kept:`. They were for a long time on the outcome alone, which
`yoyo run` prints once and which is gone with the process, so a refused proposal
and one made on a run that died before it reported both read afterwards as a
proposal never made; one run's three lost proposals went unnoticed for four runs
on exactly that account. The carried refusal above is spent by the developer's
next reply and this is not: it is what an auditor reads once the run is over.

The owner hears it where it works, and decides it there. Proposals against the
product home are carried into the Lead Product Manager's conversation and
proposals against the designs, the specifications, and the decision records into
the architect's, and each decides the ones against its own documents with its
`amendment` action — approve or decline, with the reason — recorded on the
proposal under its own authority and said to you afterwards, in the thread of
the work that raised it. What is yours is a change of fundamental intent: a
proposal against the brief or the goals that does not say it is
consistent with their intent, which the Lead Product Manager argues and you
decide. `yoyo amendment` records your decisions, and decides any other proposal
nobody has decided yet when you want to override the owner — the same override
path `yoyo invariant` takes — and the record says you exercised the owner's
authority rather than that the owner answered.
