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
checked_at: bd17ba69d85ec44d085a0e386b419945e3ca200f
built: built
parent: status-and-factory-health
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-13T20:00:00Z
    reason: "moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; of 'Where the harness stands: the four lines', the bullet on the Needs a human line with the paragraphs and the table of dashboard labels after it, and the whole subsection 'What each decision says', are moved as they were, with only their relative links fixed for the new folder, two headings added, and this opening paragraph added."
---
# What waits on you, and who owns it: the Needs a human line

Part of: overview > status-and-factory-health

This guide is for an operator reading the fourth of the four lines `yoyo status` and the dashboard print, Needs a human, to see what is waiting on them and on whom everything else is waiting. It answers what the line lists under *Yours to decide* and under *A role's decision that needs your hand*, what each head under it for a role, the harness, the forge, or the provider carries, what a document waiting for approval and a run that still owes a step say there, what each kind of entry is called on the dashboard, and what each decision put to you prints under it so you can decide it from the line alone. The first three lines and the summary above them are in [reading where things stand](reading-where-things-stand.md), and the rule for who owns each kind of entry is in [the operations guide](../operations.md#who-owns-each-kind-of-entry).

## The fourth line: Needs a human

- **Needs a human** is always present, and says either `nothing` or the list of
  what waits on the operator, the one human the line is named for, under two
  heads:

  ```text
  Needs a human (1, and 1 decision a role made that needs your hand, counted as the harness's missing capability):
    Yours to decide (1):
      intake is held, since …: the operator placed it — … — the operator's
    A role's decision that needs your hand (1), each the harness's missing capability rather than yours to decide:
      document document-412.1, a revision of ownership-and-the-operator written by the architect in conversation chat-a065…, waits for the operator's approval, … — the architect's decision, which needs your hand because the harness has no way yet of confirming a document written from a conversation as its kind's approval setting says, without a person: type `yoyo agent chat architect --message "approve document-412.1"`; the need ends once yoyodyne-ifd.433.21 (P1: …) lands
  ```

  **Yours to decide** is what you own: an entry the
  [ownership registry](../operations.md#who-owns-each-kind-of-entry) names you for, which it
  does only for a reason on your closed list, and each entry ends on that
  reason. The line's count is this head's count and no other. **A role's
  decision that needs your hand** is what a role decided and owns, where the
  harness has no way yet of carrying the decision out for it, so your keyboard
  has to: each names the role that decided, what to type, and the work item
  whose landing ends the need — named, like every other item on the line, with its priority, labels, and title — or says no item is admitted yet. Those are the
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
  yoyodyne-ifd.434.8's build lands), a document a role wrote from a
  conversation whose kind's approval setting asks for a person
  (`document-confirmation`, until yoyodyne-ifd.433.21), and a document a role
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
  nothing a role or the harness moves is said to need a human. Until
  2026-09-27 every entry was listed under `Needs a human`, and on the dashboard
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
  [recurring task whose firings keep failing before their first turn](../operations.md#reading-what-the-recurring-tasks-found),
  with the failure and how many in a row, and a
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
intent. Any other document waits on you only because the project's approval
setting for its kind asks for a person, which is no reason on the operator's
closed list, so it stays its owning role's and is listed under **A role's
decision that needs your hand** — the architect's, for a design — naming
`yoyodyne-ifd.433.21` as the item whose landing ends the need. For either of
those that wait for you, the entry names the command that decides
it, `yoyo agent chat <agent> --message "approve document-<turn>.<n>"` or
`"decline document-<turn>.<n> <reason>"` (`yoyo chat` for the Lead Product
Manager), and it leaves the line once you have: an approved document is
handed to the reviewed run that lands it, and a declined one is settled. A
document its owner holds for sending, and one a reviewed run is already
landing, is not on the line.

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
  Why: removes the blank line above each goal's Supports line (serves yoyodyne-utbi)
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
  the role offered, by number.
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
