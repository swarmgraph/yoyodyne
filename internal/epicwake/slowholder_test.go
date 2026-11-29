package epicwake

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A holder slower than the five seconds this lock used to wait is waited out
// (runstate.StateLockWait), so the caller behind it does not fail.
func TestAChangeWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := Open(root, "yoyodyne", func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	directory := home.ProductDirectory(root, "yoyodyne")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(directory, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	release, err := runstate.LockFile(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	called := make(chan error, 1)
	go func() {
		_, err := store.Owed([]Event{owed("report:r", domain.RoleArchitect, one)})
		called <- err
	}()
	time.Sleep(6 * time.Second)
	select {
	case err := <-called:
		t.Fatalf("the change returned while the lock was held (error %v), want it to wait", err)
	default:
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-called; err != nil {
		t.Fatalf("a change behind a slow holder failed: %v", err)
	}
	record, err := Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Events) != 1 {
		t.Fatalf("Events = %+v, want the one event recorded after the wait", record.Events)
	}
}
