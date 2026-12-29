package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/beads/trackertest"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// TestClosedWorkIsTitledFromTheRealListing pins title resolution against bd
// itself rather than a fake keyed on the empty status. Most items a report or a
// sweep names have closed by the time anybody reads it, and bd's own listing
// given no status leaves closed work out, so a resolution that read that
// listing would show every one of them as not in the tracker. The item is
// closed the way the harness closes one, through the client the surfaces are
// handed, and the open one beside it is the control.
func TestClosedWorkIsTitledFromTheRealListing(t *testing.T) {
	t.Parallel()

	project := trackertest.New(t)
	client := beads.Client{Runner: execution.OSProcessRunner{}, Dir: project, Timeout: 10 * time.Minute}
	ctx := context.Background()

	finished, err := client.Create(ctx, beads.NewWorkItem{
		Title:       "Price a resumed session at what it moved by",
		Description: "Landed before the report naming it was read.",
		Type:        "task",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := client.Complete(ctx, finished.ID, "landed"); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	unfinished, err := client.Create(ctx, beads.NewWorkItem{
		Title:       "Say the provider's reset in local time",
		Description: "Still somebody's.",
		Type:        "task",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	titles, err := ReadWorkItemTitles(ctx, Sources{Tracker: client})
	if err != nil {
		t.Fatalf("ReadWorkItemTitles() error = %v", err)
	}
	if title, known := titles.Title(finished.ID); !known || title != finished.Title {
		t.Fatalf("Title(%s) = %q (known = %v), want the closed item's title %q; a closed item a report names "+
			"would read as not in the tracker", finished.ID, title, known, finished.Title)
	}
	if title, known := titles.Title(unfinished.ID); !known || title != unfinished.Title {
		t.Fatalf("Title(%s) = %q (known = %v), want the open item's title %q", unfinished.ID, title, known, unfinished.Title)
	}

	text := "Blocked on " + finished.ID + " until it landed."
	got := titles.Cite(text)
	if want := ": " + finished.Title + ")"; !strings.Contains(got, finished.ID+" (P") || !strings.Contains(got, want) {
		t.Fatalf("Cite(%q) = %q, want the closed item shown with its priority and title %q", text, got, finished.Title)
	}
	if strings.Contains(got, "not in the tracker") {
		t.Fatalf("Cite(%q) = %q, shows a closed item as not in the tracker", text, got)
	}
}
