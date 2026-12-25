package runstate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The runs whose identifier begins with the characters a check's temporary
// folder is named with are found by their records, and nothing else is.
func TestRunIDsBeginningListsOnlyTheRunsWhoseIdentifierBeginsSo(t *testing.T) {
	t.Parallel()
	store, err := NewStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	if ids, err := store.RunIDsBeginning("run-01234567"); err != nil || len(ids) != 0 {
		t.Fatalf("a store with no records: %v, %v", ids, err)
	}
	if err := os.MkdirAll(store.Root(), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"run-0123456700000000000000000000000a.json",
		"run-0123456700000000000000000000000b.json",
		"run-0123456700000000000000000000000c.lease",
		"run-1123456700000000000000000000000a.json",
		"run-01234567-not-a-run.json",
	} {
		if err := os.WriteFile(filepath.Join(store.Root(), name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := store.RunIDsBeginning("run-01234567")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"run-0123456700000000000000000000000a", "run-0123456700000000000000000000000b"}
	if !slices.Equal(ids, want) {
		t.Fatalf("RunIDsBeginning() = %v, want %v", ids, want)
	}
	if _, err := store.RunIDsBeginning(" "); err == nil {
		t.Fatal("an empty beginning was accepted")
	}
}
