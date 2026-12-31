package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type listedWork struct {
	items  []beads.WorkItem
	err    error
	listed int
}

func (l *listedWork) List(context.Context, string) ([]beads.WorkItem, error) {
	l.listed++
	return l.items, l.err
}

// Only the named document's waiting changes are compared with the open work,
// and the tracker is listed only where one waits.
func TestWaitingOverlapsAreTheNamedDocumentsAlone(t *testing.T) {
	t.Parallel()

	writes := func() []runstate.PendingWrite {
		return []runstate.PendingWrite{
			{ID: "document-1.1", Artifact: "lending", Action: "revise", Answers: []string{"example-1"}},
			{ID: "document-2.1", Artifact: "queue", Action: "revise", Answers: []string{"example-2"}},
		}
	}
	tracker := &listedWork{items: []beads.WorkItem{
		{ID: "example-1", Title: "Lend a ladder", Status: "open"}, {ID: "example-2", Title: "Keep a queue", Status: "open"}}}
	found, err := waitingOverlaps(context.Background(), "lending", writes(), tracker)
	want := readmodel.WaitingOverlaps{Waiting: 1, Work: []readmodel.OverlappedWork{{ID: "example-1", Title: "Lend a ladder", Why: "the document names this item"}},
		Changes: []readmodel.WaitingChange{{ID: "document-1.1", WriteID: "document-1.1", Action: "revise"}}}
	if err != nil || !reflect.DeepEqual(found, want) {
		t.Fatalf("waitingOverlaps() = %#v, %v", found, err)
	}
	if none, err := waitingOverlaps(context.Background(), "fees", writes(), tracker); err != nil || none.Waiting != 0 || tracker.listed != 1 {
		t.Fatalf("nothing waits: %#v, %v, the tracker listed %d times", none, err, tracker.listed)
	}
	if locked, err := waitingOverlaps(context.Background(), "queue", writes(), &listedWork{err: errors.New("locked")}); err == nil || locked.Waiting != 1 {
		t.Fatalf("an unreadable tracker: %#v, %v", locked, err)
	}
}

// What waits is the writes themselves and the proposed changes no waiting write
// already carries, whether or not one says what it affects.
func TestWaitingChangesComeFromWritesAndProposals(t *testing.T) {
	t.Parallel()

	account := &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: "p1.1"}}}
	write := runstate.PendingWrite{ID: "document-1.1", Artifact: "lending", Action: "revise", DocumentKind: "design", Impact: account, Carries: []string{"amendment-1"}}
	found, err := waitingOverlaps(context.Background(), "lending", []runstate.PendingWrite{write}, &listedWork{err: errors.New("locked")})
	if err == nil || len(found.Changes) != 1 || found.Changes[0].WriteID != "document-1.1" || found.Changes[0].By != "architect" {
		t.Fatalf("waitingOverlaps() = %+v, %v", found, err)
	}
	var records []amendment.Record
	for _, proposal := range []amendment.Proposal{
		{ID: "amendment-1", Artifact: "lending", Impact: account}, {ID: "amendment-2", Artifact: "lending", Role: domain.RoleDeveloper, Impact: account},
		{ID: "amendment-3", Artifact: "queue", Impact: account}, {ID: "amendment-4", Artifact: "lending", Role: domain.RoleProductManager, Change: "say ten days", Why: "the operator asked"},
	} {
		records = append(records, amendment.Record{Proposal: &proposal})
	}
	if changes := proposedChanges("lending", records, []runstate.PendingWrite{write}); len(changes) != 2 || changes[0].By != "developer" || changes[0].WriteID != "" ||
		changes[1].ID != "amendment-4" || changes[1].Text != "say ten days" || changes[1].Why != "the operator asked" {
		t.Fatalf("proposedChanges() = %+v", changes)
	}
}

// The listing of titles the impact panel asks for takes its turn at the tracker
// as a page's reading, so a person's message goes ahead of it. The bd here
// answers with no items and notes the tickets it finds in the line, whose names
// say what each call is for.
func TestTheImpactPanelsTitlesAreReadAsAPageReading(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	t.Setenv("BEADS_DIR", "")
	configPath := writeProjectConfig(t, portableConfig)
	parts, err := buildComponents(configPath)
	if err != nil {
		t.Fatalf("buildComponents() error = %v", err)
	}
	store := filepath.Join(parts.repository, ".beads")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "metadata.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	noted := filepath.Join(bin, "tickets")
	script := "#!/bin/sh\nls '" + filepath.Join(store, "yoyodyne-writes", "turns") + "' >> '" + noted + "'\necho '[]'\n"
	if err := os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if _, err := (dashboardReader{configPath: configPath}).WorkItemTitles(context.Background()); err != nil {
		t.Fatalf("WorkItemTitles() error = %v", err)
	}
	listed, err := os.ReadFile(noted)
	if err != nil {
		t.Fatal(err)
	}
	tickets := strings.Fields(string(listed))
	if len(tickets) == 0 {
		t.Fatal("the listing took no turn at the tracker")
	}
	for _, ticket := range tickets {
		if !strings.HasSuffix(ticket, "-page.turn") {
			t.Errorf("ticket %q does not say it is a page's reading", ticket)
		}
	}
}
