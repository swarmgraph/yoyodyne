package epicprogress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The epics' progress is a record several builds share
// (docs/decisions/records-shared-across-builds.md): an older build steps over a
// field a newer build added when it only decides, and keeps it when it saves.

// olderProgress is the epics' progress as a build from before a correction's
// closed field reads it: the same record, read and saved through the same
// shared reader, with a type that has no Closed.
type olderProgress struct {
	SchemaVersion int          `json:"schema_version"`
	ProductID     string       `json:"product_id"`
	Entries       []olderEntry `json:"entries"`
}

type olderEntry struct {
	WorkItemID string       `json:"work_item_id"`
	NamedAt    time.Time    `json:"named_at"`
	BegunAt    time.Time    `json:"begun_at"`
	Checks     []olderCheck `json:"checks,omitempty"`
}

func (e olderEntry) RecordKey() string {
	return Naming{WorkItemID: e.WorkItemID, NamedAt: e.NamedAt}.RecordKey()
}

type olderCheck struct {
	ID     string           `json:"id"`
	Commit string           `json:"commit"`
	Found  string           `json:"found"`
	At     time.Time        `json:"at"`
	Owed   *olderCorrection `json:"owed,omitempty"`
}

func (c olderCheck) RecordKey() string { return c.ID }

type olderCorrection struct {
	Missing string    `json:"missing"`
	At      time.Time `json:"at"`
	Piece   string    `json:"piece,omitempty"`
	Noted   bool      `json:"noted,omitempty"`
}

// withClosed writes the progress of naming a with one check owing a correction
// whose first piece was closed and replaced, as this build writes it.
func withClosed(t *testing.T) (root string, a Naming) {
	t.Helper()
	root, a, _ = twoNamed(t)
	must(t, storeAt(t, root).Begin(a))
	at := namedAt.Add(time.Hour)
	progress := view(t, root).progress
	progress.Entries[0].Checks = []Check{{ID: "check-1", Commit: "abc", Found: FoundNotMet, At: at,
		Owed: &Correction{Missing: "the dashboard's page", At: at, Piece: "yoyodyne-second", Closed: []string{"yoyodyne-first"}}}}
	pinned, err := runstate.PinStateRoot(filepath.Dir(pathOf(root, progressName)))
	must(t, err)
	defer pinned.Close()
	kept, err := progressKind.Load(pathOf(root, progressName), nil, &Progress{})
	must(t, err)
	must(t, write(pinned, progressName, kept, progress, func(p Progress) error { return p.validate(product) }))
	return root, a
}

func TestAnOlderBuildSavingTheProgressKeepsACorrectionsClosedPieces(t *testing.T) {
	t.Parallel()
	root, a := withClosed(t)
	path := pathOf(root, progressName)
	encoded, err := os.ReadFile(path)
	must(t, err)

	// The older build reads to write, changes what it knows, adds a check, and
	// saves.
	var older olderProgress
	kept, err := progressKind.Load(path, encoded, &older)
	must(t, err)
	older.Entries[0].Checks[0].Owed.Noted = true
	older.Entries[0].Checks = append(older.Entries[0].Checks, olderCheck{ID: "check-2", Commit: "def", Found: FoundAllMet, At: namedAt.Add(2 * time.Hour)})
	saved, err := kept.Save(older)
	must(t, err)
	must(t, os.WriteFile(path, saved, 0o600))

	found := entry(t, root, a)
	if len(found.Checks) != 2 || found.Checks[0].Owed == nil || !found.Checks[0].Owed.Noted {
		t.Fatalf("the older build's own change was not saved: %+v", found.Checks)
	}
	if got := found.Checks[0].Owed.Closed; !slices.Equal(got, []string{"yoyodyne-first"}) {
		t.Fatalf("the correction's closed pieces are %v after an older build saved the progress, want them kept:\n%s", got, saved)
	}
}

func TestTheStoresOwnSaveKeepsFieldsThisBuildDoesNotKnow(t *testing.T) {
	t.Parallel()
	root, a := withClosed(t)
	path := pathOf(root, progressName)
	var record map[string]any
	encoded, err := os.ReadFile(path)
	must(t, err)
	must(t, json.Unmarshal(encoded, &record))
	record["added_at_the_top"] = "top"
	entries := record["entries"].([]any)
	first := entries[0].(map[string]any)
	first["added_in_an_entry"] = "entry"
	first["checks"].([]any)[0].(map[string]any)["owed"].(map[string]any)["added_in_a_correction"] = []any{"x"}
	newer, err := json.Marshal(record)
	must(t, err)
	must(t, os.WriteFile(path, newer, 0o600))

	// A read that only decides takes it, and changes nothing.
	if _, err := Read(root, product, epicscope.Record{}); err != nil {
		t.Fatalf("a read that only decides refused a newer build's field: %v", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(newer) {
		t.Fatal("a read that only decides wrote the file")
	}
	// This build's own writes keep every field it does not know.
	store := storeAt(t, root)
	must(t, store.Join(epicA, joins(piece)))
	must(t, store.Begin(Naming{WorkItemID: epicB, NamedAt: namedAt}))
	after := contents(t, root, progressName)
	for _, field := range []string{`"added_at_the_top": "top"`, `"added_in_an_entry": "entry"`, `"added_in_a_correction"`, `"closed"`} {
		if !strings.Contains(after, field) {
			t.Errorf("the save lost %s:\n%s", field, after)
		}
	}
	if !entry(t, root, a).Has(piece) {
		t.Fatal("the join was not written")
	}
}
