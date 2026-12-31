package runstate

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWorkItemStatesAreReadBackAsRecorded(t *testing.T) {
	t.Parallel()
	store, err := NewWorkItemStatesStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	if read, found, err := store.Read(); found || err != nil {
		t.Fatalf("Read() before any pass = %+v, %t, %v", read, found, err)
	}
	at := time.Date(2026, 12, 30, 18, 5, 0, 0, time.UTC)
	items := []WorkItemStateWas{{ID: "example-1", State: "ready", Detail: "no-slot"}, {ID: "example-2", State: "stopped", Detail: "needs-decision"}}
	for _, kept := range [][]WorkItemStateWas{items, items[1:]} {
		if err := store.Record(at, kept); err != nil {
			t.Fatal(err)
		}
		read, found, err := store.Read()
		if err != nil || !found || !read.ReadAt.Equal(at) || !reflect.DeepEqual(read.Items, kept) {
			t.Fatalf("Read() = %+v, %t, %v, want the items just kept", read, found, err)
		}
	}
	if err := os.WriteFile(store.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.Read(); found || err == nil || !strings.Contains(err.Error(), "last states") {
		t.Fatalf("a spoiled file reads as %t, %v, want an error naming it", found, err)
	}
}
