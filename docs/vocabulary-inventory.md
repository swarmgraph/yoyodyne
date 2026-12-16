# The harness's own vocabulary

Every term of art the harness uses where a person or a role reads it: where it
appears, how often, what it means in one plain sentence, and the decision made
on it — replace it with ordinary words, or register it in
[the register](terms.md) as a term that names something real. The operator
asked for it on 2026-09-27, after a program manager's report reached them saying
"environmental stop" and "idle bound" and nothing told them what either meant.
It is the inventory of the harness's coined vocabulary (yoyodyne-ifd.437.18).
The Lead Product Manager made the decisions on every term in it on 2026-10-08.

**This document is generated. Edit the script, not this file.** Run
`go run ./scripts/vocabulary > docs/vocabulary-inventory.md` from the
repository root. The terms, what they mean, and what was decided for each are
in `internal/terms/inventory`; the counts are measured each time it
runs. These were measured on 2026-12-16.

## The decisions

The decisions below were made on 2026-10-08. The inventory began as a list of
proposals; the Lead Product Manager recorded on the inventory's work item
(yoyodyne-ifd.437.18) that every one of them stands as decided, unchanged, and
the items admitted beside it carry the decisions out:

- replacing the coined vocabulary in printed strings, role contracts, shipped
  personas, and pass prompts (yoyodyne-ifd.437.19);
- replacing it in the shipped guides (yoyodyne-ifd.437.20);
- the architect replacing it in the governed documents (yoyodyne-ifd.437.21);
- the terms check, which refuses a compound word that is neither registered,
  replaced, a term below, ordinary English, nor on the list at the end of this
  document (yoyodyne-ifd.437.22).

Three terms are already being replaced on their own item — 'environmental
stop', 'idle bound', and 'stall continuation' (yoyodyne-ifd.437.17) — and
what roles write for a person is being held to the register on its own item
too (yoyodyne-ifd.437.16). When a decision changes, change the term's entry in
`internal/terms/inventory` and run the script again, so this document
says what stands.

The "In the register today" column says how far each decision has been carried
out: a term decided for registration reads "registered" once its row is
written, and a term decided for replacement reads "replaced" once
[the register](terms.md) lists it as replaced, which is when the terms check
begins refusing it.

A term decided for replacement keeps its name wherever it is an identifier: a
type, a field in a stored record, a configuration key, a package. What changes
is the words a person or a role reads.

## What was counted

- **Printed strings:** every string literal holding a space in the Go source,
  outside tests and test data, counted by package. That is what the commands
  print and their help, `yoyo status`, the development manager's list of
  stopped runs, Slack messages, and the read model the dashboard shows — and the
  role contracts and pass prompts too, which are Go strings. The dashboard's own
  files under `internal/dashboard/assets` are read whole.
- **Personas:** the shipped personas and bundle under
  `internal/config/builtin`.
- **Guides:** the README and every Markdown file under `docs/` that is
  not a governed document, the register, a record under `docs/diagnoses`,
  `docs/history`, `docs/history/experiments` or `docs/releases`, or this document.
- **Governed documents:** every Markdown file under `docs/product`,
  `docs/designs`, and `docs/decisions`, less its frontmatter.

The example of what not to write that the personas and the role contracts
quote on purpose — *stopped by the harness's idle bound when the provider's
stream went silent, settled as an environmental stop* — is not counted: it is
meant to stay where it is.

A count is of occurrences, matched at the start of a word and ignoring case, so
a stem counts its inflections: `docket` counts `docketed`. A
term written in parts is matched however its parts are spaced. Where a term's
ordinary use cannot be told from its use as a term, the entry says so, and its
count is an upper bound.

Not counted: the tracker's own items, which are the Lead Product Manager's to
reword; the records under `docs/`, which say what was true on a date in
the words used then; code comments; and a string literal with no space in it,
which is a key or an identifier rather than words anybody reads.

## Summary

| Term | Decided | In the register today | Printed strings | Personas | Guides | Governed documents |
|---|---|---|---:|---:|---:|---:|
| [`stoppage`](#stoppage) | replace | — | 237 | 2 | 174 | 13 |
| [`docket`](#docket) | replace | registered | 332 | 1 | 334 | 19 |
| [`crossing`](#crossing) | replace | — | 57 | 0 | 80 | 9 |
| [`carry-out`](#carry-out) | replace | — | 50 | 0 | 35 | 1 |
| [`environmental stop`](#environmental-stop) | replace | replaced | 4 | 0 | 50 | 0 |
| [`idle bound`](#idle-bound) | replace | replaced | 4 | 0 | 0 | 0 |
| [`provider's stream`](#providers-stream) | replace | — | 8 | 0 | 10 | 4 |
| [`stall`](#stall) | replace | — | 209 | 0 | 275 | 80 |
| [`continuation`](#continuation) | replace | — | 112 | 0 | 118 | 70 |
| [`lane`](#lane) | replace | — | 201 | 30 | 168 | 154 |
| [`summons`](#summons) | replace | — | 44 | 2 | 57 | 4 |
| [`park`](#park) | register | registered | 186 | 0 | 276 | 61 |
| [`pull`](#pull) | replace | — | 379 | 6 | 422 | 139 |
| [`the line`](#the-line) | replace | — | 100 | 2 | 212 | 53 |
| [`brake`](#brake) | replace | registered | 98 | 5 | 149 | 35 |
| [`probe`](#probe) | replace | — | 149 | 8 | 174 | 20 |
| [`watch session`](#watch-session) | replace | — | 118 | 1 | 196 | 39 |
| [`the standing`](#the-standing) | replace | — | 53 | 16 | 77 | 47 |
| [`settle`](#settle) | replace | — | 395 | 4 | 422 | 80 |
| [`witness`](#witness) | register | registered | 21 | 0 | 23 | 1 |
| [`drain`](#drain) | replace | — | 59 | 2 | 132 | 17 |
| [`mover`](#mover) | replace | — | 85 | 0 | 37 | 11 |
| [`shadow review`](#shadow-review) | register | registered | 50 | 0 | 35 | 4 |
| [`landing`](#landing) | replace | — | 585 | 7 | 633 | 409 |
| [`exchange`](#exchange) | register | registered | 176 | 1 | 151 | 60 |
| [`intake hold`](#intake-hold) | register | registered | 226 | 2 | 188 | 151 |
| [`operator hold`](#operator-hold) | replace | replaced | 9 | 0 | 25 | 2 |
| [`sweep`](#sweep) | register | registered | 196 | 7 | 439 | 33 |
| [`firing`](#firing) | replace | — | 68 | 1 | 109 | 3 |
| [`pass`](#pass) | replace | — | 469 | 5 | 716 | 237 |
| [`context bundle`](#context-bundle) | replace | — | 2 | 0 | 16 | 10 |
| [`repair`](#repair) | register | registered | 564 | 24 | 731 | 282 |
| [`repair grant`](#repair-grant) | replace | — | 48 | 0 | 44 | 4 |
| [`needs-a-human`](#needs-a-human) | replace | — | 28 | 2 | 78 | 5 |
| [`integration target`](#integration-target) | replace | replaced | 4 | 0 | 3 | 0 |
| [`promotion`](#promotion) | replace | — | 211 | 2 | 492 | 126 |
| [`lease`](#lease) | replace | — | 90 | 0 | 259 | 166 |
| [`floor`](#floor) | replace | — | 75 | 0 | 27 | 12 |
| [`triage`](#triage) | register | registered | 446 | 5 | 383 | 22 |
| [`protected path`](#protected-path) | register | registered | 31 | 0 | 136 | 21 |
| [`direct-work`](#direct-work) | register | registered | 19 | 0 | 48 | 0 |
| [`side thread`](#side-thread) | register | registered | 146 | 0 | 92 | 16 |
| [`raise`](#raise) | replace | — | 43 | 1 | 21 | 5 |
| [`remit`](#remit) | replace | — | 12 | 1 | 28 | 18 |
| [`wake`](#wake) | replace | — | 88 | 0 | 88 | 39 |
| [`gate`](#gate) | replace | replaced | 57 | 6 | 100 | 19 |
| [`usage window`](#usage-window) | replace | replaced | 7 | 0 | 40 | 0 |
| [`sink`](#sink) | replace | registered | 98 | 1 | 234 | 36 |
| [`heartbeat`](#heartbeat) | keep | registered | 5 | 0 | 36 | 1 |
| [`steer`](#steer) | keep | registered | 13 | 0 | 74 | 6 |
| [`handback`](#handback) | keep | registered | 24 | 0 | 14 | 0 |
| [`discharge`](#discharge) | keep | registered | 33 | 0 | 25 | 2 |
| [`re-arm`](#re-arm) | keep | registered | 124 | 0 | 117 | 5 |
| [`seat`](#seat) | keep | registered | 15 | 1 | 35 | 13 |
| [`minute zero`](#minute-zero) | keep | registered | 4 | 0 | 2 | 0 |

## The terms

### stoppage

- **Means:** A run that stopped and is waiting for the development manager to decide what happens to it.
- **Decided:** replace it. Write instead: a stopped run, or a run that stopped.
- **Where:** 426 in all, in 54 places: `internal/orchestrator` 88, `internal/runstate` 42, `internal/chat` 29, `internal/triage` 24, `internal/cli` 23, `docs/guides/work/decisions-and-watching.md` 22, and 48 more.

### docket

- **Means:** The development manager's list of stopped runs, runs that died before they started, and items dispatch would not start; `docketed` is being put on it.
- **Decided:** replace it. Write instead: the development manager's list of stopped runs; for `docketed`, put in front of the development manager. The register's row is retired once the replacements land; `DocketStore` and other identifiers keep their names.
- **Where:** 686 in all, in 73 places: `internal/orchestrator` 124, `internal/cli` 52, `internal/chat` 47, `internal/runstate` 45, `docs/guides/work/decisions-and-watching.md` 34, `docs/guides/recovering-interrupted-runs.md` 32, and 67 more.
- **Note:** Registered today. It is decided for replacement because it is the most frequent term in this inventory and the operator asked what `docketed` meant.

### crossing

- **Means:** Two things: the development manager raising one item's budget cap by one step past a refusal, with a reason; and a conversation turn answered by a permitted alternate model when the configured one refused.
- **Decided:** replace it. Write instead: for a budget, raising the cap ("raised the repair cap to 3"); for a model, a turn answered by the alternate model. The triage decision value `cross` keeps its name.
- **Where:** 146 in all, in 30 places: `docs/guides/configuration/triage-thresholds.md` 31, `internal/runstate` 17, `internal/chat` 16, `docs/guides/configuration/recovery.md` 12, `internal/notify` 11, `docs/guides/conversation/deciding-stopped-work.md` 10, and 24 more.

### carry-out

- **Means:** The harness acting on a decision the development manager recorded about a stopped run.
- **Decided:** replace it. Write instead: carrying out her decision; for the queue of them, decisions waiting to be carried out.
- **Where:** 86 in all, in 26 places: `internal/runstate` 25, `internal/orchestrator` 11, `docs/guides/reading-where-things-stand.md` 5, `docs/guides/work/choosing-the-work.md` 5, `docs/guides/work/decisions-and-watching.md` 5, `internal/dashboard/assets/dashboard.js` 4, and 20 more.
- **Note:** Only the hyphenated noun is counted; the verb `carry out` is ordinary.

### environmental stop

- **Means:** A run ended by something outside the work — the sandbox, the network, the tracker, a provider limit — which spends none of the item's budgets.
- **Decided:** replace it. Write instead: stopped by something outside the work, naming what it was.
- **Where:** 54 in all, in 3 places: `docs/guides/run-stops/run-ending-sites.md` 50, `internal/terms/inventory` 3, `internal/terms` 1.
- **Note:** The item replacing the three words the operator met first (yoyodyne-ifd.437.17) replaces this one. `environmental refusal` and `environmental cause` are counted with it.

### idle bound

- **Means:** The harness ending a run whose AI session produced no output for a set time.
- **Decided:** replace it. Write instead: the time limit on a session that produces no output: "produced no output for five minutes, so the harness ended the run".
- **Where:** 4 in all, in 2 places: `internal/terms` 2, `internal/terms/inventory` 2.
- **Note:** The item replacing the three words the operator met first (yoyodyne-ifd.437.17) replaces this one.

### provider's stream

- **Means:** The output of the AI session running a role; `went silent` is that output stopping.
- **Decided:** replace it. Write instead: the AI session's output; for `went silent`, produced no output.
- **Where:** 22 in all, in 16 places: `internal/terms/inventory` 5, `internal/orchestrator` 2, `docs/guides/providers/what-a-provider-session-is-held-to.md` 2, `internal/cli` 1, `docs/guides/clearing-up-after-interrupted-runs.md` 1, `docs/guides/configuration/conversations-and-reach.md` 1, and 10 more.

### stall

- **Means:** Nothing starting although work is ready, or a session producing no output.
- **Decided:** replace it. Write instead: nothing is starting although work is ready; or, of a session, produced no output.
- **Where:** 564 in all, in 85 places: `internal/runstate` 49, `docs/guides/when-a-provider-stalls.md` 38, `internal/dashboard/assets/dashboard.js` 37, `docs/guides/reporting/reporting-into-slack.md` 35, `docs/guides/why-work-is-not-starting.md` 33, `internal/cli` 32, and 79 more.
- **Note:** Counts include the `--stall-after` flag of `yoyo work`, whose name changes only with the command; a rename is its own decision.

### continuation

- **Means:** Resuming a stopped run in its kept worktree and session rather than starting it fresh; a `stall continuation` resumes one ended for producing no output, a `repair continuation` resumes one mid-repair.
- **Decided:** replace it. Write instead: resuming the stopped run in the same session.
- **Where:** 300 in all, in 65 places: `internal/orchestrator` 65, `docs/designs/orchestrator-boundaries.md` 28, `docs/guides/configuration/triage-decisions.md` 25, `internal/runstate` 18, `docs/designs/fresh-factory-health-and-preserved-run-recovery.md` 12, `internal/cli` 10, and 59 more.
- **Note:** The item replacing the three words the operator met first (yoyodyne-ifd.437.17) replaces `stall continuation`.

### lane

- **Means:** The work stream one program manager owns, identified by its tracker label.
- **Decided:** replace it. Write instead: work stream, the word the register's `program manager` row already uses; for `lane report`, the program manager's report; for `lane label`, the work stream's label.
- **Where:** 553 in all, in 61 places: `docs/designs/program-manager.md` 93, `internal/chat` 84, `docs/guides/conversation/program-managers.md` 32, `internal/runstate` 23, `docs/guides/developing-yoyo/authority-inventory.md` 23, `docs/guides/configuration/configuration-roles.md` 20, and 55 more.

### summons

- **Means:** The harness starting a development manager turn at once rather than at its next scheduled time.
- **Decided:** replace it. Write instead: starts the development manager's turn at once.
- **Where:** 107 in all, in 24 places: `internal/orchestrator` 15, `docs/guides/configuration/recurring-tasks.md` 12, `docs/guides/configuration/watching-and-waiting.md` 12, `internal/cli` 9, `internal/runstate` 9, `docs/guides/steps-only-you-can-take.md` 7, and 18 more.

### park

- **Means:** Keeping an item in the Lead Product Manager's order but stopping the harness from selecting it until somebody releases it with `unpark`, with the reason shown wherever it is listed.
- **Decided:** register it, with the meaning above: `park` and `unpark` are actions a role records and the operator reads in backlog listings, so the word is a name rather than decoration.
- **Where:** 523 in all, in 89 places: `internal/chat` 55, `internal/orchestrator` 50, `docs/guides/work/how-a-run-ends.md` 30, `docs/guides/work/choosing-the-work.md` 25, `internal/cli` 20, `docs/designs/follow-ups.md` 17, and 83 more.

### pull

- **Means:** One time the harness picks the next ready item and starts a run on it.
- **Decided:** replace it. Write instead: the next time the harness picks work.
- **Where:** 946 in all, in 115 places: `internal/orchestrator` 126, `docs/guides/work/choosing-the-work.md` 61, `internal/cli` 40, `internal/runstate` 40, `internal/notify` 37, `internal/readmodel` 37, and 109 more.
- **Note:** `pull request` is not counted. `git pull` and other ordinary uses are, so the counts are an upper bound.

### the line

- **Means:** The harness pictured as a production line choosing and running work, as in "the line is choosing nothing".
- **Decided:** replace it. Write instead: the harness, or say what is happening: "no work is starting".
- **Where:** 367 in all, in 99 places: `internal/notify` 34, `docs/guides/what-waits-on-you.md` 19, `docs/guides/reading-the-dashboard-page.md` 16, `docs/guides/reading-where-things-stand.md` 14, `internal/orchestrator` 12, `docs/guides/conversation/slack-and-the-terminal.md` 10, and 93 more.
- **Note:** Counts include ordinary uses such as "the top line" of a message, so they are an upper bound.

### brake

- **Means:** The automatic hold on starting new work after a set number of blocked runs in a row, also written `storm brake`.
- **Decided:** replace it. Write instead: the automatic stop on starting work; for `braked`, stopped. The register's row is retired once the replacements land.
- **Where:** 287 in all, in 51 places: `docs/guides/configuration/watching-and-waiting.md` 23, `docs/guides/reporting/reporting-into-slack.md` 20, `internal/runstate` 18, `docs/guides/steps-only-you-can-take.md` 17, `internal/orchestrator` 16, `internal/chat` 15, and 45 more.
- **Note:** Registered today. Decided for replacement because the operator has asked for 'stopped' in place of 'braked'.

### probe

- **Means:** Two things: one trial run started under the automatic stop to see whether work can land again; and the first command a developer runs in its worktree to show commands can run there.
- **Decided:** replace it. Write instead: a trial run; for the developer's, a first command run to show commands work. The decision value `probe` and the verification block's `probe` field keep their names.
- **Where:** 351 in all, in 57 places: `internal/orchestrator` 39, `internal/runstate` 38, `docs/guides/waiting-out-a-provider-or-network.md` 32, `docs/guides/configuration/watching-and-waiting.md` 23, `docs/guides/configuration/recovery.md` 20, `docs/guides/steps-only-you-can-take.md` 20, and 51 more.

### watch session

- **Means:** The long-running `yoyo work --watch` process that picks ready work and starts runs.
- **Decided:** replace it. Write instead: the process that starts work, or `yoyo work --watch` where the command is the point.
- **Where:** 354 in all, in 74 places: `internal/orchestrator` 25, `internal/runstate` 19, `internal/cli` 16, `internal/readmodel` 16, `internal/ownership` 14, `docs/guides/reporting/reporting-into-slack.md` 14, and 68 more.

### the standing

- **Means:** The list of role instances and what each is doing, where a restart request is shown.
- **Decided:** replace it. Write instead: the list of role instances.
- **Where:** 193 in all, in 67 places: `internal/dashboard/assets/dashboard.js` 22, `docs/guides/reading-the-dashboard-page.md` 15, `internal/config` 10, `docs/designs/reports-nobody-reads.md` 10, `docs/guides/reporting/what-agents-report.md` 9, `docs/parts/dashboard.md` 9, and 61 more.
- **Note:** Counts include ordinary uses such as "the standing decision", so they are an upper bound.

### settle

- **Means:** Bringing something interrupted or half-finished to a recorded end: a run, a directive, a promotion.
- **Decided:** replace it. Write instead: finish, resolve, or record how it ended — whichever the sentence means.
- **Where:** 901 in all, in 152 places: `internal/orchestrator` 111, `internal/cli` 51, `docs/guides/recovering-interrupted-runs.md` 51, `internal/runstate` 37, `internal/chat` 35, `docs/guides/clearing-up-after-interrupted-runs.md` 35, and 146 more.

### witness

- **Means:** The tracker's recorded copy of an item's `Goal served:` line, kept so a destroyed attribution can be found and restored; `yoyo goals witness` records it.
- **Decided:** register it, with the meaning above: it is a subcommand of `yoyo goals`, so the word is typed and cannot be swept out of its help without renaming the command.
- **Where:** 45 in all, in 10 places: `internal/cli` 13, `docs/guides/configuration/goals.md` 12, `docs/guides/documents/goals-and-staleness.md` 10, `internal/beads` 3, `internal/goal` 2, `internal/backlogrepair` 1, and 4 more.

### drain

- **Means:** A queue emptying, or a restarting process waiting for the runs it hosts to finish first.
- **Decided:** replace it. Write instead: empties; for a restart, waiting for its runs to finish. `execution.redeploy_drain_limit` keeps its name.
- **Where:** 210 in all, in 53 places: `internal/orchestrator` 21, `docs/guides/restarting-into-a-deployed-build.md` 18, `docs/guides/work/decisions-and-watching.md` 18, `docs/guides/configuration/watching-and-waiting.md` 16, `internal/runstate` 14, `internal/cli` 11, and 47 more.

### mover

- **Means:** Whoever an item or a stopped run is waiting on to act next.
- **Decided:** replace it. Write instead: who it is waiting on. The `waiting_on` field keeps its name.
- **Where:** 133 in all, in 25 places: `internal/dashboard/assets/dashboard.js` 57, `internal/triage` 21, `docs/designs/program-manager.md` 7, `docs/guides/blocked-list-and-problems.md` 6, `docs/guides/reading-the-dashboard-page.md` 6, `docs/guides/what-waits-on-you.md` 5, and 19 more.

### shadow review

- **Means:** A second review of the same change by another model, recorded for comparison and deciding nothing.
- **Decided:** register it, with the meaning above: it is the `--shadow` flag of `yoyo review`.
- **Where:** 89 in all, in 13 places: `internal/cli` 26, `docs/guides/work/what-the-reviewer-is-shown.md` 18, `docs/guides/configuration/run-models.md` 14, `internal/dashboard/assets/dashboard.css` 6, `internal/orchestrator` 6, `internal/config` 4, and 7 more.

### landing

- **Means:** A change merging onto the target branch; in a developer's reply, its claim of what that merge does to the item — closes it, lands evidence, or escalates.
- **Decided:** replace it. Write instead: merge, or merged change; for a developer's claim, what the change does to the item. The `yoyodyne-landing` block keeps its name.
- **Where:** 1634 in all, in 165 places: `internal/orchestrator` 182, `internal/runstate` 114, `docs/guides/configuration/where-checks-run.md` 71, `internal/cli` 61, `docs/guides/checks-and-review-limits.md` 52, `docs/designs/integrating-to-a-local-branch.md` 47, and 159 more.

### exchange

- **Means:** A question one role puts to another, which the harness delivers by invoking the other role and records with what it cost.
- **Decided:** register it, with the meaning above: it is the command `yoyo exchange`.
- **Where:** 388 in all, in 51 places: `internal/exchange` 56, `internal/cli` 41, `docs/parts/reports-and-asks.md` 27, `docs/designs/management-and-supervision.md` 23, `internal/notify` 20, `internal/runstate` 20, and 45 more.
- **Note:** Counts include ordinary uses, so they are an upper bound.

### intake hold

- **Means:** A stop on the harness choosing new work by itself, placed by the operator or by the automatic stop; `yoyo release` lifts it, and work already running carries on.
- **Decided:** register it, with the meaning above: it names the operator's control over autonomous work, is written in an architectural invariant, and has its own command to lift it.
- **Where:** 567 in all, in 101 places: `internal/orchestrator` 51, `docs/designs/scheduled-message-intake.md` 49, `internal/runstate` 37, `internal/cli` 31, `internal/chat` 26, `internal/notify` 26, and 95 more.

### operator hold

- **Means:** The operator pausing everything the harness would spend on a provider, with `yoyo pause`.
- **Decided:** replace it. Write instead: the operator's pause, after the command that sets it.
- **Where:** 36 in all, in 15 places: `docs/guides/work/delivery-pipeline-outcomes.md` 7, `docs/guides/work/delivery-pipeline-baseline.md` 6, `internal/terms` 5, `docs/guides/slack/slack-channel.md` 4, `internal/terms/inventory` 3, `docs/designs/machine-home.md` 2, and 9 more.

### sweep

- **Means:** One run of a recurring task and the record it leaves; `yoyo sweeps` reads them.
- **Decided:** register it, with the meaning above: it is the command `yoyo sweeps` and the heading every recurring task's findings are listed under.
- **Where:** 675 in all, in 88 places: `internal/orchestrator` 74, `docs/guides/clearing-up-after-interrupted-runs.md` 67, `internal/cli` 49, `docs/guides/recovering-interrupted-runs.md` 49, `internal/runstate` 39, `docs/guides/reading-what-the-recurring-tasks-found.md` 29, and 82 more.

### firing

- **Means:** One scheduled run of a recurring task, as in `FAILED FIRING`.
- **Decided:** replace it. Write instead: run of the task; `FAILED FIRING` becomes `FAILED RUN`.
- **Where:** 181 in all, in 32 places: `docs/guides/configuration/recurring-tasks.md` 40, `docs/guides/reading-what-the-recurring-tasks-found.md` 26, `internal/orchestrator` 22, `internal/runstate` 16, `internal/notify` 10, `internal/cli` 8, and 26 more.

### pass

- **Means:** One scheduled turn of a program manager, the supervisor, or the scheduler.
- **Decided:** replace it. Write instead: turn, or run — whichever the role does.
- **Where:** 1427 in all, in 146 places: `internal/orchestrator` 127, `docs/guides/reading-what-the-recurring-tasks-found.md` 101, `internal/cli` 78, `docs/guides/configuration/recurring-tasks.md` 68, `docs/designs/program-manager.md` 58, `docs/guides/supervisor-passes.md` 57, and 140 more.
- **Note:** Only noun phrases are counted; the verb, as in "checks pass", is ordinary.

### context bundle

- **Means:** The documents and state a role is given to read at the start of each turn.
- **Decided:** replace it. Write instead: what the role is given to read at the start of its turn.
- **Where:** 28 in all, in 14 places: `docs/parts/conversations.md` 4, `docs/designs/documents-pass.md` 4, `docs/guides/work/delivery-pipeline-baseline.md` 3, `docs/designs/v1-harness-roles-and-stores.md` 3, `internal/terms/inventory` 2, `docs/guides/configuration/artifacts.md` 2, and 8 more.

### repair

- **Means:** A developer's further attempt at its own change, in the same worktree, after a failed check or review findings; `yoyo triage repair` asks for one.
- **Decided:** register it, with the meaning above: it is a `yoyo triage` verb and a budget the status line counts.
- **Where:** 1601 in all, in 159 places: `internal/orchestrator` 253, `internal/cli` 59, `internal/chat` 57, `docs/guides/run-stops/what-stops-a-run.md` 56, `internal/runstate` 55, `docs/guides/configuration/triage-thresholds.md` 40, and 153 more.
- **Note:** Counts include ordinary uses such as "backlog repair", so they are an upper bound.

### repair grant

- **Means:** The development manager allowing a stopped item further review rounds.
- **Decided:** replace it. Write instead: further review rounds granted.
- **Where:** 96 in all, in 30 places: `internal/orchestrator` 19, `docs/guides/configuration/triage-thresholds.md` 14, `internal/triage` 10, `internal/runstate` 7, `internal/cli` 6, `internal/chat` 3, and 24 more.

### needs-a-human

- **Means:** The line in `yoyo status` and the channel listing what is waiting on a person.
- **Decided:** replace it. Write instead: waiting on you, the operator's own words.
- **Where:** 113 in all, in 52 places: `docs/guides/what-waits-on-you.md` 9, `internal/readmodel` 8, `docs/guides/blocked-list-and-problems.md` 7, `docs/guides/reading-what-the-recurring-tasks-found.md` 7, `docs/guides/steps-only-you-can-take.md` 7, `docs/guides/reading-where-things-stand.md` 6, and 46 more.

### integration target

- **Means:** The branch an approved change is merged onto.
- **Decided:** replace it. Write instead: target branch, which the same strings already use.
- **Where:** 7 in all, in 4 places: `internal/terms` 2, `internal/terms/inventory` 2, `docs/guides/work/delivery-pipeline-baseline.md` 2, `docs/guides/configuration/conversations-and-reach.md` 1.

### promotion

- **Means:** Moving the target branch forward to include an approved change.
- **Decided:** replace it. Write instead: merging the change onto the target branch.
- **Where:** 831 in all, in 101 places: `internal/orchestrator` 98, `internal/runstate` 37, `docs/guides/work/landing-a-change.md` 33, `docs/designs/v1-harness-design.md` 33, `docs/guides/run-stops/run-ending-sites.md` 32, `docs/guides/configuration/publishing.md` 28, and 95 more.
- **Note:** An architectural invariant says `promotion`; its wording is the architect's.

### lease

- **Means:** A lock one process holds so no other process does the same thing at the same time.
- **Decided:** replace it. Write instead: lock.
- **Where:** 515 in all, in 94 places: `docs/guides/developing-yoyo/not-authority-checks.md` 56, `internal/runstate` 36, `docs/guides/developing-yoyo/authority-inventory-runs.md` 34, `docs/designs/fresh-factory-health-and-preserved-run-recovery.md` 27, `docs/designs/stopped-runs-design.md` 18, `docs/designs/working-alongside-other-contributors.md` 15, and 88 more.
- **Note:** `release` is a different word and is not counted.

### floor

- **Means:** A total that is at least the figure shown, because some runs could not be priced in full.
- **Decided:** replace it. Write instead: at least: "at least $4.20; 2 runs could not be priced".
- **Where:** 114 in all, in 31 places: `internal/dashboard/assets/chart.umd.js` 37, `internal/cli` 10, `docs/designs/reducing-what-the-factory-costs.md` 9, `internal/dashboard/assets/delivery-figures.js` 5, `docs/guides/developing-yoyo/what-the-checks-hold.md` 5, `docs/guides/reporting/what-the-work-cost.md` 5, and 25 more.

### triage

- **Means:** The development manager deciding what happens to each stopped run, and `yoyo triage` carrying the decision out.
- **Decided:** register it, with the meaning above: it is the command `yoyo triage`.
- **Where:** 856 in all, in 85 places: `internal/orchestrator` 146, `internal/runstate` 82, `internal/cli` 69, `internal/chat` 68, `docs/guides/configuration/triage-thresholds.md` 50, `internal/triage` 26, and 79 more.

### protected path

- **Means:** A path a developer's change may not touch unless its work item carries a `protected-path grant:` line naming it.
- **Decided:** register it, with the meaning above: it is the grant line an item carries and the refusal a developer receives.
- **Where:** 188 in all, in 47 places: `docs/guides/developing-yoyo/authority-inventory-runs.md` 35, `internal/orchestrator` 14, `docs/guides/configuration/artifacts.md` 11, `docs/designs/integrating-to-a-local-branch.md` 11, `docs/guides/configuration/protected-paths-and-proposals.md` 9, `docs/guides/work/running-an-item.md` 8, and 41 more.

### direct-work

- **Means:** The two authorities a person can hold in a project's configuration: `own-intent`, over what the product is for, and `direct-work`, over work already running.
- **Decided:** register it, with the meaning above: they are configuration values a person writes.
- **Where:** 67 in all, in 14 places: `docs/guides/configuration/agents.md` 15, `docs/guides/slack/slack-setup.md` 9, `internal/slack` 7, `docs/guides/slack/slack-steering.md` 6, `internal/cli` 5, `internal/config` 5, and 8 more.

### side thread

- **Means:** A secondary conversation a role opens to work something out, which judges and drafts but acts on nothing, and merges its conclusion back into the main conversation.
- **Decided:** register it, with the meaning above: register `side thread` and write it for `side stream`, which is the same thing; the `sidestream` package keeps its name.
- **Where:** 254 in all, in 27 places: `internal/cli` 46, `internal/runstate` 39, `internal/sidestream` 36, `docs/guides/developing-yoyo/authority-inventory.md` 26, `docs/guides/configuration/conversations-and-reach.md` 20, `internal/agentcontext` 14, and 21 more.

### raise

- **Means:** A role putting an item in front of the development manager as unmeetable as written.
- **Decided:** replace it. Write instead: escalating the item as unmeetable.
- **Where:** 70 in all, in 21 places: `internal/chat` 27, `docs/guides/conversation/deciding-stopped-work.md` 8, `internal/runstate` 5, `internal/triage` 4, `docs/guides/work/how-a-run-ends.md` 3, `docs/designs/ownership-and-the-operator.md` 3, and 15 more.

### remit

- **Means:** What a program manager is responsible for.
- **Decided:** replace it. Write instead: what it is responsible for.
- **Where:** 59 in all, in 17 places: `docs/designs/program-manager.md` 13, `docs/guides/configuration/configuration-roles.md` 9, `docs/guides/configuration/agents.md` 5, `docs/guides/configuration/setup.md` 5, `internal/cli` 4, `internal/chat` 3, and 11 more.

### wake

- **Means:** The harness starting another turn of a role or resuming a waiting process.
- **Decided:** replace it. Write instead: started again, or given another turn.
- **Where:** 215 in all, in 51 places: `internal/orchestrator` 42, `docs/guides/configuration/recurring-tasks.md` 24, `internal/runstate` 18, `docs/designs/needs-design-gate.md` 14, `docs/designs/design-document-upkeep.md` 11, `internal/cli` 10, and 45 more.

### gate

- **Means:** A check a change has to pass before it merges: the configured checks, independent review, the protected paths.
- **Decided:** replace it. Write instead: name the check.
- **Where:** 182 in all, in 51 places: `docs/guides/work/delivery-pipeline-outcomes.md` 16, `internal/cli` 15, `docs/guides/developing-yoyo/what-the-checks-hold.md` 13, `docs/guides/steps-only-you-can-take.md` 13, `docs/guides/work/choosing-the-work.md` 11, `docs/guides/work/delivery-pipeline-baseline.md` 11, and 45 more.
- **Note:** Counts are of the whole word only, so `gates` and `gated` are not included.

### usage window

- **Means:** The period a provider's usage limit applies to, after which it resets.
- **Decided:** replace it. Write instead: the provider's usage limit, until it resets at a named time.
- **Where:** 47 in all, in 22 places: `docs/guides/reporting/reporting-into-slack.md` 7, `docs/guides/slack/slack-channel.md` 6, `docs/guides/run-stops/what-stops-a-run.md` 4, `internal/terms` 3, `docs/guides/reading-where-things-stand.md` 3, `docs/guides/waiting-out-a-provider-or-network.md` 3, and 16 more.

### sink

- **Means:** The process that posts to Slack.
- **Decided:** replace it. Write instead: the Slack reporter. The register's row is retired once the replacements land; `internal/slack` identifiers keep their names.
- **Where:** 369 in all, in 45 places: `docs/guides/slack/slack-setup.md` 54, `docs/guides/reporting/reporting-into-slack.md` 36, `internal/cli` 35, `internal/slack` 30, `docs/guides/slack/slack-channel.md` 27, `docs/designs/slack-reporting-design.md` 26, and 39 more.
- **Note:** Registered today. The coined-terms sweep (yoyodyne-ifd.206) called it the strongest rename candidate: a dataflow term with no ordinary meaning that helps.

### heartbeat

- **Means:** How often `yoyo slack` repeats that no work is starting.
- **Decided:** no change. It is registered; it is a flag name whose help says it in plain words.
- **Where:** 42 in all, in 18 places: `docs/guides/slack/slack-channel.md` 9, `docs/guides/reporting/reporting-into-slack.md` 6, `internal/cli` 4, `docs/guides/slack/slack-steering.md` 4, `docs/guides/recovering-interrupted-runs.md` 3, `docs/guides/configuration/watching-and-waiting.md` 2, and 12 more.

### steer

- **Means:** Directing the work, or changing what is being worked on.
- **Decided:** no change. It is registered; an ordinary verb that reads correctly where it is used.
- **Where:** 93 in all, in 29 places: `docs/guides/slack/slack-setup.md` 14, `docs/guides/slack/slack-steering.md` 10, `docs/guides/reporting/slack-messages-that-need-you.md` 8, `internal/slack` 6, `docs/guides/configuration/agents.md` 6, `docs/parts/slack.md` 6, and 23 more.

### handback

- **Means:** Handing the work back to the developer that made it.
- **Decided:** no change. It is registered; it reaches nobody outside code.
- **Where:** 38 in all, in 11 places: `internal/runstate` 23, `docs/guides/run-stops/run-ending-sites.md` 4, `docs/guides/configuration/merge-queue-integration.md` 2, `docs/guides/developing-yoyo/not-authority-checks.md` 2, `internal/orchestrator` 1, `docs/guides/developing-yoyo/authority-inventory-runs.md` 1, and 5 more.

### discharge

- **Means:** A change being the work its item asked for, so the item closes on it.
- **Decided:** no change. It is registered; the developer and reviewer contracts decide on it.
- **Where:** 60 in all, in 14 places: `internal/orchestrator` 23, `internal/landing` 8, `docs/guides/work/how-a-run-ends.md` 7, `docs/guides/run-stops/run-ending-sites.md` 5, `docs/guides/work/delivery-pipeline-outcomes.md` 5, `docs/guides/work/landing-a-change.md` 3, and 8 more.

### re-arm

- **Means:** Repeating a merge request a forge dropped, once per publication.
- **Decided:** no change. It is registered; it is the verb `yoyo triage rearm`.
- **Where:** 246 in all, in 36 places: `internal/orchestrator` 59, `docs/guides/recovering-interrupted-runs.md` 27, `internal/cli` 25, `docs/guides/configuration/triage-thresholds.md` 20, `internal/chat` 14, `docs/guides/configuration/triage-decisions.md` 12, and 30 more.

### seat

- **Means:** One running instance of a role, as against the developer slot it fills.
- **Decided:** no change. It is registered; the operator's own word.
- **Where:** 64 in all, in 23 places: `docs/parts/backlog-order-and-scheduler.md` 12, `docs/guides/restarting-into-a-deployed-build.md` 9, `docs/product/operating-rules.md` 7, `internal/runstate` 6, `internal/orchestrator` 5, `docs/guides/configuration/scheduling.md` 3, and 17 more.

### minute zero

- **Means:** Before development begins.
- **Decided:** no change. It is registered while an invariant's wording carries it; it retires when the architect rewords that invariant.
- **Where:** 6 in all, in 4 places: `internal/terms` 2, `internal/terms/inventory` 2, `docs/guides/configuration/where-checks-run.md` 1, `docs/guides/developing-yoyo/what-the-checks-hold.md` 1.

## The stop-cause words

The run record naming what stopped it (yoyodyne-ifd.409) prints one of ten words
in front of every stopped run's reason, as in `provider: …`. That item
asked for whoever owns their wording to confirm them before anything depends on
them, and the Lead Product Manager put the question here. They are listed and
not counted: that item's change is not on the main branch yet, and most of the
words are ordinary words a count could not tell from their ordinary use. What
was decided is to print the plain phrase in place of the bare word, keeping the
word as the value the record stores.

| Word | Means | Decided |
|---|---|---|
| `checks` | A configured check kept failing or could not run, a protected path kept being touched, or nothing was recorded running. | print instead: stopped at the checks |
| `review` | Findings the repair budget could not resolve, a reviewer that could not answer, or an approval whose independence could not be shown. | print instead: stopped at review |
| `integration` | Merging onto the target branch failed: the target kept moving, the change conflicts, or local and remote went different ways. | print instead: could not be merged |
| `publish` | Publishing the merged change to the forge failed, although the local merge landed. | print instead: could not be published to the forge |
| `cleanup` | Removing the run's worktree and branch after its work merged failed. | print instead: merged, but its worktree could not be removed |
| `recording` | The run's work was done but its completion record could not be written. | print instead: done, but the harness could not record that it finished |
| `provider` | The AI provider ended the run without the work being judged. | print instead: the AI provider ended the run |
| `environmental` | Something outside the work refused the run, which spends none of its budgets. | print instead: stopped by something outside the work |
| `cancelled` | The operator asked the run to stop, or its context was cancelled. | an ordinary word; keep it |
| `harness` | One of the harness's own steps around the work failed: saving state, writing the tracker, making a scratch directory. | print instead: the harness's own step failed |

## Finding terms this list does not have

`go run ./scripts/vocabulary -candidates` lists the hyphenated compounds in
the Go strings and the personas that no term above covers, most frequent first.
Nothing mechanical tells a coinage from an ordinary compound, so the list is for
a person to read: a term found there is added to `internal/terms/inventory`
with its meaning and a proposed decision, the Lead Product Manager decides it,
and the document is run again.

Between readings, the terms check keeps the vocabulary from growing unnoticed:
it refuses a compound word written anywhere a person or a role reads the
harness's words unless the register, this inventory, or the rules for ordinary
English account for it. [Working on yoyo
itself](guides/developing-yoyo/what-the-checks-hold.md#what-the-terms-check-counts-as-a-new-term) states
the rule.

## Compounds still to be decided

The terms check began reading for new compound words on 2026-10-06. These are
the ones it found already written that nothing accounted for: no row in the
register, no term above, not ordinary English by the check's rules, and not on
the register's list of ordinary compounds. Some are terms of art and some are
ordinary English the rules do not recognise; nobody has decided yet
which they are. The check allows each by name until somebody does.

Deciding one takes it off the list in `internal/terms/inventory`: an
ordinary compound goes on the register's list of ordinary compounds, a term
worth keeping gets a row in the register, and a term worth replacing is added
above with its meaning and its plain words. A word nothing writes any more is
reported by the check as ready to be taken off, and the change that stopped
writing it still passes.

- `account-pooling`
- `account-selection`
- `action-count`
- `activation-digest`
- `admission-trigger`
- `advisory-once`
- `agent-context`
- `agent-continuity`
- `agent-memory`
- `allow-list`
- `already-made`
- `already-runnable`
- `already-running`
- `already-spent`
- `amended-since`
- `application-support`
- `approval-forgeability`
- `approved-and-amended-since`
- `architect-amendments`
- `architect-pass`
- `artifact-changing`
- `artifact-home`
- `at-act`
- `attach-detach`
- `authority-model`
- `authority-relevant`
- `authorization-by-capability`
- `back-link`
- `base-revision`
- `bespoke-per-specialist`
- `bounce-when-idle`
- `branch-publication`
- `broken-sandbox`
- `browser-profile`
- `bulk-clear`
- `bundle-improvement`
- `candidate-bound`
- `capability-and-scope`
- `capacity-wait`
- `carried-out`
- `carry-back`
- `changed-file`
- `changed-path`
- `channel-nobody-reads`
- `chat-spawns-subprocesses`
- `check-set`
- `check-stage`
- `check-to-use`
- `checked-in`
- `checked-shape`
- `claim-audit`
- `clean-tree`
- `closed-list`
- `closed-reason`
- `closed-status`
- `code-implementation`
- `coding-agent`
- `configuration-file`
- `configuration-guide`
- `configured-check`
- `conflict-avoidance`
- `conflict-handling`
- `content-security`
- `context-reconstruction`
- `context-size`
- `contributor-mode`
- `control-plane`
- `conversation-held`
- `conversation-holding`
- `cumulative-report`
- `cut-replies`
- `decide-and-report`
- `decided-change`
- `deciders-stop`
- `default-deny`
- `delivery-pipeline`
- `dependency-test`
- `description-not-intent`
- `developer-session`
- `developer-slot`
- `developer-written`
- `diagnosis-class`
- `directory-sync`
- `disable-auto-merge`
- `display-identity`
- `diverged-target`
- `done-condition`
- `done-conditions`
- `done-means`
- `dropped-merge`
- `duplicate-admission`
- `duplicate-run`
- `durable-state`
- `effective-configuration`
- `empty-delivery`
- `endpoint-plus-invocation`
- `endpoint-switch`
- `event-recording`
- `evidence-confinement`
- `evidence-not-instruction`
- `execution-evidence`
- `execution-policy`
- `execution-termination`
- `factory-flow`
- `factory-health`
- `factory-problems`
- `failure-storm`
- `fast-forward-or-nothing`
- `file-granularity`
- `final-reply`
- `fixed-roles`
- `fixture-proven`
- `fixture-shape`
- `footprint-and-dependency`
- `force-pushing`
- `force-resolves`
- `forge-hygiene`
- `forge-url`
- `full-budget`
- `full-suite`
- `further-reading`
- `give-back`
- `goal-level-approval`
- `goal-quality`
- `goals-directory`
- `grant-refusal`
- `hand-back`
- `has-a-disposition`
- `hand-closer`
- `handed-over`
- `harness-error`
- `harness-run`
- `head-behind-target`
- `held-back`
- `held-work`
- `human-approval`
- `ignore-rule`
- `independent-reviewer`
- `individually-acceptable`
- `initialized-here`
- `integrated-work`
- `integration-resume`
- `integration-stop`
- `interrupted-review`
- `introduction-then-goals`
- `invalid-record`
- `invariants-index`
- `label-model`
- `launch-preparation`
- `legacy-migration`
- `long-held`
- `machine-read`
- `machine-too-busy`
- `management-conversation`
- `management-conversion`
- `management-loop`
- `management-request`
- `management-role`
- `mechanical-low-risk`
- `memory-budget`
- `memory-save`
- `merge-back`
- `merge-rather-than-move`
- `merge-semantics`
- `minimum-interval`
- `missing-report`
- `missing-target`
- `model-dependent`
- `model-provider`
- `model-selection`
- `model-unavailable`
- `model-version`
- `moved-anchor`
- `named-account`
- `native-resume`
- `new-file`
- `new-format`
- `newer-run`
- `no-fallback`
- `no-hosted-control-plane`
- `no-schema-change`
- `no-side-conversations`
- `no-stub`
- `not-startable`
- `nothing-running`
- `once-per-item`
- `once-per-publication`
- `operator-action`
- `operator-activation`
- `operator-attention`
- `partial-handoff`
- `pass-and-query`
- `past-reset`
- `path-string`
- `pinned-candidate`
- `pinned-install`
- `plan-mode`
- `preserved-run`
- `preserved-work`
- `private-identifier`
- `product-document`
- `product-management`
- `product-pass`
- `product-role`
- `product-to-global`
- `project-state`
- `protected-file`
- `protected-home`
- `protected-source`
- `provider-adapter`
- `provider-call`
- `provider-general`
- `provider-hold`
- `provider-outage`
- `provider-plugin`
- `provider-policy`
- `provider-refusal`
- `provider-stop`
- `provider-unavailable`
- `provider-wait`
- `queue-record`
- `queue-worker`
- `queued-head`
- `read-model`
- `readme-split`
- `ready-work`
- `reboot-class`
- `recent-activity`
- `records-store`
- `recoverable-failure`
- `recoverable-versus-terminal`
- `recovery-policy`
- `recurring-task`
- `red-target`
- `registered-assessor`
- `release-and-record`
- `release-readiness`
- `released-claim`
- `remote-boundary`
- `remote-target`
- `repeated-failure`
- `replay-test`
- `reportable-event`
- `repository-setting`
- `resolve-then-write`
- `restart-requests`
- `restart-surviving`
- `retire-kept-change`
- `retire-raise`
- `review-independence`
- `review-input`
- `review-round`
- `revision-bound`
- `revision-log`
- `role-capability`
- `role-contract`
- `role-definition`
- `role-definitions`
- `role-name`
- `rolled-back`
- `run-activity`
- `run-by-run`
- `run-ending`
- `run-state`
- `run-status`
- `run-stop`
- `runs-on`
- `runtime-internal`
- `runtime-state`
- `safe-write`
- `same-cell`
- `same-path`
- `same-provider`
- `same-run`
- `scheduled-pass`
- `security-coordinator`
- `security-review`
- `shipped-surface`
- `silent-stream`
- `slack-reporting`
- `software-delivery-bound`
- `spend-follows-the-work`
- `spine-touching`
- `split-era`
- `stale-build`
- `state-schema`
- `step-attempt`
- `still-applies`
- `still-moving`
- `stopped-run`
- `stray-identity`
- `structured-output`
- `subject-continuity`
- `symlink-escape`
- `sync-window`
- `target-failure`
- `target-position`
- `team-mode`
- `technical-health`
- `terminal-result`
- `terminal-run`
- `timing-flake`
- `token-efficiency`
- `tool-access`
- `tool-control`
- `traceable-chain`
- `tracker-action`
- `tracker-sync`
- `tree-listing`
- `turn-boundary`
- `turn-size`
- `uncertain-save`
- `unmeetable-item-returns`
- `unowned-entry`
- `unresolved-at-cap`
- `unresolved-escalation`
- `usage-limit`
- `usage-pause`
- `vanished-process`
- `web-security`
- `web-service`
- `whole-content`
- `whole-spine`
- `whole-stage`
- `work-turn`
- `worktree-write`
- `wrap-in-actions`
- `write-shell`
