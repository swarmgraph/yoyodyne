package orchestrator

// Whether a recovery about an older run still applies once its item's work is
// settled.
//
// A decision to repair or re-run a stopped run, and an item budget that records
// a repair without one, stay on the item's triage record after the item closes.
// So do the docket entries for that run, settled or not. The carry-out walks all
// of them on every pass, and before this it offered each one to the action that
// carries it out: a closed item whose later run had merged long ago had its
// older run's repair attempted, refused, and written onto the item and the
// development manager's docket as a decision she had to make again. A run that
// had itself merged was presented the same way, as a stoppage nobody could
// recover. Nothing about either is anybody's to decide.
//
// So the carry-out asks, before it offers a recovery and again before it
// executes one, whether the recovery still applies. It does not where the item
// is closed and one of these records says its work is settled:
//
//   - the run itself succeeded, and its merge is confirmed and complete;
//   - a later run of the item has a confirmed, complete merge into the same
//     target, and no newer publication of the item is still unsettled;
//   - the development manager recorded that another item does this item's
//     work instead (a stop decision naming the superseding item), no earlier
//     than any decision about the run: the item's approach was replaced;
//   - nobody has decided anything about the run, and the harness already
//     settled its docket entry: closed with its item, or with its publication.
//
// Nor does it apply where the item closed at or after the recovery was decided,
// whatever closed it, or where another item holds the run's work as its
// replacement while the item is open (recoverySettled says how each is read).
// A recovery carried out beside a replacement is the same change built,
// reviewed and checked twice at once, which is what happened on October 18
// to owning roles deciding their own amendments (yoyodyne-i92).
//
// Each is asked of a record rather than of the item's status alone: an item
// closed before the recovery was decided, with no settled work, keeps the
// recovery the action would have refused anyway, and an item that is open
// again — reopened explicitly — keeps every recovery but one a replacement
// holds, so a reopening is never mistaken for obsolete work. The confirmed
// merge is the one runretirement.go reads (confirmedCompletedPublication), so a
// later run retired from its integration and an older run's recovery found not
// to apply are judged by the same evidence.
//
// What is recorded is a carry-out finding with its own cause
// (triage.CarryOutNoLongerApplies), on the item's triage record where every
// other finding about the run is, with a note on the item. It removes nothing:
// no branch, worktree, run record, decision, or earlier note. The docket and
// the holds read it as settled rather than as a question, and a decision
// recorded after it — which only a reopening makes sense of — is not answered
// by it.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// settledWork is the record that says a recovery about one run no longer
// applies, in words: which run, which merge or which settlement.
type settledWork struct {
	account string
}

// settledWorkOf reads the run records and the run's docket closure for what
// settled the work a recovery about runID would redo. It does not read the
// item: the caller asks that the item is closed as well, because none of these
// records says the item was not reopened since.
//
// counters is the item's triage record. A settlement of the docket entry answers
// only a run nobody has decided about, since a decision recorded after a closure
// is somebody deciding past it.
func settledWorkOf(runID, workItemID string, recorded []runstate.State, closure *triage.Closure, counters runstate.TriageCounters, now time.Time) (settledWork, bool) {
	_, decided := counters.DecisionOf(runID)
	var run runstate.State
	known := false
	for _, state := range recorded {
		if state.RunID == runID {
			run, known = state, true
			break
		}
	}
	if known && run.WorkItemID != workItemID {
		return settledWork{}, false
	}
	if known && confirmedCompletedPublication(run) && run.CompletedAt != nil {
		return settledWork{account: fmt.Sprintf(
			"run %s itself succeeded: its change merged through pull request #%d at %s into %s and its publication settled at %s, so there is nothing of it to repair or run again",
			run.RunID, run.PullRequest.Number, run.PullRequest.MergeCommit, run.Integration.TargetBranch, run.CompletedAt.UTC().Format(time.RFC3339))}, true
	}
	if known {
		if later, found := laterSettledPublication(run, recorded); found {
			return settledWork{account: fmt.Sprintf(
				"a later run of the item, %s, merged its change through pull request #%d at %s into %s and its publication settled at %s, so recovering the older run %s would redo finished work",
				later.RunID, later.PullRequest.Number, later.PullRequest.MergeCommit, later.Integration.TargetBranch, later.CompletedAt.UTC().Format(time.RFC3339), run.RunID)}, true
		}
	}
	if stop, found := recordedSupersession(counters, runID); found {
		return settledWork{account: fmt.Sprintf(
			"the development manager recorded that %s does this item's work instead, in the %q %s, so recovering run %s would redo work another item has taken over",
			strings.TrimSpace(stop.SupersededBy), stop.Decision, stop.Cite(), runID)}, true
	}
	if !decided && closure != nil && closure.Holds(now) && harnessSettlement(closure.Decision) {
		account := fmt.Sprintf("nobody has decided anything about run %s, and the harness already settled its docket entry at %s (%s)",
			runID, closure.ClosedAt.UTC().Format(time.RFC3339), strings.TrimSpace(closure.Decision))
		if reason := strings.TrimSpace(closure.Reason); reason != "" {
			account += ": " + singleLine(reason, 512)
		}
		return settledWork{account: account}, true
	}
	return settledWork{}, false
}

// laterSettledPublication is the newest publication of the run's item that
// follows the run, where it is a confirmed, complete merge into the run's own
// target. A newer publication that has not settled is no such evidence, and
// neither is an older one standing behind it, exactly as RunRetirer.Retire
// refuses to substitute one for the other.
func laterSettledPublication(run runstate.State, recorded []runstate.State) (runstate.State, bool) {
	var latest runstate.State
	for _, candidate := range recorded {
		if candidate.RunID == run.RunID || candidate.WorkItemID != run.WorkItemID || candidate.Retirement != nil ||
			handedBack(candidate) || !publicationFollowsRun(candidate, run) {
			continue
		}
		if latest.RunID == "" || laterPublication(candidate, latest) {
			latest = candidate
		}
	}
	if latest.RunID == "" || !confirmedCompletedPublication(latest) || latest.CompletedAt == nil ||
		(run.TargetBranch != "" && latest.Integration.TargetBranch != run.TargetBranch) {
		return runstate.State{}, false
	}
	return latest, true
}

// recordedSupersession is the latest decision on the item's record naming the
// item that does its work instead, where it was made no earlier than the
// decision about runID. A recovery decided after it is somebody deciding past
// the supersession, and the recovery stands.
func recordedSupersession(counters runstate.TriageCounters, runID string) (runstate.TriageDecision, bool) {
	var latest runstate.TriageDecision
	found := false
	for _, decision := range counters.Decisions {
		if decision.Decision != runstate.TriageDecisionStop || strings.TrimSpace(decision.SupersededBy) == "" {
			continue
		}
		if !found || !decision.DecidedAt.Before(latest.DecidedAt) {
			latest, found = decision, true
		}
	}
	if !found {
		return runstate.TriageDecision{}, false
	}
	if current, decided := counters.DecisionOf(runID); decided && current.DecidedAt.After(latest.DecidedAt) {
		return runstate.TriageDecision{}, false
	}
	return latest, true
}

// harnessSettlement reports a closure the harness made because the question an
// entry asked was answered elsewhere: its item closed, its publication
// settled, a later run of its item holds or landed the approved change, or a
// cancelled run kept nothing to decide about.
// Every other closure is somebody's decision.
func harnessSettlement(decision string) bool {
	switch strings.TrimSpace(decision) {
	case triage.ItemClosedDecision, settledPublicationDecision, triage.SupersededByLaterRunDecision, triage.NothingKeptDecision:
		return true
	default:
		return false
	}
}

// preservedAccount says what the run's own record says of its branch and
// worktree. It is read from the record rather than assumed, so a run whose
// cleanup removed them is never described as having them kept.
func preservedAccount(runID string, recorded []runstate.State) string {
	for _, run := range recorded {
		if run.RunID != runID {
			continue
		}
		branch, worktree := "not removed", "not removed"
		if run.BranchRemoved {
			branch = "removed"
		}
		if run.WorktreeRemoved {
			worktree = "removed"
		}
		return fmt.Sprintf("run %s's record says its branch was %s and its worktree was %s", runID, branch, worktree)
	}
	return fmt.Sprintf("the harness holds no record of run %s to say what became of its branch and worktree", runID)
}

// noLongerAppliesClears is what a finding that a recovery does not apply says
// would change that. Nobody has to do anything; only a reopening does.
const noLongerAppliesClears = "Nobody needs to do anything about it. Only reopening the item and the development manager recording a new decision about this run would make a recovery of it apply again"

// recoverySettled reports a recovery about task's run that no longer applies,
// with the account the finding records. It does not apply where:
//
//   - the item is closed and settledWorkOf finds its work settled;
//   - the item closed at or after the recovery was decided, whatever settled it
//     (closedSinceDecided): a recovery decided on a stopped run is about that
//     item's work, and once the item is closed or retired there is nothing left
//     on it for the recovery to do. Carrying it out was refused by the action
//     every pass, for weeks, and handed back as a decision to make again;
//   - another item holds the run's work as its replacement (replacementOf), so
//     carrying the recovery out would build, review and check the same change
//     twice at once, the replacement's run beside the old run's.
//
// A document's publication run has no tracker item to read: its run stands as
// its own item. Its own record is asked instead (documentRunSettled).
//
// An item or a record that cannot be read establishes nothing, and the
// recovery is left to the action, whose own gates refuse what they always
// refused.
func (c CarryOut) recoverySettled(ctx context.Context, task CarryOutTask, closure *triage.Closure, counters runstate.TriageCounters, recorded []runstate.State, item func(context.Context, string) (beads.WorkItem, bool), unfinished func(context.Context) ([]beads.WorkItem, bool)) (notApplying, bool) {
	if task.Harness {
		return notApplying{}, false
	}
	if account, settled, document := documentRunSettled(task, recorded); document {
		if !settled {
			return notApplying{}, false
		}
		return notApplying{account: account, clears: documentSettledClears, noItem: true}, true
	}
	read, ok := item(ctx, task.WorkItemID)
	if !ok || read.ID != task.WorkItemID {
		return notApplying{}, false
	}
	title := strings.TrimSpace(read.Title)
	if title == "" {
		title = read.ID
	}
	kept := fmt.Sprintf("Nothing was started and nothing was spent, and nothing was removed: %s, and its history and the item's notes are kept", preservedAccount(task.RunID, recorded))
	if read.Status == "closed" {
		if settled, found := settledWorkOf(task.RunID, task.WorkItemID, recorded, closure, counters, c.now()); found {
			return notApplying{account: fmt.Sprintf("%s (%s) is closed and %s. %s. The merge says the change landed; it does not say the item's acceptance criteria were met, and anything the item records as unfinished still stands",
				title, read.ID, settled.account, kept), clears: noLongerAppliesClears}, true
		}
		if closedSinceDecided(read, task.DecidedAt) {
			return notApplying{account: fmt.Sprintf("%s (%s) %s, %s, so there is nothing left on the item for %s to do. %s",
				title, read.ID, closedSays(read), decidedSays(task), recoverySays(task), kept), clears: noLongerAppliesClears}, true
		}
		return notApplying{}, false
	}
	if replacement, found := replacementOf(ctx, task, counters, item, unfinished); found {
		return notApplying{account: fmt.Sprintf("%s of %s (%s), %s, was set aside for the replacement %s: %s. Carrying it out would build, review and check the same change twice at once. %s. The replacement's own run is what carries the work now",
			recoverySays(task), title, read.ID, decidedSays(task), replacement.names(), replacement.how, kept), clears: setAsideClears(replacement.id)}, true
	}
	return notApplying{}, false
}

// notApplying is a recovery found not to apply: the account the finding
// records, and what would make a recovery of the run apply again.
type notApplying struct {
	account string
	clears  string
	// noItem says the run stands as its own item, as a document's publication
	// run does, so there is no tracker item to note the finding on.
	noItem bool
}

// documentSettledClears is what acts on an ended document publication run
// instead of a recovery of it.
const documentSettledClears = "Nobody needs to do anything about this decision. A re-run or a repair of a document's publication run never applies, because its work item is the run itself and the tracker holds no item for either action to start from; to publish the document again, the development manager retries it, and to end its publication she retires it, both through the document decision on the run"

// documentRunSettled reports a recovery about a document's publication run that
// does not apply, read from that run's own record, with the account the finding
// records. Such a run's work item is the run itself, so the tracker holds no
// item under it. Asked there, every pass learned nothing and offered the
// recovery again; the scheduler then took a developer slot to carry it out,
// and the re-run or repair action refused it on the same missing item, because
// both read the item before they start anything (Rerunner.itemCanBeRun,
// RepairContinuer). So the slot stood counted on every pull for a run that
// could never start.
//
// It does not apply where:
//
//   - the run published its document: nothing of it is left to run again;
//   - the decision is a re-run or a repair and the run has ended, whenever the
//     decision was made. Neither action can start without a tracker item, and
//     the development manager's document decision is what acts on a stopped
//     publication instead: a retry publishes the document again by a run of
//     its own, and a retirement ends its publication;
//   - the development manager already retried or retired the document at or
//     after any other recovery was decided.
//
// The third bullet is for the harness's own continuations of a document run;
// the second answers every decision of hers about an ended one.
//
// The boolean after settled reports that the run is a document's publication
// standing as its own item, which decides the question whether or not it is
// settled: the tracker has nothing to add. A run nobody recorded, or one that is
// not a document's publication, is not this question, and the caller reads the
// item as it always did.
func documentRunSettled(task CarryOutTask, recorded []runstate.State) (string, bool, bool) {
	var run runstate.State
	found := false
	for _, state := range recorded {
		if state.RunID == task.RunID {
			run, found = state, true
			break
		}
	}
	if !found || run.Document == nil || run.WorkItemID != task.WorkItemID || run.WorkItemID != run.RunID {
		return "", false, false
	}
	document := fmt.Sprintf("document %s (%s)", run.Document.WriteID, strings.TrimSpace(run.Document.Candidate.Artifact.Title))
	kept := "Nothing was started and nothing was spent, and nothing was removed: the run's record and the decision are kept"
	if run.Status == runstate.StatusSucceeded {
		return fmt.Sprintf("run %s published %s and succeeded, so there is nothing of it to run again. %s", run.RunID, document, kept), true, true
	}
	decided := run.DocumentDecision
	what := ""
	if decided != nil {
		what = fmt.Sprintf("; %s retired the document, ending its publication, at %s", strings.TrimSpace(decided.DecidedBy), decided.DecidedAt.UTC().Format(time.RFC3339))
		if decided.Decision == runstate.DocumentDecisionRetry {
			what = fmt.Sprintf("; %s retried the document", strings.TrimSpace(decided.DecidedBy))
			if decided.RetriedAs != "" {
				what += " as run " + decided.RetriedAs
			}
			what += " at " + decided.DecidedAt.UTC().Format(time.RFC3339)
		}
		if reason := strings.TrimSpace(decided.Reason); reason != "" {
			what += " (" + singleLine(reason, 512) + ")"
		}
	}
	recovery := task.Decision == runstate.TriageDecisionRerun || task.Decision == runstate.TriageDecisionRepair
	if recovery && run.Status.Terminal() {
		return fmt.Sprintf("run %s was the publication of %s and ended as %s%s. %s, %s, cannot be carried out on it: the run's work item is the run itself, the tracker holds no item for a re-run or a repair to start from, and a stopped publication is acted on through the document decision instead. %s",
			run.RunID, document, run.Status, what, recoverySays(task), decidedSays(task), kept), true, true
	}
	if decided == nil || (!task.DecidedAt.IsZero() && decided.DecidedAt.Before(task.DecidedAt)) {
		return "", false, true
	}
	return fmt.Sprintf("run %s was the publication of %s%s, %s, so there is nothing left of this run for %s to do. %s",
		run.RunID, document, what, decidedSays(task), recoverySays(task), kept), true, true
}

// setAsideClears is what would make a recovery set aside for a replacement
// apply again. Nobody has to do anything: the replacement carries the work.
func setAsideClears(replacementID string) string {
	return fmt.Sprintf("Nobody needs to do anything about it: %s carries the work. Only the development manager recording a new decision about this run, after the replacement, would make a recovery of it apply again", replacementID)
}

// closedSinceDecided reports an item that closed at or after the recovery about
// one of its runs was decided. An item whose close time the tracker does not
// give, or a recovery whose decision time is not recorded, is taken as closed
// since: the close is what stands now, and nothing says the recovery was
// decided past it. A recovery decided after the item closed is somebody
// deciding past the close, which only a reopening makes sense of, and it is
// left to the action.
func closedSinceDecided(item beads.WorkItem, decidedAt time.Time) bool {
	return item.ClosedAt.IsZero() || decidedAt.IsZero() || !item.ClosedAt.Before(decidedAt)
}

// recoverySays names the recovery a finding is about in words: a request to
// finish a merge by what it asked for, and a triage decision by its name.
func recoverySays(task CarryOutTask) string {
	if task.Decision == DecisionFinishMerge {
		return fmt.Sprintf("the request to finish the merge of run %s", task.RunID)
	}
	return fmt.Sprintf("the %q about run %s", task.Decision, task.RunID)
}

// closedSays is when and why an item closed, as far as the tracker says.
func closedSays(item beads.WorkItem) string {
	said := "is closed"
	if !item.ClosedAt.IsZero() {
		said = "closed at " + item.ClosedAt.UTC().Format(time.RFC3339)
	}
	if reason := strings.TrimSpace(item.CloseReason); reason != "" {
		said += " (" + singleLine(reason, 512) + ")"
	}
	return said
}

// decidedSays is when the recovery was decided or asked for, where that is
// recorded.
func decidedSays(task CarryOutTask) string {
	if task.DecidedAt.IsZero() {
		return "decided at a time its record does not give"
	}
	return "decided at " + task.DecidedAt.UTC().Format(time.RFC3339)
}

// replacement is another item that holds a run's work as its replacement, and
// how that is known.
type replacement struct {
	id, title, status string
	how               string
}

// names is the replacement as a reader reads it: its title, its identifier, and
// where it stands.
func (r replacement) names() string {
	said := r.id
	if title := strings.TrimSpace(r.title); title != "" {
		said = fmt.Sprintf("%s (%s)", title, r.id)
	}
	if status := strings.TrimSpace(r.status); status != "" {
		said += ", which is " + strings.ReplaceAll(status, "_", " ")
	}
	return said
}

// replacementOf is the item that holds task's run's work as its replacement,
// where one does. Two records say so:
//
//   - the development manager's stop decision naming the item that does this
//     item's work instead (recordedSupersession), recorded no earlier than the
//     recovery; or
//   - an unfinished item broken out of the run's own item after the recovery
//     was decided, whose title or description names the run and says it
//     replaces, rebuilds or supersedes that run's change (rebuildsRun). That is
//     how the development manager rebuilds a stopped change from the current
//     target as an item of its own.
//
// A recovery decided after either is somebody deciding past the replacement,
// and it stands. A listing that cannot be read establishes nothing.
func replacementOf(ctx context.Context, task CarryOutTask, counters runstate.TriageCounters, item func(context.Context, string) (beads.WorkItem, bool), unfinished func(context.Context) ([]beads.WorkItem, bool)) (replacement, bool) {
	if stop, found := recordedSupersession(counters, task.RunID); found && !stop.DecidedAt.Before(task.DecidedAt) {
		if id := strings.TrimSpace(stop.SupersededBy); id != task.WorkItemID {
			found := replacement{id: id, how: fmt.Sprintf("the development manager recorded that it does this item's work instead, in the %q %s", stop.Decision, stop.Cite())}
			if other, ok := item(ctx, id); ok && other.ID == id {
				found.title, found.status = other.Title, other.Status
			}
			return found, true
		}
	}
	if unfinished == nil {
		return replacement{}, false
	}
	items, ok := unfinished(ctx)
	if !ok {
		return replacement{}, false
	}
	for _, candidate := range items {
		if rebuildsRun(candidate, task) {
			return replacement{id: candidate.ID, title: candidate.Title, status: candidate.Status,
				how: fmt.Sprintf("it was broken out of %s at %s, after the recovery was decided, and says it replaces the change of run %s", task.WorkItemID, candidate.CreatedAt.UTC().Format(time.RFC3339), task.RunID)}, true
		}
	}
	return replacement{}, false
}

// replacingWords are the stems an item's own text uses to say it replaces a
// run's change rather than builds on it. An item broken out of a stopped run's
// item that only builds on that change, or cites the run as evidence, says none
// of them, and its parent's recovery stands: the child may be waiting on it.
var replacingWords = []string{"replac", "rebuil", "supersed"}

// rebuildsRun reports an unfinished item, other than the run's own, broken out
// of the run's item no earlier than the recovery was decided, whose title or
// description names the run and says it replaces, rebuilds or supersedes it.
func rebuildsRun(candidate beads.WorkItem, task CarryOutTask) bool {
	if candidate.ID == "" || candidate.ID == task.WorkItemID || candidate.Status == "closed" ||
		candidate.DecomposedFrom() != task.WorkItemID {
		return false
	}
	if !task.DecidedAt.IsZero() && !candidate.CreatedAt.IsZero() && candidate.CreatedAt.Before(task.DecidedAt) {
		return false
	}
	text := candidate.Title + "\n" + candidate.Description
	if strings.TrimSpace(task.RunID) == "" || !strings.Contains(text, task.RunID) {
		return false
	}
	lower := strings.ToLower(text)
	for _, word := range replacingWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// unfinishedReader lists the unfinished items once per sweep through the
// tracker wired as Unfinished. A carry-out wired without one, or a listing
// that fails, finds no replacement item that way.
func (c CarryOut) unfinishedReader() func(context.Context) ([]beads.WorkItem, bool) {
	var listed []beads.WorkItem
	asked, failed := false, false
	return func(ctx context.Context) ([]beads.WorkItem, bool) {
		if c.Unfinished == nil || failed {
			return nil, false
		}
		if asked {
			return listed, true
		}
		items, err := c.Unfinished.ListUnfinished(ctx)
		if err != nil {
			failed = true
			return nil, false
		}
		listed, asked = items, true
		return listed, true
	}
}

// itemReader reads each item once per sweep through the tracker the carry-out
// writes its notes with. A carry-out wired with no tracker reads nothing, and
// so finds no recovery settled.
func (c CarryOut) itemReader() func(context.Context, string) (beads.WorkItem, bool) {
	read := make(map[string]beads.WorkItem)
	failed := make(map[string]bool)
	return func(ctx context.Context, id string) (beads.WorkItem, bool) {
		if c.Notes == nil || failed[id] {
			return beads.WorkItem{}, false
		}
		if item, seen := read[id]; seen {
			return item, true
		}
		item, err := c.Notes.Show(ctx, id)
		if err != nil {
			failed[id] = true
			return beads.WorkItem{}, false
		}
		read[id] = item
		return item, true
	}
}

// docketClosure is the closure standing over the docket entry a task was
// offered from, where the docket holds one.
func docketClosure(entries []triage.Entry, key string) *triage.Closure {
	for _, entry := range entries {
		if entry.Key == key {
			return entry.Closed
		}
	}
	return nil
}

// settledTask is a recovery the sweep found no longer applies, with the account
// the finding records.
type settledTask struct {
	task CarryOutTask
	notApplying
}

// recordNoLongerApplies writes the finding that one recovery does not apply onto
// the item's triage record, with a note on the item, and returns the account of
// it. It is written under a context detached from the caller's, as every other
// finding is (stopped).
func (c CarryOut) recordNoLongerApplies(ctx context.Context, task CarryOutTask, found notApplying) CarriedOut {
	account, clears := found.account, found.clears
	if clears == "" {
		clears = noLongerAppliesClears
	}
	carried := CarriedOut{
		WorkItemID: task.WorkItemID,
		RunID:      task.RunID,
		DocketKey:  task.DocketKey,
		Decision:   task.Decision,
		Cause:      triage.CarryOutNoLongerApplies,
		Gate:       runstate.TriageGateWorkItem,
		Problem: fmt.Sprintf("the %q recorded about run %s was not carried out because it no longer applies: %s. %s",
			task.Decision, task.RunID, strings.TrimSpace(account), clears),
	}
	if task.Decision == DecisionFinishMerge {
		// The request is the development manager's, written on the run rather than
		// on the triage record, so the run is where it is answered: written onto
		// the request as not carried out, which ends it being asked every pass, and
		// noted on the item by the same writer.
		if setter, ok := c.Integrations.(interface {
			SetAside(context.Context, string, string) error
		}); ok {
			why := fmt.Sprintf("%s%s. %s", finishMergeSetAside, strings.TrimSpace(account), clears)
			if err := setter.SetAside(ctx, task.RunID, why); err != nil {
				carried.RecordProblem = fmt.Sprintf("and that could not be written onto run %s's request, so the next pass finds it again: %v", task.RunID, err)
			}
			return carried
		}
	}
	if harnessOwnTask(task.Decision) {
		// Nobody decided a harness continuation, so there is no decision on the
		// triage record to write a finding against. The explanation goes onto the
		// item's notes instead, once: the same account read again is the same note.
		if c.Notes == nil || found.noItem {
			return carried
		}
		note := fmt.Sprintf("Yoyodyne did not continue run %s itself, because continuing it no longer applies: %s. %s",
			task.RunID, strings.TrimSpace(account), clears)
		noting, stopNoting := trackerRecordContext(ctx)
		defer stopNoting()
		item, err := c.Notes.Show(noting, task.WorkItemID)
		if err == nil && !strings.Contains(item.Notes, note) {
			_, err = c.Notes.RecordOutcome(noting, task.WorkItemID, note)
		}
		if err != nil {
			carried.RecordProblem = fmt.Sprintf("and that could not be noted on %s, so the next pass finds it again: %v", task.WorkItemID, err)
		}
		return carried
	}
	write, stopWriting := recordContext(ctx)
	defer stopWriting()
	if _, err := c.Decisions.RecordCarryOutRefusal(write, task.WorkItemID, runstate.TriageCarryOut{
		Cause:     triage.CarryOutNoLongerApplies,
		DecidedAt: task.DecidedAt,
		RunID:     task.RunID,
		Decision:  task.Decision,
		Gate:      runstate.TriageGateWorkItem,
		Refusal:   singleLine(account, runstate.MaxTriageCarryOutRefusalBytes),
		Clears:    clears,
	}, c.now()); err != nil {
		carried.RecordProblem = fmt.Sprintf("and that could not be written onto %s's triage record, so the next pass finds it again: %v", task.WorkItemID, err)
		return carried
	}
	// A run that stands as its own item has no tracker item to note it on; the
	// triage record, which the docket reads, is where its finding is kept.
	if c.Notes != nil && !found.noItem {
		noting, stopNoting := trackerRecordContext(ctx)
		defer stopNoting()
		if err := c.deliverItemNotes(noting, task.WorkItemID, onceRecorded(c.Runs)); err != nil {
			carried.RecordProblem = fmt.Sprintf("the finding is on the triage record but could not be appended to the item's notes; its note remains pending for a later pull: %v", err)
		}
	}
	return carried
}

// finishMergeSetAside opens what is written onto a request to finish a merge
// that was set aside because it no longer applies. The docket reads it back by
// this opening (setAsideFinishMerge), so the development manager is told on the
// run's entry, as she is of a repair or re-run set aside, even though the
// request lives on the run rather than on the item's triage record.
const finishMergeSetAside = "it was not carried out because it no longer applies: "

// setAsideFinishMerge is the docket's finding for a run whose request to
// finish its merge was set aside since the entry was recorded, and nil for
// every other run.
func setAsideFinishMerge(entry triage.Entry, run runstate.State) *triage.CarryOut {
	asked := run.RecoveryContinuation
	if asked == nil || asked.Action != runstate.RecoverFinishMerge || asked.RefusedAt == nil ||
		!strings.HasPrefix(asked.Refused, finishMergeSetAside) || asked.RefusedAt.Before(entry.RecordedAt) {
		return nil
	}
	return &triage.CarryOut{
		Cause:     triage.CarryOutNoLongerApplies,
		Decision:  DecisionFinishMerge,
		Gate:      runstate.TriageGateWorkItem,
		Refusal:   fmt.Sprintf("you asked for it as request %s, and it was not carried out: %s", asked.RequestID, strings.TrimPrefix(asked.Refused, finishMergeSetAside)),
		Clears:    "Nothing needs to be done about it; what would make it apply again is said above",
		RefusedAt: *asked.RefusedAt,
		DecidedAt: asked.RequestedAt,
	}
}

// settledNow asks recoverySettled of the records as they stand at execution,
// for one task. A record that cannot be read establishes nothing.
func (c CarryOut) settledNow(ctx context.Context, task CarryOutTask, counters runstate.TriageCounters) (notApplying, bool) {
	recorded, err := c.Runs.Recorded()
	if err != nil {
		return notApplying{}, false
	}
	var closure *triage.Closure
	if entries, err := c.Docket.List(); err == nil {
		closure = docketClosure(entries, task.DocketKey)
	}
	return c.recoverySettled(ctx, task, closure, counters, recorded, c.itemReader(), c.unfinishedReader())
}
