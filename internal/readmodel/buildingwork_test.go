package readmodel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// The labels, the tree and the filter by state on the documents page all use
// the mark worked out, not the value the header holds, and a document due only
// for its mark is not held by epic mode and says nothing of a check.
func TestTheFilterByStateUsesTheMarkWorkedOut(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	day := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(filepath.Join(repository, "docs/designs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "docs/designs/queue.md"), []byte("---\nid: queue\nbuilt: proposed\n---\n# The queue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	designDocumentsGit(t, repository, day, "add", "-A")
	designDocumentsGit(t, repository, day, "commit", "-q", "-m", "design")
	designDocumentsGit(t, repository, day.Add(time.Hour), "commit", "-q", "--allow-empty", "-m", "yoyodyne: yoyodyne-a1 Order the queue")
	head := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}

	world := &deliveryWorld{
		items: []beads.WorkItem{
			{ID: "yoyodyne-a1", Title: "Order the queue", Status: "closed", CreatedAt: day, ClosedAt: day.Add(2 * time.Hour), Notes: "Builds document: queue at revision 0"},
			{ID: "yoyodyne-a2", Title: "Something else", Status: "open", Notes: "Builds no document"},
		},
		merges: []doccoverage.Merge{{Commit: doccoverage.Commit{ID: head, At: day.Add(time.Hour)}, Subject: "yoyodyne: yoyodyne-a1 Order the queue"}},
	}
	work, err := ReadBuildingWork(context.Background(), head, world.records())
	if err != nil || len(work) != 1 || len(work["queue"]) != 1 || work["queue"][0].Unfinished || len(work["queue"][0].Landed) != 1 {
		t.Fatalf("work = %+v, %v", work, err)
	}
	documents, err := doccoverage.WorkOutMarks(context.Background(), git, []doccoverage.Document{{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Built: "proposed", Revised: day}}, head, doccoverage.MarkRecords{Builds: work})
	if err != nil {
		t.Fatal(err)
	}
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents: func() ([]doccoverage.Document, error) { return documents, nil }, Git: git, Tree: true,
		Scope: func(context.Context) (maystart.Scope, error) { return maystart.Scope{On: true}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if partly, planned := FilterDocuments(reading, "partly-built"), FilterDocuments(reading, "planned"); !slices.Equal(partly.Matches, []string{"queue"}) || len(planned.Matches) != 0 {
		t.Fatalf("partly built %v, planned %v; want the queue only among the partly built, though its header says proposed", partly.Matches, planned.Matches)
	}
	if len(reading.Documents) != 1 {
		t.Fatalf("documents = %+v", reading.Documents)
	}
	if due := reading.Documents[0]; due.Built != "partly built" || due.HeldSays != "" || !due.WorkableNow || due.CodeState != "" || !strings.Contains(due.MarkQuestion, "has to be read from the code") {
		t.Fatalf("due = %+v", due)
	}

	// A record that cannot be read leaves no landing out unsaid.
	world.mergeErr = errors.New("no such commit")
	if _, err := ReadBuildingWork(context.Background(), head, world.records()); err == nil || !strings.Contains(err.Error(), "no such commit") {
		t.Fatalf("error = %v", err)
	}
}
