---
id: follow-up-records
kind: part
title: 'Follow-ups: one role waiting on another, with an owner, a check and two deadlines'
supports:
    - design-document-upkeep
covers:
    - internal/followup/followup.go
    - internal/followup/check.go
    - internal/followup/checkrun
checked_at: a9e0851c13356426a2f71b6f38de4bc9b12b7ff3
built: built
parent: stopped-runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-23T02:57:01.042487Z
    reason: Second sending of the follow-ups part split out of the stopped-runs part, which is about 40 bytes under its size limit. The first sending (document-6648.1) was refused by make doccheck because it covered internal/orchestrator/followup*.go, outside what its parent stopped-runs covers. This one covers only follow-up files inside the parent's internal/followup folder, each by an entry more specific than the parent's, so no file is shared; the orchestrator runner stays with the parent until the parent's own revision.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-23T02:57:01.042487Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6650, for document-6650.1 under the automatic approval policy
---
# Follow-ups: one role waiting on another, with an owner, a check and two deadlines

Part of: overview > stopped-runs

## What the part does

When one role waits on another, or on something outside the work, the wait is written down as a follow-up. A follow-up says who waits, who has to act, the one check whose passing ends the wait, and two deadlines. The harness runs the check itself, so nobody has to remember to look, and nothing ends the wait but the check passing or somebody closing it with a reason.

This part was split out of [the stopped runs part](stopped-runs.md) on December 22, 2026, because that part had reached its size limit. Its rules 1 to 3 are that part's rules 18 to 20, with their wording unchanged.

## Rules that must hold

1. A follow-up names who waits and who owns it. The operator owns one only for a reason on his closed list, and never one that he or his assistant recorded. It is about at least one record, has one check from a closed list, and has two deadlines: back to its owner, then later to the owner's manager.
2. A follow-up ends only when its check passes, or when its owner, whoever waits, or the operator closes it with a reason. Being read or acknowledged ends nothing.
3. A check that could not be run has not passed. A follow-up's latest result is written only when it changes, so it says when the current answer began.
4. A check is chosen from a closed list kept in the harness's code, and names its arguments, never a command. The list is: an item closed; every item an item depends on closed; an item no longer parked; an item with a run that landed on the target branch; a pull request merged; a stopped run's stop gone from the development manager's list; a run whose recovery step had an unknown result read again; a report's handling recorded; an exchange between roles closed; a proposed change decided; a document landed on the target branch; a file existing at a path on the target branch; a hold released; a provider usable again; an environment check the harness supplies; and a command check the project declares by name in its configuration.
5. A check off the list, an argument the check does not take, a missing argument, and a value its argument cannot read are refused when the follow-up is written. A check name that reads as a command line is refused and told so.

Rules 1, 2, 4 and 5 are enforced in code with a refusal. Rule 3 is enforced by how the check runner writes a result.

## What it connects to

- The ownership registry, which resolves a follow-up's owner and the manager its second deadline goes to.
- The tracker, the forge, the run records, the report and exchange stores, and the machine, which the checks read.
- The project's configuration, which declares the command checks by name.
- Recording work a role finished in its own conversation, `internal/finishedwork`, which writes one follow-up owned by the Lead Product Manager whose check is the item closed, and closes it as hers when she sends the item back. The check runner ends it once she closes the item ([the design](../designs/finished-conversation-work.md)).
- The orchestrator's runner for open follow-ups, `internal/orchestrator/followups.go`, which runs a round of checks on a schedule. It is still listed in the stopped runs part, which covers it.
- The orchestrator's writer of the follow-ups for missing child links, `internal/orchestrator/childlinks.go`, which writes one owned by the parent's owner for each child its parent does not link to, when a document run lands, whoever records the landing, and when a watch session starts; the check for one already there and the write are one step under the store's lock, so two processes at once write one; each records the branch and commit the link was found missing at (`ReadFrom`), and what could not be written is noted on the document's work item ([a parent's missing child links reach its owner](../designs/missing-child-links-reach-their-owner.md)). The harness is who waits on those, so nobody is told when one passes. The tree they read is the tree check's, read from Git at one commit (`internal/doctree/atcommit.go`).
- The orchestrator's wake for a missing child link past its first deadline, `internal/orchestrator/childlinkwake.go`, which starts the owner's recurring pass with the parents and children listed, at most 20 parents a pass, whether or not epic mode is on. When that pass completes, the time is recorded on the follow-up (`OwnerWokenAt`, through `FollowUpStore.OwnerWoken`), and the same follow-up wakes nobody for 24 hours after it. No other kind of follow-up starts a pass this way.
- The conversations, `internal/chat/childlinks.go`, which read the open follow-ups for missing child links: while epic mode is on, a revision by the owner of one that only adds the links they ask for is let through without naming an epic.

The design this part carries out is [Follow-ups](../designs/follow-ups.md): every wait has an owner, a check the harness runs, and two deadlines.

## Where its code is

The follow-up record, its owner, its deadlines and its states are `internal/followup/followup.go`. The closed list of checks, the arguments each takes, and the refusals of rule 5 are `internal/followup/check.go`. Running the checks is the check runner folder, `internal/followup/checkrun`: `runner.go` runs one round over the open follow-ups and writes a result only when it changes, `environment.go` runs the environment checks the harness supplies, among them enough space free on a folder's disk, which passes at the warning level, `diskhold.go` reads the hold on new work for low disk space back from its open follow-up, which is the only record that hold has, `itemclosed.go` reads from the tracker whether an item is closed, `commands.go` runs the command checks a project declares, `childlinked.go` runs the check that a parent document links down to a child, reading the document tree on the branch the follow-up names, once for each commit it is at and whatever branch the main checkout is on, and recording that it could not be run while that branch does not yet hold the commit the link was found missing at, and recording that it could not be run where either document may be a file whose header this build cannot read, and `tell.go` tells whoever waits when a deadline passes.

## How to test it

Run the project's Go tests for `internal/followup` and `internal/followup/checkrun`. A check added to the closed list needs a test that it is on both the list of names and the list of arguments, because a test holds the two together. A change to the runner needs a test that a check which could not be run is recorded as not passed, and that a result unchanged since the last round writes nothing.

## Known traps

- **Never let a follow-up carry a command.** The command check names a check the project declares; the command itself lives in the project's configuration, so a role writing a follow-up has no way to put a command in front of the harness.
- **Not run is not passed.** A tracker that could not be read or a forge that did not answer leaves the follow-up open; reading either as a pass would end a wait nobody finished.
- **The main checkout can be behind a landing.** Unsaved work in it can hold the local target branch back, and it can be on another branch altogether. A check that reads documents there reads the branch by name, and takes nothing missing from it as gone until it holds the landing the follow-up was written from.
- **A check on the closed list still needs code to run it.** The watch session is given that code in `openCheckRunner` (`internal/cli/schedule.go`). A follow-up whose check has none is recorded as not run at every round and never ends by itself.
- **Reading is not closing.** Marking a follow-up read, or a role saying it has seen it, does not end it; only the check or a closure with a reason does.