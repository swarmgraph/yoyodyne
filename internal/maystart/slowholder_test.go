package maystart

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A holder slower than the five seconds this lock used to wait is waited out
// (runstate.StateLockWait), so a refusal noted behind it does not fail.
func TestARefusalWaitsOutASlowHolder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	on(t, root)
	directory := home.ProductDirectory(root, product)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(directory, refusalsLock), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	release, err := runstate.LockFile(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	start := Run(ReadyWork, outside)
	called := make(chan error, 1)
	go func() { called <- Note(root, product, start, Decide(root, product, start), at) }()
	time.Sleep(6 * time.Second)
	select {
	case err := <-called:
		t.Fatalf("the note returned while the lock was held (error %v), want it to wait", err)
	default:
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-called; err != nil {
		t.Fatalf("a note behind a slow holder failed: %v", err)
	}
	record, err := ReadRefusals(root, product)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Items) != 1 || record.Items[0].WorkItemID != outside {
		t.Fatalf("Items = %+v, want the refusal recorded after the wait", record.Items)
	}
}
