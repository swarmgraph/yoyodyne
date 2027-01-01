---
id: ownership-and-the-operator
kind: design
title: Who owns what, and when it reaches the operator
supports:
    - v1-goals
covers:
    - internal/ownership
    - internal/readmodel/operatoraction.go
    - internal/readmodel/amendments.go
    - internal/runstate/amendment.go
    - internal/chat/amendmentdecision.go
checked_at: 118d98d1d863a56396162610b3e7f92594f53fca
built: partly built
parent: ownership
status: active
revision: 29
changed:
    action: amended
    by: architect
    at: 2027-01-01T07:32:36.078881Z
    reason: 'Brings the table into line with follow-ups on who owns the hold placed when the reviewer''s provider will not run the reading guard, saying what the code does today, and adds two cases the code now rules on: an item marked in progress with no run, and a stopped run waiting for a set time.'
approved:
    policy: approvals.designs
    revision: 29
    by: harness
    at: 2027-01-01T07:32:36.078881Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 194, for document-194.1 under the automatic approval policy
---
# Who owns what, and when it reaches the operator

Part of: overview > ownership

Serves the autonomy goal: the operator states intent and approves the brief and
goals, and the roles run the rest. The operator's rule of 2026-09-26 says what
that leaves him: a change to the fundamental goals, meaning one after which the
goals would admit work they refused or refuse work they admitted. Everything
else consistent with the goals is delegated to the Lead Product Manager, or to
a program manager in its lane. This design adds the acts only a person can
physically perform, because no delegation reaches those.

## The problem this ends

Every surface has worked out on its own who moves an entry, and a case its
rules did not cover fell to the operator. The read model's owed step was
hard-coded to the operator under a comment saying it was the harness's. A
program manager's critical report reached him as something only a person could
act on, when the remedy was the development manager's re-run. Escalations of
empty runs on parked items reached him. Each was fixed where it was found, and
new code kept adding places that decide. The fix is to have exactly one place
that decides, and to make the operator an answer that place gives only for a
named reason.

How that one place works today, file by file, is described in
[the ownership part](../parts/ownership.md); this design says why it is built
that way.

## One registry, one resolver

A new package, `internal/ownership`, holds the registry. It is a table keyed by
entry kind. The kinds are the ones the read model already names, and each has
one row in the table under *The rule for each kind*; that table is the list of
kinds, and no second list is kept. Each kind has one rule. The rule reads the
entry's record and returns:

- `owner`, from the existing mover vocabulary: the operator, a role, the
  harness, or nobody where the entry lifts on a clock no one controls;
- `reason`, required when the owner is the operator and empty otherwise;
- `remedy`, the one act that ends the entry, in the words the surfaces print;
- `capability`, the registered action or tool the remedy needs;
- `hand`, present only when the owner is a role but the harness cannot yet
  perform the remedy for it (below).

The read model calls the resolver once per entry as it builds the standing.
The dashboard, the Slack sink, `yoyo status`, the conversations' context, the
needs-a-human line, the development manager's pass, and report handling all
project the answer the read model carries. None of them derives an owner. This
is the one-read-model invariant applied to who owns what.

**A wait is shown once, with one owner.** A follow-up, as
[follow-ups](follow-ups.md) describes it, is the record every wait writes: its
check, its deadlines, and who waits. Where the wait is also an entry of
another kind, such as a hold, a report, a stopped run's wait, or a parked
item, the entry is shown once, as its own kind, with the owner its own kind's
rule returns and the follow-up's check, deadlines and age beside it. The
follow-up's recorded owner was resolved by that same rule when the follow-up
was written, so the two agree. Where they disagree, the entry's own kind's
rule wins, and the disagreement is shown to the Lead Product Manager as an
unowned-entry defect, as below. A follow-up that belongs to no entry of
another kind, such as a request the operator's assistant recorded or an ask
between roles still open, is shown as the kind `follow-up`.

**The default is the Lead Product Manager, never the operator.** A record the
rule for its kind cannot classify resolves to her, with the remedy "classify
this entry": it is an unowned-entry defect, shown on the harness's line and in
her pass, and she files it against the registry.

## The rule for each kind

| Kind | Owner |
| --- | --- |
| amendment | the role that owns the target document, which decides it as described under *Who decides a proposed change*; the operator only for an amendment to the brief or the goals recorded as `intent: fundamental` or recorded with no intent, reason `fundamental-intent` |
| waiting document | for a brief, goals, non-goals or operating rules document waiting on approval, the operator, reason `fundamental-intent`, because a document filed under `docs/product` waits on him only when it changes what the goals admit or refuse, or does not say whether it does; for a document of any kind that asks the operator a question, the operator, reason `fundamental-intent`; for any other document waiting on approval, the role that owns it, with the operator's approval as the act that ends it, carried as `hand` while its kind's approval policy needs him (yoyodyne-ifd.433.21), and never with the operator as its owner; a document the harness confirms itself because its kind's approval policy is automatic is the harness's while its reviewed run lands it, and the writing role's once that run hands it back |
| finished document epic mode keeps waiting because it serves no open epic | the role that wrote it, to tie it to the epic member it serves, withdraw it or leave it waiting, until that role's first pass after the harness woke it about the document has ended; then the operator, reason `own-hold`, to let it land or keep it until epic mode ends, because epic mode is a hold the operator placed; nobody once the operator has answered to keep it; the Lead Product Manager where the record does not say who wrote it, to classify it. [Design document upkeep](design-document-upkeep.md) describes the wait |
| concern | a question a role stopped to ask about work it would not propose because of what the goals admit: the operator, reason `fundamental-intent`, whichever role asked, because each answer decides what the goals admit or refuse (yoyodyne-o4gg) |
| epic step not taken (`epic-step-not-taken`) | a step a member of an open epic waits on, owed by a role that was woken for it until its passes ran out without taking it, so no pass starts for it again: the role the step is with, to take it when asked in its conversation, or to send it back to the role it moved up from with `yoyo epic send-back`; the Lead Product Manager where the record names no role, to classify it; never the operator |
| directive | the Lead Product Manager, who ends it or carries it into a document or item; where settling it would change what the goals admit, what reaches the operator is her drafted change to the goals, as an amendment, not the directive |
| report | the Lead Product Manager, who handles it; a report addressed to a role, whatever its severity, that role, and a critical report whose remedy is a role's, that role; the operator only when her handling names a reason from the closed list; a handling recorded before such handlings were refused, which names the operator without a reason from the closed list, goes back to the role that recorded it, to handle again (yoyodyne-ifd.432.25.9), and never to the operator |
| operator action | a finding a report's handling or the development manager's escalation put to the operator: the operator, with the reason from the closed list it records, while its step passes the checks under *Checking the step behind a reason*; the role that recorded it, with why, once its step fails one of those checks; where it records a role's decision that needs his hand, the role that decided, with the `hand`; where it records neither, the role that recorded it, to decide again |
| program manager's entry blocked on a person | the operator, with the reason from the closed list the entry records; the Lead Product Manager where it records none, to correct the program manager's report |
| product decision | the Lead Product Manager's decision that an item with a run going is replaced, narrowed or retired: the development manager, who stops the run or lets it finish |
| owed step | the harness; the development manager where what is left is to decide what becomes of a run's kept work, or of a clean-up the maintenance pass handed on; the operator only where the forge refuses the harness's account, reason `repository-setting` |
| publication | the harness while it can replay, re-arm, or wait on a red target; the forge while it holds the merge until its requirements are met; the development manager for a merge handed back or dropped, and for a pull request waiting on a person that the harness cannot bring up to date; the operator where the forge refuses the harness's token, reason `repository-setting`, and where the project's merge setting leaves the merge to a person, reason `human-gate` |
| unpublished release tag | a version tag pushed to the forge whose release was never published, as [unpublished release tags](unpublished-release-tags.md) describes: the harness while its one run again is due or still going; the Lead Product Manager where the run failed, where the run again also ended without publishing, or where the forge holds no run at all, to decide on a replacement version; the operator only where the forge refuses the run again because the harness's token may not run workflows, reason `repository-setting` (yoyodyne-52ytt) |
| entry held too long at one step of the merge queue | the development manager; the operator only where what holds it is a login or account only he holds, a repository setting the harness's token cannot change, or a protected file, with that reason |
| degraded service | the harness or the supervisor |
| failing task | a recurring pass that keeps failing: whoever the failure's own record names, which is the operator only with a reason from the closed list and the step it needs, and otherwise the role that settles that pass's failures, or the development manager where the record names no role; a pass that fails before its first turn because its conversation will not open, or because the harness refused what it had put together itself: the harness |
| scheduled document pass refused its start twice or more in a row | the development manager, to find why and fix it, because the supervisor starts that pass and no role owns it; the supervisor goes on trying, and the first pass that starts ends the entry (yoyodyne-kan21) |
| part whose build cannot read the configuration | the harness, which restarts it on a build that can |
| more than one copy of a part running | the development manager |
| tracker that does not answer, supervisor that cannot read the machine's certificate store, factory that has started no work and finished no pass for too long | the harness |
| conversation whose turn is too large to send even after everything that may be shortened was shortened | the harness, because it put the turn together, and waiting does not make it smaller |
| check that could not run, place kept for a check whose processes may still be running, run record that cannot be read | the development manager |
| test that keeps passing only when it is run again | the development manager, to have it made to pass on its first run |
| low disk space | the development manager, who frees the space the factory holds, as [low disk space](low-disk-space.md) says; the operator is shown it and asked nothing |
| pass whose findings left no trace | the role whose pass it was |
| hold | the operator for a hold or pause he placed, reason `own-hold`; the development manager for the brake's hold on new work, and the Lead Product Manager once the development manager escalates it, with the operator told; the harness once the development manager has released the brake or asked it to try one run; the harness for its own pause on new work for lack of provider capacity, which it lifts at the provider's reset or after a successful check of the provider; the harness for the hold on developers placed because the installed provider program did not apply a developer's launch settings, which it lifts once that check passes; the development manager for the hold on reviewers and reading architects placed because that program would not run the guard on a reading session, since what clears it is a fixed installation or a landed change to the adapter, with the harness lifting the hold once a check passes, as [follow-ups](follow-ups.md) says under *The reading guard still running*; the development manager for a hold placed because a disk is nearly full, to free the space, with the harness lifting the hold once there is room; the Lead Product Manager for a hold whose record does not say who placed it, to classify it |
| outage, provider's usage limit | nobody, since a provider outage or a provider's usage limit lifts on the provider's clock; the operator for an expired login, reason `credential`, and for a provider's program that cannot be found on the machine the harness runs on, reason `install` |
| account close to its usage limit | nobody, since the limit lifts on the provider's clock |
| run or conversation stopped or waiting on the provider's capacity | the harness for a run it asks the provider about again, or pulls again once the limit resets; the development manager for a run the refusal stopped; nobody for a refused turn, which is served by asking again once the limit lifts |
| stall | the harness for a stalled queue, shown as a degraded service once the harness has left it down; for a run whose AI session went silent, the harness the first time and the development manager after that; for new runs refused because uncommitted changes in the main checkout stop them, the Lead Product Manager, to classify the changes as the stale build row says, and never the harness, whose only move is to try again: changes a harness process left behind she files as a defect for the development manager to clear, and changes the operator is making by hand she tells him about in her reply and her pass; never the operator as owner |
| empty developer slot | for a hold on new work, whoever the hold's own row names; the harness where a rule keeps the ready work out until something ends; the development manager for a slot still counted as taken, for ready work every item of which was passed over, for a scheduler pull still running far longer than a pull takes, for a free slot the scheduler has not reported as empty while nothing on record holds it, and for a cause the scheduler could not name (yoyodyne-ifd.428.178) |
| stale build | a watch session or supervisor still running an older build than the one main holds: the harness while the session or the supervisor moves itself onto the new build; the development manager when that move is stuck, or when the build of main fails so there is nothing to move onto; the Lead Product Manager when uncommitted changes in the main checkout stop the move, to classify them; the harness when no supervisor is running; never the operator (yoyodyne-ifd.431.13) |
| stoppage | nobody for an item marked in progress that the harness has no run of, because nothing stopped and nobody owes a decision; the harness where it continues the run itself or carries out a decision already recorded; for a run that was writing a document, the role that owns the document; otherwise the development manager |
| escalation | the role it names; the operator only when it carries a reason from the closed list |
| held work | the owner of the group it is held in: the harness for work waiting on other work to land, on a time the development manager set, or on a recorded decision to be carried out; the Lead Product Manager for parked work; the architect for work labelled as needing design; nobody for work outside the open epics or held by its epic's budget, because each is a limit the operator set doing what it was set for; nobody where what holds it could not be read; otherwise the development manager |
| a step set aside for a person (`human-gate`) | the operator, reason `human-gate`; the Lead Product Manager where the item's wording of the step cannot be read, to correct it |
| conversation-carried item | the role its executor marker names |
| diverged target | the operator, reason `diverged-history` |
| follow-up | the owner the follow-up recorded when it was written, which the rule for what it is about resolved then; the operator only with a reason from the closed list; a follow-up the operator or his assistant records is never owned by the operator, and is the Lead Product Manager's unless it names another role |
| intake question | as the query's `questions` setting says, in [scheduled message intake](scheduled-message-intake.md): the Lead Product Manager by default; the operator only under `questions: person`, which only he can set, reason `human-gate` |
| pile or queue age | the role that works that pile or queue; for a queue of proposed changes, whoever the amendment row names for the changes waiting in it |

The code also treats a diverged target as one cause of a stall and an
escalation as one source of an operator action; the owner is the same either
way. What the code does not yet do: new runs refused over uncommitted changes
in the main checkout are still given to the harness, and a missing provider
program is still given the reason `credential`. The hold over the reading guard
is also still given to the harness, which lifts it only when a reading session
on that provider starts. The check that lifts it without one, the follow-up it
writes, and its move to the development manager are to be built together
(yoyodyne-bvo3).

## Who decides a proposed change

*(yoyodyne-ifd.437.14)*

A role that does not own a document proposes a change to it rather than
making one. The proposal waits on the role that owns the document, and that
role decides it:

- **The owner decides, under its own authority.** It approves or declines the
  proposal with the amendment action, from its conversation or its recurring
  pass. The harness records the decision on the proposal under that role's
  authority, exactly as it records the operator's command, and tells the
  operator afterwards. Nobody asks him first.
- **A decline says what would change the answer.** Its reason is what the
  proposer reads, so it states what would have to be true for the proposal to
  be approved.
- **An approval writes nothing.** The owner then writes the revision of its
  document in the ordinary way, and that revision lands through its own
  reviewed run. Until it does, the approved change is still the owner's to
  write.
- **An undecided proposal stays the owner's.** It counts in the age of the
  amendment queue on the owner's list. It never moves to the operator because
  it has waited.
- **What stays the operator's.** A change to the brief or the goals recorded
  as `intent: fundamental`, or recorded without saying which it is, is his to
  decide, reason `fundamental-intent`; the Lead Product Manager drafts it and
  argues it, and the amendment action refuses it to every role. Nothing else is
  his to decide, and the record says which a change is, never prose. The
  command line and the dashboard still let him type a decision on a proposal
  nobody has decided yet, which is how a role's decision that needs his hand is
  carried out, but that is the role's decision typed for it, not his own. A
  proposal is decided once: a decision already recorded stands, his included,
  and a later decision on the same proposal is refused, so his never replaces a
  role's.
- **What is refused.** A role deciding a proposal against a document another
  role owns is refused, naming the owner.

Rejected: putting every proposal to the operator, which routes an approval to
him that is not his, the defect this design exists to end; and having the Lead
Product Manager decide every proposal, which gives her the designs and
decision records that are the architect's, and the work definitions that are
the development manager's.

### What the record of a proposal keeps

*(yoyodyne-ifd.430.69)*

Each proposal keeps its own record, and entries are only ever added to it,
never changed or removed. Besides the proposal and its decision, the record
keeps three things, so that anyone reading a proposal, including the records
attached to a question between roles, sees exactly where it stands without
matching documents and times.

1. **The revision it was written against.** When a role proposes a change,
   the harness records the document's latest recorded revision number and the
   commit of the target branch it read the document at. An invariant has no
   revision list, so for one the commit alone is recorded. A proposal recorded
   before this was built shows "not recorded"; the harness never infers the
   revision from times. Where the document has been revised since, the owner
   may still decide the proposal, and the record and every surface showing it
   name both revisions, the one the proposal was written against and the
   current one.
2. **Its withdrawal.** The role that proposed a change, or the operator, may
   withdraw it while it is undecided. Withdrawing adds an entry naming who
   withdrew it, when, and why. A withdrawn proposal leaves the owner's list and
   stays readable, shown as withdrawn. A decision on a withdrawn proposal is
   refused, naming the withdrawal; a decided proposal cannot be withdrawn.
3. **The revision and run that carry an approved change.** When the owner
   writes the revision that makes an approved change, the typed write names
   the approved proposals it carries. The harness refuses a name that is not
   an approved proposal against that same document. For each one it adds, to
   the proposal's record, the revision that carries it, then each run that
   tries to land that revision, then the commit it landed in. A run returned
   to its writer keeps its entry, and the later revision that carries the
   change again adds its own. An approved proposal that no landed revision
   carries stays on the owner's list as approved and not yet written, and
   counts in the age of the amendment queue.

A proposal therefore reads as one of: undecided, withdrawn, declined, approved
and not yet written, written and waiting to land, or landed in a named commit.

**Approvals made before landings were recorded.** Once the harness records
landings, it runs one repair per product, once. For each approved proposal with
no landing, it looks through the Git history of the proposal's document on the
target branch for a later revision whose recorded reason contains the
proposal's full identifier, and records a landing for the first one it finds,
with that revision, its commit, and "repair" in place of a run. A proposal no
such revision names stays on the list as approved and not yet written, for its
owner to write or to say was carried. This repair is the only place the words
of a revision's reason are matched; after it, only a typed write naming the
proposal takes it off the list. The same repair is stated in
[the architect loop](architect-loop.md), which shows the list.

**How much of this is built, at main 927ec92b.** Point 3 is partly built. The
landing record exists and is checked before it is written: the proposal it
names must exist, be against the same document, be approved, and not already
be landed (`internal/amendment/landing.go`, `internal/runstate/amendment.go`).
The list of approved changes not yet written is built from it and shown on
each role's pass and by `yoyo amendment list` and `yoyo amendment show`. What
is not built: a typed write cannot name the proposals it carries, landing a
document records nothing, so outside tests no landing is ever written, and the
repair above does not exist. Until they are built, every approval ever made
stays on the list, and the publication state attached to a question between
roles reads "not written" for every approved proposal, even after it has
landed. Points 1 and 2 are not built: a proposal's record keeps no revision or
commit, and a decision is only approved or declined, so nothing records a
withdrawal.

Rejected: finding the run that publishes an approved change by matching the
document and the time, which is what the code did before the landing record,
because two revisions of one document written minutes apart cannot be told
apart that way; inferring the revision a proposal was written against from
when it was made, for the same reason; treating any later landed revision of
the same document as carrying an approved change, because that revision
usually carries something else; and matching revision reasons from now on,
because a reason that discusses a change without carrying it would take it off
the list.

Enforced in code, once built: the revision and commit are recorded when a
proposal is made; a decision on a withdrawn proposal is refused; a typed write
naming a proposal that is not approved, or is against another document, is
refused; and the record of a proposal is only ever added to. A test drives one
proposal through being made, approved, carried by a revision whose run is
returned, carried again, and landed, and fails where any of those entries is
missing; another withdraws a proposal and fails where a later decision on it
is recorded; a third runs the repair over a history in which one revision's
reason names an approved proposal and another revision of the same document
does not, and fails unless exactly the named one is recorded as landed.

## The operator's closed list

The operator is the owner only for one of these reasons, named as the code
names them:

- `fundamental-intent`: a change to what the goals admit or refuse, drafted by
  the Lead Product Manager; an amendment to the brief or the goals that does
  not say which kind it is; or the answer to a concern a role raised about
  what the goals admit, since each answer decides that.
- `credential`: a credential or an external account only a person holds, as
  *What `credential` means* below sets out.
- `install`: a program that has to be installed, or put on the search path, on
  the machine the harness runs on.
- `repository-setting`: a forge or repository setting the harness's token
  cannot change.
- `protected-file`: a file beyond every grant, which today means Claude Code's
  settings files and activating a role definition, or a section of the
  project's configuration that every role's write refuses, such as `intake`.
- `human-gate`: a step an item reserved for a person with `human-gate:`, a
  step a query reserved for a person with `questions: person`, or a merge the
  project's merge setting leaves to a person.
- `own-hold`: lifting a hold or pause the operator placed himself.
- `diverged-history`: saying which history is right when a target branch
  diverged from the forge, which needs rights on the protected branch that no
  role holds.

The earlier revision of this design called two of these `forge-setting` and
`beyond-grant`; the reasons are the same and only the names changed to match
the code. The wider wording of `protected-file` and `human-gate` came with
[scheduled message intake](scheduled-message-intake.md) and with the merge
setting, and adds no reason: whether a message might fall under a rule is a
judgment about the rules, and the rules are the Lead Product Manager's, while
a merge the project left to a person is a step the project set aside for one.
The list lives in `internal/ownership` as a closed set.

Adding a reason is a revision of this section, never a code change on its own.
The revision checks the new reason against the wording of the invariant
[the-operator-owns-only-what-only-he-can-do](../decisions/invariants/the-operator-owns-only-what-only-he-can-do.md):
where that wording already covers the act, as it covers every act only a
person can physically perform, the invariant stays as it is; where it does
not, the invariant is amended first, by the architect, and the reason is added
only after.

### Checking the step behind a reason

*(yoyodyne-r3xa)*

A reason from the closed list says why only the operator can act; it does not
say the step can be taken. So the step a request names is checked when the
request is recorded, and again while it waits on his list:

- **No restart of the product, under any reason.** A step asking him to
  restart, reload, or move onto a new build any part of the product is
  refused. Slack, the dashboard, the scheduler and maintenance are started,
  stopped, restarted and moved onto a new build by the product itself, as the
  operating rules say, so a restart is never a step only a person can take.
  Where the product did not restart itself, that is the development manager's
  to look into.
- **`protected-file` names a real file beyond every grant.** The step must
  name at least one file. Each file it names must exist, in the repository or
  on the machine. Each one in the repository must be beyond every grant:
  Claude Code's settings files, or the role definitions under
  `.yoyodyne/roles` and that folder itself. A file a developer run may change
  is work to admit, not his step. A path outside the repository is out of every
  run's reach, so only that it exists is checked.
- **`own-hold` names a hold that still stands.** The request must name a hold
  or pause he placed himself that stands now, his epic mode among them. A
  request whose hold is gone is recorded as done rather than put to him. Where
  whether the hold stands cannot be read, it is taken as standing, and the
  request says so.

A restart and a hold are checked every time his list is read, because the
moment either is settled nothing waits on him. The paths a step names are
checked again once the request has waited 72 hours. A part of the check that
cannot look refuses nothing. A request refused when it is recorded goes back
to the role that recorded it with why; a request that fails a check while it
waits leaves his list, with why recorded, and is the recording role's again.

### What `credential` means

*(yoyodyne-e427)*

A request naming the operator under `credential` says what the step needs and
names it on one line:

- `secret`: a password, token or key, or an acceptance that needs the machine
  owner's password, which only a person holds;
- `account`: an account only a person holds or can log in to, such as a
  provider login or a paid plan's limit.

A request whose step needs only read access to an outside system, such as a
ticket tracker, a service that switches features on and off, or another
repository, is refused. A role could do that step if it were given read
access, so not having it is a capability the harness lacks: it is recorded
instead as a missing capability naming the role and the system, a defect for
the Lead Product Manager to admit, and never asked of the operator. A request
under `credential` that does not say which it needs is handed back to the role
that raised it, to say, rather than reaching him by default. A credential
given with any reason other than `credential` is refused.

### A provider program that cannot be found

*(yoyodyne-la2d)*

When a provider's program cannot be found on the machine the harness runs on,
the rule for an outage returns the operator with the reason `install`, and the
remedy names the program and says it has to be installed or put on the search
path the harness runs with. It no longer returns `credential`, which made
every surface call a missing program a login problem. An expired login stays
`credential`.

The invariant needed no change to admit `install`: installing software on the
harness's machine, outside the repository, is an act only a person can
physically perform, because no role or run can write there. This revision is
the record of the addition.

Rejected: keeping `credential` with plain wording printed beside it, because
the stored name would still be wrong in every record and every report that
quotes it; and giving the step to a role, because no role or run can install
a program on the harness's machine.

### How a reason is shown

A surface that shows a reason to a person shows its plain wording, never the
stored name alone:

| Stored name | What a person reads |
| --- | --- |
| `fundamental-intent` | a change to what the product is for |
| `credential` | a login or account only you hold |
| `install` | a program needs installing on this machine |
| `repository-setting` | a repository setting only you can change |
| `protected-file` | a file no role may change |
| `human-gate` | a step set aside for you to take |
| `own-hold` | a hold you placed yourself |
| `diverged-history` | which history of the branch is right |

The wording lives beside the closed set in `internal/ownership`, and every
surface takes it from there. A role that names a reason still writes the
stored name exactly, as the operating rules require.

## A role's decision that needs the operator's hand

Some remedies are a role's to decide, but the harness cannot carry them out for that role: either it lacks the capability, or the project's own configuration asks for a person. Such an entry keeps the role as its owner and carries `hand`: the operator, what the operator types, and either the item that closes the gap or the setting that makes the wait. It never sets the owner to the operator. The registry carries a hand for these three cases, and for no other:

- **Applying operational configuration**, which waits on configuration
  applied through a run (yoyodyne-ifd.434.8).
- **Committing a document written from a conversation** where this project's
  approval setting for its kind, under `approvals` in `.yoyodyne/config.yaml`,
  asks for a person. The harness already confirms such a document by itself
  where the setting lets it, so no work item ends this case: the hand names the
  setting, and says that changing it so the harness confirms such documents
  itself is what stops them waiting on the operator (yoyodyne-ifd.436.28).
- **Deciding a proposed change whose owning role holds no capability to
  decide it.** The owning role decides; the operator types its decision with
  `yoyo amendment approve` or `yoyo amendment decline`.

Raising an item's limit on attempts once the development manager has used the
five raises she may grant herself is no longer one of these cases. The Lead
Product Manager grants up to five more raises for that item from her own
conversation, as [step 3 of the stopped runs design](stopped-runs-design.md#6-step-3-the-decision) states; the
harness carries out each raise she records and tells the operator afterwards,
and refuses a raise that would take the item past ten in all
(yoyodyne-ifd.432.25.13). The waiting entry for such a raise names her as the
one deciding and carries no hand.

A hand for a capability the harness lacks names the item that ends the need
for it. Where no item is admitted yet, the hand says so, and the entry is also
shown to the Lead Product Manager as a missing capability, which she admits a
defect for as the escalation ladder below requires. A hand that the project's
approval setting makes names no item and is not shown to her as a missing
capability, because no change to the harness would end it; only changing the
setting does. Adding a case to this list is an amendment to this section, never
a code change on its own.

Two roles may record a hand themselves rather than the registry deriving it:
the Lead Product Manager when she handles a report, and the development
manager when she escalates. Either records it in place of a reason from the
closed list, and only for a capability the harness lacks, naming the role that
decided, the capability, what the operator types, and the item. A hand never
stands in for a decision of the operator's: the role has decided, and his
part is the typing.

The needs-a-human line prints two heads from this:

- **Yours to decide**: entries the operator owns, each with its reason.
- **A role's decision that needs your hand**: entries carrying `hand`, each
  naming the role that decided and what to type, and then either the item that
  ends the need or, for a document waiting on its approval setting, the setting
  and that changing it stops the wait. They are counted apart from the
  operator's own queue. The head says these are decisions that are not his to
  make, and does not call every entry under it a missing capability of the
  harness, because a wait made by the approval setting is not one; the words
  the head prints today, "each the harness's missing capability rather than
  yours to decide", are to drop "each the harness's missing capability".

## The escalation ladder

Every escalation names a role, and each rung goes to the one above it:

1. The reviewer sends a change back to its developer through its findings,
   and reports what lies outside the change to the role that owns it: the
   architect for a design or an invariant, the development manager for the
   work, the Lead Product Manager for intent.
2. The developer, through a stopped run or a raise that the item cannot be
   met, goes to the development manager.
3. The development manager goes to the Lead Product Manager on the item's
   intent, and to the architect on its design.
4. A program manager goes to the Lead Product Manager for anything outside its
   lane.
5. The architect goes to the Lead Product Manager on anything touching intent.
6. The Lead Product Manager is the top rung among the roles.

What the Lead Product Manager cannot act on is one of two things. It is either
on the closed list, and the operator owns it with that reason. Or it is a
missing capability, and she admits a defect naming the capability and the
entry that met it, under the tool interface or the capability that would close
it. It is never an ask of the operator. The development manager's `escalate`
decision, the Lead Product Manager's report handling, and every role's ask of
the operator are refused when they name the operator without a reason from the
closed list, and the refusal names the rung to use instead.

## How the operator's capabilities shrink

The capabilities only the operator held are moved to roles one at a time,
through the registered actions and tools of
[the tool interface](tool-interface.md). Each one that moves removes an entry
kind from the hand head. Already moved: a role writing its own documents from
a conversation (yoyodyne-ifd.100), the Lead Product Manager ending a directive
(yoyodyne-ifd.430.32) and withdrawing her own proposal (yoyodyne-ifd.433.18),
the development manager stopping a run (yoyodyne-ifd.428.42), and owning roles
deciding proposed changes to their own documents (yoyodyne-i92, designed under
yoyodyne-ifd.437.14). In order, next: operational configuration applied
through a run (yoyodyne-ifd.434.8); a document write from a conversation
confirmed under the approvals policy for its kind, so that only goals changing
intent ask the operator; and committing that write through a reviewed run
rather than by hand.

## What is enforced in code

- The registry covers every entry kind: a test fails on a kind with no rule.
- For every kind, a test drives fixture records through the rule and fails
  when the operator is returned without a reason from the closed list.
- The operator's mover value is named only in `internal/ownership`: a test
  over the module's non-test Go files fails on any other use.
- Escalations, report handlings, and asks naming the operator without a
  closed-list reason are refused.
- Report handlings and escalations naming the operator are also held to the
  checks under *Checking the step behind a reason* and to the check under
  *What `credential` means*. Asks naming him are held to the `credential`
  check now, and to the step checks once checking an ask as a report handling
  is checked (yoyodyne-ifd.430.101) is built.
- A request waiting on the operator is checked again as *Checking the step
  behind a reason* says: a restart and a hold on every reading, the paths it
  names after 72 hours.
- An entry with `hand` never renders under "Yours to decide".
- Deciding a proposal is refused to every role but the owner of the document it
  targets, and to every role for a change to the brief or the goals recorded as
  `intent: fundamental` or with no intent.
- A wait that has a follow-up is shown once: a test builds the standing from
  fixture records of a hold, a report, a stopped run's wait and a parked item,
  each with its follow-up, and fails where any of them is shown twice or with
  two owners.
- An intake question names the operator only under `questions: person`, with
  the reason `human-gate`: a test drives a question under each setting through
  the rule.
- A provider program that cannot be found resolves to the operator with the
  reason `install`, never `credential`: a test drives a missing program through
  the rule for an outage.
- Every reason on the closed list has plain wording: a test fails on a reason
  with none. Another renders an entry owned by the operator under each reason
  on every surface that shows one, and fails where the stored name appears
  without its wording.

The existing tests stay: the renders of every owner's label
(yoyodyne-ifd.432.23), every persona and contract carrying the
decide-and-report rule (yoyodyne-ifd.430.21), and critical reports reaching the
Lead Product Manager at once (yoyodyne-ifd.430.27).

## Alternatives rejected

- **Fixing each surface where it misroutes.** That is what was done, and new
  code kept adding places that decide.
- **Keeping the operator as the fallback and auditing it.** The development
  manager's pass over what waits on the operator (yoyodyne-ifd.430.31) does
  that, and it finds misroutes after they have reached him. It stays as a
  second check, not as the mechanism.
- **Setting the owner to the operator while a capability is missing.** That
  tells him a decision is his when it is not, which is the defect this design
  exists to end. The hand field says what is true: the role decided, and the
  harness needs his keyboard until an item lands.
- **Showing a follow-up as a second entry beside the wait it belongs to.** Two
  entries for one wait could name two owners, and the operator would count one
  wait twice. The follow-up is shown beside its entry instead.
- **Keeping a list of kinds beside the table.** The list fell behind the table
  at every addition; the table alone is the list.

## Build

Three bounded items, admitted by the Lead Product Manager:

1. The registry, the resolver, the three tests, and every surface reading the
   resolved owner, removing the owner logic each surface derives today.
2. The hand field and the two heads on the needs-a-human line, the dashboard,
   and Slack.
3. The refusals of operator-targeted escalations, handlings, and asks without
   a closed-list reason, with the refusal naming the rung to use.

Owning roles deciding proposed changes to their own documents was built
separately (yoyodyne-i92). The `follow-up` kind, its row, and the test that a
wait is shown once are built with the follow-up store and the surfaces, pieces
1 and 5 of [follow-ups](follow-ups.md). The intake question kind, its row, its
test, and the wider wording of `human-gate` for a query are built with piece 6
of [scheduled message intake](scheduled-message-intake.md), and the wider
wording of `protected-file` with its piece 3, which files the report that uses
it.

The checks on the step behind a reason are built (yoyodyne-r3xa), and so is
the `credential` check (yoyodyne-e427), both in `internal/ownership` and
applied to report handlings and escalations. Applying the step checks to asks
is built with yoyodyne-ifd.430.101.

The `install` reason (yoyodyne-la2d) is built in three further items, admitted
by the Lead Product Manager:

1. The registry's closed set and its test accept `install`, and the rule for
   an outage returns it for a provider program that cannot be found, with the
   test that drives a missing program through the rule.
2. The plain wording for every reason, and each place that renders a reason
   taking it from there, with the two tests on wording above.
3. The shipped role contracts and personas, and the harness's check of the
   reason a role gives when it names the operator, list `install`.
