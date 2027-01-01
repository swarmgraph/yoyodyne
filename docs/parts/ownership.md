---
id: ownership
kind: part
title: 'Ownership: who moves each waiting thing next, and when that is the operator'
supports:
    - design-document-upkeep
covers:
    - internal/ownership
    - internal/readmodel/operatoraction.go
    - internal/readmodel/amendments.go
    - internal/runstate/amendment.go
    - internal/chat/amendmentdecision.go
checked_at: 0212cfaed389888df23d8a56e79733b2ebc0f55e
parent: overview
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-23T05:56:33.577326Z
    reason: 'The waiting-document fix (yoyodyne-ifd.436.28) landed on main at 89018663: a document waiting on its kind''s approval setting now names the setting and no work item, and is not a missing capability. This part still said every such entry is counted as a capability the harness lacks, which the design (revision 25) and the code no longer say. The fifth thing the part does and the known traps now say which hands are missing capabilities and which are made by the setting, and that the head wording stays until the heading fix (yoyodyne-rcn0b) lands. No rule changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-23T05:56:33.577326Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6697, for document-6697.1 under the automatic approval policy
---
# Ownership: who moves each waiting thing next, and when that is the operator

Part of: overview

## What the part does

This part decides, in one place, who has to act next on everything the harness lists as waiting: a proposed change to a document, a stopped run, a hold, a stalled queue, a report nobody has handled, a pull request that is not merging, and the rest. Status, the dashboard and Slack print the answer this part gives and work out no owner of their own, so the three cannot disagree about who acts next.

It also decides the one question the product cares most about here: whether something is the operator's. He is named only for a reason on a closed list, eight in the design and seven of them in the code today, and a role that names him for anything else is refused and told which role above it to go to instead. The design behind it is [who owns what, and when it reaches the operator](../designs/ownership-and-the-operator.md), and the constraint it enforces is [the operator owns only what only he can do](../decisions/invariants/the-operator-owns-only-what-only-he-can-do.md).

It does five things:

- Keeps a table of rules, one for each kind of waiting entry. Each rule reads the facts on the entry's own record and answers who moves it next, the one act that ends it, and the command or action that act needs.
- Holds the closed list of reasons the operator may be named for, each with the words a person reads, and the same list as the role contracts teach it.
- Holds the order roles escalate in: a developer or reviewer to the development manager, the development manager to the Lead Product Manager on intent or the architect on design, and every other role to the Lead Product Manager. The operator is on no step of it.
- Checks a request to the operator before it is recorded and again while it waits: a protected file it names must exist and be beyond every grant, the `intake` section of the project's configuration counting as such a file, a hold it names must still stand, a credential it names must be a secret or an account only a person holds rather than read access a role lacks, a repository setting it names must be asked for as a change rather than as something to confirm, and no step may ask him to restart part of the product. A request under `repository-setting` is checked against what the harness read of the repository's settings on the forge, and is recorded with that reading appended, so he sees the current value beside the change he is asked for.
- Records, beside a role's answer, where a decision is the role's but a person has to type the command: either the harness cannot yet carry it out, or the project's approval setting for a kind of document asks for a person. Such an entry stays the role's and is never his decision. One the harness cannot carry out is counted as a capability the harness lacks and names the item that ends it. One the approval setting makes names the setting and no item, because only changing the setting ends it.

Two things the part keeps beside the folder follow from the same rule. The record of proposed changes to documents is one log per product that outlives the run that raised each proposal, and the owning role decides a proposal from its own conversation, under its own authority, writing the same record the operator's command writes. What needs the operator's hand, and how the queue of proposed changes stands, are each worked out once from the durable records for every surface to read.

## Rules that must hold

1. Every kind of waiting entry has a rule in the table, and the table holds no rule for a kind that does not exist. A test fails on either.
2. The operator is named only for one of these reasons: `fundamental-intent` for a change to what the goals admit or refuse, `credential` for a credential or account only a person holds, `install` for a program that has to be installed, or put on the search path, on the machine the harness runs on, `repository-setting` for a forge or repository setting the harness's token cannot change, `protected-file` for a file beyond every grant, `human-gate` for a step the work item reserves for a person, `own-hold` for lifting a hold or pause he placed himself, and `diverged-history` for saying which history is right when a target branch has diverged from the forge. That is eight reasons, exactly as the design's closed list holds them. The code holds seven today: `install` is designed and not yet built, so a provider program that cannot be found is still named under `credential`, with a remedy saying to install the program again or give its full path. A reason is added by revising the design's closed list first, checked against the wording of the invariant; the invariant is amended first only where its wording does not already cover the act, and a code change never adds a reason on its own.
3. A rule's answer that names the operator without a reason from the list is never shown. The entry goes to the Lead Product Manager to classify, as does an entry whose kind has no rule or whose record its rule cannot read. Nothing unowned falls to the operator by default.
4. Only this folder names the operator as the one who moves an entry. Any other code may ask an answer whether it names him, and may not decide that it does. A test reads every Go file in the module and fails on one that does.
5. A reason is dropped from an answer naming anybody but the operator, and an answer naming the operator carries no hand: what is his is his to decide, not a role's decision waiting on his keyboard.
6. The capabilities the harness lacks are a closed set. A record naming one the set does not hold is refused rather than shown, and one the harness has since gained, such as granting an item another raise of its limit, resolves to the role that now decides it.
7. A proposed change is decided by the role that owns the document. The operator decides only a change to the brief or the goals that changes what they admit or refuse, or does not say whether it does; the record says which, never prose. A proposal is decided once, and a decision against a proposal already decided is refused.
8. A request to the operator whose step fails its check while it waits goes back to the role that recorded it, saying why. A hold that cannot be read is treated as standing, because a hold nobody can read is not one that was lifted.
9. A request that names him under `credential` says whether it needs a secret or an account and names which. One that needs only read access to an outside system is refused, because that is a capability the harness lacks and a defect for the Lead Product Manager to admit.
10. The intake brake never summons the operator. Once escalated, its hold is the Lead Product Manager's, with him told, and he may release it.

## What it connects to

- The read model, which builds every waiting entry, fills the facts each rule reads, resolves it here once, and carries the answer to status, the dashboard and Slack.
- The report handlings and the development manager's decisions on stopped runs, which are the records that can say a finding needs the operator, and with which reason.
- The conversations, where an owning role records its decision on a proposed change and where every role's escalations, handlings and questions to the operator are checked against the closed list.
- The operator's own switches: his pause over spending, his hold on intake, and epic mode, read to tell whether a hold he placed still stands.
- The forge, through the conversations: the repository's settings, read by `RepositorySettings` in `internal/publish/repositorysettings.go` and handed to the step check as words (`StepWorld.RepositorySettings`). The same reading is what a management role asks for with a `yoyodyne-forge` block (`internal/chat/forgesettings.go`).
- The list of who hands work to whom (`internal/workflow/handoffs`), which names a kind of waiting entry and asks this part who takes it, rather than stating the role itself. Its tests fail on an entry that states a role where this part has a rule, and on a kind of waiting entry that no handoff names and that has no reason given for it.
- The role contracts and shipped personas, which teach the closed list from the one text this folder holds; tests in this folder and in the configuration package fail on a contract or guide that teaches only part of it.
- [Steps only you can take](../guides/steps-only-you-can-take.md): the guide for the operator, saying which steps are the operator's and how the operator is told of them.

## Where its code is

- The ownership folder: the kinds of waiting entry, the table of rules and the function every surface calls, the closed list of reasons and the words for each, who moves an entry and how each is named in a sentence, the order of escalation, the checks on a request's step and on a credential, the capabilities the harness lacks and the one wait the approval setting makes, and the causes of a stall, an empty developer slot, a stale build, a failing pass and a document kept waiting.
- In the run state folder, the log of proposed changes, the decisions on them, the revisions that name an approved one as carried (with the revision and the run, one entry for each publishing run that has started, and none for a run that never opened), and the landings of those revisions (with the commit), which are the only thing that takes an approved change off the list of those not yet written. A line carrying only a kind of entry the build reading it does not know is read past rather than failing the log, so a build one behind the one that wrote it keeps reading its proposals and decisions.
- In the conversations folder, the owning role's decision on a proposed change.
- In the folder that assembles what status and the dashboard show, what needs the operator's hand and how the queue of proposed changes stands.

## How to test it

Run the project's Go tests for the folders named above. A change to a rule needs a case in the table test that follows the design's table. The tests that drive every rule through every combination of facts must still find no answer naming the operator without a reason from the list, and every reason on the list named by some rule. A change to the closed list starts as a revision of the design's closed list, checked against the invariant's wording, and then changes the list, the words for each reason, and the text the contracts embed, together.

## Known traps

- **Which asks only confirm is read from words.** `ConfirmOnly` takes a request as asking only to confirm where it carries a word for being told, such as confirm, verify or whether, or asks whether something is so, and carries none of the words a change is asked in, such as enable, remove or set. A request worded unusually can pass either way, and a refusal is made only where the forge could be read.
- **A reason says why only he can act, not that he can.** Recording a request with a reason from the list is not enough; its step is checked when it is recorded and again after three days of waiting, and a hold it names is checked on every reading.
- **A role's decision needing his hand is not his decision.** It is listed under its own head. Naming the operator as its owner would tell him a decision is his when it is not.
- **Not every hand is a missing capability.** A document waiting because its kind's approval setting asks for a person names the setting, names no work item, and is not shown to the Lead Product Manager as a defect, because no change to the harness would end it. Until the heading fix (yoyodyne-rcn0b) lands, the head still prints "each the harness's missing capability" over every entry under it, this one included.
- **Who acts next is not who owns.** An answer's `ActsNext` is the operator where the owner's decision needs his hand, and the owner otherwise. It is for saying what work is held on, such as an epic member whose written design waits only on his approval, which no pass of the deciding role can move; the answer's owner stays the role. Use the owner for whose decision it is, and `ActsNext` only for what is held waiting.
- **Asking whether, never naming.** Code outside this folder that needs to know whether an entry is the operator's asks the answer. Writing the operator in by hand fails the module-wide test, which is the point of it.
- **Some rules read words.** Whether a leftover pull request is the development manager's or needs a person with rights on the repository is read from fixed phrases the clean-up code writes. Those phrases are defined here and used there; change them in one place only.
- **An unclassified entry is a defect, not a resting place.** The Lead Product Manager is its owner so that she files the missing rule, not so that entries can sit with her.
- **A missing program still reads as a login.** Until `install` is built, the rule for an outage names a provider program that cannot be found under `credential`, so every surface calls it a login or account problem. Building `install` changes that rule, the words for every reason, and the role contracts together, and this part's rule 2 then stops saying the code holds seven.
