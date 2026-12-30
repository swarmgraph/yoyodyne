---
id: cost
kind: part
title: 'Cost: how spend is recorded, kept apart by kind, and counted by the week'
supports:
    - design-document-upkeep
covers:
    - internal/readmodel/weeklycost.go
    - internal/readmodel/spend.go
    - internal/readmodel/ownerinterventions.go
    - internal/intervention
checked_at: 8b26efe2b5c7ef0f03eca6a06f4fe7aa6abd1576
parent: overview
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-27T21:51:28.92263Z
    reason: 'yoyodyne-kdknb: the decision on timing the owner''s attention names this part as its parent, but the part''s list of documents under it did not link to it. This adds that one line; nothing else changes.'
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-27T21:51:28.92263Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7372, for document-7372.1 under the automatic approval policy
---
# Cost: how spend is recorded, kept apart by kind, and counted by the week

Part of: overview

## What the part does

This part keeps a record of what every provider call cost, and turns that record into the figures the operator reads on status and the dashboard. It also counts how often the operator had to step in, because the milestone goals measure the product by useful work per hour of his attention.

It does four things:

- Records one line per provider call in each product's cost log, when the call ends, naming exactly one thing the money was spent on: a run, a conversation, a side thread, a question between roles, a branch review or a document check. Only a run's line names a work item.
- Adds costs up through one summation that keeps four kinds apart and never adds them together: reported by the provider, estimated, a comparison at published API prices (which is not money spent), and unknown.
- Shows what was spent in the last 24 hours, counted back from this moment, and in the last seven local days, with a listing of the last thirty days behind them, split by what was invoked: runs, conversations, branch reviews, side threads and questions between roles.
- Makes the weekly figures: for the current week and the three before it, Monday to Sunday in Pacific time, the week's known spend, the cost per work item closed, the cost per code change landed, the same split by role, the management roles' share of known spend, and what merge conflicts cost. Beside them it counts the operator's interventions over the last day and the last four weeks, and gives the time they took: recorded, estimated, and the total.

## Rules that must hold

1. A line in the cost log is written once and never changed. Repricing adds a later estimate that is read onto the call it prices; a cost the provider reported is never repriced.
2. A call the provider gave no price for is recorded as zero with a reason, and every total reads it as unknown, never as free. A total that includes one says it is a lower bound.
3. A resumed session's call is charged what the session's running total rose by, with the provider's own figure kept beside it.
4. A line that cannot be read is left out of every total and counted, so each total says it may be short by that many.
5. Every surface that shows cost by kind uses the one summation. No surface adds the four kinds together, and no surface computes a total of its own: the dashboard figure and the terminal figure come from the same code and cannot disagree.
6. A call made for a merge queue batch of several changes is split equally among their runs. A total over the whole log counts it once and in full.
7. A count whose source could not be read is absent, never zero, and no figure is divided by it. A day no priced record reaches carries no figures at all, because a day nobody measured is not a day nothing was spent.
8. A document published is counted beside the code changes landed and never as one, so publishing documents cannot stand in for delivering software.
9. A week's cost includes every call recorded in it, including calls that name no work item, such as conversations and questions between roles. The figures divide cost by counts; they attribute nothing to any one item.
10. Spend whose moment could not be read belongs to no day: it is counted in every window and on no day of the listing, and stated on its own.
11. The intervention count is a lower bound: an intervention nobody recorded is not in it.

## What it connects to

- Every provider call the harness makes, whose adapter reports what the call used and cost.
- The run records, which say which runs ended having landed a change and which published a document.
- The tracker, read once with closed items included, for the items closed each week.
- The report handlings, from which asks put to the operator are counted.
- The record of the operator's hand steps and messages.
- The conversations' logs, from which the words of the operator's messages and of the replies they answered are counted.
- The status command and the dashboard, which print these figures as this part renders them.
- The epic and team cost figures, which read the same cost log.

The documents under this part:

- [Provider usage and cost](../designs/provider-usage-and-cost.md): what each call records, the four kinds of cost, and how totals keep them apart.
- [Reading the providers' published prices](../designs/reading-published-prices.md): how the price list is filled without any developer run reaching the network.
- [Reducing what the factory costs to run](../designs/reducing-what-the-factory-costs.md): what the harness reuses or skips so that work costs less, and how the saving is measured.
- [Timing the owner's attention](../decisions/timing-the-owners-attention.md): how the time the owner spends on asks, messages and hand steps is estimated from what the harness records.
- [What the work cost](../guides/reporting/what-the-work-cost.md): the guide to reading the cost figures on status and the dashboard.

## Where its code is

- The folder that records the operator's hand steps and messages, each as one event never revised. A step taken outside the harness may be written down afterwards and marked as observed.
- In the folder that assembles what status and the dashboard show: the count of the operator's interventions, the weekly cost figures, and the spend windows with the thirty day listing.
- In the run state folder, the reading of what each invocation attempt of a run cost (`internal/runstate/routingview.go`), which walks the run's event log by the same rule that prices the whole run, so the attempts and the invocations no attempt names add up to the run's price.

- In the run state folder, the summary of the cost log's recent lines (`internal/runstate/spendsummary.go`): the lines of the last five weeks and every line charged to a branch review call, corrected and folded as a whole reading of the log leaves them, kept under the product's spend index and read on from where it stopped, so status, the weekly figures and a named epic's cost read only what was appended. A reader asking for older lines reads the whole log. Beside it, what each event stream spent (`internal/runstate/streamspendindex.go`, `internal/runstate/streamspendprogress.go`): a finished stream's priced calls kept once, with how many lines of cost evidence could not be read, and a conversation or side thread still going read on from where the last reading stopped. Where nothing usable is kept, as after an upgrade that changes either format, the process that reads the whole log or every stream's log holds a lock beside what it keeps while it does (`lockBuilding` in `internal/runstate/spendsummary.go`), and a process that also found nothing waits for it, for at most 45 seconds, and reads on from what it wrote, so the logs are read whole once between them. The streams' logs are read eight at a time (`describeAhead` in `internal/runstate/stream.go`). The supervisor makes all of these as a new build starts, before it starts any other part of the product (`readmodel.KeepSummaries` in `internal/readmodel/keptsummaries.go`, called from `internal/cli/product.go`), so after an upgrade the first readers read on from what it kept rather than waiting for one of them to read every log; it holds its start for at most two minutes for this. In the same step it brings the saved copy of ended run records up to date (`readmodel.KeepSavedRuns`, `internal/runstate/savedrunrecords.go`), which also carries each ended run's price, so the first `yoyo status` on a new build decodes no ended run and prices no named epic's ended run again.

The same part also has code this description does not yet list as covered, because its paths were not confirmed when it was written: the cost log store and its shares in the run state folder, the summation by kind of cost, pricing, the budget, and the conflict cost and epic cost readings. A developer changing any of those reads the code first, and adds its path and what it does here in the same change.

## How to test it

Run the project's Go tests for the folders named above. A change to how cost is added up needs a test that an unpriced call makes the total a lower bound rather than adding zero, that the four kinds are never summed together, and that a count that could not be read gives no figure divided by it. A change to how the operator's time is worked out needs fixed events for each rule of the decision, as the tests in `internal/readmodel/ownerinterventions_test.go` have.

## Known traps

- **Two kinds of week.** The intervention count uses weeks of seven days counted back from the moment of the reading. The weekly cost figures use Monday to Sunday in Pacific time. The two are not meant to line up; do not compare one week of each as if they did.
- **Recorded time and estimated time are never mixed.** Only a step written down afterwards says how long it took (`yoyo intervention record` requires `--took`, and a program manager's block may give `took`); that is recorded time. An answered ask, a message, and a step the harness carried out are estimated when the figures are made, by the rates and the sitting rule of [the decision on timing the owner's attention](../decisions/timing-the-owners-attention.md), all in `ownerinterventions.go`. An ask not yet answered has no time and joins no sitting. Each entry's estimate is its own, so the entries do not add up to a stretch's estimated time.
- **A message is timed from its conversation's log, not from its record.** The record repeats only the start of a message. The log is read through `ConversationStore.ShortenedEvents` (`internal/runstate/shortenedevents.go`), which keeps each message's word count and never its words, under the limits on saved readings of conversation logs, and the supervisor makes these readings as a new build starts (`readmodel.KeepOwnerMessageLogs`). Change the reading's name whenever the counting changes, or a saved reading answers for the old count.
- **Whether only a person could take an ask is read from its handling.** An ask is his alone only when its handling names a reason from his closed list and is not a capability the harness lacks. A message says nothing either way and is counted as not said.
- **Unpriced calls still count as calls.** They raise the week's call count and make its cost a lower bound, but add nothing to the money.
- **Run records are read by the caller.** The weekly reading does not read every run record itself; it takes the ones its caller already read. A caller that passes none must say why, or no code change is known to have landed that week. `yoyo status` passes only the runs the run index says started or ended since the first of the four weeks, or have not ended (`weeklyCostRuns` in `internal/cli/status.go`, `WeeklyCostFrom` in `weeklycost.go`), because a change is counted only in the week its run ended.
- **A comparison at published prices is not spend.** It exists to show what a subscription call would have cost, and adding it to money spent makes every total wrong.
- **The intervention listing is bounded.** It carries at most fifty entries from the last seven days and counts the rest as omitted.
