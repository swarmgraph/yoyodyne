package orchestrator

// The reconcile sweep's count of its own cleanups that keep failing, and the
// hand-off of one that fails the same way three passes in a row
// (docs/designs/clearing-leftovers-of-finished-work.md, section 2; the record
// is runstate's maintenancetasks.go).
//
// BeginMaintenanceTasks reads the record before the sweep settles anything and
// decides which cleanups that were handed on are not due this pass. Those are
// put off where the sweep would have tried them: a run's own settlement in
// Reconcile, its checkout folder and branch in Converge, and the read of its
// item in EndEscalations, so a put-off clean-up costs the pass no tracker,
// forge, or Git call. Every settlement the sweep does try is noted as it
// records its finding (recordReconcileFinding), and FinishMaintenanceTasks
// folds what was noted into the record once the sweep has tried everything:
// a failure counts a pass, the third pass in a row the same way files one
// report to the development manager, and a success removes the clean-up and,
// where it had been handed on, tells its item. A clean-up already done — its
// run's finding gone without the sweep trying it — is removed the same way.
// A refusal still on an ended run of a closed item that no step tried this pass
// is counted as failing as it stands (noteStandingFindings), so a settlement no
// step reaches any more is handed on too rather than named on status for ever.
// A clean-up the development manager stopped ("stop-cleanup") is put off on
// every pass, and one she asked to have tried again ("retry-cleanup") is due
// at the next pass (runstate's MaintenanceTask.Due).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ActionPutOff reports a run whose own settlement keeps failing the same way
// and was handed to the development manager, so this sweep did not try it.
const ActionPutOff ReconcileAction = "put-off"

// MaintenanceTaskRecord is where the count is kept. It is satisfied by
// *runstate.MaintenanceTaskStore.
type MaintenanceTaskRecord interface {
	Read() (runstate.MaintenanceTasks, error)
	Write(runstate.MaintenanceTasks) error
}

// MaintenanceTasks is one sweep's hold on the count. Reconciler carries it by
// pointer, so the copies each step makes of the reconciler share it.
type MaintenanceTasks struct {
	Record  MaintenanceTaskRecord
	Reports ReportCollector
	// Build is the harness's build, and Attribution what a report is filed
	// under.
	Build       string
	Attribution report.Attribution

	mu     sync.Mutex
	tasks  runstate.MaintenanceTasks
	read   bool
	putOff map[string]runstate.MaintenanceTask
	tried  map[string]maintenanceTry
	// standing is each refusal an ended run's record still held once the
	// sweep's findings were maintained (noteStanding), counted at the end of
	// the sweep where nothing tried it (noteStandingFindings).
	standing map[string]maintenanceTry
	finished bool
	problem  string
}

type maintenanceTry struct {
	runID, workItemID string
	step              runstate.ReconcileStep
	problem           string
}

func maintenanceKey(runID string, step runstate.ReconcileStep) string {
	return runID + "\x00" + string(step)
}

// MaintenanceTaskPass is what one sweep made of its failing cleanups.
type MaintenanceTaskPass struct {
	// HandedOn is each clean-up handed to the development manager this pass,
	// PutOff each one that was not tried, and Cleared each one that had been
	// handed on and has now succeeded or was found done.
	HandedOn []string `json:"handed_on,omitempty"`
	PutOff   []string `json:"put_off,omitempty"`
	Cleared  []string `json:"cleared,omitempty"`
	// Stopped is each clean-up the development manager decided is never to be
	// tried again, which this pass did not try.
	Stopped []string `json:"stopped,omitempty"`
	// Failing is how many cleanups are failing after this pass.
	Failing int    `json:"failing"`
	Problem string `json:"problem,omitempty"`
}

// runReader reads one run's record. *runstate.Store is one; a store that
// cannot leaves what a clean-up depends on unread, which is never a change.
type runReader interface {
	Read(runID string) (runstate.State, error)
}

// BeginMaintenanceTasks reads the count and decides which cleanups that were
// handed on are put off this pass. A record that cannot be read puts nothing
// off and is said by FinishMaintenanceTasks.
func (r Reconciler) BeginMaintenanceTasks(ctx context.Context) {
	tasks := r.MaintenanceTasks
	if tasks == nil || tasks.Record == nil {
		return
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	tasks.putOff = map[string]runstate.MaintenanceTask{}
	tasks.tried = map[string]maintenanceTry{}
	tasks.standing = map[string]maintenanceTry{}
	record, err := tasks.Record.Read()
	if err != nil {
		tasks.problem = err.Error()
		return
	}
	tasks.tasks, tasks.read = record, true
	handed := record.HandedOn()
	if len(handed) == 0 {
		return
	}
	closed := r.closedItemSet(ctx)
	now := r.clock().Now()
	for _, task := range handed {
		if !task.Due(now, r.seen(task.RunID, task.WorkItemID, closed, tasks.Build)) {
			tasks.putOff[maintenanceKey(task.RunID, task.Step)] = task
		}
	}
}

// closedItemSet is which work items the sweep's one listing of closed work holds,
// or nil where it has none or could not read it.
func (r Reconciler) closedItemSet(ctx context.Context) map[string]bool {
	if r.ClosedListing == nil {
		return nil
	}
	items, err := r.ClosedListing.List(ctx, "closed")
	if err != nil {
		return nil
	}
	closed := make(map[string]bool, len(items))
	for _, item := range items {
		closed[strings.TrimSpace(item.ID)] = true
	}
	return closed
}

// seen is what a clean-up depends on as it stands now.
func (r Reconciler) seen(runID, workItemID string, closed map[string]bool, build string) runstate.MaintenanceTaskSeen {
	seen := runstate.MaintenanceTaskSeen{Build: build}
	if reader, ok := r.Store.(runReader); ok {
		if state, err := reader.Read(runID); err == nil {
			seen.RunStatus, seen.RunPhase = state.Status, state.Phase
		}
	}
	if closed != nil && beads.ValidIssueID(workItemID) {
		isClosed := closed[workItemID]
		seen.ItemClosed = &isClosed
	}
	return seen
}

// putOff says why the sweep does not try a run's clean-up this pass, and is
// empty where it tries it.
func (r Reconciler) putOff(runID string, step runstate.ReconcileStep) string {
	tasks := r.MaintenanceTasks
	if tasks == nil {
		return ""
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	task, held := tasks.putOff[maintenanceKey(runID, step)]
	if !held {
		return ""
	}
	if task.Stopped() {
		return fmt.Sprintf("not tried: the development manager stopped trying it (%s), so the harness never tries it again", task.Decision.Reason)
	}
	return fmt.Sprintf("not tried this pass: it failed the same way on %d passes in a row and was handed to the development manager in report %s; it is next tried after %s, or at once when its run or item changes",
		task.Passes, task.ReportID, task.NextTry().Local().Format("2006-01-02 15:04 MST"))
}

// noteTry notes one settlement the sweep tried, with the refusal it recorded or
// empty where it succeeded. A failure noted in a pass stands over a success
// noted for the same clean-up later in it.
func (r Reconciler) noteTry(runID, workItemID string, step runstate.ReconcileStep, problem string) {
	tasks := r.MaintenanceTasks
	if tasks == nil || !runstate.CountsAsMaintenanceTask(step) {
		return
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	if tasks.finished || tasks.tried == nil {
		return
	}
	key := maintenanceKey(runID, step)
	if earlier, noted := tasks.tried[key]; noted && earlier.problem != "" && problem == "" {
		return
	}
	tasks.tried[key] = maintenanceTry{runID: runID, workItemID: workItemID, step: step, problem: problem}
}

// FinishMaintenanceTasks folds what the sweep tried into the count, hands on
// each clean-up that has now failed the same way three passes in a row, and
// writes the count. It is called once, after every step that settles a run.
func (r Reconciler) FinishMaintenanceTasks(ctx context.Context) MaintenanceTaskPass {
	tasks := r.MaintenanceTasks
	if tasks == nil || tasks.Record == nil {
		return MaintenanceTaskPass{}
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	tasks.finished = true
	var pass MaintenanceTaskPass
	if !tasks.read {
		pass.Problem = "the count of failing cleanups could not be read, so none was put off or handed on: " + tasks.problem
		return pass
	}
	now := r.clock().Now()
	closed := r.closedItemSet(ctx)
	var problems []string
	noteStandingFindings(tasks, closed)
	keys := make([]string, 0, len(tasks.tried))
	for key := range tasks.tried {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		try := tasks.tried[key]
		if try.problem == "" {
			if task, was := tasks.tasks.Succeeded(try.runID, try.step); was && task.HandedOn() {
				pass.Cleared = append(pass.Cleared, describeTask(task))
				if problem := r.tellCleared(ctx, task, "it succeeded"); problem != "" {
					problems = append(problems, problem)
				}
			}
			continue
		}
		if !tasks.tasks.Failed(try.runID, try.workItemID, try.step, try.problem, r.seen(try.runID, try.workItemID, closed, tasks.Build), now) {
			continue
		}
		task, _ := tasks.tasks.Find(try.runID, try.step)
		id, err := tasks.handOff(task, now)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s could not be handed to the development manager, so the next pass tries again: %v", describeTask(task), err))
			continue
		}
		tasks.tasks.HandOff(task.RunID, task.Step, id, now)
		pass.HandedOn = append(pass.HandedOn, fmt.Sprintf("%s (%s)", describeTask(task), id))
	}
	// A clean-up not tried this pass — put off, stopped, or one the sweep no
	// longer reaches — is checked before it is tried again: where its run's
	// record holds no finding at that step any more, what it was for is done, and
	// it is cleared without trying it.
	done := map[string]bool{}
	if reader, ok := r.Store.(runReader); ok {
		for _, task := range slices.Clone(tasks.tasks.Tasks) {
			key := maintenanceKey(task.RunID, task.Step)
			if _, tried := tasks.tried[key]; tried {
				continue
			}
			state, err := reader.Read(task.RunID)
			if err != nil || slices.ContainsFunc(state.ReconcileFindings, func(f runstate.ReconcileFinding) bool { return f.Step == task.Step && !f.Resolved }) {
				continue
			}
			tasks.tasks.Succeeded(task.RunID, task.Step)
			done[key] = true
			if task.HandedOn() {
				pass.Cleared = append(pass.Cleared, describeTask(task))
				if problem := r.tellCleared(ctx, task, "what it was for is already done"); problem != "" {
					problems = append(problems, problem)
				}
			}
		}
	}
	for key, task := range tasks.putOff {
		switch {
		case done[key]:
		case task.Stopped():
			pass.Stopped = append(pass.Stopped, describeTask(task))
		default:
			pass.PutOff = append(pass.PutOff, describeTask(task))
		}
	}
	slices.Sort(pass.PutOff)
	slices.Sort(pass.Stopped)
	if err := tasks.Record.Write(tasks.tasks); err != nil {
		problems = append(problems, fmt.Sprintf("the count of failing cleanups could not be written, so this pass is counted again by the next: %v", err))
	}
	pass.Failing = len(tasks.tasks.Tasks)
	pass.Problem = strings.Join(problems, "; ")
	return pass
}

// standingFindingProblem is how a pass counts a refusal no step of it tried
// again: the refusal the run's record still holds, said as standing. It is the
// same words on every pass while the record holds the same refusal, so the
// count adds up to a hand-off.
func standingFindingProblem(problem string) string {
	return "no step of the maintenance pass tries this again, and the run's record still holds its refusal: " + problem
}

// noteStanding keeps, for this sweep's count, each refusal an ended run's
// record still holds at a counted step. The findings' own maintenance visits
// every run that holds one (maintainRunFindings) and calls it with the run as
// it left it, so nothing else reads every run record for it.
func (r Reconciler) noteStanding(state runstate.State) {
	tasks := r.MaintenanceTasks
	if tasks == nil || !state.Status.Terminal() {
		return
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	if tasks.finished || tasks.standing == nil {
		return
	}
	for _, finding := range state.ReconcileFindings {
		if finding.Resolved || !runstate.CountsAsMaintenanceTask(finding.Step) {
			continue
		}
		tasks.standing[maintenanceKey(state.RunID, finding.Step)] = maintenanceTry{runID: state.RunID, workItemID: state.WorkItemID, step: finding.Step, problem: standingFindingProblem(finding.Problem)}
	}
}

// noteStandingFindings counts, as one failed pass each, the refusals that no
// step of this sweep tried again: an unresolved finding at a counted step on an
// ended run whose item the sweep's listing holds as closed. Such a run is in no
// step's candidates any more — its settlement, its escalation's ending, or its
// clean-up has nothing that reaches it — so without this its refusal would be
// named on status on every pass with nothing counting it, handing it on, or
// clearing it. Counted, it is handed to the development manager on the third
// pass like any other failing clean-up, and her "stop-cleanup" takes it off the
// leftovers of finished work. A clean-up put off or stopped this pass is not
// counted, so a handed-on one is counted again only when it is due. Where the
// closed listing cannot be read nothing is counted, and the next pass decides.
// The caller holds tasks.mu.
func noteStandingFindings(tasks *MaintenanceTasks, closed map[string]bool) {
	if closed == nil {
		return
	}
	for key, try := range tasks.standing {
		if !closed[strings.TrimSpace(try.workItemID)] {
			continue
		}
		if _, tried := tasks.tried[key]; tried {
			continue
		}
		if _, putOff := tasks.putOff[key]; putOff {
			continue
		}
		tasks.tried[key] = try
	}
}

func describeTask(task runstate.MaintenanceTask) string {
	return fmt.Sprintf("the clean-up to %s of run %s", runstate.MaintenanceTaskPurpose(task.Step), task.RunID)
}

// handOff files the one report that hands a clean-up to the development
// manager, and returns its id.
func (m *MaintenanceTasks) handOff(task runstate.MaintenanceTask, now time.Time) (string, error) {
	if m.Reports == nil {
		return "", fmt.Errorf("no report pile is wired")
	}
	item := task.WorkItemID
	if item == "" {
		item = "an item the record does not name"
	}
	message := fmt.Sprintf("The maintenance pass's clean-up to %s of run %s, for %s, has failed the same way on %d passes in a row since %s: %s. "+
		"The harness now tries it once a day instead of on every pass, and at once when the run or its item changes or the harness moves to a new build; a success clears it and says so on the item. "+
		"Two decisions are yours, each a triage action naming this run and a reason: \"retry-cleanup\" has the next pass try it, and \"stop-cleanup\" has the harness never try it again and takes the run off the leftovers of finished work. "+
		"Nothing here needs the operator: what fails is named above, and the run's finding in yoyo status carries the rest.",
		runstate.MaintenanceTaskPurpose(task.Step), task.RunID, item, task.Passes, task.FirstAt.Local().Format("2006-01-02 15:04 MST"), task.Problem)
	attribution := m.Attribution
	attribution.Role, attribution.Agent = report.HarnessReporter, ""
	attribution.RunID, attribution.WorkItemID, attribution.Build = task.RunID, task.WorkItemID, m.Build
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning,
		For:      domain.RoleDevelopmentManager,
		Message:  oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)),
	}}, attribution, now)
	if err != nil {
		return "", err
	}
	if err := m.Reports.Append(collected[0]); err != nil {
		return "", err
	}
	return collected[0].ID, nil
}

// tellCleared says on the item of a clean-up that was handed on that it no
// longer fails, and returns what stopped it saying so.
func (r Reconciler) tellCleared(ctx context.Context, task runstate.MaintenanceTask, why string) string {
	if r.Tracker == nil || !beads.ValidIssueID(task.WorkItemID) {
		return ""
	}
	note := fmt.Sprintf("The maintenance pass's clean-up to %s of run %s, handed to the development manager in report %s, no longer fails: %s. Nothing about it waits on anybody now.",
		runstate.MaintenanceTaskPurpose(task.Step), task.RunID, task.ReportID, why)
	callCtx, cancel := trackerCallContext(ctx)
	defer cancel()
	if _, err := r.Tracker.RecordOutcome(callCtx, task.WorkItemID, note); err != nil {
		return fmt.Sprintf("%s no longer fails, and %s could not be told so: %v", describeTask(task), task.WorkItemID, err)
	}
	return ""
}

// putOffItems is the work items of the cleanups at one step that are put off
// this pass, for a step that reads an item rather than a run.
func (r Reconciler) putOffItems(step runstate.ReconcileStep) map[string]bool {
	items := map[string]bool{}
	tasks := r.MaintenanceTasks
	if tasks == nil {
		return items
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	for _, task := range tasks.putOff {
		if task.Step == step && task.WorkItemID != "" {
			items[task.WorkItemID] = true
		}
	}
	return items
}
