package runstate

// How each of the maintenance pass's cleanups of finished runs has been
// failing, kept so one that fails the same way pass after pass is handed on
// rather than tried on every pass for nobody
// (docs/designs/clearing-leftovers-of-finished-work.md, section 2).
//
// A clean-up is one settlement `yoyo reconcile` makes of one run: settling
// what the run left once it ended, removing its checkout folder or its branch,
// or telling its item that its escalation has ended. A refusal of one is kept
// on the run as a ReconcileFinding, and before this the sweep tried every one
// of them again on every pass. This record counts, for each, how many passes in
// a row it has failed with the same kind of error. The third such pass hands it
// to the development manager in a report, and from then on it is tried once a
// day, or at once when its run or item changes or the harness moves to a new
// build. A success removes it; a different error starts its count again. The
// development manager may decide about one handed to her: "retry-cleanup" has
// the next pass try it, and "stop-cleanup" has the harness never try it again.
//
// The kept changes of closed items (ReconcileSuperseded) and the forge's side of
// a publication are not counted here: what clears those is the other half of the
// same design.
//
// Two things write it: the reconcile sweep, with what it counted, and the
// development manager's conversation, with her decision. Each write reads,
// changes and writes the record under one lock, and the sweep's keeps any
// decision recorded while it ran.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// MaintenanceTasksSchemaVersion is 1 and has never changed.
const MaintenanceTasksSchemaVersion = 1

const (
	// MaintenanceTaskPassesBeforeHandOff is how many passes in a row a clean-up
	// fails the same way before it is handed to the development manager. One
	// failure is often a slow tracker or forge that recovers by itself.
	MaintenanceTaskPassesBeforeHandOff = 3
	// MaintenanceTaskRetryEvery is how long after its last try a clean-up that
	// was handed on is tried again when nothing it depends on has changed.
	MaintenanceTaskRetryEvery = 24 * time.Hour

	maintenanceTasksFile = "maintenance-tasks.json"
	maintenanceTasksLock = ".maintenance-tasks.lock"
	// maxMaintenanceProblemBytes bounds the words kept of the latest failure;
	// the whole of it is on the run's finding.
	maxMaintenanceProblemBytes = 1 << 10
	// maxMaintenanceFailureBytes bounds the kind of error a failure is matched
	// by.
	maxMaintenanceFailureBytes = 256
)

// CountsAsMaintenanceTask reports a settlement step whose failures are counted
// here: the four the sweep can put off on its own for one run.
func CountsAsMaintenanceTask(step ReconcileStep) bool {
	switch step {
	case ReconcileRun, ReconcileWorktree, ReconcileBranch, ReconcileEscalation:
		return true
	}
	return false
}

// MaintenanceTaskPurpose is what a clean-up is for, in a reader's words.
func MaintenanceTaskPurpose(step ReconcileStep) string {
	switch step {
	case ReconcileRun:
		return "settle what the run left once it ended"
	case ReconcileWorktree:
		return "remove the run's checkout folder once nothing needs it"
	case ReconcileBranch:
		return "remove the run's branch once its change is settled"
	case ReconcileEscalation:
		return "tell the item that the escalation of its run to the operator has ended"
	}
	return "settle the run's " + string(step)
}

// MaintenanceFailureKind is the kind of error a failure is, which is what makes
// two failures the same: its words with every run of digits and hexadecimal
// identifiers put as "#", so a process number, a timestamp, or a commit that
// differs from pass to pass does not make the same refusal a new one.
func MaintenanceFailureKind(problem string) string {
	kind := numberLike.ReplaceAllString(strings.Join(strings.Fields(problem), " "), "#")
	return oneline.Fold(kind, maxMaintenanceFailureBytes)
}

// numberLike is a run of hexadecimal characters holding at least one digit: a
// number, a process id, a commit, or the hexadecimal part of an identifier.
var numberLike = regexp.MustCompile(`[0-9a-fA-F]*[0-9][0-9a-fA-F]*`)

// MaintenanceTaskSeen is what a clean-up depends on as it stood when it was last
// tried: its run's status and phase, whether its item was closed, and the build.
// An empty field is one that could not be read, and is never a change.
type MaintenanceTaskSeen struct {
	RunStatus  Status `json:"run_status,omitempty"`
	RunPhase   Phase  `json:"run_phase,omitempty"`
	ItemClosed *bool  `json:"item_closed,omitempty"`
	Build      string `json:"build,omitempty"`
}

// ChangedFrom reports something the clean-up depends on that differs from
// before, where both readings know it.
func (s MaintenanceTaskSeen) ChangedFrom(before MaintenanceTaskSeen) bool {
	differs := func(now, then string) bool { return now != "" && then != "" && now != then }
	if differs(string(s.RunStatus), string(before.RunStatus)) || differs(string(s.RunPhase), string(before.RunPhase)) || differs(s.Build, before.Build) {
		return true
	}
	return s.ItemClosed != nil && before.ItemClosed != nil && *s.ItemClosed != *before.ItemClosed
}

// MaintenanceTask is one clean-up of one run, and how it has been failing.
type MaintenanceTask struct {
	RunID      string        `json:"run_id"`
	WorkItemID string        `json:"work_item_id,omitempty"`
	Step       ReconcileStep `json:"step"`
	// Failure is the kind of error (MaintenanceFailureKind), and Problem the
	// latest failure's own words.
	Failure string `json:"failure"`
	Problem string `json:"problem"`
	// Passes is how many passes in a row it has failed this way, FirstAt the
	// first of them and LatestAt the latest try.
	Passes   int                 `json:"passes"`
	FirstAt  time.Time           `json:"first_at"`
	LatestAt time.Time           `json:"latest_at"`
	Seen     MaintenanceTaskSeen `json:"seen"`
	// HandedOnAt is when it was handed to the development manager, and ReportID
	// the report that did; both absent until then.
	HandedOnAt *time.Time `json:"handed_on_at,omitempty"`
	ReportID   string     `json:"report_id,omitempty"`
	// Decision is the development manager's latest decision about a clean-up
	// handed to her, absent until she takes one.
	Decision *MaintenanceTaskDecision `json:"decision,omitempty"`
}

// The two decisions the development manager takes on a clean-up handed to her.
const (
	// MaintenanceDecisionRetry has the next pass try it, whatever the day's wait.
	MaintenanceDecisionRetry = "retry-cleanup"
	// MaintenanceDecisionStop has the harness never try it again, and takes its
	// run off the leftovers of finished work.
	MaintenanceDecisionStop = "stop-cleanup"
)

// MaintenanceTaskDecision is one decision of the development manager about a
// clean-up handed to her: which, why, who took it, and when.
type MaintenanceTaskDecision struct {
	Decision  string    `json:"decision"`
	Reason    string    `json:"reason"`
	DecidedBy string    `json:"decided_by"`
	At        time.Time `json:"at"`
	// LeftInPlace is, on a stop, what the clean-up never done leaves as it is
	// (MaintenanceTaskLeftInPlace), written as the decision is recorded so the
	// decision itself says it. Absent on a retry.
	LeftInPlace string `json:"left_in_place,omitempty"`
}

// MaintenanceTaskLeftInPlace is what stopping a clean-up leaves as it is: the
// thing the clean-up was to change, and the refusal the run's record keeps.
func MaintenanceTaskLeftInPlace(task MaintenanceTask) string {
	var left string
	switch task.Step {
	case ReconcileRun:
		left = "whatever the run left when it ended stays as it is, its branch, checkout folder and pull request included"
	case ReconcileWorktree:
		left = "the run's checkout folder stays on disk"
	case ReconcileBranch:
		left = "the run's branch stays"
	case ReconcileEscalation:
		left = "the item is not told that the escalation of its run ended"
	default:
		left = "what the run's " + string(task.Step) + " settlement was to change stays as it is"
	}
	return oneline.Fold(left+"; the run's record keeps the refusal: "+task.Problem, maxMaintenanceProblemBytes)
}

// Stopped reports a clean-up the development manager decided is never to be
// tried again.
func (t MaintenanceTask) Stopped() bool {
	return t.Decision != nil && t.Decision.Decision == MaintenanceDecisionStop
}

// RetryAsked reports a clean-up the development manager asked to have tried
// again, and that has not been tried since she asked.
func (t MaintenanceTask) RetryAsked() bool {
	return t.Decision != nil && t.Decision.Decision == MaintenanceDecisionRetry && t.Decision.At.After(t.LatestAt)
}

// HandedOn reports a clean-up that was handed to the development manager.
func (t MaintenanceTask) HandedOn() bool { return t.HandedOnAt != nil }

// NextTry is when a clean-up that was handed on is next tried if nothing it
// depends on changes first.
func (t MaintenanceTask) NextTry() time.Time { return t.LatestAt.Add(MaintenanceTaskRetryEvery) }

// Due reports whether the sweep should try the clean-up this pass: always while
// it has not been handed on; after that once a day, at once when something it
// depends on has changed, and at the next pass after the development manager
// asks for it; and never once she has stopped it.
func (t MaintenanceTask) Due(now time.Time, current MaintenanceTaskSeen) bool {
	if t.Stopped() {
		return false
	}
	return !t.HandedOn() || t.RetryAsked() || !now.Before(t.NextTry()) || current.ChangedFrom(t.Seen)
}

// Says is the clean-up as a person reads it on a surface: what it is for, how
// it fails, and whose it is now. It names no time, so it reads the same in
// every zone; a surface says when it is next tried from NextTry.
func (t MaintenanceTask) Says() string {
	says := fmt.Sprintf("the maintenance pass's clean-up to %s of run %s has failed the same way on %d passes in a row: %s",
		MaintenanceTaskPurpose(t.Step), t.RunID, t.Passes, t.Problem)
	if !t.HandedOn() {
		return says
	}
	says += fmt.Sprintf("; it was handed to the development manager in report %s", t.ReportID)
	switch {
	case t.Stopped():
		says += fmt.Sprintf(", who stopped it, so the harness never tries it again: %s", t.Decision.Reason)
		if t.Decision.LeftInPlace != "" {
			says += "; left in place: " + t.Decision.LeftInPlace
		}
		return says
	case t.RetryAsked():
		return says + fmt.Sprintf(", who asked for it to be tried again at the next pass: %s", t.Decision.Reason)
	}
	return says + ", and the harness now tries it once a day, or at once when its run or item changes or the harness moves to a new build, until it succeeds or she decides to try it again now or to stop trying it"
}

// MaintenanceTasks is every clean-up that is failing, one per run and step.
type MaintenanceTasks struct {
	SchemaVersion int               `json:"schema_version"`
	ProductID     domain.ProductID  `json:"product_id"`
	Tasks         []MaintenanceTask `json:"tasks"`
}

func (m MaintenanceTasks) find(runID string, step ReconcileStep) int {
	return slices.IndexFunc(m.Tasks, func(t MaintenanceTask) bool { return t.RunID == runID && t.Step == step })
}

// Find returns the clean-up of one run at one step, where it is failing.
func (m MaintenanceTasks) Find(runID string, step ReconcileStep) (MaintenanceTask, bool) {
	if index := m.find(runID, step); index >= 0 {
		return m.Tasks[index], true
	}
	return MaintenanceTask{}, false
}

// Decide records the development manager's decision about every clean-up of
// one run that was handed to her, and returns those it was recorded on. A run
// with none handed on is refused, since there is nothing for her to decide.
func (m *MaintenanceTasks) Decide(runID string, decision MaintenanceTaskDecision) ([]MaintenanceTask, error) {
	if decision.Decision != MaintenanceDecisionRetry && decision.Decision != MaintenanceDecisionStop {
		return nil, fmt.Errorf("a decision about a clean-up is %q or %q, not %q", MaintenanceDecisionRetry, MaintenanceDecisionStop, decision.Decision)
	}
	if strings.TrimSpace(decision.Reason) == "" {
		return nil, errors.New("a decision about a clean-up is recorded with its reason, and none was given")
	}
	decision.Reason = oneline.Fold(decision.Reason, maxMaintenanceProblemBytes)
	decision.DecidedBy = oneline.Fold(decision.DecidedBy, maxMaintenanceProblemBytes)
	decision.At = decision.At.UTC()
	var decided []MaintenanceTask
	for index := range m.Tasks {
		if m.Tasks[index].RunID == runID && m.Tasks[index].HandedOn() {
			recorded := decision
			recorded.LeftInPlace = ""
			if recorded.Decision == MaintenanceDecisionStop {
				recorded.LeftInPlace = MaintenanceTaskLeftInPlace(m.Tasks[index])
			}
			m.Tasks[index].Decision = &recorded
			decided = append(decided, m.Tasks[index])
		}
	}
	if len(decided) == 0 {
		return nil, fmt.Errorf("no clean-up of run %s was handed to the development manager, so there is nothing to decide about it", runID)
	}
	return decided, nil
}

// carryDecisions keeps on each clean-up here the decision a newer copy of the
// record holds for the same clean-up, so a sweep writing what it counted never
// drops a decision taken while it ran.
func (m *MaintenanceTasks) carryDecisions(newer MaintenanceTasks) {
	for _, task := range newer.Tasks {
		index := m.find(task.RunID, task.Step)
		if index < 0 || task.Decision == nil || !m.Tasks[index].HandedOn() {
			continue
		}
		if current := m.Tasks[index].Decision; current == nil || task.Decision.At.After(current.At) {
			decided := *task.Decision
			m.Tasks[index].Decision = &decided
		}
	}
}

// HandedOn is every clean-up that was handed to the development manager.
func (m MaintenanceTasks) HandedOn() []MaintenanceTask {
	var handed []MaintenanceTask
	for _, task := range m.Tasks {
		if task.HandedOn() {
			handed = append(handed, task)
		}
	}
	return handed
}

// Failed records one pass's failed try of a clean-up, and reports whether it
// has now failed the same way on enough passes to be handed on and has not been
// yet. A different kind of error from the one counted starts the count again,
// and the clean-up is then no longer handed on.
func (m *MaintenanceTasks) Failed(runID, workItemID string, step ReconcileStep, problem string, seen MaintenanceTaskSeen, now time.Time) bool {
	now = now.UTC()
	kind := MaintenanceFailureKind(problem)
	index := m.find(runID, step)
	if index < 0 || m.Tasks[index].Failure != kind {
		task := MaintenanceTask{RunID: runID, Step: step, Failure: kind, FirstAt: now}
		if index < 0 {
			m.Tasks = append(m.Tasks, task)
			index = len(m.Tasks) - 1
		} else {
			m.Tasks[index] = task
		}
	}
	task := &m.Tasks[index]
	if workItemID != "" {
		task.WorkItemID = workItemID
	}
	task.Passes++
	task.Problem = oneline.Fold(problem, maxMaintenanceProblemBytes)
	task.LatestAt = now
	task.Seen = seen
	return !task.HandedOn() && task.Passes >= MaintenanceTaskPassesBeforeHandOff
}

// HandOff records that a clean-up was handed to the development manager in the
// report named.
func (m *MaintenanceTasks) HandOff(runID string, step ReconcileStep, reportID string, now time.Time) {
	if index := m.find(runID, step); index >= 0 {
		at := now.UTC()
		m.Tasks[index].HandedOnAt, m.Tasks[index].ReportID = &at, reportID
	}
}

// Succeeded removes a clean-up that has stopped failing, and returns it as it
// stood, where it was failing.
func (m *MaintenanceTasks) Succeeded(runID string, step ReconcileStep) (MaintenanceTask, bool) {
	index := m.find(runID, step)
	if index < 0 {
		return MaintenanceTask{}, false
	}
	task := m.Tasks[index]
	m.Tasks = slices.Delete(m.Tasks, index, index+1)
	return task, true
}

// MaintenanceTaskStore keeps the record, one file in the product's state
// directory.
type MaintenanceTaskStore struct {
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewMaintenanceTaskStore(root string, productID domain.ProductID) (*MaintenanceTaskStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the maintenance task record's state root: %w", err)
	}
	return &MaintenanceTaskStore{stateRoot: stateRoot, anchor: anchor, productID: productID}, nil
}

func (s *MaintenanceTaskStore) directory() string {
	return filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID)))
}

// Path names the record, so a failure can say where it is.
func (s *MaintenanceTaskStore) Path() string {
	return filepath.Join(s.stateRoot, s.directory(), maintenanceTasksFile)
}

// Read returns the record. No file is the ordinary answer and reads as nothing
// failing. A field this build does not know is stepped over.
func (s *MaintenanceTaskStore) Read() (MaintenanceTasks, error) {
	empty := MaintenanceTasks{SchemaVersion: MaintenanceTasksSchemaVersion, ProductID: s.productID}
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, fmt.Errorf("open the maintenance task record: %w", err)
	}
	defer file.Close()
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedStateBytes+1))
	if err != nil {
		return empty, fmt.Errorf("read the maintenance task record: %w", err)
	}
	if len(encoded) > maxEncodedStateBytes {
		return empty, fmt.Errorf("the maintenance task record exceeds %d bytes", maxEncodedStateBytes)
	}
	var record MaintenanceTasks
	if _, err := decodeTolerating(encoded, &record); err != nil {
		return empty, fmt.Errorf("decode the maintenance task record: %w", err)
	}
	if record.SchemaVersion != MaintenanceTasksSchemaVersion {
		return empty, fmt.Errorf("maintenance task record schema version %d is not supported", record.SchemaVersion)
	}
	if record.ProductID != s.productID {
		return empty, fmt.Errorf("the maintenance task record belongs to product %q, not %q", record.ProductID, s.productID)
	}
	return record, nil
}

// Write replaces the record under its lock with what a sweep counted, keeping
// any decision the development manager recorded since the sweep read it.
func (s *MaintenanceTaskStore) Write(record MaintenanceTasks) error {
	return s.update(func(current MaintenanceTasks) (MaintenanceTasks, error) {
		record.carryDecisions(current)
		return record, nil
	})
}

// Decide records the development manager's decision about the clean-ups of one
// run that were handed to her, and returns those it was recorded on.
func (s *MaintenanceTaskStore) Decide(runID string, decision MaintenanceTaskDecision) ([]MaintenanceTask, error) {
	var decided []MaintenanceTask
	err := s.update(func(current MaintenanceTasks) (MaintenanceTasks, error) {
		var err error
		decided, err = current.Decide(runID, decision)
		return current, err
	})
	return decided, err
}

// update reads the record, changes it, and writes it back, all under its lock,
// so two writers never lose each other's change.
func (s *MaintenanceTaskStore) update(change func(MaintenanceTasks) (MaintenanceTasks, error)) error {
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return fmt.Errorf("pin the maintenance task record's state root: %w", err)
	}
	defer root.Close()
	directory := s.directory()
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create the product state directory: %w", err)
	}
	lock, err := root.OpenLock(filepath.Join(directory, maintenanceTasksLock), 0o600)
	if err != nil {
		return fmt.Errorf("open the maintenance task record's lock: %w", err)
	}
	defer lock.Close()
	if err := lockStateFile(context.Background(), lock); err != nil {
		return fmt.Errorf("lock the maintenance task record: %w", err)
	}
	defer unlockStateFile(lock)
	current, err := s.Read()
	if err != nil {
		// A record this build cannot read is replaced rather than left to stop
		// every later pass from counting.
		current = MaintenanceTasks{SchemaVersion: MaintenanceTasksSchemaVersion, ProductID: s.productID}
	}
	record, err := change(current)
	if err != nil {
		return err
	}
	record.SchemaVersion, record.ProductID = MaintenanceTasksSchemaVersion, s.productID
	if record.Tasks == nil {
		record.Tasks = []MaintenanceTask{}
	}
	encoded, err := encodeRecord("maintenance task record", record)
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedStateBytes {
		return fmt.Errorf("encoded maintenance task record is %d bytes, limit is %d", len(encoded), maxEncodedStateBytes)
	}
	if err := root.WriteFile(filepath.Join(directory, maintenanceTasksFile), encoded, 0o600, false); err != nil {
		return fmt.Errorf("write the maintenance task record: %w", err)
	}
	return root.Unchanged()
}
