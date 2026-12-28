package orchestrator

// Docketing the work that has stopped moving.
//
// Two things stop work in a way no further attempt of the harness resolves. A
// run stops with its change still there — on a durable blocker the harness
// recorded, or by dying before anything could record one — and an approved
// change is published to a forge that then never merges it. The first is an
// event the harness is present for: the store marks the stop for the list as it
// records it on the run (runstate.State.StopGoesOnTheList), and the list works
// the entry out from the run's record, so no line is written for it. The
// second is the absence of an event, which nothing can be present for, so it is
// worked out from the run's record each time the list is read (runstate's
// recordedPublication), and no line is written for it either; so is a merge
// whose run record and target branch disagree (mergedisagreement.go).
//
// The two shapes of the first are one class here because they are one fact to
// whoever reads them: the work is still there and nothing is going to pick it up.
// What separates them is only whether the harness got as far as saying so, and
// stoppedRun below says why that must not decide who hears about it.
//
// The configured stuck-merge age is weighed as the list is read, so a
// publication is on the list from the moment it has waited that long, whatever
// has or has not scanned since.
//
// A line this file still writes is one idempotent write keyed to the event, so
// a run that dockets itself and a sweep that settles the same run afterwards
// produce one entry between them rather than two accounts of one stoppage.
//
// A third thing stops work before it moves at all, and it is docketed here for
// the same reason as the other two rather than for a new one. An item whose own
// statement asks for something the tree does not have is work nothing is going
// to pick up either, and the only way anybody found that out was to spend a run
// on it — four times in a fortnight. RecordUnreadyItem is that finding made
// where it costs a read, and it is the one entry on this docket with no run
// behind it.
//
// A fourth stops before that: a dispatch that died before it could take its item.
// It is the one failure that leaves nothing at all — no blocker on the item, no
// worktree, no branch — so every rule above reads it as nothing having happened,
// and until it was put on the list it reached no surface anybody looks at.
// That is how one item was dispatched twenty-nine times in twenty hours, dying at
// the claim each time, with the harness's next-mover line saying only that
// nothing was recorded for anybody to decide. A run that has a record is listed
// from that record (runstate's DocketStore.List), so no line is written for it
// here; RecordUnstartedAttempt writes the line for an attempt that never became
// a run, which has no record to list it from.
//
// A fifth is not a thing that stopped but somebody saying it should. A developer
// or a reviewer that finds the work item unmeetable as written escalates in the
// round it reached, and the run's terminal write marks that stop for the list
// (runstate.State.StopGoesOnTheList), which lists it from the run's record with
// no line written. It is listed rather than only recorded because what it needs
// is the same thing the other three need — the development manager deciding — and
// because the alternative it replaces is the expensive one: a role with no cheap
// way to say "this cannot work" spends repair rounds against a wall, or spends
// the item's whole budget, before the stoppage reaches her at all.
//
// # What takes an entry off again
//
// A triage decision does, by closing it: the docket's lifecycle is
// create-on-death and close-on-decision. Nothing used to close one, and because
// the docket is rebuilt from durable records at every scan, a stoppage decided
// last week came back on every docket after it — three of the six decisions that
// settle a stoppage spend no counter, so nothing the harness reads could tell a settled stoppage from a
// fresh one, and the only guard against deciding it twice was prose telling the
// development manager to go and read the item's notes. The listing she is given
// is bounded, so the settled ones crowded out the ones nobody had looked at.
//
// A closure is joined where the docket is read and the entry stays on the log,
// which is what keeps the two halves from fighting: the scan goes on finding the
// same stoppage in the same records and goes on recording nothing, because the
// key is already there.
//
// Its item closing does too. An entry asks something about a work item, and a
// closed or retired item asks nobody anything, so SettleClosedItems closes the
// entries standing for one: where the item is closed, and on every reconcile
// sweep over the tracker's closed items, which catches whatever closed it
// elsewhere. An unfinished publication is the exception, because it asks about a
// merge the forge holds rather than about the item, which closes on integration.
//
// An attempt that never became a run is also closed by its item becoming one:
// a build settles it once a run of the same item is recorded as starting after
// it (docketredispatch.go).
//
// # What puts one back
//
// Two things, and neither is the scan changing its mind. The same work stopping
// again is the first: a key names a run rather than one moment of it, a repair
// continues the run that stopped, and a run that dies again after being repaired
// derives the key its settled entry carries — so a stoppage that happened after
// the decision about the last one is docketed, and one nothing has happened to
// since is not. The run's own ending is what that is measured by rather than this
// build's clock, because every scan re-derives the same stoppages and only the
// run says whether anything has happened.
//
// The second is a decision that only held for a while. Waiting says the forge
// still has the merge, and nothing about a merge that is not happening ever
// changes, so a wait that settled the entry for good would be a stuck publication
// disappearing on the strength of a decision to look at it again. It comes back
// when the decision lapses, carrying what was decided, and nothing is docketed
// twice for it. A wait that names the admitted work item it depends on has no
// window: it lapses when that item is closed or retired, found by the same
// sweeps that close an entry with its own item (endWaitOnClosedWork).
//
// # One live entry per stopped run
//
// A key names a class of event as well as the run, so one run can stand on the
// log under more than one: it stops on a blocker, and a later scan finds the
// publication it left sitting unmerged behind the same stoppage. Those are one
// question, and on 2026-09-25 they were listed as several — yoyodyne-ifd.362 six
// times. So the docket a build hands over folds every open entry of one run into
// the one recorded last, with the rest beneath it, and a decision about that
// entry closes all of them (cli's conversationDocketLog). The log is not
// rewritten; the fold is a join, like the closure.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/readiness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// Docket is the durable docket entries are recorded into and read back from.
// It is satisfied by runstate.DocketStore.
//
// Close is here for the closures the harness makes rather than a role: a
// publication entry whose publication a later sweep finished, an unready item
// the pull found ready, and an entry whose item was closed. Every other closure
// is a triage decision, recorded in the conversation that made it.
type Docket interface {
	RecordOnce(entry triage.Entry) (bool, error)
	List() ([]triage.Entry, error)
	Close(closure triage.Closure) (bool, error)
}

// DocketRuns is the run evidence a docket is built from: every record the
// harness holds. Reading them decides nothing about any run, which is what lets
// a build run beside whatever else is happening.
type DocketRuns interface {
	Recorded() ([]runstate.State, error)
}

// DocketDecisions is the durable per-item record of what triage has decided and
// what the item has cost, which is the record the triage guards spend and refuse
// against. The docket reads it rather than counting the same things again from
// the runs: a second count is a second answer, and an entry that reports one
// while the guard enforces the other is a decision made against numbers that do
// not exist.
//
// It is satisfied by runstate.TriageStore.
type DocketDecisions interface {
	Counters(workItemID string) (runstate.TriageCounters, error)
}

// DocketReruns is what the harness has carried out of those decisions: the
// re-runs claimed for one work item, one per docketed stoppage. It is the other
// half of the re-run gate — a decision authorizes one re-run and a claim is what
// says it was acted on — so an entry that showed the decisions without the claims
// would say a stoppage may be run again where the guard refuses it.
//
// It is satisfied by runstate.RerunStore.
type DocketReruns interface {
	Claimed(workItemID string) ([]runstate.Rerun, error)
}

// DocketStops is the stops asked of runs, which a stopped run's entry carries
// where one was asked and the run stopped for some other reason before reading
// it. It is satisfied by *runstate.Store.
type DocketStops interface {
	StopRequested(runID string) (runstate.StopRequest, bool, error)
}

// Docketer makes and reads the triage docket. It has no tracker, no worktree
// access, and no forge access, and that is the point: docketing is a statement
// that work stopped, assembled from evidence somebody already recorded. What to
// do about a docketed entry is the development manager's, and nothing here can
// claim, repair, escalate, or retire anything.
type Docketer struct {
	Docket Docket
	Runs   DocketRuns
	// Decisions is the item's durable triage record. Required: every entry
	// reports what triage has already decided about its item, and an entry built
	// without that record would report an item nobody had decided anything about,
	// which is indistinguishable from one whose recovery is already authorized.
	Decisions DocketDecisions
	// Reruns is what has been carried out of those decisions. Required to read the
	// docket, for the same reason: a stoppage whose re-run has been claimed and
	// one whose decision is still waiting are opposite answers to the question the
	// development manager is about to ask.
	Reruns DocketReruns
	// Stops is where a stop asked of a run is read, so a run that stopped for
	// another reason after one was asked says so on its entry. Optional: a
	// docketer with none dockets such a stoppage without the stop beside it, which
	// is still an undecided stoppage, only one missing half of its account.
	Stops DocketStops
	// Caps are the ceilings the guards refuse against, as the caller assembled
	// them for every other reader of the same record. They are reported beside
	// what has been spent, because a count with no ceiling beside it says nothing
	// about whether the next decision will be refused.
	Caps runstate.TriageCaps
	// Triage is what the docket measures against: the age past which an unmerged
	// publication is stuck, and the budgets every entry reports beside what the
	// item has already spent.
	Triage      config.Triage
	RepairLimit int
	// ProductID is which product an entry belongs to, and is required only by the
	// one entry that is not made from a run record. Every other entry takes it
	// from the run, which is the more reliable source and stays the source: this
	// is here because an item dispatch declined to start has no run to take it
	// from, not because the product is a thing this decides.
	ProductID domain.ProductID
	// Remains is the repository an entry asks what the stopped run left, as the
	// entry is written and again every time the docket is built for somebody to
	// read. Nil answers from the run's own record, and the entry says nothing
	// looked rather than passing the record off as a check.
	Remains readmodel.Remains
	// Reports is where an item the tree is not ready for is also said to the
	// product manager, as a report her conversation is given. Optional: a
	// docketer with none dockets exactly as before, and the refusal reaches her
	// only through whoever reads the development manager's docket. RepositoryID
	// and Harness — the revision this binary was built from — are what that
	// report is attributed with, as every report is.
	Reports      ReportCollector
	RepositoryID string
	Harness      string
	Clock        execution.Clock
	// Unready reads the items the docket holds as unready again, as the tracker
	// now holds them, each time the docket is built for somebody to read; see
	// settleListedUnready. Optional: a docketer with none leaves those entries
	// to the next pull, which reads them again anyway, and a hold whose words
	// are gone then stands until a pull is made.
	Unready DocketUnready
	// WouldStart is the decision on what may start under the named epics, with
	// nothing kept, read for the publications it keeps from being brought up to
	// date (updateRefused). Nil refuses nothing.
	WouldStart StartDecision
	// NotStarted reads the refused starts kept (maystart.ReadRefusals), whose
	// refused update of a run is what shows that update is due (updateRefused).
	// Nil shows none due, so nothing is left off.
	NotStarted func() (maystart.Refusals, error)
	// MergeQueues is the product's merge queues, read for the publications of
	// runs whose change still waits in one (withoutStandingQueueEntries). Nil
	// reads no queue, so nothing is left off.
	MergeQueues DocketMergeQueues
}

// DocketMergeQueues is what the docket reads of the merge queues: a queue's
// entries and an entry's landing record, which together say whether a run's
// change still waits its turn (runstate.MergeQueueStore).
type DocketMergeQueues interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
}

// DocketUnready reads again the items the docket holds as unready. It is given
// the identifiers of the items whose entries stand and returns how each now
// reads, so a tracker behind it is asked once for all of them rather than once
// per entry. An error is a reading that could not be made, which settles
// nothing.
type DocketUnready interface {
	RereadUnready(workItemIDs []string) (func(workItemID string) UnreadyReading, error)
}

// DocketBuild is what one build found: the docket as it now stands, and how
// many entries this build is what created. The count is reported rather than
// the entries themselves because a build is not a notification — an entry
// created by this build and one created by last week's sweep are the same
// standing fact to whoever reads the docket.
type DocketBuild struct {
	// Entries are the stoppages nobody has decided about, which is what a docket
	// is for. An entry a triage decision closed is not among them — unless the
	// harness has since tried to carry that decision out and a gate stopped it,
	// which puts the entry back carrying both the decision and the gate; see
	// openDocket.
	Entries []triage.Entry `json:"entries"`
	// Waiting are the stoppages a decision to wait still holds over, folded one per
	// run as Entries are. They are closed and are not among Entries, which is what
	// every reader that counts open questions reads; they are carried so the
	// development manager's docket can list them after everything else rather
	// than lose sight of them until the wait runs out (triage.Stoppage.Waiting).
	// A run docketed again since the wait is a question again, and is in Entries
	// instead.
	Waiting []triage.Entry `json:"waiting,omitempty"`
	// CarryingOut are the stoppages whose repair or re-run the harness is still
	// carrying out, each marked so (triage.Entry.CarryingOut) and folded one per
	// run as Entries are (beingCarriedOut). Like Waiting they are closed, are not
	// among Entries, and are counted in Closed; they are carried so her docket
	// shows each such decision as being carried out until it is carried out and
	// checked, or refused, which puts it back among Entries.
	CarryingOut []triage.Entry `json:"carrying_out,omitempty"`
	// Added is how many lines this build wrote to the docket's log. A stop of a
	// run that has a run record gets none, so what a sweep put on the list is
	// read from the list instead (NewlyListed).
	Added int `json:"added"`
	// Closed is how many of the docket's entries have been decided and are
	// therefore not among Entries; the waits in Waiting are counted in it. It is reported rather than dropped because a docket
	// that silently shows a subset is one a reader takes for the whole: the number
	// says the rest were settled rather than never noticed. No harness step reads
	// it to find work. It counts the decided entries of the runs the run index
	// still names: a run whose stops are all settled for good has left the index
	// and the list entirely, and is not counted, because counting it would mean
	// reading it, which the narrowing exists to stop
	// (docs/designs/stopped-runs-decisions.md, section 6, point 4).
	Closed int `json:"closed"`
	// Folded is how many open entries are listed beneath a later docketing of the
	// same run rather than beside it, which is what one live entry per stopped run
	// comes to: they are still open, and a decision about the entry above them
	// settles them with it.
	Folded int `json:"folded,omitempty"`
	// NotDocketed is each run whose record could not supply an entry, or whose
	// entry could not be written, with why. It is kept apart from the build's
	// error because it is about one run rather than the docket: the runs beside
	// it were docketed and are listed, so a sweep names it and carries on rather
	// than failing over it. Incomplete is the same problems as one error, for a
	// reader that says the docket is partial.
	NotDocketed []NotDocketed `json:"not_docketed,omitempty"`
}

// NewlyListed is what the development manager's list gained between two
// readings of it: how many of the open entries in built, the ones folded
// beneath another included, the listing read before did not show, and the
// runs among them whose record carries no reason they stopped, each named once
// (triage.Entry.StopUnrecorded). It is how a sweep says what it put in front of
// her, read from the list rather than from the lines it wrote, since a stop of
// a run that has a run record is listed from that record and given no line
// (docs/designs/stopped-runs-list.md, retiring the two logs).
//
// An entry is the same entry in both readings where its key and the moment it
// was recorded are the same: a stop listed from its record is dated by the stop.
func NewlyListed(before []triage.Entry, built DocketBuild) (int, []string) {
	type identity struct {
		key string
		at  time.Time
	}
	listed := make(map[identity]bool, len(before))
	for _, entry := range before {
		listed[identity{entry.Key, entry.RecordedAt.UTC()}] = true
	}
	added := 0
	var unrecorded []string
	count := func(entry triage.Entry) {
		if listed[identity{entry.Key, entry.RecordedAt.UTC()}] {
			return
		}
		added++
		if entry.StopUnrecorded != "" && !slices.Contains(unrecorded, entry.RunID) {
			unrecorded = append(unrecorded, entry.RunID)
		}
	}
	for _, entry := range built.Entries {
		count(entry)
		for _, earlier := range entry.Earlier {
			count(earlier)
		}
	}
	return added, unrecorded
}

// NotDocketed is one run a docket build could not put on the docket, and why.
type NotDocketed struct {
	RunID   string `json:"run_id"`
	Problem string `json:"problem"`
}

// Incomplete is every run this build could not docket, as one error, and nil
// where it docketed every run it found.
func (b DocketBuild) Incomplete() error {
	problems := make([]error, 0, len(b.NotDocketed))
	for _, missed := range b.NotDocketed {
		problems = append(problems, errors.New(missed.Problem))
	}
	return errors.Join(problems...)
}

// Listed is what the development manager's docket is rendered from: the open
// stoppages and, after them, the decisions being carried out and the ones she
// is waiting on. triage.Live tells them apart by the decision each carries, so
// they are handed over as one list.
func (b DocketBuild) Listed() []triage.Entry {
	if len(b.Waiting) == 0 && len(b.CarryingOut) == 0 {
		return b.Entries
	}
	listed := append(slices.Clone(b.Entries), b.CarryingOut...)
	return append(listed, b.Waiting...)
}

// Build scans every recorded run, dockets what has stopped and is not docketed
// yet, and returns the stoppages nobody has decided about. It is safe to repeat
// and safe to run concurrently with anything: every write is keyed to the event
// it describes, so a build that races another build records the same entries and
// the docket collapses them.
//
// A run whose record cannot supply an entry is skipped rather than failing the
// build: a docket that refuses to be read because one run is odd is a docket
// nobody sees, and the runs beside it are exactly the ones somebody needs. It is
// named in NotDocketed rather than returned as the build's error, so the sweep
// that builds the docket names it and finishes; a conversation reading the
// docket says it is partial from Incomplete.
//
// What comes back is joined to the triage record as it stands now, not as it
// stood when each entry was written. An entry is recorded once, as the work
// stops, and every decision about it is made afterwards — so a build that
// returned the entries as recorded would show every decision as absent, which is
// what let one authorized re-run be about to be decided a second time.
func (d Docketer) Build() (DocketBuild, error) {
	if err := d.validate(); err != nil {
		return DocketBuild{}, err
	}
	if d.Reruns == nil {
		return DocketBuild{}, errors.New("reading the docket requires the re-runs already carried out, so an entry never shows a stoppage as re-runnable that the harness would refuse")
	}
	recorded, err := d.Runs.Recorded()
	if err != nil {
		return DocketBuild{}, fmt.Errorf("read the recorded runs to build the triage docket: %w", err)
	}
	// One build looks at every stopped run on the docket, so all its looks are
	// answered from one listing of the branches, made after the records are read.
	d.Remains = readmodel.ListedOnce(d.Remains)
	// What is already docketed is read once rather than once per candidate. The
	// store refuses a repeated key anyway; this is what stops a build over a long
	// history from re-reading the whole docket for every run in it.
	//
	// Whether a stop still needs its line is asked of the lines alone, as the
	// store's own RecordOnce asks it: a later stop the listing works out from a
	// run record is still given its line, so it stays on the docket if that
	// record later cannot be read or is removed.
	docketed, err := docketLinesOf(d.Docket)
	if err != nil {
		return DocketBuild{}, fmt.Errorf("read the triage docket: %w", err)
	}
	already := docketStanding(docketed)
	// An entry the listing works out from its run's record before any line is
	// written for it can be decided from the listing alone: a publication, a
	// stop she decided herself, whose closure is written with no line, and any
	// other stop listed from its record. Its decision is what stands under its
	// key, so the line this build would write, dated now, is not then read as a
	// stoppage newer than that decision. A listing that cannot be read here is
	// reported where the build reads it below.
	if listed, err := d.Docket.List(); err == nil {
		alreadyDecidedFromRecords(already, listed)
	}
	now := d.now()
	copies := documentCopiesOf(recorded)
	added := 0
	var problems []error
	var missed []NotDocketed
	// A stop of a run that has a run record is listed from that record and given
	// no line (docs/designs/stopped-runs-list.md, retiring the two logs): a
	// stopped run, a cancelled one and a re-run that ended with no blocker among
	// them, and a document run handed over or whose publication is still open.
	// What this scan still writes lines for is entriesFor's.
	for _, state := range recorded {
		// A run whose record supplies some entries and refuses another has the
		// ones it supplied docketed: entriesFor returns both.
		entries, err := d.entriesFor(state, now, already)
		if err != nil {
			missed = append(missed, NotDocketed{RunID: state.RunID, Problem: err.Error()})
		}
		for _, entry := range entries {
			created, err := d.Docket.RecordOnce(entry)
			if err != nil {
				missed = append(missed, NotDocketed{RunID: state.RunID, Problem: fmt.Errorf("docket %s of run %s: %w", entry.Class, state.RunID, err).Error()})
				continue
			}
			if created {
				added++
			}
		}
	}
	byID := make(map[string]runstate.State, len(recorded))
	for _, state := range recorded {
		byID[state.RunID] = state
	}
	// A product decision whose run has ended with nothing else docketed about it
	// has no run left to stop, so it is settled before the docket is read for
	// somebody to decide from. See productdecision.go.
	if _, err := d.settleEndedProductDecisions(byID, now); err != nil {
		problems = append(problems, err)
	}
	// So is an attempt that never became a run whose item has since become one: see
	// docketredispatch.go.
	if _, err := d.settleRedispatchedAttempts(recorded, now); err != nil {
		problems = append(problems, err)
	}
	// And so is an earlier run whose item a later run holds or has landed the
	// approved change for: see docketsupersededruns.go.
	if _, err := d.settleSupersededRuns(recorded, now); err != nil {
		problems = append(problems, err)
	}
	// And so is the publication of a run whose change the merge queue landed: see
	// docketqueuelanded.go.
	if _, err := d.settleQueueLandedPublications(recorded, now); err != nil {
		problems = append(problems, err)
	}
	// And so is a cancelled run whose branch and checkout are both gone: see
	// docketnothingkept.go.
	if _, err := d.settleCancelledLeavingNothing(recorded, now); err != nil {
		problems = append(problems, err)
	}
	// And so is the stop a run's record kept only because an older build left
	// the stall's reason on a run the harness continued: see
	// docketcontinuedstall.go.
	if _, err := d.settleStopsLeftByStallContinuation(recorded, now); err != nil {
		problems = append(problems, err)
	}
	// And an item held for what its text said is read again as it now reads, so
	// the development manager is never listed a hold whose words the item no
	// longer carries.
	if err := d.settleListedUnready(docketed, now); err != nil {
		problems = append(problems, err)
	}
	entries, err := d.Docket.List()
	if err != nil {
		problems = append(problems, fmt.Errorf("read the triage docket: %w", err))
		return DocketBuild{Added: added, NotDocketed: missed}, errors.Join(problems...)
	}
	// A decided entry leaves the docket here rather than in each reader of it. The
	// entry stays on the log, which is what stops the same stoppage being docketed
	// again from the same durable records the next time anything scans; what a
	// decision ends is its being a question, and this is where the questions are
	// handed over.
	//
	// The record is joined before the questions are separated, because one kind
	// of settled entry is a question again: a decision the harness carries out
	// itself, tried, and stopped by a gate. Which entries those are is on the
	// item's record rather than on the entry, so the join has to be read to find
	// them. It is read for the settled entries whose decision the harness carries
	// out and for no other settled entry, since a re-scope, a wait, and an
	// escalation are never attempted and have nothing to be stopped by.
	listable, waiting, unlisted := listableDocket(entries, now)
	problems = append(problems, d.joinDecisions(listable, docketedRunsOf(entries), publicationsOf(recorded), byID)...)
	listable, awaited := withoutAwaitedPublications(listable, now)
	unlisted += awaited
	listable = d.withoutRefusedUpdates(listable, byID, now)
	listable = d.withoutStandingQueueEntries(listable, byID, now)
	// A repair or re-run decided and not yet carried out and checked, or
	// refused, is being carried out, and stays on her list as that until it
	// ends (beingCarriedOut).
	carrying := beingCarriedOut(listable, byID, now)
	open, closed := openDocket(listable, now)
	// One live entry per stopped run. The repeats are folded here, where every
	// docket anybody reads is built, rather than rewritten on the log — so the
	// sweep folds the ones already standing the first time it builds, and a run
	// docketed again tomorrow folds the same way.
	live := triage.Fold(open)
	d.lookAgain(live, recorded)
	joinDocuments(live, byID, copies)
	// Where a run a product decision is about stands now, which is what she
	// decides between stopping it and letting it finish from.
	joinProductDecisions(live, byID, now)
	return DocketBuild{Entries: live, Waiting: waitingDocket(waiting, live), CarryingOut: waitingDocket(carrying, live), Added: added, Closed: closed + unlisted, Folded: len(open) - len(live),
		NotDocketed: missed}, errors.Join(problems...)
}

// lookAgain puts what the repository holds now onto every open entry whose run
// left a branch or a worktree. An entry is written once, as the work stops, and
// read by the development manager hours or days later; what it said about the
// branch then is not what she decides on, so the build she reads is the moment
// it is looked for again. Nothing is written back: the entry on the log keeps
// what was found when it was recorded, and the reading carries what is there.
func (d Docketer) lookAgain(entries []triage.Entry, recorded []runstate.State) {
	byID := make(map[string]runstate.State, len(recorded))
	for _, state := range recorded {
		byID[state.RunID] = state
	}
	for index := range entries {
		d.lookAt(&entries[index], byID)
		d.joinRequestedStop(&entries[index], byID)
		// What was folded beneath the entry is decided from too, so it is looked at
		// again as well.
		for earlier := range entries[index].Earlier {
			d.lookAt(&entries[index].Earlier[earlier], byID)
			d.joinRequestedStop(&entries[index].Earlier[earlier], byID)
		}
	}
}

// joinRequestedStop puts the stop asked of a run onto the stopped-run entry
// of the stop it ended on, where the entry carries none: an entry the listing
// worked out from the run's record, whose stop was written before stops carried
// the request, or for a stop nobody decided (runstate's requestedStopOf). It is
// read from the store of stop requests, as a line's entry was written with it:
// a stop that landed for a cancelled run, and one the run never reached for a
// run that ended some other way (requestedStop).
func (d Docketer) joinRequestedStop(entry *triage.Entry, byID map[string]runstate.State) {
	if entry.Class != triage.ClassStoppedRun || entry.StopRequested != nil || entry.SetAside != nil {
		return
	}
	state, known := byID[entry.RunID]
	if !known || !aboutCurrentStop(*entry, state) {
		return
	}
	entry.StopRequested = d.requestedStop(state)
}

// aboutCurrentStop reports an entry about the stop the run is stopped on now.
// An entry that carries no stop, or a run whose record keeps none, as one
// written before stops were kept, is read as about the run's ending where the
// run has ended.
func aboutCurrentStop(entry triage.Entry, state runstate.State) bool {
	if entry.Stop == nil || len(state.Stops) == 0 {
		return state.Status.Terminal()
	}
	stop, stopped := state.CurrentStop()
	return stopped && stop.StoppedAt.Equal(entry.Stop.StoppedAt)
}

func (d Docketer) lookAt(entry *triage.Entry, byID map[string]runstate.State) {
	if entry.Artifacts.Branch == "" && entry.Artifacts.WorktreePath == "" {
		return
	}
	state, known := byID[entry.RunID]
	if !known {
		return
	}
	found := d.look(state)
	entry.Artifacts.Found = &found
	if entry.Class == triage.ClassStoppedRun {
		entry.HarnessContinuesChecks = state.HarnessContinuesCheckStage()
		entry.CheckStageStop = singleLine(state.CheckStageStopSays(), triage.MaxMessageBytes)
		d.joinWhatTheRecordCannotSay(entry, state, found)
	}
}

// joinWhatTheRecordCannotSay puts on a stopped-run entry of the stop the run is
// stopped on now what a line written as the run stopped carried and the run's
// record alone cannot say, because it rests on what the repository holds of
// the change or on the store of stop requests (joinedStoppedRunEntry): whether
// the session it stopped in can be carried on and at which step, and, for a run
// cancelled holding its item, the account of that cancellation. A field the
// entry already carries is left as it is, so an entry from a line keeps what
// its line said (docs/designs/stopped-runs-list.md, three more kinds the docket
// build still writes lines for, point 4).
func (d Docketer) joinWhatTheRecordCannotSay(entry *triage.Entry, state runstate.State, found triage.Found) {
	if entry.SetAside != nil || entry.Document != nil || !aboutCurrentStop(*entry, state) {
		return
	}
	if !entry.SessionResumable {
		entry.SessionResumable = continuableStall(state) && !found.Unknown && found.BranchThere && found.WorktreeThere
	}
	if entry.ResumesAt == "" {
		entry.ResumesAt = resumesAtOf(state)
	}
	if strings.TrimSpace(entry.Cancelled) == "" && state.CancelledHoldingItem(found.Holds()) {
		requestedBy := ""
		if requested := d.requestedStop(state); requested != nil {
			requestedBy = requested.By
		}
		entry.Cancelled = oneline.Fold(state.CancelledSays(requestedBy), triage.MaxMessageBytes)
	}
}

// look is what the repository holds of one run's change, asked now, or as one
// build of the docket listed the branches (Build).
func (d Docketer) look(state runstate.State) triage.Found {
	return readmodel.LookAt(context.Background(), d.Remains, d.now, state)
}

// listableDocket is every entry the docket might list, and how many it will
// not whatever the record says: the entries nobody has decided about, and the
// settled ones whose decision is one the harness carries out — which are listed
// again only where the harness has tried and a gate stopped it, and that is
// read off the item's record by the join. The rest were settled by a decision
// nothing attempts, so nothing about them changes after the closure. Of those,
// the ones a wait holds over are handed back apart, still counted as unlisted.
func listableDocket(entries []triage.Entry, now time.Time) (listable, waiting []triage.Entry, unlisted int) {
	listable = make([]triage.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Closed != nil && entry.Closed.Holds(now) && !harnessCarriesOut(entry.Closed.Decision) {
			unlisted++
			if entry.WaitStands(now) {
				waiting = append(waiting, entry)
			}
			continue
		}
		listable = append(listable, entry)
	}
	return listable, waiting, unlisted
}

// waitingDocket is the waited stoppages folded one per run, less any run that
// has an open entry: a run docketed again since somebody decided to wait on it
// is a question again, and the open entry speaks for it. The decisions being
// carried out are folded beside the open entries the same way.
func waitingDocket(waiting, open []triage.Entry) []triage.Entry {
	if len(waiting) == 0 {
		return nil
	}
	asked := make(map[string]bool, len(open))
	for _, entry := range open {
		asked[strings.TrimSpace(entry.RunID)] = true
	}
	kept := make([]triage.Entry, 0, len(waiting))
	for _, entry := range waiting {
		if run := strings.TrimSpace(entry.RunID); run == "" || !asked[run] {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return triage.Fold(kept)
}

// harnessCarriesOut reports a decision the scheduling pass fires itself: the two
// that ask for a run, and a re-arm, which the watch has made as a merge request
// since yoyodyne-ifd.429.31 and yoyodyne-ifd.428.46. The other three ask for
// nothing.
//
// A re-arm was left out after the watch began carrying it out, so every refusal
// of one was written onto the item's triage record and then dropped here with
// its settled entry: the re-arm of the maintenance-duties item's merge
// (yoyodyne-ifd.434.10) was refused fifty-five times on 2026-09-28 and 29 and the
// development manager was shown none of them (yoyodyne-edi).
func harnessCarriesOut(decision string) bool {
	switch strings.TrimSpace(decision) {
	case runstate.TriageDecisionRepair, runstate.TriageDecisionRerun, runstate.TriageDecisionRearm:
		return true
	default:
		return false
	}
}

// beingCarriedOut marks, and returns, each settled entry whose decision is a
// repair or re-run the harness has neither carried out and checked nor refused:
// the decision still stands by the shared rule (triage.DecisionStands, joined
// onto the entry's counters), no re-run has been claimed against the entry, and
// the run's record keeps no carry-out applied since the decision
// (runstate.State.CarriedSince). A carry-out refused since the decision leaves
// the entry undecided, carrying the refusal, so it is not among these; a
// carry-out still recorded as carrying is, until its result is written.
//
// Until one of those ends it, the entry stays on the development manager's
// list showing the decision as being carried out (stopped-runs-list design: an
// entry leaves the list only once its decision is carried out and checked). An
// entry whose item's record could not be read is left out of them, because
// what its decision came to is not known.
func beingCarriedOut(entries []triage.Entry, runs map[string]runstate.State, now time.Time) []triage.Entry {
	var carrying []triage.Entry
	for index := range entries {
		entry := &entries[index]
		if entry.Undecided(now) || entry.CountersProblem != "" {
			continue
		}
		action, carried := runstate.CarriedAction(entry.Closed.Decision)
		if !carried || !entry.Counters.DecisionStands() {
			continue
		}
		if action == runstate.RecoverRerun && entry.Rerun != nil {
			continue
		}
		if state, recorded := runs[entry.RunID]; recorded {
			if request, found := state.CarriedSince(action, entry.Closed.ClosedAt); found && request.Outcome == runstate.RecoveryApplied {
				continue
			}
		}
		entry.CarryingOut = true
		carrying = append(carrying, *entry)
	}
	return carrying
}

// openDocket separates the stoppages nobody has decided about from the ones a
// standing decision settled, and reports how many were settled.
//
// A decision that has lapsed leaves its entry open, which is what waiting means:
// the forge still had the merge when somebody looked, and the entry is a
// question again once it has been sitting there as long as it took to become one
// in the first place. The entry still carries what was decided, so the reader
// who gets it back is told they have seen it before.
//
// So does a decision the harness tried to carry out and a gate stopped, for the
// reason the whole carry-out exists: a decision recorded and never fired, with
// nothing anywhere saying why, is the thirty-three-item silence of 2026-09-07.
// The entry comes back carrying the decision and the gate, so the development
// manager reads it as a decision she made that is not happening — and what it
// asks of her is the gate, since deciding the same stoppage again is what the
// budgets refuse. A gate that clears on its own is listed too, worded as
// waiting: a decision waiting on the operator's hold is still a decision that is
// not happening, and the docket saying so is what the operator's own reading of
// it is built on.
func openDocket(entries []triage.Entry, now time.Time) ([]triage.Entry, int) {
	open := make([]triage.Entry, 0, len(entries))
	closed := 0
	for _, entry := range entries {
		if !entry.Undecided(now) {
			closed++
			continue
		}
		open = append(open, entry)
	}
	if len(open) == 0 {
		// Nothing open reads as nothing to decide wherever a docket is rendered, and
		// an empty slice and no slice at all must not be two different answers to it.
		return nil, closed
	}
	return open, closed
}

// standingDocket is what the docket already holds for each key: an entry nobody
// has decided about, or the decision that settled the one it holds.
//
// The two are kept apart because they answer differently. A key with an entry
// standing is one this build leaves alone. A key whose entry was settled is one
// this build dockets again only if the work stopped again since the decision —
// re-deriving the same settled stoppage is exactly the phantom that closing the
// entry was for, and refusing every later stoppage under that key is how a fresh
// death on a repaired run reaches nobody.
// A key with no entry is absent from it; a key with one maps to the decision
// that settled that entry, or to nothing where nobody has decided about it.
type standingDocket map[string]*triage.Closure

// docketLinesOf is the docket as its lines alone stand, one entry per key, where
// the docket can say so (runstate.DocketStore.Lines), and its listing otherwise:
// a docket that keeps nothing but lines lists exactly that.
func docketLinesOf(docket Docket) ([]triage.Entry, error) {
	if lined, ok := docket.(interface {
		Lines() ([]triage.Entry, error)
	}); ok {
		return lined.Lines()
	}
	return docket.List()
}

func docketStanding(entries []triage.Entry) standingDocket {
	standing := make(standingDocket, len(entries))
	latest := make(map[string]time.Time, len(entries))
	for _, entry := range entries {
		// A key can carry several entries: several stops of one run, or a stop
		// and a merge queue set-aside of it, which stand apart. The latest is
		// what the key stands at.
		if at, seen := latest[entry.Key]; !seen || entry.RecordedAt.After(at) {
			latest[entry.Key] = entry.RecordedAt
			standing[entry.Key] = entry.Closed
		}
	}
	return standing
}

// alreadyDecidedFromRecords adds to what is already docketed each key no line
// stands for whose latest entry the listing shows decided: an entry worked out
// from its run's record alone and decided before its line was written
// (runstate's DocketStore.List). The listing puts each key's entries newest
// first, so the first one met is the one the key stands at.
func alreadyDecidedFromRecords(already standingDocket, listed []triage.Entry) {
	seen := make(map[string]bool, len(listed))
	for _, entry := range listed {
		if seen[entry.Key] {
			continue
		}
		seen[entry.Key] = true
		if entry.Closed == nil {
			continue
		}
		if _, lined := already[entry.Key]; !lined {
			already[entry.Key] = entry.Closed
		}
	}
}

// dockets reports a stoppage this build records under one key: one the docket
// holds no entry for, or one whose entry was decided before the work stopped
// again. The stoppage's own moment is what decides it rather than this build's,
// because every scan re-derives the same stoppages from the same records and it
// is the run that says whether anything has happened since.
func (s standingDocket) dockets(key string, stoppedAt time.Time) bool {
	decided, docketed := s[key]
	if !docketed {
		return true
	}
	if decided == nil {
		return false
	}
	return stoppedAt.After(decided.ClosedAt)
}

// joinDecisions puts the triage record as it now stands onto every entry: what
// has been decided about the item, what the caps will refuse the next one
// against, and what has already been claimed against this entry's own stoppage.
//
// The record is read once per work item rather than once per entry, because one
// item's stoppages share one record and a docket over a long history would
// otherwise read the same file repeatedly.
//
// An item whose record cannot be read says so on its entries and is reported as
// a problem, and its counters are left as the entry recorded them rather than
// blanked: a zero nobody could distinguish from a fresh item is the reading that
// spends a decision twice.
//
// published is what each run's record says about the publication it made, which
// is where the re-arms the harness has actually repeated are written. It is
// indexed once for the same reason the item records are read once: a docket over
// a long history would otherwise walk the runs per entry.
//
// docketedRuns is every run the whole docket holds an entry for, which is not
// the same as the runs of the entries handed here: those are the listable ones,
// and a run whose only entry was left out of them is still a run the docket
// holds, so a finding about it must not be shown as though it held none.
func (d Docketer) joinDecisions(entries []triage.Entry, docketedRuns map[string]bool, published map[string]publicationRearms, runs map[string]runstate.State) []error {
	var problems []error
	read := make(map[string]itemDecisions, len(entries))
	// A refusal that will not clear is one question to her, so where it is about
	// a run the docket does not hold it is shown on one entry of the item.
	attached := make(map[string]bool)
	for index := range entries {
		entry := &entries[index]
		decisions, seen := read[entry.WorkItemID]
		if !seen {
			decisions = d.decisionsFor(entry.WorkItemID)
			read[entry.WorkItemID] = decisions
			if decisions.problem != nil {
				problems = append(problems, decisions.problem)
			}
		}
		if decisions.problem != nil {
			entry.CountersProblem = decisions.problem.Error()
			continue
		}
		// Whatever a previous reader could not do is not this reader's answer: the
		// record was read, so the entry carries what it says and nothing about the
		// reading of it.
		entry.CountersProblem = ""
		// The repair attempts stay as the entry recorded them: they are what the
		// stopped run spent of its own budget, which is evidence about that run
		// rather than a figure any guard reads.
		// A publication entry's re-arm figures are its own publication's; a stopped
		// run is about none, and the zero value says exactly that.
		publication := publicationRearms{}
		if entry.Class == triage.ClassPublication {
			publication = published[entry.RunID]
		}
		// The run's own record is read beside the ledger, because it is what says a
		// granted repair was handed back (TriageCounters.StandingOf); a run the
		// listing does not hold is asked of the ledger alone.
		run, recorded := runs[entry.RunID]
		if !recorded {
			run = runstate.State{RunID: entry.RunID}
		}
		entry.Counters = d.counters(decisions.counters, run, entry.Counters.RepairAttempts, len(decisions.claimed), publication)
		entry.Rerun = rerunOf(*entry, decisions.claimed)
		entry.SpentClaim = spentClaimOf(*entry, decisions.claimed, runs)
		entry.LiftSkipped = liftSkippedOf(run)
		// Joined here and never written, exactly as the re-run above is: an override
		// answers the escalation this entry produced, so it is always made after the
		// entry exists.
		entry.Overrides = docketedOverrides(decisions.counters.Overrides)
		// And what became of the harness's own attempt to carry this entry's
		// decision out, where a gate stopped it. Joined here for the sharpest
		// version of the reason the two above are: the attempt is made after the
		// decision, which is made after the entry, so one frozen into the entry
		// could only ever be absent — and an absent one reads as a decision the
		// harness is about to act on, which is precisely what a refused carry-out
		// is not.
		entry.CarryOut = docketedCarryOut(*entry, decisions.counters, run)
		// A request to finish the run's merge is on the run rather than on the
		// item's record, so one set aside because it no longer applies is read from
		// the run (recoveryapplicability.go), where nothing later stands about it.
		if entry.CarryOut == nil && recorded {
			entry.CarryOut = setAsideFinishMerge(*entry, run)
		}
		// A finding about the item's latest decision is shown on the item's entries
		// where that decision names a run this docket holds no entry for, because
		// otherwise nothing she reads would carry it: yoyodyne-ifd.187's re-run of
		// an undocketed run was refused thirty-nine times onto the item's record
		// while every entry she was shown said nothing (yoyodyne-ifd.428.52).
		if latest := undocketedCarryOut(*entry, decisions.counters, runsOfItem(runs, entry.WorkItemID), docketedRuns); latest != nil &&
			!attached[entry.WorkItemID] && (entry.CarryOut == nil || entry.CarryOut.RefusedAt.Before(latest.RefusedAt)) {
			entry.CarryOut = latest
			attached[entry.WorkItemID] = latest.Cause != ""
		}
	}
	return problems
}

// docketedRunsOf is every run the docket holds an entry for, of any class.
func docketedRunsOf(entries []triage.Entry) map[string]bool {
	runs := make(map[string]bool, len(entries))
	for _, entry := range entries {
		runs[entry.RunID] = true
	}
	return runs
}

// runsOfItem is the recorded runs of one item, in the order of their
// identifiers, for asking which decision stands about each of them.
func runsOfItem(runs map[string]runstate.State, workItemID string) []runstate.State {
	var item []runstate.State
	for _, run := range runs {
		if run.WorkItemID == workItemID {
			item = append(item, run)
		}
	}
	slices.SortFunc(item, func(a, b runstate.State) int { return strings.Compare(a.RunID, b.RunID) })
	return item
}

// decidedAtOf is when the decision a carry-out finding is about was recorded:
// the decision standing about the run, read through the one reading of
// decisions (runstate.StandingAboutRunIn), where there is one, and otherwise
// the time the finding itself carries.
func decidedAtOf(counters runstate.TriageCounters, run runstate.State, recorded runstate.TriageCarryOut) time.Time {
	if decision, decided := runstate.StandingAboutRunIn(run, counters, time.Now()); decided {
		return decision.Decision.DecidedAt
	}
	return recorded.DecidedAt
}

// undocketedCarryOut is the carry-out finding about the item's latest decision
// where that decision names a run the docket holds no entry for, in the shape an
// entry of the same item carries it. It is taken only while the decision is the
// item's latest and only where the finding was written since the decision, so a
// finding about a decision she has since decided past is never shown as though
// it stood, and it names its run so it is not read as a finding about the
// entry's own.
//
// The latest decision is read through the one reading of decisions over the
// item's runs given and every run its triage record names
// (runstate.StandingAboutItemIn).
func undocketedCarryOut(entry triage.Entry, counters runstate.TriageCounters, runs []runstate.State, docketedRuns map[string]bool) *triage.CarryOut {
	standing, found := runstate.LatestStanding(runstate.StandingAboutItemIn(entry.WorkItemID, runs, counters, time.Now()))
	latest := standing.TriageDecision()
	if !found || docketedRuns[latest.RunID] {
		return nil
	}
	recorded, found := counters.CarryOutOf(latest.RunID)
	if !found || !recorded.AboutDecision(latest.Decision, latest.DecidedAt) || recorded.RefusedAt.Before(entry.RecordedAt) {
		return nil
	}
	return &triage.CarryOut{
		RunID:       latest.RunID,
		Cause:       recorded.Cause,
		Decision:    recorded.Decision,
		Gate:        recorded.Gate,
		Refusal:     recorded.Refusal,
		Clears:      recorded.Clears,
		Waiting:     recorded.Waiting,
		Attempts:    recorded.Attempts,
		RefusedAt:   recorded.RefusedAt,
		Unattempted: recorded.Unattempted,
		DecidedAt:   latest.DecidedAt,
	}
}

// docketedCarryOut is the carry-out finding standing about one entry's own
// stoppage, in the shape the entry carries it. It is matched on the run rather
// than on the item, because an item with several stoppages has a decision and an
// attempt for each of them and a finding shown against the wrong one is a finding
// about a change the reader cannot see.
//
// A finding older than the entry is about a stoppage this one replaced: a
// repaired run that died again is docketed afresh under the same run, and what
// the harness was stopped doing about the last stoppage says nothing about this
// one.
//
// run is the entry's run as recorded, or a run with no record of its own where
// none is; the decision standing about it is read through the one reading of
// decisions (runstate.StandingAboutRunIn).
func docketedCarryOut(entry triage.Entry, counters runstate.TriageCounters, run runstate.State) *triage.CarryOut {
	recorded, found := counters.CarryOutOf(entry.RunID)
	if !found || recorded.RefusedAt.Before(entry.RecordedAt) {
		return nil
	}
	standing, decided := runstate.StandingAboutRunIn(run, counters, time.Now())
	if decision := standing.TriageDecision(); decided && !recorded.AboutDecision(decision.Decision, decision.DecidedAt) {
		return nil
	}
	return &triage.CarryOut{
		Cause:       recorded.Cause,
		Decision:    recorded.Decision,
		Gate:        recorded.Gate,
		Refusal:     recorded.Refusal,
		Clears:      recorded.Clears,
		Waiting:     recorded.Waiting,
		Attempts:    recorded.Attempts,
		RefusedAt:   recorded.RefusedAt,
		Unattempted: recorded.Unattempted,
		DecidedAt:   decidedAtOf(counters, run, recorded),
	}
}

// itemDecisions is one work item's triage record as the guards read it: what has
// been decided, what has been carried out, and what stopped either being read.
type itemDecisions struct {
	counters runstate.TriageCounters
	claimed  []runstate.Rerun
	problem  error
}

func (d Docketer) decisionsFor(workItemID string) itemDecisions {
	counters, err := d.Decisions.Counters(workItemID)
	if err != nil {
		return itemDecisions{problem: fmt.Errorf("read what triage has recorded about %s: %w", workItemID, err)}
	}
	claimed, err := d.Reruns.Claimed(workItemID)
	if err != nil {
		return itemDecisions{problem: fmt.Errorf("read the re-runs already carried out for %s: %w", workItemID, err)}
	}
	return itemDecisions{counters: counters, claimed: claimed}
}

// rerunOf is the re-run claimed against one entry's own stoppage, which is what
// the once-per-stoppage guard refuses a second of. It is matched on the docket
// key rather than on the run or the item, because the key is what the claim was
// taken under.
func rerunOf(entry triage.Entry, claimed []runstate.Rerun) *triage.Rerun {
	for _, existing := range claimed {
		if existing.DocketKey == entry.Key {
			return &triage.Rerun{ClaimedAt: existing.ClaimedAt, RunID: existing.RunID}
		}
	}
	return nil
}

// spentClaimOf is the re-run claim the entry's run was started by, where it was
// one: matched on the fresh run the claim records, so an entry about the
// stopped run the claim was taken against is not mistaken for one about the
// run it started.
//
// A claim that names no fresh run is matched on the stopped run's own entry
// instead, where no run of the item has started since the claim was taken:
// the run it was for never started and the harness could not save giving the
// claim back, so this entry is the only place it can be put in front of her. A
// claim with a run of the item started since is one whose run is still being
// settled, or was refused after the claim was saved, and is left alone.
func spentClaimOf(entry triage.Entry, claimed []runstate.Rerun, runs map[string]runstate.State) *triage.SpentClaim {
	if strings.TrimSpace(entry.RunID) == "" {
		return nil
	}
	for _, claim := range claimed {
		noFreshRun := false
		switch {
		case claim.RunID == entry.RunID:
		case claim.RunID == "" && claim.DocketKey == entry.Key && claim.PriorRunID == entry.RunID && !runStartedSince(runs, claim.WorkItemID, claim.ClaimedAt):
			noFreshRun = true
		default:
			continue
		}
		spent := &triage.SpentClaim{
			NoFreshRun: noFreshRun,
			PriorRunID: claim.PriorRunID,
			DocketKey:  claim.DocketKey,
			ClaimedAt:  claim.ClaimedAt,
			Reason:     claim.Reason,
		}
		if decided := claim.ClaimDecision; decided != nil {
			spent.Decision = fmt.Sprintf("%q, %s: %s", decided.Decision, decided.Cite(), strings.TrimSpace(decided.Reason))
			if claim.GiveBackOutstanding() {
				spent.Decision += "; the harness gives it back at its next pull"
			}
		}
		return spent
	}
	return nil
}

// liftSkippedOf is what a docket entry says of a run that was selected to start
// from a kept change and started from the target branch without it, in the
// words the run's item was told (runstate.LiftSkip.Describe), and nothing for
// every other run.
func liftSkippedOf(run runstate.State) string {
	if run.LiftSkipped == "" || run.Selection == nil || run.Selection.Lift == nil {
		return ""
	}
	return run.LiftSkipped.Describe(*run.Selection.Lift, run.TargetBranch)
}

// runStartedSince reports a recorded run of the item started at or after a
// moment.
func runStartedSince(runs map[string]runstate.State, workItemID string, at time.Time) bool {
	for _, state := range runs {
		if state.WorkItemID == workItemID && !state.StartedAt.Before(at) {
			return true
		}
	}
	return false
}

// RecordStoppedRun writes the docket's line for a run that ended with its
// change landed and environments its item names still to be checked, at the
// moment it ended, and reports whether this call is what wrote it. It is called
// wherever a run becomes terminal: by the pipeline as it ends one, and by the
// sweep as it settles one.
//
// Every other run it is called for gets no line. A stop of a run that has a run
// record is listed from that record (runstate's DocketStore.List, through the
// mark the store sets on the stop as it records it,
// runstate.State.StopGoesOnTheList), so nothing here writes a line for a stopped
// run, a cancelled one, or a re-run that ended with no blocker
// (docs/designs/stopped-runs-list.md, retiring the two logs). A landed run is
// not a stop: its record carries none, so its line is what lists it.
func (d Docketer) RecordStoppedRun(state runstate.State) (bool, error) {
	if err := d.validate(); err != nil {
		return false, err
	}
	if state.StopsDecidedElsewhere() || !landedLeavingEnvironments(state) {
		return false, nil
	}
	// A run whose change landed with environments still to be checked is put on
	// the list so the development manager can decide a fresh run of its item
	// (environmentsleft.go).
	entry, err := d.environmentsLeftEntry(state, d.now())
	if err != nil {
		return false, err
	}
	return d.Docket.RecordOnce(entry)
}

// RecordDecidedStop closes the entry of a run the development manager decided
// to stop in flight with her decision, once the run has stopped.
//
// Any other run that ends cancelled holding its item is listed as a question
// for her (runstate's CancelledHoldingItem). This one is a stoppage she has
// already decided, and the change it leaves on its branch is still hers to
// account for, so it stays on the list where she and anybody reading after her
// find it, as a settled entry carrying who stopped it and why, rather than as a
// question put back to the person who already answered it.
//
// The run's worker writes her request on the stop it records
// (runstate.State.StopCarriesItsRequest), and the listing works the entry out
// from that record; only the closure is written here, never a line
// (docs/designs/stopped-runs-list.md, three more kinds the docket build still
// writes lines for, point 3). The closure goes through the docket's Close, which
// writes it onto the stopped run's own record, carrying the item her request
// named as doing the work instead, and not to the decision log
// (runstate's DocketStore.Close). Where the listing does not show the stop the
// run ended on, such as a record whose final save did not land, there is no
// entry to settle and nothing is written.
func (d Docketer) RecordDecidedStop(state runstate.State, request runstate.StopRequest) error {
	if err := d.validate(); err != nil {
		return err
	}
	key := triage.Key(triage.ClassStoppedRun, state.RunID)
	listed, err := d.listsItsStop(state, key)
	if err != nil || !listed {
		return err
	}
	// The closure is dated now rather than by her decision: a closure dated
	// before the entry it settles reads as a decision about some earlier
	// stoppage, and the decision itself was made before the run stopped. When
	// she decided is on the item's triage record and in the stop request.
	at := d.now()
	_, err = d.Docket.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           key,
		ProductID:     state.ProductID,
		RunID:         state.RunID,
		WorkItemID:    state.WorkItemID,
		Decision:      strings.TrimSpace(request.Decision),
		Reason:        singleLine(strings.TrimSpace(request.Reason), triage.MaxMessageBytes),
		DecidedBy:     request.StoppedBy(),
		ClosedAt:      at.UTC(),
	})
	return err
}

// listsItsStop reports the docket's listing showing the stop state ended on. A
// listing that cannot be read is an error, so the caller says the closure was
// not written rather than reporting nothing to settle.
func (d Docketer) listsItsStop(state runstate.State, key string) (bool, error) {
	if state.CompletedAt == nil {
		return false, nil
	}
	listed, err := d.Docket.List()
	if err != nil {
		return false, fmt.Errorf("read the triage docket to settle the stop of run %s: %w", state.RunID, err)
	}
	return slices.ContainsFunc(listed, func(entry triage.Entry) bool {
		return entry.Key == key && entry.Stop != nil && entry.Stop.StoppedAt.Equal(*state.CompletedAt)
	}), nil
}

// askedStop is the development manager's request that state stop, as the run
// carrying it out writes it on the record that ends it, with the item her
// decision named as doing its work instead; nil for a stop she did not decide.
// A docketer that is absent, or cannot read the item's triage record, names no
// such item, and the request is still written.
func (d *Docketer) askedStop(state runstate.State, request runstate.StopRequest) *runstate.AskedStop {
	if strings.TrimSpace(request.Decision) == "" {
		return nil
	}
	supersededBy := ""
	if d != nil && d.Decisions != nil {
		supersededBy = d.supersededBy(state)
	}
	asked := runstate.AskedStopOf(request, supersededBy)
	return &asked
}

// RecordSetAsideRun dockets the run of a merge queue entry the development
// manager set aside (orchestrator's setAsideStopped). Its record is read as it
// stands and never written, so it still says the run succeeded with its change
// approved, which is not a shape RecordStoppedRun dockets. The entry is built
// beside the docket's listing (runstate.SetAsideRunEntry), marked as a
// set-aside so it is listed as an entry of its own and never as one of the
// run's stops; what is added here is what the repository holds of the change
// and what the item's triage record has spent.
func (d Docketer) RecordSetAsideRun(state runstate.State, queued runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) (bool, error) {
	if err := d.validate(); err != nil {
		return false, err
	}
	entry, err := d.joinedStoppedRunEntry(state, runstate.SetAsideRunEntry(state, d.now(), queued, handback), d.look(state))
	if err != nil {
		return false, err
	}
	return d.Docket.RecordOnce(entry)
}

// supersededBy is the item a stop decision about this run named as doing its
// work instead, read off the item's triage record, and empty where there is no
// such decision or the record cannot be read: the stop is docketed either way,
// and the reason it carries still names the superseding item where she gave one.
func (d Docketer) supersededBy(state runstate.State) string {
	counters, err := d.Decisions.Counters(state.WorkItemID)
	if err != nil {
		return ""
	}
	standing, decided := runstate.StandingAboutRunIn(state, counters, d.now())
	decision := standing.TriageDecision()
	if !decided || decision.Decision != runstate.TriageDecisionStop {
		return ""
	}
	return strings.TrimSpace(decision.SupersededBy)
}

// settledPublicationDecision is the word a closure the harness makes carries, so
// a reader of a closed publication entry can tell a stoppage that stopped being
// one from a stoppage somebody decided about.
const settledPublicationDecision = triage.SettledDecision

// SettlePublication closes the docket entries a run's publication had open, once
// a sweep has finished that publication. It reports how many it closed.
//
// This is the one closure the harness makes rather than a role, and it is not a
// decision: a publication entry is the absence of an event, and the merge being
// confirmed on the remote is the event. Left open, the entry would say a
// publication needs a person while the record beside it says nothing about it
// is outstanding — and a docket rebuilt from the records would never re-derive
// it, so it would stand there until somebody decided a question that had already
// been answered. Eight did, after PR 497 merged ten held requests on
// 2026-09-13.
//
// The stopped-run entry is closed with it only where the settlement cleared the
// run's blocker, which it does for a blocker about this publication and for
// nothing else: a run that stopped on something other than its publication is
// still stopped.
func (d Docketer) SettlePublication(state runstate.State, reason string) (int, error) {
	if err := d.validate(); err != nil {
		return 0, err
	}
	if state.PullRequest == nil {
		return 0, nil
	}
	entries, err := d.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to settle the publication of run %s: %w", state.RunID, err)
	}
	classes := []triage.Class{triage.ClassPublication}
	if strings.TrimSpace(state.Blocker) == "" {
		classes = append(classes, triage.ClassStoppedRun)
	}
	now := d.now().UTC()
	closed := 0
	var problems []error
	for _, entry := range entries {
		if entry.RunID != state.RunID || !slices.Contains(classes, entry.Class) {
			continue
		}
		if entry.Closed != nil && entry.Closed.Holds(now) {
			continue
		}
		took, err := d.Docket.Close(triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           entry.Key,
			ProductID:     entry.ProductID,
			RunID:         entry.RunID,
			WorkItemID:    entry.WorkItemID,
			Decision:      settledPublicationDecision,
			Reason:        reason,
			DecidedBy:     "the harness, settling the publication in a reconcile sweep",
			ClosedAt:      now,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("close the %s entry of run %s: %w", entry.Class, entry.RunID, err))
			continue
		}
		if took {
			closed++
		}
	}
	return closed, errors.Join(problems...)
}

// RecordUnreadyItem dockets one item dispatch declined to start because the tree
// does not meet a prerequisite it states. It reports whether this call is what
// created the entry, so a caller can tell docketing a finding from finding it
// already docketed — which for a watching session is nearly every pull, since
// the queue is re-read every interval and the item is still unready.
//
// It is the one entry here made about work that never ran, and it takes the item
// and the reading rather than a run record because there is no run: the whole
// value of catching this is that it cost a read. What that means for the entry's
// other halves is stated in the entry rather than left to be noticed — nothing
// was preserved, nothing failed, and the counters are the item's own history
// rather than anything this finding spent.
//
// An item that meets everything it states dockets nothing and is not an error,
// which is nearly every item.
func (d Docketer) RecordUnreadyItem(item beads.WorkItem, unmet []readiness.Unmet) (bool, error) {
	if d.Docket == nil {
		return false, errors.New("a triage docket is required to route an unready item to it")
	}
	if len(unmet) == 0 {
		return false, nil
	}
	entry, err := d.unreadyEntry(item, unmet, d.now())
	if err != nil {
		return false, err
	}
	created, err := d.Docket.RecordOnce(entry)
	if err != nil || !created {
		return created, err
	}
	// Said to the product manager once per entry, which is once per refusal: a
	// pull that finds the same entry standing records nothing and reports nothing,
	// and one the pull took off and then found again is a new entry and news.
	if err := d.reportUnready(entry, unmet); err != nil {
		return true, fmt.Errorf("docketed %s as unready and could not report it to the Lead Product Manager: %w", item.ID, err)
	}
	return true, nil
}

// reportUnready files the refusal as a report, which is how it reaches the
// product manager's conversation: the report pile is delivered to the role that
// decides what becomes of a report, and she is that role.
//
// It exists because the docket alone put the refusal in front of the wrong
// person. yoyodyne-ifd.298 sat passed over at priority 1 for a sentence in its
// own description that only the product manager could remove, and the only
// surface that said so was the development manager's docket; it reached the
// product manager when the operator's assistant relayed it. The docket entry
// stays, because recording the dependency the sentence names is the development
// manager's; this is the other half of who can release it.
func (d Docketer) reportUnready(entry triage.Entry, unmet []readiness.Unmet) error {
	if d.Reports == nil {
		return nil
	}
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning,
		Message:  unreadyReportMessage(entry.WorkItemID, unmet),
	}}, report.Attribution{
		Role: report.HarnessReporter,
		// The docket entry is the record this leads back to, as an exchange is for
		// the report an unresolved one files: there is no run, because being
		// refused before one was reserved is what the finding is.
		RunID:        entry.Key,
		WorkItemID:   entry.WorkItemID,
		Build:        d.Harness,
		ProductID:    d.ProductID,
		RepositoryID: d.RepositoryID,
	}, entry.RecordedAt)
	if err != nil {
		return err
	}
	for _, reported := range collected {
		if err := d.Reports.Append(reported); err != nil {
			return err
		}
	}
	return nil
}

// unreadyReportMessage is the two sentences the product manager is told: which
// item is passed over and for which words, and what releases it. The words are
// the readiness package's own description, so the report, the docket entry, and
// the pass's refusal quote one sentence one way.
func unreadyReportMessage(workItemID string, unmet []readiness.Unmet) string {
	return fmt.Sprintf("%s is passed over at every pull, and dispatched to nobody, because of what it states: %s. "+
		"Amend the item where that no longer holds, or have the development manager record the dependency it names; every pull reads the item again as the tracker holds it, so it is taken at the first pull after the words are gone.",
		workItemID, singleLine(readiness.Describe(unmet), report.MaxMessageBytes/2))
}

// UnreadyReading is what one pull found of an item the docket holds as unready.
type UnreadyReading struct {
	// Present is the item being in the backlog the pull read. An item that has
	// left it — closed, most often — is asking nothing of anybody.
	Present bool
	// Unmet is what the item states that the tree does not meet, read from the
	// item as the tracker held it at this pull.
	Unmet []readiness.Unmet
	// Unreadable is a reading of the tree that failed. It settles nothing: a tree
	// that could not be read says nothing about the item, in either direction.
	Unreadable bool
}

// SettleUnreadyItems takes off the docket every unready entry a fresh reading of
// its item no longer supports, and reports how many it took off. A pull calls it
// with the items it read, and building the docket calls it with the items as the
// tracker then holds them (settleListedUnready).
//
// Nothing did this before, and the docket entry outlived the sentence it quoted.
// yoyodyne-ifd.298's entry went on quoting "this item does not start before
// 282's design lands" after the product manager had removed the words, after a
// pull had dispatched the item, and after the item had closed: the pull read the
// item afresh every time, and the docket, which is what anybody reading about
// the item was shown, was never told. So each pull asks the question again of
// every entry standing, and an entry is taken off where the item now asks for
// nothing the tree lacks, where it has left the backlog, or where what it asks
// for is no longer what the entry quotes — the last so that an item amended to a
// different sentence is docketed again in the words it now carries, rather than
// standing under the words it used to.
func (d Docketer) SettleUnreadyItems(reread func(workItemID string) UnreadyReading) (int, error) {
	if d.Docket == nil {
		return 0, errors.New("a triage docket is required to settle the unready items on it")
	}
	entries, err := d.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to settle its unready items: %w", err)
	}
	now := d.now().UTC()
	settled := 0
	var problems []error
	for _, entry := range entries {
		if entry.Class != triage.ClassUnreadyItem || entry.Unready == nil {
			continue
		}
		if entry.Closed != nil && entry.Closed.Holds(now) {
			continue
		}
		reading := reread(entry.WorkItemID)
		if reading.Unreadable {
			continue
		}
		reason := ""
		switch {
		case !reading.Present:
			reason = "the item is no longer in the backlog, so it is asking nothing of anybody"
		case len(reading.Unmet) == 0:
			reason = "the item was read again, as the tracker then held it, and asks for nothing the tree does not have"
		case !samePrerequisites(entry.Unready.Prerequisites, reading.Unmet):
			reason = "the item was read again and what it asks for is no longer what this entry quotes: " +
				singleLine(readiness.Describe(reading.Unmet), triage.MaxMessageBytes/2)
		default:
			continue
		}
		// Closed a moment before the pull's own, because the same pull goes on to
		// docket the item again where it is restated, and the docket opens a key
		// again only for an entry recorded after the closure that settled it. It is
		// never before the entry itself, which the docket would refuse as a decision
		// about some earlier entry.
		closedAt := now.Add(-time.Nanosecond)
		if closedAt.Before(entry.RecordedAt) {
			closedAt = entry.RecordedAt
		}
		took, err := d.Docket.Close(triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           entry.Key,
			ProductID:     entry.ProductID,
			WorkItemID:    entry.WorkItemID,
			Decision:      clearedUnreadyDecision,
			Reason:        reason,
			DecidedBy:     "the harness, reading the item again",
			ClosedAt:      closedAt,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("take %s off the docket as no longer unready: %w", entry.WorkItemID, err))
			continue
		}
		if took {
			settled++
		}
	}
	return settled, errors.Join(problems...)
}

// settleListedUnready reads again every item the docket holds as unready, as the
// tracker now holds it, and takes off the entries that reading no longer
// supports, by the same rule a pull settles them by (SettleUnreadyItems).
//
// It is here because a pull is not made while every developer slot is busy, and
// a hold read only at a pull stood for hours on a priority 0 item after the
// development manager had reworded the sentence it quoted. Building the docket
// is what lists it to her, so reading the holds again here means no hold she is
// shown is older than the item's current text. A docket with no unready entry
// standing asks the tracker nothing.
func (d Docketer) settleListedUnready(docketed []triage.Entry, now time.Time) error {
	if d.Unready == nil {
		return nil
	}
	var standing []string
	for _, entry := range docketed {
		if entry.Class != triage.ClassUnreadyItem || entry.Unready == nil {
			continue
		}
		if entry.Closed != nil && entry.Closed.Holds(now) {
			continue
		}
		standing = append(standing, entry.WorkItemID)
	}
	if len(standing) == 0 {
		return nil
	}
	reread, err := d.Unready.RereadUnready(standing)
	if err != nil {
		return fmt.Errorf("read again the items the docket holds as unready, so some may still stand there under words their item no longer carries: %w", err)
	}
	_, err = d.SettleUnreadyItems(reread)
	return err
}

// clearedUnreadyDecision is the word a closure made by SettleUnreadyItems
// carries. It is not one of the development manager's decisions, and is worded
// so nobody reads it as one.
const clearedUnreadyDecision = "no-longer-unready"

// closedItemDecision is the word a closure made by SettleClosedItems carries.
// Like the two beside it it is the harness's and not a triage decision, and it
// says what settled the entry: the item it is about left the backlog.
const closedItemDecision = triage.ItemClosedDecision

// SettleClosedItem closes every entry standing on the docket for one work item,
// because the item has been closed or retired. It reports how many it closed.
// The reason is what the entries are closed with, and says who closed the item
// and how, in the words of whatever closed it.
func (d Docketer) SettleClosedItem(workItemID, reason string) (int, error) {
	return d.SettleClosedItems(map[string]string{workItemID: reason})
}

// SettleClosedItems closes every entry standing on the docket whose work item is
// among those given, and reports how many it closed. The map is the items the
// tracker holds as closed, each with the reason its entries are closed with.
//
// Nothing did this before, and an entry outlived its item for good. A stoppage
// settled by a re-run that landed, by the product manager closing the item, or by
// the item being retired stayed on the docket, because the only things that
// closed an entry were a decision about that entry and the two settlements above.
// On 2026-09-25 125 of the 187 open entries belonged to closed items, and the
// development manager's bounded listing showed her 11 of them: the dead ones
// crowded out the stoppages that were still somebody's to decide.
//
// Every class that asks a question about the item is closed, the unready item
// included, because a closed item asks nothing. An unfinished publication is not
// one of them and is never closed here: it asks about a merge the forge holds,
// and an item is closed as its change is integrated while that merge can still be
// dropped or stuck afterwards — which is what `rearm` is for. Its entry closes
// when the publication settles, or on a decision about it. A decision standing
// over an entry is left as it is, since that entry is already off the docket; one
// that has lapsed is not, and the entry is closed here. A wait on named work is
// not left either way: the entry closes with its own item, and an entry waiting
// on one of the closed items is put back on the docket (endWaitOnClosedWork).
func (d Docketer) SettleClosedItems(closed map[string]string) (int, error) {
	if d.Docket == nil {
		return 0, errors.New("a triage docket is required to close the entries of closed items")
	}
	if len(closed) == 0 {
		return 0, nil
	}
	entries, err := d.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to close the entries of closed items: %w", err)
	}
	now := d.now().UTC()
	settled := 0
	var problems []error
	for _, entry := range entries {
		reason, isClosed := closed[entry.WorkItemID]
		if !isClosed || !closesWithItem(entry.Class) {
			// An entry whose own item is open may still be waiting on one of these.
			// Ending that wait closes nothing, so it is not counted.
			if _, err := d.endWaitOnClosedWork(entry, closed, now); err != nil {
				problems = append(problems, err)
			}
			continue
		}
		// A wait on named work gives way to the item closing: nothing about a closed
		// item is anybody's to decide, whatever it was waiting on.
		if entry.Closed != nil && entry.Closed.Holds(now) && !entry.Closed.WaitsOnWork() {
			continue
		}
		// Never before the entry itself, which the docket would refuse as a decision
		// about some earlier stoppage.
		closedAt := now
		if closedAt.Before(entry.RecordedAt) {
			closedAt = entry.RecordedAt
		}
		took, err := d.Docket.Close(triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           entry.Key,
			ProductID:     entry.ProductID,
			RunID:         entry.RunID,
			WorkItemID:    entry.WorkItemID,
			Decision:      closedItemDecision,
			Reason:        singleLine(reason, triage.MaxMessageBytes),
			DecidedBy:     "the harness, closing the entry with its item",
			ClosedAt:      closedAt,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("close the %s entry of %s with its item: %w", entry.Class, entry.WorkItemID, err))
			continue
		}
		if took {
			settled++
		}
	}
	return settled, errors.Join(problems...)
}

// endWaitOnClosedWork puts an entry back on the docket once the work item a
// decision to wait named is among the closed ones, and reports whether it did.
//
// A wait on named work has no window, so this is the only thing that ends it.
// It records a closure that holds nothing and names the item that landed, so
// the entry is a question again exactly once: the next decision about it is
// recorded over that closure, and a later sweep finds no wait standing to end.
// The development manager's earlier reasoning is carried in it, because what
// she is shown is the closure standing, and a second look that did not say
// what the first one concluded would be read as a first.
func (d Docketer) endWaitOnClosedWork(entry triage.Entry, closed map[string]string, now time.Time) (bool, error) {
	if entry.Closed == nil || !entry.Closed.WaitsOnWork() || !entry.Closed.Holds(now) {
		return false, nil
	}
	waitedOn := strings.TrimSpace(entry.Closed.WaitsOn)
	if _, landed := closed[waitedOn]; !landed {
		return false, nil
	}
	// Strictly after the wait, so the docket reads this as the closure standing
	// over the entry rather than as one made at the same moment as the wait.
	endedAt := now
	if !endedAt.After(entry.Closed.ClosedAt) {
		endedAt = entry.Closed.ClosedAt.Add(time.Second)
	}
	reason := fmt.Sprintf("%s decided to wait on %s at %s: %s",
		strings.TrimSpace(entry.Closed.DecidedBy), waitedOn,
		entry.Closed.ClosedAt.UTC().Format(time.RFC3339), strings.TrimSpace(entry.Closed.Reason))
	took, err := d.Docket.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           entry.Key,
		ProductID:     entry.ProductID,
		RunID:         entry.RunID,
		WorkItemID:    entry.WorkItemID,
		Decision:      triage.WaitLandedDecision,
		Reason:        singleLine(reason, triage.MaxMessageBytes),
		DecidedBy:     "the harness, finding the work the wait named closed",
		ClosedAt:      endedAt,
		Landed:        waitedOn,
	})
	if err != nil {
		return false, fmt.Errorf("put the %s entry of %s back on the docket now that %s is closed: %w", entry.Class, entry.WorkItemID, waitedOn, err)
	}
	return took, nil
}

// LeadAnswer is one act of the Lead Product Manager's on a work item that
// answers an escalation of one of its stopped runs to her: a note, an update,
// a release from parking, or a grant of a further raise of its limits.
type LeadAnswer struct {
	WorkItemID string
	// Act is what she did, in words that follow "the Lead Product Manager",
	// such as "added a note to the item".
	Act string
	// Where is where she did it, such as "in conversation chat-1, after turn 4".
	Where string
	At    time.Time
}

// ItemRuns is the recorded runs of one work item. It is satisfied by
// *runstate.Store.
type ItemRuns interface {
	Runs(workItemID string) ([]runstate.State, error)
}

// EscalationAnswers hands a stop the development manager escalated to the Lead
// Product Manager back to the development manager once she has acted on its
// item. Docket and Decisions are required; Runs may be nil, and every entry is
// then asked about as a run with no record of its own, which still reads a
// decision the item's triage record keeps.
type EscalationAnswers struct {
	Docket    Docket
	Runs      ItemRuns
	Decisions DocketDecisions
}

// Return closes each of the item's entries that an escalation to the Lead
// Product Manager settled before her act with the closure that hands an
// escalation back (triage.EscalationReturnedDecision), saying what she did and
// when, and reports how many it closed. That closure holds nothing, so the stop
// is a question on the development manager's list again, and it jumps the walk
// through that list (triage.Entry.Critical), so it is in front of her at her
// next pass.
//
// It returns an escalation once for each of her acts: an entry already handed
// back, and one the development manager has decided about since, carries no
// escalation to her any more and is left alone, and her next act on the item
// returns nothing more until the stop is escalated to her again. An act made at
// or before the moment of the escalation is not an answer to it.
func (a EscalationAnswers) Return(answer LeadAnswer) (int, error) {
	if a.Docket == nil || a.Decisions == nil {
		return 0, errors.New("a triage docket and the items' triage records are required to hand an answered escalation back")
	}
	workItemID := strings.TrimSpace(answer.WorkItemID)
	if workItemID == "" || answer.At.IsZero() {
		return 0, errors.New("an answer to an escalation names its work item and when it was made")
	}
	entries, err := a.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to hand %s's escalation back to the development manager: %w", workItemID, err)
	}
	var (
		runs     map[string]runstate.State
		counters runstate.TriageCounters
		read     bool
	)
	returned := 0
	var problems []error
	for _, entry := range entries {
		runID := strings.TrimSpace(entry.RunID)
		if entry.WorkItemID != workItemID || runID == "" || entry.Closed == nil ||
			strings.TrimSpace(entry.Closed.Decision) != runstate.TriageDecisionEscalate ||
			!entry.Closed.Holds(answer.At) || !answer.At.After(entry.Closed.ClosedAt) {
			continue
		}
		if !read {
			if runs, counters, err = a.itemRecords(workItemID); err != nil {
				return 0, err
			}
			read = true
		}
		run, recorded := runs[runID]
		if !recorded {
			run = runstate.State{RunID: runID, WorkItemID: workItemID}
		}
		standing, found := runstate.StandingAboutRunIn(run, counters, answer.At)
		decision := standing.TriageDecision()
		if !found || !standing.Rule.Decided || !decision.EscalatesToLeadProductManager() || !answer.At.After(decision.DecidedAt) {
			continue
		}
		took, err := a.Docket.Close(triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           entry.Key,
			ProductID:     entry.ProductID,
			RunID:         entry.RunID,
			WorkItemID:    entry.WorkItemID,
			Decision:      triage.EscalationReturnedDecision,
			Reason:        singleLine(leadAnsweredReason(*entry.Closed, answer), triage.MaxMessageBytes),
			DecidedBy:     "the harness, finding the Lead Product Manager had answered the escalation",
			ClosedAt:      answer.At,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("put the %s entry of run %s back in front of the development manager: %w", entry.Class, runID, err))
			continue
		}
		if took {
			returned++
		}
	}
	return returned, errors.Join(problems...)
}

// itemRecords reads the item's runs, by run, and its triage record.
func (a EscalationAnswers) itemRecords(workItemID string) (map[string]runstate.State, runstate.TriageCounters, error) {
	counters, err := a.Decisions.Counters(workItemID)
	if err != nil {
		return nil, runstate.TriageCounters{}, fmt.Errorf("read what triage decided about %s to hand its escalation back: %w", workItemID, err)
	}
	byID := make(map[string]runstate.State)
	if a.Runs == nil {
		return byID, counters, nil
	}
	runs, err := a.Runs.Runs(workItemID)
	if err != nil {
		return nil, runstate.TriageCounters{}, fmt.Errorf("read the runs of %s to hand its escalation back: %w", workItemID, err)
	}
	for _, run := range runs {
		byID[strings.TrimSpace(run.RunID)] = run
	}
	return byID, counters, nil
}

// leadAnsweredReason is what the development manager reads on the returned
// entry: whom she escalated it to and why, and what the Lead Product Manager
// did since and when, in local time with the zone named.
func leadAnsweredReason(escalation triage.Closure, answer LeadAnswer) string {
	where := ""
	if trimmed := strings.TrimSpace(answer.Where); trimmed != "" {
		where = " " + trimmed
	}
	return fmt.Sprintf("%s escalated this to the Lead Product Manager at %s: %s; it is back for a decision because the Lead Product Manager %s at %s%s",
		strings.TrimSpace(escalation.DecidedBy), runstate.LocalStamp(escalation.ClosedAt), strings.TrimSpace(escalation.Reason),
		strings.TrimSpace(answer.Act), runstate.LocalStamp(answer.At), where)
}

// closesWithItem reports an entry class whose question is answered by its item
// closing. The unfinished publication is the one that is not: see
// SettleClosedItems.
func closesWithItem(class triage.Class) bool {
	return class != triage.ClassPublication
}

// ClosedItemReasons is the reason each item the tracker holds as closed has its
// docket entries closed with, as a sweep that read the tracker states it.
func ClosedItemReasons(items []beads.WorkItem, readBy string) map[string]string {
	reasons := make(map[string]string, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		reasons[item.ID] = fmt.Sprintf("the tracker holds %s as closed, as %s read it, so nothing about this stoppage is anybody's to decide", item.ID, readBy)
	}
	return reasons
}

// samePrerequisites reports an entry quoting exactly what a reading found, in
// the same order: the same kinds and the same words. The entry's copy is bounded
// to what a docket entry carries, so the reading is compared up to that bound.
func samePrerequisites(recorded []triage.Prerequisite, unmet []readiness.Unmet) bool {
	if len(unmet) > triage.MaxPrerequisites {
		unmet = unmet[:triage.MaxPrerequisites]
	}
	if len(recorded) != len(unmet) {
		return false
	}
	for index, one := range unmet {
		if recorded[index].Kind != string(one.Kind) || recorded[index].Missing != one.Missing {
			return false
		}
	}
	return true
}

// UnstartedAttempt is one dispatch that never became a run: the item that was
// chosen, why it was chosen, what stopped the dispatch, and whether the session
// that made it has excluded the item for the rest of its life.
//
// It is assembled by the caller rather than read from a run record, because the
// whole of what the class describes is a dispatch for which no run record was
// ever written. Everything here is held by the process that made the attempt and
// by nothing else, which is exactly why it has to be written down where it
// happens.
type UnstartedAttempt struct {
	WorkItemID string
	// WorkItemTitle is what the item is called. It is carried for the reason the
	// run record carries it: an entry outlives whatever could look the title up,
	// and one holding only an identifier says nothing about what was being tried.
	WorkItemTitle string
	// SelectedBecause is the reason the scheduler recorded for choosing the item,
	// which would have gone onto the run record had one been written.
	SelectedBecause string
	// Failure is what stopped the dispatch, in the words of whatever stopped it.
	Failure string
	// ExcludedForTheSession reports the session refusing to try the item again
	// until the item changes, which is the state that turns one failed dispatch
	// into a queue nothing pulls from.
	ExcludedForTheSession bool
}

// RecordUnstartedAttempt dockets one dispatch that failed before any run record
// existed, at the moment it failed. It reports whether this call is what created
// the entry, so a caller can tell docketing an attempt from finding it already
// docketed — which for a session meeting the same failure twice is the second
// one.
//
// It is separate from a run that died before it claimed its item, which the
// list works out from that run's record and writes no line for; this one
// exists precisely because there is no record to make anything from, so it takes
// what the dispatching process holds and is the only thing that can write it
// down. An attempt that reached a reservation dockets nothing here and is not an
// error, which is nearly every attempt.
func (d Docketer) RecordUnstartedAttempt(attempt UnstartedAttempt) (bool, error) {
	if d.Docket == nil {
		return false, errors.New("a triage docket is required to record an attempt that never became a run")
	}
	if strings.TrimSpace(attempt.Failure) == "" {
		return false, nil
	}
	entry, err := d.attemptEntry(attempt, d.now())
	if err != nil {
		return false, err
	}
	return d.Docket.RecordOnce(entry)
}

// attemptEntry is one dispatch that produced no run record, as the development
// manager reads it.
//
// Like the unready entry it names no run and carries no change evidence, because
// there is neither. What it carries instead is the selection — the one thing a
// run record would have held that nothing else in the harness wrote down.
func (d Docketer) attemptEntry(attempt UnstartedAttempt, now time.Time) (triage.Entry, error) {
	// Bounded to what an entry may carry, for the reason the unstarted run's
	// failure is: an entry refused for its length is a failure the development
	// manager never hears about, which is the silence this class exists to end.
	failure := runstate.RecordFailure(attempt.Failure)
	entry := triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.AttemptKey(attempt.WorkItemID, failure),
		Class:         triage.ClassUnstartedAttempt,
		ProductID:     d.ProductID,
		WorkItemID:    attempt.WorkItemID,
		WorkItemTitle: attempt.WorkItemTitle,
		RecordedAt:    now.UTC(),
		Failure:       failure,
		// The selection is carried whole rather than bounded again. It is the same
		// string a reservation would have validated at runstate.MaxSelectionReasonBytes,
		// which is a quarter of what an entry holds, so cutting it here would only
		// ever cut something already inside the bound.
		Attempt: &triage.Attempt{
			SelectedBecause:       attempt.SelectedBecause,
			ExcludedForTheSession: attempt.ExcludedForTheSession,
		},
	}
	// The counters are read for the reason the unready entry reads them: what a
	// development manager may still decide about this item is the same question
	// whether the item stopped, never started, or never got as far as a run, and an
	// entry showing zeros is indistinguishable from an item nobody has decided
	// anything about.
	entry.Counters, entry.CountersProblem = d.unreadyCounters(attempt.WorkItemID)
	if err := entry.Validate(); err != nil {
		return triage.Entry{}, fmt.Errorf("docket the attempt at %s that never became a run: %w", attempt.WorkItemID, err)
	}
	return entry, nil
}

func (d Docketer) unreadyEntry(item beads.WorkItem, unmet []readiness.Unmet, now time.Time) (triage.Entry, error) {
	read := now.UTC()
	prerequisites := make([]triage.Prerequisite, 0, len(unmet))
	for _, one := range unmet {
		prerequisites = append(prerequisites, triage.Prerequisite{
			Kind:     string(one.Kind),
			Missing:  one.Missing,
			Evidence: one.Evidence,
			Decides:  one.Decides,
		})
	}
	if len(prerequisites) > triage.MaxPrerequisites {
		prerequisites = prerequisites[:triage.MaxPrerequisites]
	}
	entry := triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.UnreadyKey(item.ID, readiness.Kinds(unmet)),
		Class:         triage.ClassUnreadyItem,
		ProductID:     d.ProductID,
		WorkItemID:    item.ID,
		WorkItemTitle: item.Title,
		RecordedAt:    read,
		Unready:       &triage.Unready{Prerequisites: prerequisites, ReadAt: read},
	}
	// The counters are read for the reason every other entry reads them: what a
	// development manager may still decide about this item is the same question
	// whether the item stopped or never started, and an entry showing zeros is
	// indistinguishable from an item nobody has decided anything about. A record
	// that will not read says so on the entry rather than failing the finding,
	// because a finding nobody is told at all is worse than one whose budget line
	// is missing.
	entry.Counters, entry.CountersProblem = d.unreadyCounters(item.ID)
	if err := entry.Validate(); err != nil {
		return triage.Entry{}, fmt.Errorf("docket %s as unready: %w", item.ID, err)
	}
	return entry, nil
}

// entriesFor is what one run record contributes to the docket, leaving out
// what is already on it: its stoppage, or the environments a landed change left
// unchecked.
//
// An escalation, a stuck publication and a merge disagreement contribute no
// line: the list works each out from the record (runstate's DocketStore.List).
// A line written for one before that is still read where no record keeps it.
//
// A document run contributes nothing either: one handed to the development
// manager, or whose pull request is still open, is listed from its record
// (runstate's DocumentMayBeListed and unlinedDocuments; see documentdocket.go).
func (d Docketer) entriesFor(state runstate.State, now time.Time, already standingDocket) ([]triage.Entry, error) {
	if state.OutsideFile != nil || state.Document != nil {
		return nil, nil
	}
	var entries []triage.Entry
	var problems []error
	// A stopped run gets no line, whatever stopped it: its stop is listed from its
	// record (runstate's StopGoesOnTheList, recordedKinds), and a line written for
	// one before that is still read where the record does not show it.
	if landedLeavingEnvironments(state) && already.dockets(triage.Key(triage.ClassStoppedRun, state.RunID), stoppedAt(state)) {
		entry, err := d.environmentsLeftEntry(state, now)
		if err != nil {
			problems = append(problems, err)
		} else {
			entries = append(entries, entry)
		}
	}
	// A stuck publication and a merge disagreement get no line: the list works
	// each out from the run's record (runstate's recordedPublication), and a line
	// written for one before that is still read where the record no longer shows
	// it.
	return entries, errors.Join(problems...)
}

// carryOutAwaited reports a decision about this run that the harness has still
// to carry out: a repair or re-run waiting for a developer slot, most often, or
// a re-arm the watch has not made yet. The run's publication is not docketed
// while one stands. Her decision is already the answer for the whole run, its
// pull request included, so listing the request to her again as unpublished
// would ask her a question she has already answered. Once the decision is carried out
// or refused it no longer stands in the way, and the publication is docketed by
// the rules below as any other.
//
// A record that cannot be read says nothing is awaited, which dockets the
// publication as before rather than hiding it.
func (d Docketer) carryOutAwaited(state runstate.State) bool {
	if strings.TrimSpace(state.WorkItemID) == "" {
		return false
	}
	counters, err := d.Decisions.Counters(state.WorkItemID)
	if err != nil {
		return false
	}
	// A re-run waiting for its item to be unparked is her answer for the run as
	// surely as one the harness owes now, so it keeps the publication off too.
	standing, _ := runstate.StandingAboutRunIn(state, counters, d.now())
	return triage.DecisionStands(standing.Rule)
}

// withoutAwaitedPublications leaves out the open publication entries whose run
// has a decision the harness has still to carry out, read off the record the
// join put on each entry (carryOutAwaited says why), and reports how many it
// left out. It is the same rule applied to an entry docketed before the
// decision, or before the rule existed, which nothing else takes off.
func withoutAwaitedPublications(entries []triage.Entry, now time.Time) ([]triage.Entry, int) {
	kept := make([]triage.Entry, 0, len(entries))
	left := 0
	for _, entry := range entries {
		if entry.Class == triage.ClassPublication && entry.Undecided(now) && entry.CountersProblem == "" &&
			entry.Counters.DecisionStands() {
			left++
			continue
		}
		kept = append(kept, entry)
	}
	return kept, left
}

// refusedUpdateShowsDue is how long a refused update of a run shows that update
// is due. A check that finds no update due takes the refusal away, and this
// bounds how long one it could not take away hides a change.
const refusedUpdateShowsDue = time.Hour

// updateRefused reports a publication whose update is due and that the decision
// on what may start keeps from being brought up to date: a merge queued on
// GitHub (Reconciler.updateQueuedHead) or a request waiting for a person's merge
// (Reconciler.updatePersonMerge). There is nothing in one for the development
// manager to decide: it moves once the operator adds its item or ends epic mode.
// Status shows the refused start.
//
// That the update is due is read off one saved fact only: the refused start the
// check kept, under the path that fits the change, naming this run, and refused
// within refusedUpdateShowsDue. The check takes it away when it finds no update
// due — a head level with its target, say — or cannot tell, as with checks that
// could not be read, so such a change is listed as any other. The record's check
// reading is not consulted, since for a merge GitHub dropped it may be from
// before the drop.
//
// A refused start that cannot be read, or a decision that could not be made,
// hides nothing, and neither does one about a publication that is stuck for
// another reason: closed, its merge failed, or one the harness could not bring
// up to date whatever the decision said.
func (d Docketer) updateRefused(state runstate.State, now time.Time) bool {
	if d.WouldStart == nil || d.NotStarted == nil || state.PullRequest == nil || !state.Status.Terminal() ||
		state.PublishFailure != "" || state.MergeDisagreement != nil || state.PullRequest.Closed() {
		return false
	}
	var path maystart.Path
	switch {
	case state.WaitingForPersonMerge():
		if state.PersonMerge.RepairHoldsRequest() || cannotUpdatePersonMerge(state) != "" {
			return false
		}
		path = maystart.UpdateForPerson
	case state.Integration != nil && state.PullRequest.MergeQueued && unreplayable(state) == "":
		path = maystart.UpdateQueued
	default:
		return false
	}
	refusals, err := d.NotStarted()
	if err != nil {
		return false
	}
	due := slices.ContainsFunc(refusals.Items, func(item maystart.RefusedItem) bool {
		return item.WorkItemID == state.WorkItemID && item.Path == path && item.RunID != "" && item.RunID == state.RunID &&
			now.Sub(item.Last) <= refusedUpdateShowsDue
	})
	return due && d.WouldStart(maystart.Run(path, state.WorkItemID)).Answer == maystart.MayNot
}

// withoutRefusedUpdates is updateRefused applied to an open publication entry
// docketed before the decision refused. It is not counted among the entries left
// out as settled, because nobody has decided it. An entry that is back because a
// decision of hers could not be carried out stays.
func (d Docketer) withoutRefusedUpdates(entries []triage.Entry, runs map[string]runstate.State, now time.Time) []triage.Entry {
	kept := make([]triage.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Class == triage.ClassPublication && entry.Undecided(now) &&
			!entry.CarryOutStopped() && !entry.SpentClaim.Stranded() && d.updateRefused(runs[entry.RunID], now) {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}

// waitsInMergeQueue reports a run whose approved change has an entry in the
// harness's merge queue that the queue has not finished with: not landed,
// handed back, released, set aside, or passed over (MergeQueueLanding.Waiting).
// Such a run ended succeeded with its own pull request open, and that request
// is not how its change reaches the target, so its age says nothing about the
// change: the queue lands it, hands it back, or lets it go, and each of those
// is what ends the wait. The queue's own record says which, so it is read here
// rather than the run's, which a release or a set-aside never writes.
//
// The run's latest entry is the one read, since an entry admitted again after
// the first left the queue supersedes it. A queue that cannot be read, or that
// holds no entry for the run, says the run does not wait, so its publication is
// listed as before rather than hidden.
func (d Docketer) waitsInMergeQueue(state runstate.State) bool {
	if d.MergeQueues == nil || state.MergeQueue == nil || landedByMergeQueue(state) {
		return false
	}
	key := state.MergeQueue.Key()
	entries, err := d.MergeQueues.Entries(key)
	if err != nil {
		return false
	}
	latest := -1
	for index, entry := range entries {
		if entry.RunID == state.RunID {
			latest = index
		}
	}
	if latest < 0 {
		return false
	}
	landing, found, err := d.MergeQueues.Landing(key, entries[latest].EntryID)
	if err != nil {
		return false
	}
	// An entry with no landing record yet is one the queue has not begun
	// landing, which is waiting.
	return !found || landing.Waiting()
}

// withoutStandingQueueEntries leaves out the open publication entries whose
// run's change still waits in the merge queue (waitsInMergeQueue), however
// long the entry has stood. Once the queue hands the change back or lets it
// go, the entry is listed again as it would have been. It is not counted among
// the entries left out as settled, because nobody has decided it. An entry that
// is back because a decision of hers could not be carried out stays.
func (d Docketer) withoutStandingQueueEntries(entries []triage.Entry, runs map[string]runstate.State, now time.Time) []triage.Entry {
	if d.MergeQueues == nil {
		return entries
	}
	kept := make([]triage.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Class == triage.ClassPublication && entry.Undecided(now) &&
			!entry.CarryOutStopped() && !entry.SpentClaim.Stranded() && d.waitsInMergeQueue(runs[entry.RunID]) {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}

// documentHandedOver reports a document run that is the development manager's
// to decide about: the last of its document's attempts, every one of which
// stopped without judging the document. Every other document run is its owning
// conversation's, which retries it or hands it back to its owner, so none of
// them is docketed; see Pipeline.PublishDocument.
func documentHandedOver(state runstate.State) bool {
	return runstate.DocumentHandedOver(state)
}

// stoppedRun reports a run that ended on a durable blocker. Both halves matter.
// The blocker is what says a person has to decide something, and the terminal
// status is what says nobody is going to: a run that is still going, or parked
// waiting out a provider, an operator, or a directive, is owed a continuation
// and is not stopped work at all — every one of those pauses is recorded on a
// run that is still running, which is exactly what this excludes.
func stoppedRun(state runstate.State) bool {
	return state.Blocker != "" && state.Status.Terminal()
}

// diedHolding reports a run that died holding its change, with nothing having
// classified the death as a stoppage, answered from the repository, for the
// docket and for the guards that carry out a decision about that stoppage.
//
// A run that fails inside its own process records an outcome note rather than
// a blocker, because the harness may yet resume it, and a blocked item is one
// it would refuse to resume. Once the run is terminal nothing resumes it, and
// the change is still on a branch for the development manager to decide about,
// so its stop is listed from its record where the change is kept (runstate's
// StopListedAsStoppedRun). The conditions the death itself carries are
// runstate.DiedInItsOwnProcess, asked there because the hold the pull reads
// asks the same question of the same record; what is added here is the look
// at the repository.
func diedHolding(state runstate.State, found triage.Found) bool {
	return state.DiedInItsOwnProcess() && found.Holds()
}

// stuckPublication reports an approved publication that did not finish and is
// not going to without somebody looking at it (runstate.PublicationStuck).
func stuckPublication(state runstate.State, now time.Time, stuckMergeAge time.Duration) bool {
	return runstate.PublicationStuck(state, now, stuckMergeAge)
}

// publicationApprovedAt is when the publication became something waiting on the
// forge (runstate.PublicationApprovedAt).
func publicationApprovedAt(state runstate.State) time.Time {
	return runstate.PublicationApprovedAt(state)
}

// stoppedAt is when this run's work stopped moving, which is what a build
// compares against a decision already made about it: a run that was repaired and
// died again ended after the decision that settled its last stoppage, and a run
// nothing has touched since ended before it.
//
// The moment the run ended rather than the moment its record was last written,
// for the reason the publication's age is measured from there: a sweep that
// writes to a settled record must not be able to make an old stoppage look new.
func stoppedAt(state runstate.State) time.Time {
	if state.CompletedAt != nil {
		return *state.CompletedAt
	}
	return state.UpdatedAt
}

// requestedStop is a stop asked of a run whose stoppage this entry records, and
// whether that stop is what ended it.
//
// Two stoppages carry one. A run that honored the stop ends cancelled — an
// operator's `/stop` does, and is then settled into a durable blocker and
// docketed here — and the stop landed. A run that passed its last boundary
// before the request was read ended some other way, a failed review or a check,
// and the stop never reached it: the entry carries it beside what actually
// stopped the run, so whoever decides the stoppage knows the stop was asked, and
// knows it decides nothing here. Cancelled is what a stop that landed leaves, and
// a run that failed or was blocked on its own account is not cancelled, so the
// status is what tells the two apart.
//
// A request that cannot be read is left off rather than failing the entry: the
// stoppage is undecided either way, and an entry refused over the half of its
// account that could not be read is a stoppage nobody is shown.
func (d Docketer) requestedStop(state runstate.State) *triage.RequestedStop {
	if d.Stops == nil {
		return nil
	}
	request, requested, err := d.Stops.StopRequested(state.RunID)
	if err != nil || !requested {
		return nil
	}
	return &triage.RequestedStop{
		By:       singleLine(request.StoppedBy(), triage.MaxMessageBytes),
		At:       request.RequestedAt.UTC(),
		Reason:   singleLine(strings.TrimSpace(request.Reason), triage.MaxMessageBytes),
		Decision: strings.TrimSpace(request.Decision),
		Landed:   state.Status == runstate.StatusCancelled,
	}
}

// stoppedRunEntryCarrying builds a stopped-run entry for the one line this file
// still writes for a run, a run that landed with environments still to be
// checked, with the failure the entry carries named by the caller.
func (d Docketer) stoppedRunEntryCarrying(state runstate.State, now time.Time, found triage.Found, failure string) (triage.Entry, error) {
	// What the run's record says is built beside the docket's listing
	// (runstate.StoppedRunEntry); what is added here is what the repository holds
	// of the change and what the item's triage record has spent.
	return d.joinedStoppedRunEntry(state, runstate.StoppedRunEntry(state, now, failure), found)
}

// joinedStoppedRunEntry adds to a stopped run's entry, as runstate built it
// from the run's record, what is read from outside that record: what the
// repository holds of the change, the item's counters, whether the session can
// be carried on, and the run's document, and validates the result.
func (d Docketer) joinedStoppedRunEntry(state runstate.State, entry triage.Entry, found triage.Found) (triage.Entry, error) {
	counters, err := d.recordedCounters(state, publicationRearms{})
	if err != nil {
		return triage.Entry{}, err
	}
	entry.Artifacts.Found = &found
	// Whether the session this run stopped in can simply be carried on is read
	// from the same predicate the repair carry-out admits a stall by, so the
	// entry cannot offer a continuation the verb then refuses.
	entry.SessionResumable = continuableStall(state) && !found.Unknown && found.BranchThere && found.WorktreeThere
	// And where it is carried on, from the predicate that decides the phase the
	// carry-out puts the run back at, for the same reason.
	entry.ResumesAt = resumesAtOf(state)
	entry.Counters = counters
	// A document publication has no work item to carry a blocker, so the reason
	// it stopped is carried on its document, which is joined here rather than by
	// the caller: validated without it, the entry carries no reason and is
	// refused. What the other copies say is joined where the docket is built.
	if state.Document != nil {
		entry.Document = documentCopies{}.document(state)
	}
	if state.CancelledHoldingItem(found.Holds()) {
		requestedBy := ""
		if requested := d.requestedStop(state); requested != nil {
			requestedBy = requested.By
		}
		entry.Cancelled = oneline.Fold(state.CancelledSays(requestedBy), triage.MaxMessageBytes)
	}
	entry.StopUnrecorded = stopUnrecorded(entry, state)
	if err := entry.Validate(); err != nil {
		return triage.Entry{}, fmt.Errorf("docket the stoppage of run %s: %w", state.RunID, err)
	}
	return entry, nil
}

// stopUnrecorded is what a stopped run's entry says where the record carries
// none of the reasons an entry is docketed on, and empty where it carries one.
// Such a run is listed saying so, in the record's own words where it has any,
// rather than refused: a stoppage left off the list is one nobody can see or
// decide, and a refusal failed the whole reconcile it was found in.
func stopUnrecorded(entry triage.Entry, state runstate.State) string {
	if strings.TrimSpace(entry.Blocker) != "" || strings.TrimSpace(entry.Failure) != "" || strings.TrimSpace(entry.Cancelled) != "" || strings.TrimSpace(entry.CheckStageFailure) != "" ||
		(entry.Document != nil && strings.TrimSpace(entry.Document.Stopped) != "") {
		return ""
	}
	ended := fmt.Sprintf("it ended %s at its %s step, with no blocker on its work item and no failure the harness classified", state.Status, nonEmpty(string(state.Phase), "unrecorded"))
	if said := strings.TrimSpace(runstate.StopReason(state.RecordedStopClass(), state.Failure)); said != "" {
		ended += "; its record says: " + said
	}
	return oneline.Fold(ended, triage.MaxMessageBytes)
}

// resumesAtOf is the step a resumable stall past its developer attempt is
// continued at, as the docket carries it, and empty for every other stoppage.
func resumesAtOf(state runstate.State) string {
	if !stallResumesPastTheAttempt(state) {
		return ""
	}
	return string(state.Phase)
}

func (d Docketer) publicationEntry(state runstate.State, now time.Time) (triage.Entry, error) {
	entry, err := d.unvalidatedPublicationEntry(state, now)
	if err != nil {
		return triage.Entry{}, err
	}
	if err := entry.Validate(); err != nil {
		return triage.Entry{}, fmt.Errorf("docket the unmerged publication of run %s: %w", state.RunID, err)
	}
	return entry, nil
}

// unvalidatedPublicationEntry is publicationEntry before it is checked, for an
// entry that adds to it first (disagreementEntry): the entry the run's record
// gives (runstate.PublicationEntry), with what the item has spent and what the
// repository holds of the run's change, which are read from outside the record.
func (d Docketer) unvalidatedPublicationEntry(state runstate.State, now time.Time) (triage.Entry, error) {
	counters, err := d.recordedCounters(state, rearmsOf(state))
	if err != nil {
		return triage.Entry{}, err
	}
	entry := runstate.PublicationEntry(state, now)
	entry.Artifacts = lookedAt(state, d.look(state))
	entry.Counters = counters
	return entry, nil
}

// counters are what the item has already spent and been given, beside what it is
// allowed to spend, and what has been carried out of what triage decided.
//
// Every figure but the repair attempts comes from the item's own triage record
// and the caps the guards refuse against, rather than being counted again here.
// The rounds are the case that shows why: the record counts a round per
// developer attempt judged, and summing the rounds each run recorded counts a
// replayed change's re-review as well — so a docket that added them up could
// report an item at its cap that the guard would grant, and refuse in a reader's
// head what nothing refuses in the record.
//
// It is every figure the record holds rather than a chosen few. A field the
// ledger keeps and the view drops is a decision the guards can see and the
// development manager cannot, which reads on the docket as a decision nobody
// took: the rounds a grant came to, whether the cap cut it, and what it stands
// committed to are all of them detail the harness reported as it recorded the
// grant, and all of them were missing from the entry it was recorded against.
//
// The caps it reports are the configured ones as the item's own recorded
// overrides leave them, which is what the guards refuse against. An operator has
// crossed a cap precisely when a development manager was refused past it, so an
// entry stating the configured figure would refuse in its reader's head exactly
// the decision the operator sat down to make possible. The overrides themselves
// are on the entry rather than in here — a budget larger than the project
// configured and no account of why is a number a reader has to decide whether to
// trust, and they are joined where the docket is read for the reason the re-run
// beside them is.
// publication, when the entry is about one, is what the re-arm figures are read
// per: that budget is the publication's rather than the item's, so the entry
// carries what has been decided and made about the one publication it describes
// beside the item's total.
//
// run is the stoppage the entry is about, and is what makes the standing below
// this entry's own rather than the item's; its record is what says a granted
// repair was handed back to it. An entry that names no run — an
// unready item, a dispatch that never became one — carries no standing, which is
// the truth about it: nothing can have been decided about a stoppage that never
// happened, however much the item has been decided about elsewhere.
func (d Docketer) counters(ledger runstate.TriageCounters, run runstate.State, repairAttempts, rerunsCarriedOut int, publication publicationRearms) triage.Counters {
	permitted := d.Caps.Overridden(ledger.Overrides)
	return triage.Counters{
		ReviewRounds:        ledger.ReviewRounds,
		ReviewRoundsCap:     permitted.ReviewRounds,
		RepairAttempts:      repairAttempts,
		RepairAttemptsLeft:  max(0, run.RepairBudget(d.RepairLimit)-repairAttempts),
		RepairGrantAttempts: d.Triage.RepairGrantAttempts,
		RepairGrants:        ledger.RepairGrants,
		RepairGrantsCap:     permitted.RepairGrants,
		GrantedRounds:       ledger.GrantedRounds,
		TruncatedGrants:     ledger.TruncatedGrants,
		CommittedRounds:     ledger.CommittedRounds,
		Reruns:              ledger.Reruns,
		RerunsCap:           permitted.Reruns,
		MergeRearms:         ledger.MergeRearms,
		MergeRearmsCap:      permitted.MergeRearms,
		// Decided is read off the item's record under this publication's key, and
		// made off the publication's own record, which is where the harness writes
		// what it has actually repeated. The two are separate facts for the reason
		// the re-run's decision and claim are: a decision waiting to be carried out
		// and one already acted on are opposite answers to what the development
		// manager is about to ask.
		PublicationRearms:     ledger.RearmsOf(publication.key),
		PublicationRearmsMade: publication.made,
		RerunsCarriedOut:      rerunsCarriedOut,
		// What the development manager has already crossed on his own authority,
		// beside the bound the store refuses the next one against. Both are read from
		// the same record the guard reads, so the figure on the entry and the figure
		// that refuses can never be two different counts.
		Crossings:      ledger.DelegatedCrossings(),
		CrossingsBound: runstate.MaxDelegatedCapCrossings,
		// What stands decided about this entry's own stoppage, reduced by the
		// ledger itself to the shape the shared carry-out rule reads. It is the
		// one figure here that is not an item total, and it is read from the same
		// record the status surfaces read it from, by the same rule: an item that
		// read as the harness's on the docket and as the development manager's on
		// the status head would be one piece of work with two next movers.
		Standing: d.standingRule(run, ledger),
	}
}

// standingRule is the decision standing about the run's latest stop in the
// shape the shared carry-out rule reads, through the one reading of decisions
// (runstate.StandingAboutRunIn); a run no decision stands about carries what
// the item's record says of it without one.
func (d Docketer) standingRule(run runstate.State, ledger runstate.TriageCounters) triage.Standing {
	standing, _ := runstate.StandingAboutRunIn(run, ledger, d.now())
	return standing.Rule
}

// publicationRearms is the publication an entry is about, for the figures that
// are read per publication: the key its decisions are recorded under, and how
// many re-arms of it the harness has made. A stopped-run entry carries the zero
// value, which names no publication and reads as nothing decided about one.
type publicationRearms struct {
	key  string
	made int
}

// rearmsOf is the publication one run's record describes, or nothing where that
// run published nothing. It is read from the record rather than from the entry
// for the reason every other figure here is: the entry says what was true when
// it was written, and what the guard reads is what is true now.
func rearmsOf(state runstate.State) publicationRearms {
	if state.PullRequest == nil {
		return publicationRearms{}
	}
	return publicationRearms{
		key:  triage.PublicationKey(state.RunID, state.PullRequest.Number),
		made: state.PullRequest.MergeRearms,
	}
}

// docketedOverrides carries the recorded cap decisions onto an entry. It is a
// copy rather than the record's own type for the reason every other figure here
// is copied: what reaches a development manager must not change shape because the
// durable schema was refactored.
func docketedOverrides(recorded []runstate.TriageOverride) []triage.Override {
	if len(recorded) == 0 {
		return nil
	}
	carried := make([]triage.Override, 0, len(recorded))
	for _, override := range recorded {
		carried = append(carried, triage.Override{
			Budget:    override.Budget,
			Cap:       override.Cap,
			Cleared:   override.Cleared,
			DecidedBy: override.DecidedBy,
			DecidedAt: override.DecidedAt,
			Reason:    override.Reason,
			// The role is carried as the title a reader reads rather than as the
			// marker the record keys it by, for the reason the entry copies every
			// other figure: the entry is prose a development manager reads, and a
			// slug there is one more thing to resolve.
			CrossedBy: crossedBy(override),
		})
	}
	return carried
}

// crossedBy names the role that crossed a cap on its own authority, and is empty
// for the operator's own override — which every one of them was before the
// delegation existed.
func crossedBy(override runstate.TriageOverride) string {
	if !override.Delegated() {
		return ""
	}
	return override.CrossedBy.Title()
}

// recordedCounters are the counters an entry is written with: the item's triage
// record as it stands at the moment the work stopped. What is written is a
// snapshot and is refreshed wherever the docket is read, because the decisions
// that matter to a reader are all made after the entry exists.
//
// What has been carried out is not read here. A stoppage being docketed has had
// nothing carried out about it yet, and reading the claims to write a zero would
// buy nothing the read side does not do again properly.
func (d Docketer) recordedCounters(state runstate.State, publication publicationRearms) (triage.Counters, error) {
	ledger, err := d.Decisions.Counters(state.WorkItemID)
	if err != nil {
		return triage.Counters{}, fmt.Errorf("read what triage has recorded about %s: %w", state.WorkItemID, err)
	}
	return d.counters(ledger, state, state.RepairAttempts, 0, publication), nil
}

// publicationsOf indexes what each run's record says about the publication it
// made, by run. A run that published nothing is absent, which reads as the zero
// value: no publication, and nothing re-armed about one.
func publicationsOf(recorded []runstate.State) map[string]publicationRearms {
	published := make(map[string]publicationRearms, len(recorded))
	for _, state := range recorded {
		if state.PullRequest == nil {
			continue
		}
		published[state.RunID] = rearmsOf(state)
	}
	return published
}

// unreadyCounters is what the item has spent and what it may still spend, and
// the reason it could not be read where that is the answer. Nothing this finding
// did costs the item anything — no run was made — so the repair attempts and the
// re-runs carried out are zero rather than counted from anywhere. Neither entry
// names a run, so neither carries a standing: there is no stoppage for a decision
// to have been made about.
func (d Docketer) unreadyCounters(workItemID string) (triage.Counters, string) {
	if d.Decisions == nil {
		return d.counters(runstate.TriageCounters{}, runstate.State{}, 0, 0, publicationRearms{}),
			"nothing was wired to read what triage has recorded about " + workItemID + ", so the figures beside this entry are the configured caps and no spend at all"
	}
	ledger, err := d.Decisions.Counters(workItemID)
	if err != nil {
		return d.counters(runstate.TriageCounters{}, runstate.State{}, 0, 0, publicationRearms{}),
			fmt.Sprintf("read what triage has recorded about %s: %v", workItemID, err)
	}
	return d.counters(ledger, runstate.State{}, 0, 0, publicationRearms{}), ""
}

func (d Docketer) validate() error {
	var problems []error
	if d.Docket == nil {
		problems = append(problems, errors.New("a triage docket is required"))
	}
	if d.Runs == nil {
		problems = append(problems, errors.New("the recorded runs are required to build a triage docket"))
	}
	if d.Decisions == nil {
		problems = append(problems, errors.New("the item's durable triage record is required, because every entry reports what triage has already decided about its item"))
	}
	return errors.Join(problems...)
}

func (d Docketer) now() time.Time {
	if d.Clock == nil {
		return execution.RealClock{}.Now()
	}
	return d.Clock.Now()
}

// lookedAt is the artifacts a run recorded, with what the repository was found
// to hold of them as the entry was written.
func lookedAt(state runstate.State, found triage.Found) triage.Artifacts {
	artifacts := runstate.DocketArtifacts(state)
	artifacts.Found = &found
	return artifacts
}
