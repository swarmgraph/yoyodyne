package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// readCount is how often a sweep went to disk for the records it should read
// once: through the one reading it started, and around it.
type readCount struct {
	readings []*runstate.StopDecisionReading
	// aroundTheReading counts each question put to the stores directly while a
	// reading was there to answer it, each of which reads a whole record again.
	standingAsked, claimedAsked, docketListed int
}

// countedRuns is the run store, counting each decision asked of it directly and
// keeping each reading it starts.
type countedRuns struct {
	*runstate.Store
	count *readCount
}

func (r countedRuns) StopDecisionReading() *runstate.StopDecisionReading {
	reading := r.Store.StopDecisionReading()
	r.count.readings = append(r.count.readings, reading)
	return reading
}

func (r countedRuns) StandingStopDecision(run runstate.State, stop runstate.RunStop, at time.Time) (runstate.StandingStopDecision, bool, error) {
	r.count.standingAsked++
	return r.Store.StandingStopDecision(run, stop, at)
}

// countedReruns is the re-run store, counting each item's claims asked of it.
type countedReruns struct {
	*runstate.RerunStore
	count *readCount
}

func (r countedReruns) Claimed(workItemID string) ([]runstate.Rerun, error) {
	r.count.claimedAsked++
	return r.RerunStore.Claimed(workItemID)
}

// countedDocket is the docket store, counting each listing that reads its
// decision log for itself.
type countedDocket struct {
	*runstate.DocketStore
	count *readCount
}

func (d countedDocket) List() ([]triage.Entry, error) {
	d.count.docketListed++
	return d.DocketStore.List()
}

// withoutOneReading is a run store that starts no reading of its own, so the
// sweep asks the stores about every run as it did before there was one.
type withoutOneReading struct{ CarryOutRuns }

// stoppedProduct is a product with one stopped run on each of items work items,
// closures lines in the docket's decision log about those stops, and reruns
// re-run claims, the shape of the records a scheduler pass reads every poll.
// Every fifth line of the log is a re-run decided after the stop, so some
// items have a re-run to carry out and some have one already claimed; the rest
// are waits, some lapsed and some still standing.
func stoppedProduct(t testing.TB, items, closures, reruns int) (*runstate.Store, *runstate.DocketStore) {
	t.Helper()
	root := t.TempDir()
	runs, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewStore() error = %v", err)
	}
	docket, err := runstate.NewDocketStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewDocketStore() error = %v", err)
	}
	docket = docket.WithClock(func() time.Time { return docketedNow.Add(3 * time.Hour) })
	runOf := func(index int) string { return fmt.Sprintf("run-%032x", index+1) }
	itemOf := func(index int) string { return fmt.Sprintf("%s-s%04d", docketedItem, index) }
	stoppedAt := docketedNow.Add(-time.Hour)
	// One record is saved through the store, which writes what a stopped run's
	// record carries, its stops among it, and the rest are copies of it under
	// their own run and item, with the index rebuilt once: saving each through
	// the store costs a full rewrite of the index apiece.
	first := stoppedState()
	first.RunID, first.WorkItemID = runOf(0), itemOf(0)
	if err := runs.Create(first); err != nil {
		t.Fatalf("Create(%s) error = %v", first.RunID, err)
	}
	record, err := os.ReadFile(filepath.Join(runs.Root(), first.RunID+".json"))
	if err != nil {
		t.Fatalf("read the first run record: %v", err)
	}
	for index := 1; index < items; index++ {
		copied := bytes.ReplaceAll(record, []byte(first.RunID), []byte(runOf(index)))
		copied = bytes.ReplaceAll(copied, []byte(first.WorkItemID), []byte(itemOf(index)))
		if err := os.WriteFile(filepath.Join(runs.Root(), runOf(index)+".json"), copied, 0o600); err != nil {
			t.Fatalf("write run record %s: %v", runOf(index), err)
		}
	}
	if err := runs.RebuildRunIndex(); err != nil {
		t.Fatalf("RebuildRunIndex() error = %v", err)
	}
	var log bytes.Buffer
	for line := 0; line < closures; line++ {
		index := line % items
		closure := triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           triage.Key(triage.ClassStoppedRun, runOf(index)),
			ProductID:     "yoyodyne",
			RunID:         runOf(index),
			WorkItemID:    itemOf(index),
			Decision:      runstate.TriageDecisionWait,
			Reason:        "waiting on the fix that has to land first",
			DecidedBy:     "development-manager (conversation chat-scale)",
			ClosedAt:      stoppedAt.Add(time.Duration(line+1) * time.Second),
		}
		switch {
		case line%5 == 0:
			closure.Decision, closure.Reason = runstate.TriageDecisionRerun, "the ground moved under a change that was never wrong"
		case line%2 == 0:
			closure.RevisitAfter = docketedNow.Add(24 * time.Hour)
		default:
			closure.RevisitAfter = closure.ClosedAt.Add(time.Minute)
		}
		encoded, err := json.Marshal(closure)
		if err != nil {
			t.Fatalf("encode closure: %v", err)
		}
		log.Write(append(encoded, '\n'))
	}
	if err := os.MkdirAll(filepath.Dir(docket.ClosurePath()), 0o755); err != nil {
		t.Fatalf("make the docket's folder: %v", err)
	}
	if err := os.WriteFile(docket.ClosurePath(), log.Bytes(), 0o600); err != nil {
		t.Fatalf("write the decision log: %v", err)
	}
	for claim := 0; claim < reruns; claim++ {
		index := claim % items
		if _, err := runs.Reruns().Claim(context.Background(), runstate.Rerun{
			DocketKey:  triage.Key(triage.ClassStoppedRun, runOf(index)),
			PriorRunID: runOf(index),
			WorkItemID: itemOf(index),
			Reason:     "re-run decided by the development manager",
			ClaimedAt:  docketedNow.Add(time.Duration(claim) * time.Second),
		}); err != nil {
			t.Fatalf("Claim() of %s error = %v", runOf(index), err)
		}
	}
	return runs, docket
}

// sweepOver is the carry-out a scheduler pass builds, over the stores given.
func sweepOver(docket CarryOutDocket, runs CarryOutRuns, decisions *runstate.Store, reruns CarryOutReruns) CarryOut {
	return CarryOut{
		Docket:    docket,
		Decisions: decisions.Triage(),
		Reruns:    reruns,
		Runs:      runs,
		Rerunner:  &fakeCarryOutRerunner{},
		Clock:     laterClock{after: 3 * time.Hour},
	}
}

// fakeCarryOutRerunner is a rerunner the sweep never calls: reading what is
// outstanding fires nothing.
type fakeCarryOutRerunner struct{}

func (*fakeCarryOutRerunner) Rerun(context.Context, RerunRequest) (RerunResult, error) {
	return RerunResult{}, fmt.Errorf("the sweep fired a re-run while only reading")
}

// diskReads is how many times the decision log has been read from disk, and how
// many re-run records decoded, for this product, by this process.
func diskReads(runs *runstate.Store, docket *runstate.DocketStore) (log, reruns int) {
	return docket.ClosureLogReads(), runs.Reruns().RecordReads()
}

// A scheduler pass sweeps the stopped work several times: to choose what to
// carry out, again in later rounds of the same pull, and to record what nobody
// attempted. Across all of them it reads the docket's decision log once and
// decodes each re-run record once, however many stopped runs and items it asks
// about, and asks nothing of the stores around the reading each sweep starts. A
// claim or a decision written between sweeps is read, and only it: the next
// sweep decodes the one new record and reads the log again, and decides on what
// was written.
func TestOneSchedulerPassReadsTheDecisionLogAndTheReRunRecordsOnce(t *testing.T) {
	t.Parallel()
	const items, lines, claims = 120, 480, 72
	runs, docket := stoppedProduct(t, items, lines, claims)
	count := &readCount{}
	carrying := sweepOver(countedDocket{docket, count}, countedRuns{runs, count}, runs, countedReruns{runs.Reruns(), count})
	logBefore, rerunsBefore := diskReads(runs, docket)

	if _, err := carrying.Outstanding(); err != nil {
		t.Fatalf("Outstanding() error = %v", err)
	}
	if _, err := carrying.Outstanding(); err != nil {
		t.Fatalf("Outstanding() in a later round error = %v", err)
	}
	// A year's grace is more than any decision here has stood, so recording
	// what nobody attempted sweeps the records and writes nothing.
	if _, err := carrying.RecordUnattempted(context.Background(), 365*24*time.Hour, nil); err != nil {
		t.Fatalf("RecordUnattempted() error = %v", err)
	}
	reading, err := carrying.read()
	if err != nil {
		t.Fatalf("read() error = %v", err)
	}
	if len(reading.tasks)+len(reading.held) == 0 {
		t.Fatal("read() found no decision standing; the records were meant to hold re-runs")
	}
	log, reruns := diskReads(runs, docket)
	if log-logBefore != 1 || reruns-rerunsBefore != claims {
		t.Fatalf("four sweeps read the decision log %d times and decoded %d re-run records, want the log once and each of the %d records once", log-logBefore, reruns-rerunsBefore, claims)
	}
	if count.standingAsked != 0 || count.claimedAsked != 0 || count.docketListed != 0 {
		t.Fatalf("the sweeps asked the stores directly: %d decisions, %d items' claims, %d docket listings; want every one through a reading", count.standingAsked, count.claimedAsked, count.docketListed)
	}
	if len(count.readings) != 4 {
		t.Fatalf("four sweeps started %d readings, want one each", len(count.readings))
	}

	// A re-run claimed between sweeps is decoded, alone, and the decision it
	// carries out is no longer held back as one to carry out.
	var heldRun string
	for _, held := range reading.held {
		if held.task.Decision == runstate.TriageDecisionRerun {
			heldRun = held.task.RunID
			break
		}
	}
	if heldRun == "" {
		t.Fatalf("no re-run is held back to claim between sweeps: %#v", reading.held)
	}
	stopped, err := runs.Load(heldRun)
	if err != nil {
		t.Fatalf("Load(%s) error = %v", heldRun, err)
	}
	if _, err := runs.Reruns().Claim(context.Background(), runstate.Rerun{
		DocketKey:  triage.Key(triage.ClassStoppedRun, heldRun),
		PriorRunID: heldRun,
		WorkItemID: stopped.WorkItemID,
		Reason:     "re-run carried out between sweeps",
		ClaimedAt:  docketedNow.Add(2 * time.Hour),
	}); err != nil {
		t.Fatalf("Claim() of %s error = %v", heldRun, err)
	}
	after, err := carrying.read()
	if err != nil {
		t.Fatalf("read() after the claim error = %v", err)
	}
	for _, held := range after.held {
		if held.task.RunID == heldRun && held.task.Decision == runstate.TriageDecisionRerun {
			t.Fatalf("the re-run claimed between sweeps is still held back as one to carry out: %#v", held)
		}
	}
	if log, reruns := diskReads(runs, docket); log-logBefore != 1 || reruns-rerunsBefore != claims+1 {
		t.Fatalf("after one new claim the sweeps read the decision log %d times and decoded %d re-run records, want the log once and %d records", log-logBefore, reruns-rerunsBefore, claims+1)
	}

	// A decision added to the log between sweeps has the next sweep read the log
	// again, once, and nothing more after it.
	if _, err := docket.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           triage.Key(triage.ClassStoppedRun, heldRun),
		ProductID:     "yoyodyne",
		RunID:         heldRun,
		WorkItemID:    stopped.WorkItemID,
		Decision:      runstate.TriageDecisionWait,
		Reason:        "waiting on the fresh run",
		DecidedBy:     "development-manager (conversation chat-scale)",
		ClosedAt:      docketedNow.Add(150 * time.Minute),
	}); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	logBeforeSweeps, _ := diskReads(runs, docket)
	for sweep := 0; sweep < 2; sweep++ {
		if _, err := carrying.read(); err != nil {
			t.Fatalf("read() after the decision error = %v", err)
		}
	}
	if log, _ := diskReads(runs, docket); log-logBeforeSweeps > 1 {
		t.Fatalf("two sweeps after one new decision read the decision log %d times, want at most once", log-logBeforeSweeps)
	}
}

// The sweep decides exactly what it decided when it asked the stores about each
// run in turn: the same tasks offered, the same decisions held back and why,
// and the same recoveries set aside.
func TestTheOneReadingDecidesWhatAskingAboutEachRunDecided(t *testing.T) {
	t.Parallel()
	runs, docket := stoppedProduct(t, 60, 240, 36)
	once, err := sweepOver(docket, runs, runs, runs.Reruns()).read()
	if err != nil {
		t.Fatalf("read() through one reading error = %v", err)
	}
	each, err := sweepOver(docket, withoutOneReading{runs}, runs, runs.Reruns()).read()
	if err != nil {
		t.Fatalf("read() asking about each run error = %v", err)
	}
	if len(once.tasks)+len(once.held) == 0 {
		t.Fatal("read() found no decision standing; the records were meant to hold re-runs")
	}
	if !reflect.DeepEqual(once, each) {
		t.Fatalf("one reading decided\n%#v\nasking about each run decided\n%#v", once, each)
	}
}

// BenchmarkCarryOutSweepOverAPassSizedRecord times one sweep over records the
// size a scheduler pass reads: 1,250 stopped items, 5,000 lines of the decision
// log and 750 re-run records. Asking about each run in turn read the whole log
// and every re-run record again for each, and took six to nine minutes over
// records this size. Run it with
//
//	go test -trimpath ./internal/orchestrator -run '^$' -bench CarryOutSweep -benchtime 3x
//
// The first sweep reads the records from disk; the ones after it find them
// unchanged, as every later sweep of a pass does.
func BenchmarkCarryOutSweepOverAPassSizedRecord(b *testing.B) {
	runs, docket := stoppedProduct(b, 1250, 5000, 750)
	carrying := sweepOver(docket, runs, runs, runs.Reruns())
	started := time.Now()
	if _, err := carrying.read(); err != nil {
		b.Fatalf("read() error = %v", err)
	}
	b.Logf("the first sweep, reading the records from disk, took %s", time.Since(started))
	b.ResetTimer()
	for b.Loop() {
		if _, err := carrying.read(); err != nil {
			b.Fatalf("read() error = %v", err)
		}
	}
}
