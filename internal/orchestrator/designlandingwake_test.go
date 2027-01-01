package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// pageDesignBody is a design shaped as the dashboard page design was: a
// section of fixes with bold names and expected sizes.
const pageDesignBody = "# One design pass over the page\n\n" +
	"## The fixes, in order\n\n" +
	"1. **Merge queue entries and the read model's times (about 400 lines, Go).** A handed back entry counted as finished.\n" +
	"2. **One folding control, ten rows on load, one column (about 550 lines).** The heading button on every list.\n" +
	"3. Words and times on the page. The problem kind labels.\n"

// landingFixture is an architect's design landed through the pipeline, as a
// document run does, and the Lead Product Manager's recurring task last taken
// ten minutes before the trigger's clock, so whatever fires is fired by the
// landing.
type landingFixture struct {
	runs   *runstate.Store
	sweeps *runstate.SweepStore
	role   *wokenRole
}

func landPiecesDesign(t *testing.T, body string) landingFixture {
	t.Helper()
	_, _, provider, pipeline, runs := automaticFixture(t)
	original := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleArchitect {
			write := fmt.Sprintf("Written.\n%s\n{\"documents\":[{\"action\":\"create\",\"id\":\"page-pass\",\"kind\":\"design\",\"title\":\"One design pass over the page\",\"directory\":\"docs/designs\",\"body\":%q,\"reason\":\"yoyodyne-page: the design pass over the page\"}]}\n```", artifact.WriteFence, body)
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: write}, nil
		}
		return original(request)
	}
	options, _ := publicationConversation(t, pipeline, provider)
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Write the design."); err != nil {
		t.Fatal(err)
	}
	recorded, err := runs.Recorded()
	if err != nil || len(recorded) != 1 || recorded[0].Integration == nil {
		t.Fatalf("runs = %+v, %v; want the design landed", recorded, err)
	}
	sweeps := sweepStore(t)
	if _, err := sweeps.Claim(context.Background(), "report-triage", time.Hour, recurringNow.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := sweeps.Settle(context.Background(), "report-triage", ""); err != nil {
		t.Fatal(err)
	}
	return landingFixture{runs: runs, sweeps: sweeps, role: &wokenRole{answers: []scriptedTurn{{result: complete("admitted the pieces")}}}}
}

func (f landingFixture) trigger(work RecurringOpenWork, decide StartDecision) Trigger {
	return Trigger{Tasks: reportTriageTask(), Claims: f.sweeps, Reports: f.sweeps, Roles: f.role, Clock: recurringClock{},
		DesignLandings: f.runs, OpenWork: work, MayStart: decide}
}

func (f landingFixture) waiting(t *testing.T) []runstate.State {
	t.Helper()
	waiting, err := f.runs.DesignPiecesWaitingSince(recurringNow.Add(-DesignLandingWindow))
	if err != nil {
		t.Fatal(err)
	}
	return waiting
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

	f := landPiecesDesign(t, pageDesignBody)
	if waiting := f.waiting(t); len(waiting) != 1 {
		t.Fatalf("waiting = %d run(s), want the landed design's run", len(waiting))
	}
	decide := epicModeOn(t)
	if decide(maystart.Pass(maystart.RecurringPass, domain.RoleProductManager)).MayStart() {
		t.Fatal("epic mode lets her scheduled pass start, so this test proves nothing about the wake")
	}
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
		"page-pass (One design pass over the page) at docs/designs/page-pass.md, landed on main as commit ",
		"It answers yoyodyne-page.",
		"Pieces no work item matches by the document's own words:\n    - Merge queue entries and the read model's times\n    - Words and times on the page\n",
		"Pieces an item already matches:\n    - One folding control, ten rows on load, one column: yoyodyne-fold",
		"work the collected reports",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("the wake is missing %q:\n%s", want, message)
		}
	}
	if waiting := f.waiting(t); len(waiting) != 0 {
		t.Fatalf("waiting = %+v, want the landing marked once the pass completed", waiting)
	}
	recorded, err := f.runs.Recorded()
	if err != nil || len(recorded) != 1 || recorded[0].DesignPiecesWoken == nil {
		t.Fatalf("runs = %+v (%v), want the run marked as put to her", recorded, err)
	}
	crossing.Crossed(t, handoffs.DesignNamesPieces, handoffs.By(handoffs.Role(recorded[0].Document.Owner)), handoffs.Role(swept.Fired[0].Role))
	again, err := f.trigger(work, decide).Fire(context.Background())
	if err != nil || len(again.Fired) != 0 {
		t.Fatalf("second Fire() = %+v (%v), want nothing fired for a landing already put to her", again, err)
	}
}

// A design naming no pieces leaves nothing waiting and wakes nobody.
func TestALandedDesignNamingNoPiecesWakesNobody(t *testing.T) {
	t.Parallel()

	f := landPiecesDesign(t, "# A ruling\n\n## Why\n\n1. A reason, not a piece.\n")
	if waiting := f.waiting(t); len(waiting) != 0 {
		t.Fatalf("waiting = %+v, want nothing", waiting)
	}
	swept, err := f.trigger(openWork{}, nil).Fire(context.Background())
	if err != nil || len(swept.Fired) != 0 || len(f.role.messages) != 0 {
		t.Fatalf("Fire() = %+v (%v), want nothing fired", swept, err)
	}
}

// A design every piece of which already has an item still wakes her, because a
// match by wording can be wrong: the wake says every piece seems matched and
// names the items for her to confirm. An item naming the item the document
// answers, with most of a piece's words, counts as a match.
func TestALandedDesignWhosePiecesAreAdmittedStillWakesHerToConfirm(t *testing.T) {
	t.Parallel()

	f := landPiecesDesign(t, pageDesignBody)
	work := openWork{items: []beads.WorkItem{
		{ID: "yoyodyne-queue", Title: "Merge queue entries and the read model's times", Status: "closed"},
		{ID: "yoyodyne-fold", Title: "Fold every list", Description: "Fix 2 of the design answering yoyodyne-page: one folding control, ten rows when the page loads, in one column."},
		{ID: "yoyodyne-words", Title: "Words and times on the page."},
	}}
	swept, err := f.trigger(work, nil).Fire(context.Background())
	if err != nil || len(swept.Fired) != 1 || len(f.role.messages) != 1 {
		t.Fatalf("Fire() = %+v (%v), want one pass", swept, err)
	}
	message := f.role.messages[0]
	for _, want := range []string{
		"Every piece has an item that matches it by the document's own words",
		"confirm each item below covers its piece",
		"- Merge queue entries and the read model's times: yoyodyne-queue",
		"- One folding control, ten rows on load, one column: yoyodyne-fold",
		"- Words and times on the page: yoyodyne-words",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("the wake is missing %q:\n%s", want, message)
		}
	}
	if strings.Contains(message, "Pieces no work item matches") {
		t.Fatalf("the wake lists unmatched pieces where every piece matched:\n%s", message)
	}
}

// A tracker that cannot be read still wakes her, saying it could not tell and
// listing every piece; a pass that did not complete leaves the landing waiting,
// and the next is not tried within the recurring minimum.
func TestALandingWhoseMatchCannotBeToldIsSaidSoAndKeptUntilAPassCompletes(t *testing.T) {
	t.Parallel()

	f := landPiecesDesign(t, pageDesignBody)
	f.role.answers = []scriptedTurn{{err: errors.New("the provider refused")}}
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
	if waiting := f.waiting(t); len(waiting) != 1 {
		t.Fatalf("waiting = %+v, want the landing still waiting after a pass that did not complete", waiting)
	}
	again, err := f.trigger(unreadableWork{}, nil).Fire(context.Background())
	if err != nil || len(again.Fired) != 0 {
		t.Fatalf("Fire() straight after = %+v (%v), want no second pass within the recurring minimum", again, err)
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

	f := landPiecesDesign(t, pageDesignBody)
	trigger := f.trigger(openWork{}, nil)
	trigger.Tasks = map[string]config.RecurringTask{}
	swept, err := trigger.Fire(context.Background())
	if err != nil || len(swept.Fired) != 0 {
		t.Fatalf("Fire() = %+v (%v), want nothing fired", swept, err)
	}
	if waiting := f.waiting(t); len(waiting) != 1 {
		t.Fatalf("waiting = %+v, want the landing kept", waiting)
	}
}
