package runstate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// heldLongerThanFiveSeconds holds the lock at path for six seconds, longer than
// these locks used to wait, while call runs, and fails the test if call fails:
// a holder still writing is waited out (StateLockWait).
func heldLongerThanFiveSeconds(t *testing.T, path string, call func() error) {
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
	time.Sleep(6 * time.Second)
	select {
	case err := <-called:
		t.Fatalf("the call returned while the lock was held (error %v), want it to wait", err)
	default:
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-called; err != nil {
		t.Fatalf("a caller behind a slow holder failed: %v", err)
	}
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
	heldLongerThanFiveSeconds(t, store.Path(request.Agent)+".lock", func() error {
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
	heldLongerThanFiveSeconds(t, store.Path()+".lock", func() error {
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
