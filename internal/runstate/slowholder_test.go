package runstate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
)

// heldFor holds the lock at path for hold while call runs, and fails the test
// if call returns before the lock is let go or fails once it is: a holder
// still writing is waited out. The waits that keep StateLockWait as their limit
// are held six seconds, longer than they used to wait; those with no limit
// (lockWithoutLimit) are held slowLockHolder, past StateLockWait, so a limit
// brought back fails them.
func heldFor(t *testing.T, path string, hold time.Duration, call func() error) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	release, err := LockFile(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	called := make(chan error, 1)
	go func() { called <- call() }()
	select {
	case err := <-called:
		_ = release()
		t.Fatalf("the call returned while the lock was held (error %v), want it to wait", err)
	case <-time.After(hold):
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-called:
		if err != nil {
			t.Fatalf("a caller behind a slow holder failed: %v", err)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("the call never returned once the lock was let go")
	}
}

// heldLongerThanFiveSeconds is heldFor six seconds, for a wait that keeps
// StateLockWait as its limit.
func heldLongerThanFiveSeconds(t *testing.T, path string, call func() error) {
	t.Helper()
	heldFor(t, path, 6*time.Second, call)
}

func TestAPassRequestWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewPassRequestStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	id, err := NewPassRequestID()
	if err != nil {
		t.Fatal(err)
	}
	request := PassRequest{SchemaVersion: PassRequestSchemaVersion, ProductID: "example", ID: id,
		Agent: "technical-health-pm", AskedBy: PassAskerProductManager, RequestedAt: time.Now().UTC()}
	heldFor(t, store.Path(request.Agent)+".lock", slowLockHolder, func() error {
		_, err := store.Request(request)
		return err
	})
}

func TestAFirstSeenRecordWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewFirstSeenStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	heldLongerThanFiveSeconds(t, store.Path()+".lock", func() error {
		_, err := store.Observe([]string{"factory-pgm"}, time.Now().UTC())
		return err
	})
}

func TestARestartRequestWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewRestartRequestStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	request := restartRequest(t, "factory-pgm", config.ServiceScheduler, time.Now().UTC())
	heldFor(t, store.Path()+".lock", slowLockHolder, func() error {
		_, err := store.Request(request)
		return err
	})
}

func TestAnIntakeHoldWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewIntakeHoldStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	heldLongerThanFiveSeconds(t, store.path()+".lock", func() error {
		_, err := store.Hold(IntakeHolderOperator, "reordering the backlog first", time.Now().UTC())
		return err
	})
}

func TestAStallReadingWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store := newStallStore(t)
	observation := StallObservation{Stalled: true, Since: stallMoment, Ready: 4,
		Chooser: "the session choosing work last recorded watching at 2026-09-01T06:05:00Z",
		At:      stallMoment.Add(45 * time.Minute)}
	heldLongerThanFiveSeconds(t, store.Path()+".lock", func() error {
		_, err := store.Reconcile(observation)
		return err
	})
}

// Closing a pass request behind a slow holder waits, because a request left
// open has its pass taken a second time.
func TestClosingAPassRequestWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewPassRequestStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	id, err := NewPassRequestID()
	if err != nil {
		t.Fatal(err)
	}
	asked := time.Now().UTC()
	request, err := store.Request(PassRequest{SchemaVersion: PassRequestSchemaVersion, ProductID: "example", ID: id,
		Agent: "technical-health-pm", AskedBy: PassAskerProductManager, RequestedAt: asked})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Take(request.Agent, request.ID, "pass-1", asked); err != nil {
		t.Fatal(err)
	}
	heldFor(t, store.Path(request.Agent)+".lock", slowLockHolder, func() error {
		_, err := store.Close(request.Agent, request.ID, "pass-1", PassRequestCompleted, "", asked.Add(time.Minute))
		return err
	})
	if open, found, err := store.Open(request.Agent); err != nil || found {
		t.Fatalf("Open() = %#v, %v, %v; want the request closed once the lock was let go", open, found, err)
	}
}

// Answering a restart request behind a slow holder waits, because a request
// left open has its part restarted a second time.
func TestAnsweringARestartRequestWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewRestartRequestStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	asked := time.Now().UTC()
	request, err := store.Request(restartRequest(t, "factory-pgm", config.ServiceScheduler, asked))
	if err != nil {
		t.Fatal(err)
	}
	heldFor(t, store.Path()+".lock", slowLockHolder, func() error {
		_, err := store.Answer(request.ID, "restarted the scheduler", asked.Add(time.Minute))
		return err
	})
	if open, err := store.Open(); err != nil || len(open) != 0 {
		t.Fatalf("Open() = %#v, %v; want the request answered once the lock was let go", open, err)
	}
}

// A hand step recorded behind a slow holder waits, because a step the log
// could not take is one the operator's attention figures never count.
func TestAHandStepWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	store, err := NewInterventionStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	event := handStepFor(t, intervention.KindRun, time.Now().UTC())
	heldFor(t, store.Path()+".lock", slowLockHolder, func() error {
		return store.Record(event)
	})
	if events, err := store.List(); err != nil || len(events) != 1 || events[0].ID != event.ID {
		t.Fatalf("List() = %#v, %v; want the step recorded once the lock was let go", events, err)
	}
}

// A pass counting stops behind a slow holder waits for as long as its own
// context lasts, and a pass that is stopped stops waiting.
func TestCountingStopsWaitsOutASlowHolderUntilThePassStops(t *testing.T) {
	t.Parallel()
	store := newStopCauseStore(t)
	record := func(ctx context.Context) error {
		_, err := store.Record(ctx, "factory-flow-pm", stopCauseNow, func(account StopCauseAccount) ([]StopCauseEntry, error) {
			return account.StopEntries([]StopEvent{checkTimeStop("run-a", stopCauseNow)}), nil
		})
		return err
	}
	heldFor(t, store.Path("factory-flow-pm")+".lock", slowLockHolder, func() error { return record(context.Background()) })
	if account, err := store.Account("factory-flow-pm"); err != nil || len(account.Causes) != 1 {
		t.Fatalf("Account() = %#v, %v; want the stop counted once the lock was let go", account, err)
	}

	file, err := os.OpenFile(store.Path("factory-flow-pm")+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	release, err := LockFile(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	ctx, stop := context.WithCancel(context.Background())
	called := make(chan error, 1)
	go func() { called <- record(ctx) }()
	stop()
	select {
	case err := <-called:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Record() after its pass stopped = %v, want the stop as its error", err)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("a stopped pass went on waiting for the lock")
	}
}
