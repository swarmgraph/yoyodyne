package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	conflictLanded = "# Recovery\n\nThe widget spins once through internal/widget/widget.go, and nothing else moves.\n"
	conflictHeld   = "# Recovery\n\nThe widget spins once through internal/widget/widget.go, and the\nrevision adds a second turn.\n"
	conflictQuote  = "The widget spins once through internal/widget/widget.go, and nothing else moves."
)

func conflictDesign() artifact.Artifact {
	return artifact.Artifact{ID: "recovery-design", Kind: artifact.KindDesign, Title: "Recovery design", Path: "docs/designs/recovery-design.md"}
}

func TestDesignConflictRule(t *testing.T) {
	t.Parallel()

	wrapped := "The widget spins once through   internal/widget/widget.go,\nand nothing else moves."
	cases := []struct {
		name string
		item beads.WorkItem
		want bool
	}{
		{"a dropped passage quoted by an item naming the design by id", beads.WorkItem{ID: "x-1", Description: `Follow recovery-design: "` + conflictQuote + `"`}, true},
		{"curly quotes", beads.WorkItem{ID: "x-1", Design: "See recovery-design, which says “" + conflictQuote + "”"}, true},
		{"backticks", beads.WorkItem{ID: "x-1", Notes: "recovery-design says `" + conflictQuote + "`"}, true},
		{"the passage wrapped differently", beads.WorkItem{ID: "x-1", AcceptanceCriteria: `recovery-design: "` + wrapped + `"`}, true},
		{"the design named by path", beads.WorkItem{ID: "x-1", Title: `"` + conflictQuote + `" docs/designs/recovery-design.md`}, true},
		{"a passage the held copy still has", beads.WorkItem{ID: "x-1", Description: `recovery-design: "The widget spins once through internal/widget/widget.go"`}, false},
		{"an item that does not name the design", beads.WorkItem{ID: "x-1", Description: `"` + conflictQuote + `"`}, false},
		{"the id only as part of a longer word", beads.WorkItem{ID: "x-1", Description: `not-recovery-design-2 says "` + conflictQuote + `"`}, false},
		{"a short quotation", beads.WorkItem{ID: "x-1", Description: `recovery-design: "nothing else"`}, false},
		{"no quotation", beads.WorkItem{ID: "x-1", Description: "recovery-design says nothing else moves"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := designConflicts(conflictDesign(), conflictLanded, conflictHeld, []beads.WorkItem{tc.item})
			if _, found := got["x-1"]; found != tc.want {
				t.Fatalf("designConflicts() = %v, want conflict %v", got, tc.want)
			}
		})
	}
	if got := designConflicts(conflictDesign(), "", conflictHeld, []beads.WorkItem{{ID: "x-1", Description: `recovery-design: "` + conflictQuote + `"`}}); len(got) != 0 {
		t.Fatalf("a design that has not landed conflicts with %v", got)
	}
}

// The quoted sentence is still in the held copy, word for word, however the
// item cut it, the design wrapped or stressed it, or other marks stand near it;
// the same quotation of a sentence the held copy drops is still a conflict.
func TestAQuotedSentenceTheRevisionStillHoldsIsNotReported(t *testing.T) {
	t.Parallel()

	const sentence = "Every maintenance pass tries again and clears the line once the process is gone."
	const around = "It is named in `yoyo status`.\n\n%s A named process lists `internal/widget/widget.go`.\n"
	landed := fmt.Sprintf(around, sentence)
	cases := []struct{ name, held, quote string }{
		{"whole", sentence, `"` + sentence + `"`},
		{"cut short at the end", sentence, `"Every maintenance pass tries again and clears..."`},
		{"cut in the middle", sentence, `"Every maintenance pass tries … the line once the process is gone."`},
		{"wrapped in the design", strings.ReplaceAll(sentence, " again and ", " again\nand "), `"` + sentence + `"`},
		{"stressed in the design", "**Every maintenance pass** tries _again_ and clears the `line` once the process is gone.", `"` + sentence + `"`},
		{"stressed in the item", sentence, `"Every **maintenance pass** tries again and clears the line once the process is gone."`},
		{"after an unpaired mark", sentence, `a 5" gap, then "` + sentence + `"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []beads.WorkItem{{ID: "x-1", Description: "recovery-design says " + tc.quote}}
			if got := designConflicts(conflictDesign(), landed, fmt.Sprintf(around, tc.held)+"More.\n", items); len(got) != 0 {
				t.Errorf("a sentence still in the revision is reported: %v", got)
			}
			if got := designConflicts(conflictDesign(), landed, fmt.Sprintf(around, "It is gone."), items); len(got) != 1 {
				t.Errorf("a sentence the revision drops is not reported")
			}
		})
	}
}

// A code block's marks once paired with the code marks after it, so the design's
// own words between two code spans were read as quoted, and a revision changing
// any of them was reported by the words that had not changed.
func TestTextBetweenTwoQuotationsIsNotAQuotation(t *testing.T) {
	t.Parallel()

	const between = "\n\nEvery maintenance pass tries again and clears the line once the process is gone. "
	copied := "recovery-design:\n\n```text\nnot stopped: permission refused\n```" + between + "The search belongs to `internal/execution`, the package the adapters use, and `internal/orchestrator`."
	held := strings.Replace(copied, "The search belongs", "A process in use is left. The search belongs", 1)
	held = strings.Replace(held, "the package the adapters use", "the one package the adapters use", 1)
	if got := designConflicts(conflictDesign(), copied, held, []beads.WorkItem{{ID: "x-1", Description: copied}}); len(got) != 0 {
		t.Fatalf("designConflicts() = %v, want none", got)
	}
}

// A long passage is shown by the words the revision dropped, not by an opening
// it still holds.
func TestALongDroppedPassageIsShownByWhatWasDropped(t *testing.T) {
	t.Parallel()

	opening := strings.TrimSpace(strings.Repeat("The widget is turned by hand. ", 12))
	landed := opening + " Then it is oiled twice. " + strings.Repeat("It rests. ", 30)
	got := designConflicts(conflictDesign(), landed, opening+" Then it is left dry.",
		[]beads.WorkItem{{ID: "x-1", Description: `recovery-design: "` + strings.TrimSpace(landed) + `"`}})
	if shown := got["x-1"]; !strings.Contains(shown, "it is oiled twice") || len(shown) > maxConflictPassage+6 {
		t.Fatalf("shown = %q, want the dropped words within the limit", shown)
	}
}

// copiedDocument is the note the harness leaves on an item a document answers.
func copiedDocument(id, body string) string {
	return runstate.RulingNoteOpening + id + " (" + id + ", document document-3.1) by the architect in conversation chat-a, after turn 3.\n\nReason: it answers the item.\n\nIt is finished and sent for publication.\n\n# " + id + "\n\n" + body
}

func TestWhatOnlyACopiedDocumentHoldsIsNotQuotedByTheItem(t *testing.T) {
	t.Parallel()

	const (
		name     = "`internal/widget/examples.js`"
		roleNote = "Noted by the Lead Product Manager in conversation chat-b, after turn 9.\n\n"
		landed   = "The panel is drawn from " + name + ".\n"
		held     = "The panel is drawn from the run records.\n"
	)
	same := copiedDocument("recovery-design", landed)
	other := copiedDocument("other-design", "This replaces recovery-design, and "+name+" is removed.\n\n"+strings.Repeat("More of the design.\n", 900))
	quoting := roleNote + "recovery-design names " + name + ", which this relies on."
	plain := roleNote + "Nothing here quotes the design."

	var several []string
	for range 25 {
		several = append(several, other, plain, same)
	}
	cases := []struct {
		name  string
		item  beads.WorkItem
		notes []string
		want  bool
	}{
		{"a copy of the same design", beads.WorkItem{}, []string{plain, same}, false},
		{"a copy of a different design", beads.WorkItem{}, []string{other}, false},
		{"several copies in long notes", beads.WorkItem{}, several, false},
		{"several copies and a role's note", beads.WorkItem{}, append(slices.Clone(several), quoting, other), true},
		{"a copy and the item's own text", beads.WorkItem{Description: "Read " + name}, []string{same}, true},
	}
	for _, tc := range cases {
		for _, recorded := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, boundaries recorded %v", tc.name, recorded), func(t *testing.T) {
				t.Parallel()
				item := tc.item
				item.ID = "x-1"
				item.Notes = strings.Join(tc.notes, "\n")
				if recorded {
					var framed []string
					for _, note := range tc.notes {
						framed = append(framed, beads.FrameNote(note))
					}
					item.FramedNotes = strings.Join(framed, "\n")
				}
				if len(tc.notes) > 20 && len(item.Notes) < 408_000 {
					t.Fatalf("the notes are %d bytes, shorter than the longest seen", len(item.Notes))
				}
				got := designConflicts(conflictDesign(), landed, held, []beads.WorkItem{item})
				if _, found := got["x-1"]; found != tc.want {
					t.Fatalf("designConflicts() = %v, want conflict %v", got, tc.want)
				}
			})
		}
	}
}

// conflictTracker is the pipeline's tracker with the listing a tracker that
// can list unfinished work has.
type conflictTracker struct {
	WorkTracker
	items []beads.WorkItem
	err   error
}

func (c conflictTracker) ListUnfinished(context.Context) ([]beads.WorkItem, error) {
	return c.items, c.err
}

// conflictReports keeps what is filed and reads it back, as the report store does.
type conflictReports struct {
	mu    sync.Mutex
	kept  []report.Report
	fails bool
}

func (c *conflictReports) Append(r report.Report) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fails {
		return errors.New("the pile is full")
	}
	c.kept = append(c.kept, r)
	return nil
}

func (c *conflictReports) List() ([]report.Report, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]report.Report(nil), c.kept...), nil
}

func (c *conflictReports) all() []report.Report {
	kept, _ := c.List()
	return kept
}

func admittedItem() beads.WorkItem {
	return beads.WorkItem{ID: "yoyodyne-admitted.1", Title: "Spin the widget once", Status: "open",
		Description: `Implement recovery-design exactly as it says: "` + conflictQuote + `"`}
}

// requireTwoReports checks the pair a conflict files, one for each role.
func requireTwoReports(t *testing.T, kept []report.Report, document runstate.DocumentPublication) {
	t.Helper()
	if len(kept) != 2 {
		t.Fatalf("reports = %+v, want two", kept)
	}
	var got []domain.AgentRole
	for _, r := range kept {
		got = append(got, r.For)
		if r.Severity != report.SeverityWarning || r.Role != report.HarnessReporter || r.WorkItemID != "yoyodyne-admitted.1" {
			t.Errorf("report = %+v; want a harness warning about the item", r)
		}
		for _, want := range []string{landedDesign, "Recovery design", "yoyodyne-admitted.1", "Spin the widget once", "(document " + document.WriteID + ")", "nothing else moves", "One of them has to change"} {
			if !strings.Contains(r.Message, want) {
				t.Errorf("report says %q, want it to say %q", r.Message, want)
			}
		}
		if err := r.Validate(); err != nil {
			t.Errorf("report is invalid: %v", err)
		}
	}
	if got[0] != domain.RoleArchitect || got[1] != domain.RoleProductManager {
		t.Fatalf("reports are for %v, want the architect and the Lead Product Manager", got)
	}
}

// A revision that drops wording an admitted item quotes is reported to both
// roles while the revision itself still lands.
func TestARevisionDroppingWhatAnAdmittedItemQuotesIsReportedToBothRoles(t *testing.T) {
	t.Parallel()

	f := newCompanionFixture(t)
	first := f.confirm(t, designWrite(artifact.WriteCreate, firstBody), "document-1.1", 1)
	if delivery, err := f.pipeline.PublishDocument(context.Background(), first); err != nil || !delivery.Landed {
		t.Fatalf("PublishDocument() = %+v, %v; want it landed", delivery, err)
	}
	reports := &conflictReports{}
	f.pipeline.Reports = reports
	f.pipeline.Tracker = conflictTracker{WorkTracker: f.pipeline.Tracker, items: []beads.WorkItem{admittedItem()}}

	revision := f.confirm(t, designWrite(artifact.WriteRevise, revisedBody), "document-2.1", 2)
	delivery, err := f.pipeline.PublishDocument(context.Background(), revision)
	if err != nil || !delivery.Landed {
		t.Fatalf("PublishDocument(revision) = %+v, %v; the check must not stop the landing", delivery, err)
	}
	requireTwoReports(t, reports.all(), revision)
}

// A document the intake hold keeps from starting is checked and reported, and
// offering it again files nothing more.
func TestAnIntakeHeldDesignIsCheckedAndReportedOnce(t *testing.T) {
	t.Parallel()

	f := newCompanionFixture(t)
	first := f.confirm(t, designWrite(artifact.WriteCreate, firstBody), "document-1.1", 1)
	if delivery, err := f.pipeline.PublishDocument(context.Background(), first); err != nil || !delivery.Landed {
		t.Fatalf("PublishDocument() = %+v, %v; want it landed", delivery, err)
	}
	revision := f.confirm(t, designWrite(artifact.WriteRevise, revisedBody), "document-2.1", 2)

	intake := newIntakeHoldStore(t)
	if _, err := intake.Hold(runstate.IntakeHolderOperator, "the queue is heading somewhere wrong", time.Now()); err != nil {
		t.Fatalf("Hold() error = %v", err)
	}
	reports := &conflictReports{}
	held := f.pipeline
	held.Intake = intake
	held.Reports = reports
	held.Tracker = conflictTracker{WorkTracker: f.pipeline.Tracker, items: []beads.WorkItem{admittedItem()}}
	for range 2 {
		delivery, _ := held.PublishDocument(context.Background(), revision)
		if delivery.Landed {
			t.Fatalf("delivery = %+v; the intake hold should have kept the document from landing", delivery)
		}
	}
	requireTwoReports(t, reports.all(), revision)

	// A later revision is another handoff and is reported again.
	later := f.confirm(t, designWrite(artifact.WriteRevise, revisedBody+"\nMore.\n"), "document-3.1", 3)
	held.PublishDocument(context.Background(), later)
	if got := len(reports.all()); got != 4 {
		t.Fatalf("reports = %d, want four after a second handoff", got)
	}
}

// A landing that keeps the wording the item quotes, an item that does not name
// the design, a tracker that cannot list, and a pile that cannot be written
// each file nothing and change nothing.
func TestARevisionNoItemDisagreesWithFilesNoReport(t *testing.T) {
	t.Parallel()

	f := newCompanionFixture(t)
	first := f.confirm(t, designWrite(artifact.WriteCreate, firstBody), "document-1.1", 1)
	if delivery, err := f.pipeline.PublishDocument(context.Background(), first); err != nil || !delivery.Landed {
		t.Fatalf("PublishDocument() = %+v, %v; want it landed", delivery, err)
	}
	reports := &conflictReports{}
	f.pipeline.Reports = reports
	kept := admittedItem()
	kept.Description = `recovery-design: "The widget spins once through internal/widget/widget.go"`
	unnamed := admittedItem()
	unnamed.Description = `"` + conflictQuote + `"`
	f.pipeline.Tracker = conflictTracker{WorkTracker: f.pipeline.Tracker, items: []beads.WorkItem{kept, unnamed}}

	revision := f.confirm(t, designWrite(artifact.WriteRevise, revisedBody), "document-2.1", 2)
	if delivery, err := f.pipeline.PublishDocument(context.Background(), revision); err != nil || !delivery.Landed {
		t.Fatalf("PublishDocument(revision) = %+v, %v; want it landed", delivery, err)
	}
	if got := reports.all(); len(got) != 0 {
		t.Fatalf("reports = %+v, want none", got)
	}
}
