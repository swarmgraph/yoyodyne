package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pageDesign is a design shaped as the dashboard page design was: a section of
// fixes with bold names and expected sizes, and other lists around it that are
// not pieces.
const pageDesign = `---
id: page-pass
kind: design
title: One design pass over the page
---
# One design pass over the page

## What is wrong

- **Not a piece.** The tiles repeat the sections.

## The fixes, in order

Each is sized to the work item size rule.

1. **Merge queue entries and the read model's times (about 400 lines, Go).** A handed back entry counted as finished.
2. **One folding control, ten rows on load, one column (about 550 lines).** The heading button on every list.
   - an indented detail line, not a piece
3. Words and times on the page. The problem kind labels.

` + "```" + `
1. **Inside a code block.** Not a piece.
` + "```" + `

## How to tell the work is done

1. Not a piece either.
`

func TestBuildPiecesReadsTheSectionOfPiecesInTheDocumentsOwnWords(t *testing.T) {
	t.Parallel()

	got := BuildPieces(pageDesign)
	want := []string{
		"Merge queue entries and the read model's times",
		"One folding control, ten rows on load, one column",
		"Words and times on the page",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("BuildPieces() = %q, want %q", got, want)
	}
	numbered := "## 7. Build pieces, for the Lead Product Manager to admit\n\n- The overlap list: worked out from the records.\n### A sub-heading stays inside\n- A second piece\n## Next\n- outside\n"
	if got := BuildPieces(numbered); !slices.Equal(got, []string{"The overlap list", "A second piece"}) {
		t.Fatalf("BuildPieces(numbered heading) = %q", got)
	}
	for _, none := range []string{"# Title\n\n## Why\n\n1. A reason, not a piece.\n", "## Which cause explains it, and what fixes it\n\n1. Not a piece.\n", ""} {
		if got := BuildPieces(none); len(got) != 0 {
			t.Fatalf("BuildPieces(%q) = %q, want no pieces", none, got)
		}
	}
}

// landingFixture is a run store that keeps the record of landed designs, a
// sweep store, and the Lead Product Manager's recurring task already taken this
// hour, so whatever fires is fired by the landing.
type landingFixture struct {
	runs   *runstate.Store
	sweeps *runstate.SweepStore
	role   *wokenRole
	root   string
}

func newLandingFixture(t *testing.T) landingFixture {
	t.Helper()
	root := t.TempDir()
	runs, err := runstate.NewStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	sweeps := sweepStore(t)
	claimed(t, sweeps, "report-triage")
	return landingFixture{runs: runs, sweeps: sweeps, role: &wokenRole{answers: []scriptedTurn{{result: complete("admitted the pieces")}}}, root: root}
}

func (f landingFixture) trigger(work RecurringOpenWork, decide StartDecision) Trigger {
	return Trigger{Tasks: reportTriageTask(), Claims: f.sweeps, Reports: f.sweeps, Roles: f.role, Clock: recurringClock{},
		DesignLandings: f.runs.DesignLandings(), OpenWork: work, MayStart: decide}
}

func landedDocument(owner domain.AgentRole, content, before string) runstate.DocumentPublication {
	return runstate.DocumentPublication{
		WriteID: "document-12.1",
		Owner:   owner,
		Answers: []string{"yoyodyne-page"},
		Candidate: artifact.ConfirmedDocument{
			Artifact: artifact.Artifact{ID: "page-pass", Title: "One design pass over the page", Path: "docs/designs/page-pass.md"},
			Content:  content,
			Before:   before,
		},
	}
}

func (f landingFixture) land(t *testing.T, document runstate.DocumentPublication) {
	t.Helper()
	recordDesignLanding(context.Background(), f.runs, document, "on main as commit abc123 through run run-1.", recurringNow.Add(-time.Minute))
}

func (f landingFixture) pending(t *testing.T) []runstate.DesignLanding {
	t.Helper()
	record, _, err := f.runs.DesignLandings().Load()
	if err != nil {
		t.Fatal(err)
	}
	return record.Pending
}

// epicModeOn opens an epic in a state root of its own and answers starts as
// the harness would with it open.
func epicModeOn(t *testing.T) StartDecision {
	t.Helper()
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Members: []string{"yoyodyne-ep.1"}}, baseTime); err != nil {
		t.Fatal(err)
	}
	return func(start maystart.Start) maystart.Decision { return maystart.Decide(root, "yoyodyne", start) }
}

// An architect's design that lands naming pieces wakes the Lead Product
// Manager's next pass with epic mode on, naming the document, the item it
// answers, and which pieces have no item, and wakes her for it once.
func TestALandedDesignNamingPiecesWakesTheLeadProductManagerWhileEpicModeIsOn(t *testing.T) {
	t.Parallel()

	f := newLandingFixture(t)
	decide := epicModeOn(t)
	if decide(maystart.Pass(maystart.RecurringPass, domain.RoleProductManager)).MayStart() {
		t.Fatal("epic mode lets her scheduled pass start, so this test proves nothing about the wake")
	}
	f.land(t, landedDocument(domain.RoleArchitect, pageDesign, ""))
	work := openWork{items: []beads.WorkItem{
		{ID: "yoyodyne-page", Title: "Design the page", Description: "Merge queue entries and the read model's times are wrong."},
		{ID: "yoyodyne-fold", Title: "One folding control, ten rows on load, one column", Status: "open"},
		{ID: "yoyodyne-other", Title: "Something else entirely"},
	}}

	swept, err := f.trigger(work, decide).Fire(context.Background())
	if err != nil {
		t.Fatalf("Fire() error = %v", err)
	}
	if len(swept.Fired) != 1 || swept.Fired[0].Task != "report-triage" || len(f.role.messages) != 1 {
		t.Fatalf("Fire() = %+v with %d message(s), want her task fired once for the landing", swept, len(f.role.messages))
	}
	message := f.role.messages[0]
	for _, want := range []string{
		"landed on the target branch naming pieces to build",
		"page-pass (One design pass over the page) at docs/designs/page-pass.md, landed on main as commit abc123 through run run-1",
		"It answers yoyodyne-page.",
		"- Merge queue entries and the read model's times\n",
		"- Words and times on the page\n",
		"Pieces an item already matches:\n    - One folding control, ten rows on load, one column: yoyodyne-fold",
		"work the collected reports",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("the wake is missing %q:\n%s", want, message)
		}
	}
	if pending := f.pending(t); len(pending) != 0 {
		t.Fatalf("pending = %+v, want the landing settled once the pass completed", pending)
	}
	again, err := f.trigger(work, decide).Fire(context.Background())
	if err != nil || len(again.Fired) != 0 {
		t.Fatalf("second Fire() = %+v (%v), want nothing fired for a landing already put to her", again, err)
	}
	// The same landing reported again, as the queue's account of it would be,
	// wakes nobody.
	f.land(t, landedDocument(domain.RoleArchitect, pageDesign, ""))
	if pending := f.pending(t); len(pending) != 0 {
		t.Fatalf("pending = %+v, want a landing already put to her not recorded again", pending)
	}
}

// A design naming no pieces, a revision whose pieces its earlier revision named,
// and a document of another role wake nobody.
func TestALandedDesignNamingNoNewPiecesWakesNobody(t *testing.T) {
	t.Parallel()

	f := newLandingFixture(t)
	f.land(t, landedDocument(domain.RoleArchitect, "# A ruling\n\n## Why\n\n1. A reason.\n", ""))
	f.land(t, landedDocument(domain.RoleArchitect, pageDesign+"\nA later paragraph.\n", pageDesign))
	f.land(t, landedDocument(domain.RoleProductManager, pageDesign, ""))
	if pending := f.pending(t); len(pending) != 0 {
		t.Fatalf("pending = %+v, want nothing recorded", pending)
	}
	swept, err := f.trigger(openWork{}, nil).Fire(context.Background())
	if err != nil || len(swept.Fired) != 0 || len(f.role.messages) != 0 {
		t.Fatalf("Fire() = %+v (%v), want nothing fired", swept, err)
	}
}

// A design every piece of which already has an item is settled without a pass,
// because there is nothing for her to admit; an item naming the document, or
// the item it answers, with most of a piece's words counts as one.
func TestALandedDesignWhosePiecesAreAdmittedWakesNobody(t *testing.T) {
	t.Parallel()

	f := newLandingFixture(t)
	f.land(t, landedDocument(domain.RoleArchitect, pageDesign, ""))
	work := openWork{items: []beads.WorkItem{
		{ID: "yoyodyne-queue", Title: "Merge queue entries and the read model's times", Status: "closed"},
		{ID: "yoyodyne-fold", Title: "Fold every list", Description: "Fix 2 of page-pass: one folding control, ten rows when the page loads, in one column."},
		{ID: "yoyodyne-words", Title: "Fix 3: the words and times shown on the page", Description: "Named by the design answering yoyodyne-page."},
	}}
	swept, err := f.trigger(work, nil).Fire(context.Background())
	if err != nil || len(swept.Fired) != 0 || len(f.role.messages) != 0 {
		t.Fatalf("Fire() = %+v (%v), want no pass for pieces all admitted", swept, err)
	}
	record, _, err := f.runs.DesignLandings().Load()
	if err != nil || len(record.Pending) != 0 || record.Delivered["document-12.1"].IsZero() {
		t.Fatalf("record = %+v (%v), want the landing settled as delivered", record, err)
	}
}

// A tracker that cannot be read still wakes her, saying it could not tell and
// listing every piece; a pass that did not complete leaves the landing waiting.
func TestALandingWhoseMatchCannotBeToldIsSaidSoAndKeptUntilAPassCompletes(t *testing.T) {
	t.Parallel()

	f := newLandingFixture(t)
	f.role.answers = []scriptedTurn{{err: errors.New("the provider refused")}}
	f.land(t, landedDocument(domain.RoleArchitect, pageDesign, ""))
	swept, err := f.trigger(unreadableWork{}, nil).Fire(context.Background())
	if err != nil {
		t.Fatalf("Fire() error = %v", err)
	}
	if len(swept.Fired) != 1 || len(f.role.messages) != 1 {
		t.Fatalf("Fire() = %+v, want one pass", swept)
	}
	message := f.role.messages[0]
	for _, want := range []string{"could not tell which of its pieces already have an admitted item", "the tracker is busy", "- One folding control, ten rows on load, one column\n"} {
		if !strings.Contains(message, want) {
			t.Fatalf("the wake is missing %q:\n%s", want, message)
		}
	}
	if pending := f.pending(t); len(pending) != 1 {
		t.Fatalf("pending = %+v, want the landing still waiting after a pass that did not complete", pending)
	}
}

type unreadableWork struct{}

func (unreadableWork) List(context.Context, string) ([]beads.WorkItem, error) {
	return nil, errors.New("the tracker is busy")
}

// Without a recurring task of the Lead Product Manager's nothing is woken, and
// the landing waits rather than being dropped.
func TestALandingWaitsWhereTheLeadProductManagerHasNoTask(t *testing.T) {
	t.Parallel()

	f := newLandingFixture(t)
	f.land(t, landedDocument(domain.RoleArchitect, pageDesign, ""))
	trigger := f.trigger(openWork{}, nil)
	trigger.Tasks = map[string]config.RecurringTask{}
	swept, err := trigger.Fire(context.Background())
	if err != nil || len(swept.Fired) != 0 {
		t.Fatalf("Fire() = %+v (%v), want nothing fired", swept, err)
	}
	if pending := f.pending(t); len(pending) != 1 {
		t.Fatalf("pending = %+v, want the landing kept", pending)
	}
}
