---
id: what-waits-on-you
kind: guide
title: 'What waits on you, and who owns it: the Needs a human line'
covers:
    - internal/readmodel/attention.go
    - internal/readmodel/decisionaccount.go
    - internal/readmodel/documentapprovals.go
    - internal/readmodel/concernwaits.go
    - internal/ownership/hand.go
    - internal/ownership/registry.go
    - internal/readmodel/capacityhold.go
    - internal/readmodel/waitingpullrequests.go
    - internal/readmodel/usagewindows.go
    - internal/readmodel/ownerinterventions.go
    - internal/readmodel/programmanagers.go
checked_at: 7c12100858052c0bc770cd53dc0f10d1dd76db78
built: built
parent: status-and-factory-health
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:34:20.706341Z
    reason: 'The guide said only the provider pause or the limit on waiting pull requests is ever put above the four lines, which contradicts status-and-factory-health and the code (internal/readmodel/standing.go at d9142b5f047c): the move to the new home, the team pause and a run waiting for GitHub are said there too.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-31T06:34:20.706341Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 179, for document-179.1 under the automatic approval policy
---
# What waits on you, and who owns it: the Needs a human line

Part of: overview > status-and-factory-health

This guide is for an operator reading the fourth of the four lines `yoyo status` and the dashboard print, Needs a human, to see what is waiting on them and on whom everything else is waiting. It answers what the line lists under *Yours to decide* and under *A role's decision that needs your hand*, what each head under it for a role, the harness, the forge, or the provider carries, what a document waiting for approval and a run that still owes a step say there, what each kind of entry is called on the dashboard, and what each decision put to you prints under it so you can decide it from the line alone. The first three lines and the summary above them are in [reading where things stand](reading-where-things-stand.md), and the rule for who owns each kind of entry is [below](#who-owns-each-kind-of-entry), followed by [what is printed above and under the four lines](#what-is-printed-above-and-under-the-four-lines): the provider banners, the pull requests waiting for a person to merge, each account's provider usage, the operator's interventions, the items you raised on purpose, the management roles that are unavailable, and the program managers' lines. What `--json` carries for each entry under `standing.needs_human`, the capacity and problems lists, and the Blocked list printed under the four lines, with the reports not yet handled after it, are in [the Blocked list and the problems list](blocked-list-and-problems.md).

## The fourth line: Needs a human

- **Needs a human** is always present, and says either `nothing` or the list of
  what waits on the operator, the one human the line is named for, under two
  heads:

  ```text
  Needs a human (1, and 1 decision a role made that needs your hand, counted as the harness's missing capability):
    Yours to decide (1):
      intake is held, since …: the operator placed it — … — the operator's
    A role's decision that needs your hand (1), each the harness's missing capability rather than yours to decide:
      document document-412.1, a revision of ownership-and-the-operator written by the architect in conversation chat-a065…, waits for the operator's approval, … — the architect's decision, which needs your hand because this project's approval setting for that kind of document, under `approvals` in .yoyodyne/config.yaml, asks for the operator: type `yoyo agent chat architect --message "approve document-412.1"`; changing that setting so the harness confirms such documents itself is what stops them waiting on you
  ```

  **Yours to decide** is what you own: an entry the
  [ownership registry](#who-owns-each-kind-of-entry) names you for, which it
  does only for a reason on your closed list, and each entry ends on that
  reason. The line's count is this head's count and no other. **A role's
  decision that needs your hand** is what a role decided and owns, where the
  harness has no way yet of carrying the decision out for it, so your keyboard
  has to: each names the role that decided, what to type, and the work item
  whose landing ends the need — named, like every other item on the line, with its priority, labels, and title — or says no item is admitted yet; a document waiting on its kind's approval setting names the setting instead, below. Those are the
  harness's missing capability rather than your queue: they are counted apart
  from your count, in the line's head, never under *Yours to decide*, and not
  again under the deciding role's own head below. The head is printed only
  where there is one, and *Yours to decide* says `nothing` when the only
  entries are the second kind. Four gaps make one today, each a closed value
  carried as `hand` in the registry's answer: a change proposed to a document
  whose owning role cannot decide it (`amendment-decision`; with the roles the
  harness ships, every owner decides its own, so none carries it, and no item is
  admitted to close it for a role the harness has not given the decision), a
  configuration value a role decided that only a person can write into
  `.yoyodyne/config.yaml` (`operational-configuration`, until
  the harness can write such a value itself), a document a role wrote from a
  conversation whose kind's approval setting asks for a person
  (`document-confirmation`; no work item ends this one, because the harness
  already confirms such a document by itself where the setting lets it: the
  entry says the setting asks for you, and changing the setting under
  `approvals` in `.yoyodyne/config.yaml` is what stops the wait, so it is not
  told to the Lead Product Manager as a missing capability; on the dashboard
  its card and its row in the Blocked list say *What stops the wait* where
  other entries name the item that fixes them), and a document a role
  finished and the harness confirmed that waits only for a person to put it in
  a repository the harness cannot reach, such as a companion intent repository
  missing from its configured path (`document-placement`; no item is admitted
  to close it). That last entry names the document, the item it answers, the
  repository and file it goes to, and how long it has waited; the item it
  answers is not listed as waiting on the architect's design meanwhile, and the
  entry clears by itself once the document's conversation finds it there. A raise of an item's
  cap once the development manager has used her own five is not among them:
  the Lead Product Manager grants it, and it waits under her name. An entry whose
  hand names no item is also told to the Lead Product
  Manager, as the harness's own warning in her report pile before her
  next scheduled pass, naming the role that decided, the capability the harness
  lacks, and the entry, so she admits a defect for it. It is told once for each
  entry, however many passes read it; once a build names an item that closes
  the gap, nothing more is told, and a warning about it she has not yet handled
  is recorded by the harness as needing nothing, naming that item. Everything
  else that is waiting is printed under it, one line per mover — `Waiting on the
  development manager (2):`, `Waiting on the harness (1):`, `Waiting on the
  forge (1):` — in the order the Lead Product Manager, the architect, the
  development manager, the developer, the reviewer, the harness, the forge, the
  provider, nobody's move, then a role the harness cannot name, each head
  counting its own entries and printed only where it has any. Those are not a
  fifth line: they are the fourth line split by whose move it is, so that
  nothing a role or the harness moves is said to need a human. Once,
  every entry was listed under `Needs a human`, and on the dashboard
  a pile of thirty-four items the development manager and the harness were
  moving read as "held for a person". The brief rendering the channel's hourly
  message carries keeps every one of those heads and drops the entries. Taken
  together, the line and the heads under it list who each thing is waiting on:
  the operator's two switches — a held intake with who
  it waits on, which for [a hold the brake placed](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it)
  is the development manager's or the harness's rather than yours until she
  escalates it, and names the probe run while one is in flight — an unresolved
  directive, each [finding that needs your hand](steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes)
  by name — among them each batch of recommendations an owning role argued on a
  [recurring pass](configuration/recurring-tasks.md#working-the-amendment-queue-on-a-cadence),
  one per pass, as one decision list that is yours — a
  proposed change nobody has decided, a run that ended still owing a step, a
  promotion the forge has not published, work
  marked for a conversation rather than for a run, work held by a step only a
  person can take — named with the step and the `yoyo gate record` that takes
  it — a target branch the harness
  will not catch up to the remote's, with
  [the recovery](git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge), a
  queue nothing is pulling from — a session sitting idle over it, or no session at all — while admitted
  work waits behind that, the provider holding every role at once (below), a
  part of the product [its supervisor has left down](starting-and-stopping.md)
  as degraded, with the reason, a running part whose build
  [cannot read the configuration](setting-up.md#checking-the-installation) — the part, its
  build, and the keys, as the harness's move whichever part it is, with what
  brings the part onto a build that reads the file — a
  [recurring task whose firings keep failing before their first turn](reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found),
  with the failure and how many in a row, the
  [scheduled document pass refused its start twice in a row](documents/keeping-documents-true.md#when-the-scheduled-pass-is-refused-its-start),
  or its weekly header landing refused on two passes in a row, with the latest
  reason and since when, and a
  [pile of collected reports](reporting/what-agents-report.md#whether-the-pile-is-draining) whose
  oldest undecided entry has been waiting more than a week, and its sibling: a
  queue of proposed changes whose oldest undecided one has been waiting more
  than a week, said as a count and an age — `44 of 51 proposed change(s) are
  undecided, the oldest raised 23d ago, against the architect's documents` —
  because the proposals are each named on the line already and a list is not
  an age. A stall over an empty
  queue is not listed: it is a state of the machine rather than something waiting
  on you, and neither is a report pile or an amendment queue that is being worked through — what is
  listed is one that is not. It carries, too, each thing a [program
  manager's lane report](conversation/program-managers.md#a-program-managers-lane-report) lists
  as blocked on a human, once per item, until the operator's act is recorded
  on the record the entry cites. Each head names ten entries and counts the rest,
  except a finding that needs your hand, a Blocked on a human entry, a
  repeatedly failing product pass, and a hold the brake placed: those are
  named wherever they fall and never counted into `and N things not named
  here`, because a finding folded into a count is one that did not reach you. The unpublished promotions are the same set the
  channel's hourly line counts as awaiting the forge, read by the same
  derivation, and each says who it is waiting on: the forge's while it holds the
  merge queued with passing or running checks; the harness's when the last
  reading has failed checks to settle — with the checks the last sweep read
  beside it, since a merge
  held for checks that will not pass is [not left queued](recovering-interrupted-runs.md)
  — the harness's while a queued merge's check state is unread, with the error
  and the next sweep named; a finished run that still owes a reconcile step is
  also the harness's — the development manager's once it has dropped one, the development
  manager's too for a request nothing ever asked it to merge, which is on her
  docket to arm or re-run rather than yours to merge by hand, and the harness's
  for a promotion whose record holds no request at all — the next
  [`yoyo reconcile`](clearing-up-after-interrupted-runs.md) looks the request up by the
  run's branch and arms its merge. A merge withdrawn because its checks failed on
  the target itself is the harness's as well, saying it waits on the target's red
  check and naming the item filed for it, which the harness takes up once that
  closes ([recovering interrupted runs](recovering-interrupted-runs.md)). An unmerged request whose record carries some
  other account and no drop is still named as the operator's. All of them leave
  the line the moment the forge records the merge and `yoyo reconcile` settles
  it.

A `document-approval` entry is a document a role wrote in a conversation that
either has not been confirmed yet or is confirmed and waits only for a person to
put it in place: which document, whether it is new or a revision,
which role wrote it in which conversation, and since when. One the harness
confirms by itself — under its kind's approval setting, or as the Lead Product
Manager's change consistent with intent — is listed under **Waiting on the
harness** as `document waiting to be published`. It needs nobody's approval,
names no command, and leaves the line once it is sent to be published. One
already confirmed that a person has to put in a repository the harness cannot
reach is labelled `document waiting to be put in place` and listed under **A
role's decision that needs your hand**. There is nothing to approve or decline:
the entry says the repository and file it goes to and how long it has waited,
and it leaves the line once its conversation finds it there. Every
other entry waits for your approval. One of those stating
the product's intent — the brief, the goals and non-goals, the operating
rules — is under **Waiting on the operator**, for a change of fundamental
intent. So is one of any kind that [asks you a
question](documents/writing-a-document.md#what-a-change-to-an-agreed-passage-affects):
the entry gives the question and why it is yours, approving is go ahead, and
declining is no. Any other document waits on you only because the project's approval
setting for its kind asks for a person, which is no reason on the operator's
closed list, so it stays its owning role's and is listed under **A role's
decision that needs your hand** — the architect's, for a design — saying
that the setting asks for you and that changing it is what stops such
documents waiting on you; it names no work item. For either of
those that wait for you, the entry names the command that decides
it, `yoyo agent chat <agent> --message "approve document-<turn>.<n>"` or
`"decline document-<turn>.<n> <reason>"` (`yoyo chat` for the Lead Product
Manager), and it leaves the line once you have: an approved document is
handed to the reviewed run that lands it, and a declined one is settled. A
document its owner holds for sending, and one a reviewed run is already
landing, is not on the line.

Every document that waits only on you — for your approval, or to be put in
place — is listed however long it has waited, whichever role wrote it, and
whatever its kind, and its entry says how long it has waited. It is never
counted outside the open epics while epic mode is on, though it names no work
item and wakes no role's pass: you, not a pass, are what moves it. One waiting
for your approval is also among what *Needs your decision* in the summary and
in the Blocked list's [first group](blocked-list-and-problems.md#the-blocked-list-in-groups),
which is the dashboard's *Waiting on you*, with its approve and decline. The
work items it is the design or ruling for are named on it, and each of them is
not listed as waiting on the architect's design meanwhile: an epic member it
holds is said to wait on you. Its entry also says how much of its
conversation's room for waiting documents the documents there waiting on you
take — `in this conversation, the documents waiting on a person take 3 of its
8 places for waiting documents, 8 taken in all, and 210 KB of the 512 KB it
may keep, 548 KB in all` — because a conversation whose eight places or 512 KB
are full is refused its next document, so a document left waiting on you can
stop its role writing. `--json` carries the same figures under the document's
`room`.

An `owed-step` entry is only for a finished run with no live process holding
it. A live run in its checks, including landing checks after integration, never
appears as an ended run here. The entry carries the recorded ending and phase,
the cleanup failure, unfinished landing checks, or undelivered configuration
comparison, and the pull request with the forge's last check reading when a merge still needs settlement. Its words say
which step remains and what moves it: finishing cleanup, recording completion,
delivering a saved configuration comparison, confirming a queued merge, rerunning jobs the forge ended, waiting for a rerun
already requested, or withdrawing a merge over failed checks. A job cancelled,
timed out, or never started is rerun within the head's two-rerun limit, with the
merge left queued; a reading still awaiting that rerun spends nothing more,
even at the limit. Withdrawal follows a refusal, an exhausted limit, or a step
that failed, as [merge recovery](recovering-interrupted-runs.md) describes. These are
the harness's steps, under **Waiting on the harness**, and `yoyo reconcile`
settles them. A merge withdrawn over the change's own failing check is a
stopped-run entry under **Waiting on the development manager**, with the
forge failure carried for repair; its unchanged revision cannot be re-armed.
Other dropped merges already handed back are separate publication entries
under **Waiting on the development manager**, for her to decide a re-run or
re-arm. If the same run still owes cleanup of a local promotion, its
`owed-step` entry names only that cleanup, with **the harness** as its mover;
the dropped-merge decision stays on the publication entry. A superseded
publication or one handed back for a fresh run asks for nothing and is absent,
but its run's unfinished landing checks or local cleanup still appear as the
harness's steps. Something only a person can do is named separately, with what
that person has to do; a run having ended
never makes its remaining step the operator's.

The dashboard list's grey tag and the card's heading and kind field all read
the same `label` from the model. Code identifiers remain in JSON as `kind`;
they are not the labels a person reads:

| JSON kind | Dashboard label |
| --- | --- |
| `amendment` | proposed document change |
| `conversation-carried-item` | work in conversation |
| `report` | reports waiting |
| `amendment-queue` | document changes waiting |
| `owed-step` | run not finished or merge waiting or merge stuck |
| `publication` | merge waiting or merge stuck |
| `degraded-service` | service down |
| `failing-task` | scheduled task failing |
| `config-mismatch` | service cannot read configuration |
| `service-copies` | more than one copy running |
| `hold` | work paused |
| `directive` | direction unresolved |
| `outage` | provider unavailable |
| `stall` | work not starting |
| `held-work` | work waiting |
| `operator-action` | person needed, or report to handle again |
| `product-decision` | work decision waiting |
| `human-gate` | person's step waiting |
| `untraced-pass` | findings not recorded |
| `factory-stall` | nothing completing |
| `tracker-unanswered` | tracker not answering |
| `forge-certificate` | GitHub unreachable from the supervisor's shell |
| `check-could-not-run` | check not running |
| `heavy-check-kept` | check place kept |
| `blocked-on-a-human` | blocked on a human |
| `document-approval` | document waiting for approval, document waiting to be published where the harness confirms it by itself, or document waiting to be put in place where it is confirmed and a person has to put it in a repository the harness cannot reach |
| `unreadable-run` | unreadable run |
| `merge-queue-overdue` | merge queue not moving |
| `concern` | question waiting for your answer |
| `epic-step-not-taken` | epic step not taken |
| `conversation-turn-too-large` | conversation stopped: turn too large |
| `unpublished-release-tag` | release not published |
| `low-disk-space` | low disk space |
| `test-passed-on-rerun` | test passing only on its rerun |

## What each decision says

Every decision put to you — a `document-approval`, an `amendment` that is
yours or needs your hand, and a `concern` — is printed with what you need to
decide it from the line alone, under the entry, one part to a line, on
`yoyo status` (the summary and the four lines), in the channel's answer, and on
the dashboard. A document waiting to be put in place is not a decision, so none
of these lines is printed for it; the summary's line for it names the document,
the repository and file it goes to, and how long it has waited:

```text
document document-4803.1, a revision of milestone-goals ("Milestone goals") written by the Lead Product Manager in conversation chat-…, waits for the operator's approval, since … — the operator's — …
  What changes: replaces the text of milestone-goals ("Milestone goals")
  Before: - [owner-attention-measure] Yoyodyne is measured by …
  After: - [owner-attention-measure] Yoyodyne is measured by … / *Supports: the human's attention goes only where it is needed.*
  Why: removes the blank line above each goal's Supports line (serves <item-id>)
  If you approve: it is published through a reviewed run, as a code change lands, and the Lead Product Manager is told
  If you decline: nothing reaches the repository, and the Lead Product Manager is told your reason
  Why it is yours: it states the product's intent and does not say whether it changes what the goals admit or refuse, which makes it a change to the goals that the Lead Product Manager could not approve as consistent with intent, so it waits for the operator to decide
```

- **What changes** says what approving does to the repository or the work.
  For a document, **Before** and **After** are a short excerpt of the part
  that changes, read against the document as it stands in the checkout:
  the lines the revision replaces and the lines it puts there, with the
  lines the two share set aside. A new document's before is nothing. A
  proposed change says what should become true rather than the text, so it
  has no before and after: its owner writes the text if you approve.
- **Why** is the writer's own reason, with the work items it names as what it
  serves; for a concern, the kind of concern and the role's reason for asking.
- **If you approve** and **If you decline** say what each leads to. A concern
  is answered rather than approved: the two lines say what answering that the
  work should go ahead, and that it should not, lead to, and give the command
  `yoyo chat --message "answer c<turn>.<n> <your answer>"` with any answers
  the role offered, by number. The dashboard takes the same answer
  [with no command](deciding-from-the-dashboard-page.md#answering-a-question).
- **Why it is yours** ends on the reason from your closed list.
- **Not in its record** names any of these the record does not hold — a
  document written with no reason, a revision whose current text could not be
  read and why — rather than leaving it out.

A `concern` entry is a question a role stopped to ask in its conversation
instead of proposing work: work it cannot place under any goal, work that
would cut against one, or work that fits the goals and that it judges to be
against what the product is for. Each answer decides what the goals admit, so
it is under **Yours to decide**, for a change of fundamental intent, whichever
role asked, and it leaves the line once you answer it.

A question about an intake message, from a query whose questions you reserved
for yourself (`questions: person`), is under **Yours to decide** on
`yoyo status` only where the project has no Slack configured; where it has,
the question is sent to you as a direct message instead. Its entry names the
message's number and query and what to type, and under it the sender, the
rules that might apply, the source's link on a line of its own exactly as the
source gave it, and one line written by the AI reader from the message and not
checked. It is printed at your terminal only, and is counted on the line there
but not on the dashboard, in `--json`, or in a channel message, which carry the
question as a count on the intake line instead
([what status and the dashboard show](setting-up-message-intake.md#what-status-and-the-dashboard-show)).
It leaves the line once you answer it with `yoyo intake answer`, or when it
ends as ignored seven days after it was asked.

## Who owns each kind of entry


Who owns an entry is the ownership registry's answer (`internal/ownership`),
one rule per kind, resolved once as the standing is read and carried on the
entry as `ownership`; no surface works it out for itself. You are the owner
only for a reason on your closed list, and an entry no rule can classify is
the Lead Product Manager's to classify, never yours. Where a role owns the
decision and the harness has no way yet of carrying it out, the role stays the
owner and the answer carries `hand` — under **A role's decision that needs
your hand**, never under **Yours to decide**.

| Kind | Who owns it |
| --- | --- |
| `amendment`, `amendment-queue` | the role that owns the document; yours only for a change to the brief or the goals that does not say it is consistent with their intent (`fundamental-intent`); with your hand where the owning role cannot decide it |
| `conversation-carried-item` | the role the item's executor marker names |
| `report` | the Lead Product Manager, who works the pile |
| `addressed-report` | the role the report is addressed to |
| `owed-step` | the harness; the development manager where reconcile cannot settle it without her deciding what becomes of the run's work |
| `publication` | the harness while it can look up, re-read, re-run, or wait on a red target; the forge while it holds the merge; the development manager for a merge dropped or never asked for |
| `degraded-service`, `config-mismatch`, `tracker-unanswered`, `forge-certificate`, `factory-stall` | the harness |
| `failing-task` | the harness for a firing refused before its first turn; the development manager for the scheduled document pass refused its start, or its weekly header landing refused, twice in a row; for a repeatedly failing pass, the role that resolves its failures, and yours only for a recorded person-only step |
| `service-copies`, `check-could-not-run`, `heavy-check-kept`, `product-decision`, `unreadable-run`, `low-disk-space`, `test-passed-on-rerun` | the development manager |
| `epic-step-not-taken` | the role the step is with, which is the Lead Product Manager once work has moved up to her |
| `conversation-turn-too-large` | the harness: what is left in the turn once everything that may be shortened is shortened is the role's instructions, the picture's fixed sections and the turn itself, so the fix is in the harness |
| `merge-queue-overdue` | the development manager; yours only for a change the queue's worker stopped on the same way pass after pass because the forge refused the harness's token, or the Git remote refused its key or login (`credential`) |
| `hold` | yours for your own pause or intake hold (`own-hold`); for the brake's hold, the development manager, the harness while it carries her decision out, and the Lead Product Manager once it is escalated; the harness for the provider holding every role |
| `directive` | the Lead Product Manager |
| `outage` | yours for a lapsed login (`credential`); nobody's for a provider nobody can reach |
| `stall` | by its reason: yours for a target branch that diverged (`diverged-history`) or your own hold; the harness for a session to start or a read to retry; nobody's for waits that clear by themselves |
| `held-work` | the development manager for a decision, the harness for a carry-out or named work, the Lead Product Manager for parked work |
| `operator-action` | yours for the closed-list reason it was recorded with; the role that decided it, with your hand, where it was recorded with a hand; otherwise back to the role that handled the report, or, for an escalation, to the development manager |
| `human-gate` | yours (`human-gate`); the Lead Product Manager for a declaration nothing could read |
| `untraced-pass` | the role whose pass it was |
| `capacity-degraded` | nobody's |
| `blocked-on-a-human` | yours for the closed-list reason the program manager gave; otherwise the Lead Product Manager's to correct |
| `document-approval` | the harness for a document it confirms by itself under its kind's approval setting, or as the Lead Product Manager's change consistent with intent, until it sends it to be published, labelled `document waiting to be published`; the owning role's, with your hand, for one already confirmed that a person has to put in place, whatever its kind; yours for any other document stating the product's intent (`fundamental-intent`); otherwise the owning role's, with your hand |
| `concern` | yours (`fundamental-intent`), whichever role raised it |
| `unpublished-release-tag` | the harness while its one run again of the release workflow is due or going; the Lead Product Manager where the run failed, the run again also ended without publishing, or GitHub holds no run, to decide on a replacement version; yours only where GitHub refused the run again because the harness's token may not run workflows (`repository-setting`) |

A role records a decision that needs your hand with `hand` in place of a
reason of yours: a report handling, by whichever role may handle the report,
with `"hand": "operational-configuration"`. It is said to you directly once, like
any finding, and stands until a later handling ends it. A raise past the
development manager's five is the Lead Product Manager's to grant and needs no
hand: a new escalation naming `"hand": "cap-crossing"` is refused, and one
recorded before is listed under her as the one deciding.

A line with nothing in it says `nothing` in words, and a line whose records could
not be read says that instead — never `nothing`, which would be a confident
emptiness assembled from a file nobody could open. There is no fifth line and no
residual bucket: a state that will not render into these four is a bug in the
state.

## What is printed above and under the four lines

**One banner can be printed above them.** It is for a cause that holds back more than one item, and it is printed only while such a cause stands. Where more than one stands, it says the first of these: the provider pausing the harness; the state being moved to the new home; the team pause; as many pull requests waiting for a person to merge as the limit allows; and a run waiting for GitHub at its merge step. A move to the new home is the one that is added after a provider pause rather than left out.

While the harness is waiting on the provider's usage limit until it resets, the reading opens with that:

```text
Paused on the provider's usage limit until 2026-09-05 06:43 PDT
Running: nothing
Working: nothing
Not startable (3 of 7 admitted items):
  ...
```

A provider that cannot be reached, is not logged in, or has no program on this machine to run is said there the same way.

While the harness's state is being moved to the new home, the banner says so,
naming the supervisor that began the move and when. Where a provider wait is
said there too, the move follows it in the same banner, because the move also
refuses what you ask for and the provider wait does not explain that.

It is a banner rather than a fifth line — the four are unchanged and are all
still printed — and it is there because a reading is one of the messages that
reaches you when you want to know why nothing is happening, and the reason for it
should be the first thing you read rather than the third line down beside one
item. The provider's sentence is the same one the channel says and the same one the refusals
carry, from the one derivation, and it is off the moment the window lifts.

The same place carries the other capacity state, which the session choosing
work never records because it is not the thing being refused: **the provider
holding every role at once**.

```text
Every role is paused on the provider's usage limit until 2026-09-12 20:00 PDT: all 5 agents run on opus and none names an alternate, so nothing fails over; 134 turns refused since 2026-09-08 00:38 PDT
Running: nothing
...
Needs a human: nothing
Waiting on the harness (1):
  every role is held by the provider's usage limit, since 2026-09-08 00:38 PDT, until 2026-09-12 20:00 PDT — the harness's — the window lifts on the provider's clock, and enabling failover on the agents is what would move the work onto another model before it does
```

It is read from the [refusals the harness records outside a run](waiting-out-a-provider-or-network.md#a-provider-refusal-outside-a-run)
and from the runs parked on a limit — each run's own record, since a park is
written there and not in the log — against what each agent is configured to
ask for and to fail over to: a hold stands while a refusal the provider has
not said lifts yet covers the model every agent's turn ends on — its alternate
where it names one, its own model otherwise — and at least one of those
refusals was a turn that actually stopped, or a run that actually parked,
rather than one an alternate served through. A refusal is not standing once
the provider has served the same account and model since it was recorded, or
once its conversation is no longer its role's, so a window lifted early by
added capacity ends the hold at the first served turn rather than at the
quoted reset — see [a watch session inside a recorded
window](waiting-out-a-provider-or-network.md#a-watch-session-inside-a-recorded-window). The sentence counts the two as
what they are, `2 runs parked and 20 turns refused since …`, and a run is one
refusal however many probes it makes while it waits. A refusal that names no model,
which is every one recorded by earlier builds, counts only where every agent
asks for the same thing, because on a project whose agents differ it cannot be
attributed — and it counts as a refusal of the model they ask for first, never
of an alternate, so enabling failover after such refusals were written ends
the hold they made rather than turning it into one over an alternate that is
being served. Unlike the session's window it is on the attention line as well,
because it is the one capacity state with a move in it: the window is the
provider's, and the configuration that let one window hold every role is yours.
Over five days once, the harness recorded 134 of these refusals and
said nothing about what they added up to; this is what says it. Where the
session's own window and this are both true, the session's is the banner —
it is the same fact with less inference — and the hold is still on the
attention line.

Where neither the provider nor a move is said there, a project in team mode says there that [the team pause](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) is set, and who set it.

Where none of those is said, the same place says why **no
new work is starting because pull requests are waiting for a person to merge**,
once as many are waiting as
[`execution.max_waiting_pull_requests`](configuration/watching-and-waiting.md#pull-requests-waiting-for-a-person-to-merge)
allows, naming each one by number and by its work item:

```text
Not starting new work because 5 pull requests are waiting for a person to merge (the limit is 5): #41 for (P1) Retry the merge (ex-7); ... New work starts again by itself once one of them is merged or closed.
Running: ...
```

It goes once the count falls below the limit, with nothing to release.

Where nothing else is said there, a run waiting at its merge step for GitHub to answer is said there: the first such run's work item and what it is waiting for, and how many more runs are waiting too. The merge carries on by itself once GitHub answers.

Nothing other than these is put above the four lines: every other reason the harness is
choosing nothing is inside them.

**Under the four lines, each account's provider usage**, as Claude Code or Codex
last reported it:

```text
Provider usage (as the provider last reported it):
  default: 41% of the week used (fable 62%), resets 2026-10-16 20:00 PDT; five hours 7%, resets 2026-10-11 04:00 PDT; read 4 minutes ago
  default on Codex: 11% of the week used, resets 2026-10-14 06:40 PDT; read 2 hours ago
  second: no reading yet
```

Claude Code reports its usage limits on nearly every invocation, and Codex keeps
them in its own session record, which the harness reads when each Codex turn
ends ([where the reading comes from](providers/provider-plugins.md#provider-plugins)). Each
reading is recorded as it arrives under `usage-windows.json` in the product's
state directory: the five-hour and seven-day share used, when each resets, the
limit's status and overage, and the model, session, and moment that heard it,
one entry per provider, account and limit, a newer reading replacing an older one. Each
account says the share of the week used first, with the share of any model's
own week beside it — Fable's, where the readings carry one — then the five
hours, each reset in this machine's local time with the zone named, and how
long ago the reading arrived. An account no invocation has reported a limit
for says `no reading yet` rather than a zero. An account signed in to both
providers has a line for each, and the Codex one says `on Codex`; before any
reading, that line is shown where an agent is configured to run on Codex or the
account is stated to be Codex's. A reading older than the limit's own period, or
taken before the limit last reset, is said as stale with its age, such as `11%
of the week used, stale: read 8 days ago, before the limit reset at 2026-10-14
06:40 PDT`, rather than standing as the share used now.
It is information and waits on nobody; a limit past
`execution.usage_window_degraded_percent` (90 by default) is said among the
dashboard's factory problems instead. `yoyo status --json` carries it under
`standing.usage_windows`, each account with its `provider`.

**Under those, the operator's interventions** — the asks put to him, his
messages to the roles, and the hand steps recorded — over the last 24 hours and
each of the last four weeks, with the recorded time, the estimated time and the
total time they took, printed only once anything in those weeks is
recorded or a record behind them could not be read. It waits on nobody;
[counting your hand steps](steps-only-you-can-take.md#counting-your-hand-steps) says what each kind is and
when to record one, and `--json` carries it as `standing.owner_interventions`.

**Under those, the items you raised on purpose** — every unfinished item
carrying the `raised-by-operator` label, one line each, whether or not a review
of unmet goals is running:

```text
Items the operator raised on purpose (1), left where he put them:
  (P1, raised-by-operator) MCP calls through the harness (<item-id>); raised by him at 2026-11-10 07:57 PST, saying "speed up the MCP pieces"; it stands ahead of 14 items waiting in the queue now; his last word on it was 38 days ago
```

Each line names the item as every list here names one, with its priority,
labels, title and identifier, and says in words where it is being worked on or
is blocked. Then it gives when you said the words the latest raising note
quotes, in this machine's local time with the zone named, your words, how many
items waiting in the queue it stands ahead of now, and how long ago your last
word on it was. `--json` lists the first twenty of those items by identifier,
under `ahead`. That last word is the latest raising note, because
recording a raising and ending one, both through the Lead Product Manager's
`operator_raised` action, are the only acts of yours the item's record holds. An
item a run is carrying is listed too. An item carrying the label with no note
that can be read is listed saying so rather than left out. The section is read
from the label and its note each time and keeps no list of its own, and the
daily review of unmet goals lists the same items, with the same words, apart
from the goals it goes through. It waits on nobody, is printed only where an
item carries the label or the work items could not be read, and `--json`
carries it as `standing.raised_items`.

**Under those, one line per management role that is unavailable**: the
development manager, the Lead Product Manager, the architect, or a program
manager instance, each saying since when, in this machine's local time with
the zone named, and why, in the words of the
[forward progress design](../designs/forward-progress.md#when-the-development-manager-counts-as-unavailable).
A role is unavailable while its pass is overdue, while every provider endpoint
its conversation may use is refused (a usage limit, a refusal the provider
named no reset for, or a lapsed login), or while its last three passes each
ended without completing, and it is available again as soon as one of its
passes completes. While epic mode is on, the Lead Product Manager's, the
development manager's and the architect's pass is overdue only on an event of a
named epic owed to them that has waited twice their interval, and at least an
hour, since their last completed pass; a role owed no event is not overdue
however long ago its last pass was. The program manager stays on its schedule.
It is worked out from the harness's own records and asks no provider anything,
so it still answers while every provider refuses. Nothing is printed while
every role is available and every record was read:

```text
Management roles unavailable (1):
  the development manager has been unavailable since 2026-12-23 09:02 PST: its last 3 passes each ended without completing, the first at 2026-12-23 06:00 PST
```

`--json` carries every role, available or not, as `standing.role_availability`,
each with `unavailable`, `since`, `reason` (`pass-overdue`,
`no-usable-endpoint` or `passes-not-completing`) and every reason that holds
under `because`; `health.observe` carries the same answers under
`management_roles`. It is shown only; nothing yet acts on it.

**Under those, one line per [program manager](../designs/program-manager.md)
instance**, where any is configured or any has a restart request open:

```text
Program managers (2):
  factory-pgm — lane reliability — stale: no pass has completed since 2026-09-25 00:00 PDT, and its schedule is every 1h0m0s; blocked on a human for 1 thing
    Completed (last 24 hours):
      - "Retire the operator's maintenance job" (<item-id>) — closed, 2026-09-25 06:40 PDT
    Handed off (last 24 hours):
      - "Move the checkout timeout out of the hot path" (<item-id>) — admitted, to a developer, 2026-09-25 05:58 PDT
    Blocked on a human:
      - "Read the forge job logs behind pull request 866" (<item-id>): grant the harness's token read access to the repository's Actions — a repository setting the harness's token cannot change; since 2026-09-24 09:40 PDT; cleared when the act is recorded on report-…
  writing-pgm — lane writing — blocked: blocked on 1 open ask (exchange-0123456789abcdef); 1 blocker its report names that the record does not bear out
    Completed (last 24 hours): none
    Handed off (last 24 hours): none
    Blocked on a human: none
```

Under each instance's line come the three lists its [lane
report](conversation/program-managers.md#a-program-managers-lane-report) opens with, one line
per entry and `none` where a list is empty: what it completed and what it
handed off in the last 24 hours, which the read model derives from its
recorded acts, and what its report lists as blocked on a human, carried from
pass to pass until the operator's act is recorded on the record each entry
cites.

It is not a fifth line, and nothing on it waits on you: you read an instance
when you choose. Each instance says its name, its lane, and one word — **blocked**,
**stale**, or **working** — and, where the word is not `working` or a pass was
missed, why. The word
is derived by the read model, and nothing an instance writes sets it:

- **Blocked** is a blocker in the instance's latest
  [lane report](conversation/program-managers.md#a-program-managers-lane-report) whose `cites`
  names a record of the instance's own that is still open: a report the Lead Product
  Manager has not handled, an amendment nobody has decided, an exchange still
  open, or a restart request nothing has answered — or a Blocked on a human
  entry whose record does not yet carry the operator's clearing act. A citation that names
  nothing, names another instance's record, or names one already decided blocks
  nothing; it is carried as a claim, with the reason, and the line counts them.
- **Stale** is no completed pass within twice the instance's `triggers.every`,
  measured from the last pass that ended in an account. A pass the provider
  refused, a turn the size backstop rejected, and a scheduler that died all look
  the same here, which is the point: it is the sign that the watcher is not
  watching, and it is plain Go over the pass records with no provider call on
  the path, held there by the sweep in `internal/watchdog` that holds the stall
  reading to the same. An instance that has never completed a pass is measured
  from when the harness first saw it in the loaded configuration: the first load
  that carries an instance — `yoyo status`, the dashboard or the Slack sink as
  it starts, or any verb that builds the harness — records that moment under the
  state root at `projects/<product>/state/program-managers/first-seen.json`, and no
  later load moves it. The dashboard and Slack sink also record their own
  build and the configuration keys it reads as they start, under
  `projects/<product>/state/config-readers/`. These records direct no work; the
  surfaces otherwise only read. The first-seen record is on them on purpose:
  the dead scheduler this word is for is
  exactly the case in which nothing else loads the configuration. So an
  instance the scheduler has never woken reads stale twice its schedule after
  it was first seen; the line says `first seen in the configuration at …`.
  Where its first conversation is earlier — an instance configured before the
  record existed — that is the moment instead, said as `first woken at …`. The
  moment is kept when an instance is taken out of the configuration, so one put
  back under the same name long afterwards, with no pass completed in between,
  reads stale at once until its first pass completes. One with no `every` is
  never stale.
- **Working** is neither. Stale outranks blocked in the word, and both are
  carried.

**A pass the instance missed is said on its line under any of the three
words**, since its last completed pass: the
[missed pass](reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found) its sweep record holds —
which trigger owed it, whether no pass followed or the pass was cancelled
before it completed, when, and the record's own account of the cause — as the
harness's move, which the next completed pass ends:

```text
  factory-pgm — lane reliability — working: its scheduled pass was cancelled before it completed at 2026-09-26 12:04 PDT — the harness's — the scheduled pass of the program manager instance factory-pgm, taken at 2026-09-26 12:04 PDT, was cancelled before it completed: nothing recorded how it ended, …
```

It does not change the word: a missed pass is the stall before the instance
reads stale, named while it stands rather than two schedules later.

`--json` carries each instance under `standing.program_managers`: its `agent`,
`lane`, `status`, `stale` and `blocked` separately, `stale_says`,
`last_completed_pass_at`, the three opening lists as `completed` and
`handed_off` (each entry with its `item`, `title`, `record`, `what`, `at`, and
for a handoff `to`) and `blocked_on_a_human` (each with its `item`, `title`,
`what`, `reason`, `reason_says`, `cites`, `record`, `since`, `carried`, and
`mover`), the `missed_pass` where one stands — its `trigger`,
`how`, the `what` the line opens the miss with, `at`, `recorded_at`, what it `says`, and its mover under `waiting_on`,
always `harness` — the `blockers` each with its mover (`waiting_on`),
its citation, and the kind of record it resolved to, the `claims` each with its
`reason`, the report's `report_path` and `report_written_at`, its open
`restart_requests`, and its `pass_requests` — every request for its pass still
open and the latest five of the rest, each carried whole with its `state`
(`waiting`, `taken`, `joined`, `completed`, or `failed`) and `since`, when it
reached that state. The text lists the same requests under the instance's
opening lists, one line each, as `Pass requests:`, and lists nothing for an
instance nobody has asked. A record behind them that could not be read is said under
the line and in `program_managers_problem`, and never read as none: a pass log
nobody could open calls nobody stale. The channel's hourly line counts the
stale instances — `Program managers stale: 1 of 2 (factory-pgm)` — inside the
message it already posts for a stopped line, and posts nothing for a stale
instance alone. The dashboard's
[program managers section](reading-the-dashboard-page.md#what-the-page-presents) lists the same instances
from the same field, and opens each one's report.
