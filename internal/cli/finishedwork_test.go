package cli

// Work a role finishes in its own conversation, through the real reading and
// the real trigger (docs/designs/finished-conversation-work.md).

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// finishedListing is the tracker as finished work reads and writes it, over
// the listing a pass reads.
type finishedListing struct{ *passWorkListing }

func (l finishedListing) Show(_ context.Context, id string) (beads.WorkItem, error) {
	for _, item := range l.items {
		if item.ID == id {
			return item, nil
		}
	}
	return beads.WorkItem{}, errors.New("no such item")
}

func (l finishedListing) Update(_ context.Context, id string, change beads.WorkItemChange) (beads.WorkItem, error) {
	for i, item := range l.items {
		if item.ID == id {
			l.items[i].Notes = strings.TrimSpace(item.Notes + "\n\n" + change.AppendNotes)
			return l.items[i], nil
		}
	}
	return beads.WorkItem{}, errors.New("no such item")
}

type toldReports struct{ filed []report.Report }

func (r *toldReports) Append(filed report.Report) error {
	r.filed = append(r.filed, filed)
	return nil
}

// The check runner a watch session opens can run the check finished work waits
// on.
func TestTheWatchSessionCanCheckThatAnItemIsClosed(t *testing.T) {
	runner, err := openCheckRunner(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if check, wired := runner.Checks[followup.CheckItemClosed].(checkrun.ItemClosed); !wired || check.Items == nil {
		t.Fatalf("the check that an item is closed = %+v, want it read from the tracker", runner.Checks[followup.CheckItemClosed])
	}
}

const recoveredRun = "ex-recover"

// A development manager's pass that says, in a "left" entry, that it finished
// an item carried in its conversation records it: one note and one follow-up,
// the item judged taken and no passed-over note. Its next pass lists the item
// apart from its work to take and writes no such note; the Lead Product
// Manager's pass is handed it under its own heading with the role's reason;
// and once she sends it back, the item is back in the work to take with her
// reason said under it.
func TestFinishedConversationWorkReachesTheLeadProductManagerAndIsSentBack(t *testing.T) {
	t.Parallel()
	listing := &passWorkListing{items: []beads.WorkItem{
		{ID: recoveredRun, Title: "Recover the redeploy-stopped run", Status: "open", Priority: 0, Executor: domain.ConversationWith(domain.RoleDevelopmentManager)},
	}}
	root := t.TempDir()
	followUps, err := runstate.NewFollowUpStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 13, 8, 50, 0, 0, time.UTC)
	tracker := finishedListing{listing}
	finished := finishedWork{tracker: tracker, followUps: func() (*runstate.FollowUpStore, error) { return followUps, nil }, now: func() time.Time { return at }}
	role := &scriptedPasses{accounts: []sweep.Result{
		leaves(sweep.Left{Item: recoveredRun, Reason: "the run is recovered and its change landed", WaitsOn: sweep.LeftWaitsOnClose}),
	}}
	notes := notesByItem{}
	trigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{
			"dm-pass": {Role: domain.RoleDevelopmentManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Move the work.", MaxTurns: 1},
		},
		Claims: sweeps, Reports: sweeps, Roles: role, ItemNotes: notes, Clock: settableClock{at: &at},
		ConversationWork: sweepConversationWork{items: listing, followUps: followUps},
		FinishedWork:     finished,
	}
	fire := func() {
		t.Helper()
		if fired, err := trigger.Fire(context.Background()); err != nil || len(fired.Fired) != 1 {
			t.Fatalf("Fire() = %+v, %v", fired, err)
		}
		at = at.Add(time.Hour)
	}
	fire()
	fire()

	kept, _ := followUps.List()
	if open := finishedwork.Open(kept); len(open) != 1 || finishedwork.Item(open[0]) != recoveredRun {
		t.Fatalf("open finished follow-ups = %+v, want one for %s", open, recoveredRun)
	}
	if reason, found := finishedwork.ReasonIn(listing.items[0].Notes); !found || reason != "the run is recovered and its change landed" {
		t.Fatalf("the item's notes = %q, want the finished note with the role's reason", listing.items[0].Notes)
	}
	if len(notes[recoveredRun]) != 0 {
		t.Fatalf("a pass wrote a passed-over note on the finished item: %q", notes[recoveredRun])
	}
	recorded, _, err := sweeps.List()
	if err != nil || len(recorded) != 2 {
		t.Fatalf("passes = %d, %v", len(recorded), err)
	}
	if first := entryFor(t, recorded[0], recoveredRun); !first.Taken {
		t.Fatalf("the pass that finished it recorded %+v, want it taken", first)
	}
	if second := entryFor(t, recorded[1], recoveredRun); !second.Apart || !strings.Contains(second.HeldOutside, "waits for the Lead Product Manager to close it") {
		t.Fatalf("the next pass recorded %+v, want it listed apart as waiting to be closed", second)
	}
	if !strings.Contains(role.messages[1], apartHeading) || !strings.Contains(role.messages[1], "you recorded it finished at") ||
		!strings.Contains(role.messages[1], "one recorded finished comes back only if the Lead Product Manager sends it back") {
		t.Fatalf("the next pass was not shown the item apart:\n%s", role.messages[1])
	}

	// The Lead Product Manager's pass is handed it under its own heading.
	lead := &scriptedPasses{}
	leadTrigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{
			"pm-sweep": {Role: domain.RoleProductManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Sweep.", MaxTurns: 1},
		},
		Claims: sweeps, Reports: sweeps, Roles: lead, ItemNotes: notes, Clock: settableClock{at: &at},
		ConversationWork: sweepConversationWork{items: listing, followUps: followUps},
		FinishedWork:     finished,
	}
	if fired, err := leadTrigger.Fire(context.Background()); err != nil || len(fired.Fired) != 1 {
		t.Fatalf("Fire() = %+v, %v", fired, err)
	}
	for _, want := range []string{"## " + finishedwork.HeadingTitle + " (1)", "Recover the redeploy-stopped run (" + recoveredRun + ")", "finished by the development manager", "reason: the run is recovered and its change landed"} {
		if !strings.Contains(lead.messages[0], want) {
			t.Fatalf("the Lead Product Manager's pass does not say %q:\n%s", want, lead.messages[0])
		}
	}

	// Once she closes it, the check the watch session runs ends the follow-up,
	// the role is told, and the item leaves her heading. Reopened, it can be
	// recorded finished again.
	reports := &toldReports{}
	runner := &checkrun.Runner{Store: followUps, Tell: &checkrun.Teller{Reports: reports, ProductID: "example", RepositoryID: "example"},
		Checks: map[followup.CheckName]checkrun.Evaluator{followup.CheckItemClosed: checkrun.ItemClosed{Items: finished.tracker}}}
	if round := runner.Round(context.Background(), at); round.Ran != 1 || len(round.Passed) != 0 || len(round.Problems) != 0 {
		t.Fatalf("round over the open item = %+v, want its check run and not passed", round)
	}
	listing.items[0].Status = "closed"
	if section, err := finished.Section(context.Background()); err != nil || section != "" {
		t.Fatalf("her heading once she closed the item = %q, %v; want nothing", section, err)
	}
	at = at.Add(time.Hour)
	if round := runner.Round(context.Background(), at); len(round.Passed) != 1 || round.Told != 1 || len(round.Problems) != 0 {
		t.Fatalf("round over the closed item = %+v, want the follow-up ended and the role told", round)
	}
	if len(reports.filed) != 1 || reports.filed[0].For != domain.RoleDevelopmentManager || !strings.Contains(reports.filed[0].Message, recoveredRun+" is closed") {
		t.Fatalf("reports = %+v, want the development manager told the item is closed", reports.filed)
	}
	kept, _ = followUps.List()
	if open := finishedwork.Open(kept); len(open) != 0 {
		t.Fatalf("still open after she closed the item: %+v", open)
	}
	listing.items[0].Status = "open"
	if err := finished.Record(context.Background(), domain.RoleDevelopmentManager, recoveredRun, "finished again", "pass-again"); err != nil {
		t.Fatalf("recording the reopened item finished: %v", err)
	}

	// She sends it back; the role's next pass has it as work again, with her
	// reason.
	if _, found, err := finishedwork.SendBack(followUps, recoveredRun, "its merge has not landed on main yet", at); err != nil || !found {
		t.Fatalf("SendBack = %v, %v", found, err)
	}
	fire()
	recorded, _, _ = sweeps.List()
	if back := entryFor(t, recorded[len(recorded)-1], recoveredRun); back.Apart {
		t.Fatalf("the item sent back is still listed apart: %+v", back)
	}
	if said := role.messages[len(role.messages)-1]; !strings.Contains(said, "the Lead Product Manager sent it back") || !strings.Contains(said, "its merge has not landed on main yet") {
		t.Fatalf("the pass after the send-back was not told her reason:\n%s", said)
	}
}

type noReports struct{}

func (noReports) List() ([]report.Report, error)        { return nil, nil }
func (noReports) Handlings() ([]report.Handling, error) { return nil, nil }

type noAmendments struct{}

func (noAmendments) List() ([]amendment.Record, error) { return nil, nil }

// An item finished after her last completed pass, whose follow-up deadline is a
// day away, starts her next scheduled pass and is handed to her; while the list
// stays as it was, the pass is skipped.
func TestANewlyFinishedItemStartsTheLeadProductManagersNextScheduledPass(t *testing.T) {
	t.Parallel()
	listing := &passWorkListing{items: []beads.WorkItem{
		{ID: recoveredRun, Title: "Recover the redeploy-stopped run", Status: "open", Priority: 2, Executor: domain.ConversationWith(domain.RoleDevelopmentManager)},
	}}
	root := t.TempDir()
	followUps, err := runstate.NewFollowUpStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 13, 8, 50, 0, 0, time.UTC)
	clock := func() time.Time { return at }
	finished := finishedWork{tracker: finishedListing{listing}, followUps: func() (*runstate.FollowUpStore, error) { return followUps, nil }, now: clock}
	lead := &scriptedPasses{}
	trigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{
			"pm-sweep": {Role: domain.RoleProductManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Sweep.", MaxTurns: 1},
		},
		Claims: sweeps, Reports: sweeps, Roles: lead, ItemNotes: notesByItem{}, Clock: settableClock{at: &at},
		Pile: noReports{}, Amendments: noAmendments{}, FinishedWork: finished,
		Changes: passChanges{
			head:          func(context.Context) (string, error) { return "aaaa", nil },
			items:         listing,
			conversations: func() ([]runstate.Conversation, error) { return nil, nil },
			runs:          func() ([]runstate.State, error) { return nil, nil },
			followUps:     followUps.List,
			now:           clock,
		},
	}
	fire := func(when string, wantSkipped bool) {
		t.Helper()
		fired, err := trigger.Fire(context.Background())
		if err != nil || len(fired.Fired) != 1 || (fired.Fired[0].Skipped != "") != wantSkipped {
			t.Fatalf("%s: Fire() = %+v, %v; want skipped = %v", when, fired, err, wantSkipped)
		}
		at = at.Add(time.Hour)
	}
	fire("first pass", false)
	fire("nothing finished", true)
	if err := finished.Record(context.Background(), domain.RoleDevelopmentManager, recoveredRun, "it landed", "pass-1"); err != nil {
		t.Fatal(err)
	}
	fire("newly finished", false)
	if said := lead.messages[len(lead.messages)-1]; !strings.Contains(said, "## "+finishedwork.HeadingTitle+" (1)") {
		t.Fatalf("the pass it started was not handed the item:\n%s", said)
	}
	fire("same item still waiting", true)
}

// Where only some follow-up records can be read, her heading and the role's own
// list both say so rather than looking complete.
func TestAPartlyReadableFollowUpStoreIsSaid(t *testing.T) {
	t.Parallel()
	manager := domain.ConversationWith(domain.RoleDevelopmentManager)
	listing := &passWorkListing{items: []beads.WorkItem{
		{ID: recoveredRun, Title: "Recover the redeploy-stopped run", Status: "open", Priority: 2, Executor: manager},
		{ID: "ex-hidden", Title: "Finished in a record nobody can read", Status: "open", Priority: 2, Executor: manager},
	}}
	root := t.TempDir()
	store, err := runstate.NewFollowUpStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 13, 8, 50, 0, 0, time.UTC)
	finished := finishedWork{tracker: finishedListing{listing}, followUps: func() (*runstate.FollowUpStore, error) { return store, nil }, now: func() time.Time { return at }}
	for _, id := range []string{recoveredRun, "ex-hidden"} {
		if err := finished.Record(context.Background(), domain.RoleDevelopmentManager, id, "it landed", "pass-1"); err != nil {
			t.Fatal(err)
		}
	}
	kept, _ := store.List()
	hidden, _ := finishedwork.OpenFor(kept, "ex-hidden")
	readable, _ := finishedwork.OpenFor(kept, recoveredRun)
	spoilFollowUp(t, root, hidden.ID)

	section, err := finished.Section(context.Background())
	if err != nil || !strings.Contains(section, recoveredRun) || !strings.Contains(section, "Some follow-up records could not be read") || !strings.Contains(section, hidden.ID) {
		t.Fatalf("her heading = %q, %v; want the readable item and the unread record named", section, err)
	}
	reading, err := sweepConversationWork{items: listing, followUps: store}.Read(context.Background(), domain.RoleDevelopmentManager, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reading.Section, "Whether you recorded it finished could not be fully read") || strings.Count(reading.Section, hidden.ID) != 1 {
		t.Fatalf("the role's list does not say it once, under the item with no readable finish:\n%s", reading.Section)
	}

	// With the readable finish sent back, no item is left to list and the
	// heading's place is taken by the problem.
	if _, err := store.Close(readable.ID, followup.ClosedByOwner, "not landed", at); err != nil {
		t.Fatal(err)
	}
	if section, err := finished.Section(context.Background()); err == nil || section != "" {
		t.Fatalf("her heading = %q, %v; want the read problem", section, err)
	}
	if reading, err = (sweepConversationWork{items: listing, followUps: store}).Read(context.Background(), domain.RoleDevelopmentManager, nil, nil); err != nil ||
		!strings.Contains(reading.Section, "because: not landed Whether you recorded it finished could not be fully read") {
		t.Fatalf("the item sent back does not say both: %v\n%s", err, reading.Section)
	}
}

// spoilFollowUp makes one stored follow-up unreadable.
func spoilFollowUp(t *testing.T, root, id string) {
	t.Helper()
	spoiled := 0
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.Name() != id+".json" {
			return err
		}
		spoiled++
		return os.WriteFile(path, []byte("{"), 0o600)
	})
	if err != nil || spoiled != 1 {
		t.Fatalf("spoiled %d records of %s, %v", spoiled, id, err)
	}
}
