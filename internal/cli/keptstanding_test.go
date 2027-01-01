package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// countedStanding is a kept picture whose builds are counted and whose clock a
// test moves. Building the picture is what reads every run record, so a count
// that rises on an idle pull is an idle pull reading every run record again.
type countedStanding struct {
	kept   *keptStanding
	builds int
	at     time.Time
}

func newCountedStanding() *countedStanding {
	c := &countedStanding{at: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	c.kept = &keptStanding{
		now: func() time.Time { return c.at },
		read: func(context.Context, readmodel.Sources) readmodel.Standing {
			c.builds++
			return readmodel.Standing{Epics: &readmodel.Epics{}}
		},
	}
	return c
}

// pull is one pull of the epic events: a new pull, then the picture they read.
func (c *countedStanding) pull(key string) {
	c.kept.pulled()
	c.kept.forEvents(context.Background(), "", key)
}

func (c *countedStanding) want(t *testing.T, builds int, after string) {
	t.Helper()
	if c.builds != builds {
		t.Fatalf("after %s the picture was built %d times, want %d", after, c.builds, builds)
	}
}

func TestTheEpicEventsBuildThePictureOnceOverIdlePulls(t *testing.T) {
	t.Parallel()
	c := newCountedStanding()
	for range 10 {
		c.pull("same")
		c.at = c.at.Add(20 * time.Second)
	}
	c.want(t, 1, "ten idle pulls within five minutes")
}

func TestTheEpicEventsBuildThePictureAgainAfterFiveMinutes(t *testing.T) {
	t.Parallel()
	c := newCountedStanding()
	c.pull("same")
	c.at = c.at.Add(keptStandingFor - time.Second)
	c.pull("same")
	c.want(t, 1, "a pull just under five minutes later")
	c.at = c.at.Add(time.Second)
	c.pull("same")
	c.want(t, 2, "a pull five minutes after the picture was built")
}

func TestTheEpicEventsBuildThePictureAgainAfterARunOrPassEnded(t *testing.T) {
	t.Parallel()
	c := newCountedStanding()
	c.pull("same")
	c.kept.ended()
	c.pull("same")
	c.want(t, 2, "a run or pass ended between two pulls")
	c.pull("same")
	c.want(t, 2, "the pull after that")
}

func TestANewSchedulerBuildsThePictureAtItsFirstPull(t *testing.T) {
	t.Parallel()
	first := newCountedStanding()
	first.pull("same")
	restarted := newCountedStanding()
	restarted.pull("same")
	restarted.want(t, 1, "the first pull of a new scheduler")
}

// A report filed, or one handled, changes the key the picture is kept under, and
// so does a change to the named epics.
func TestTheEpicEventsBuildThePictureAgainWhenReportsOrNamedEpicsChange(t *testing.T) {
	t.Parallel()
	stateRoot := t.TempDir()
	product := domain.ProductID("kept-product")
	operator, err := epicscope.ForOperator(stateRoot, product)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"}, at)
	if err != nil {
		t.Fatal(err)
	}
	filed := report.Report{ID: "report-0123456789abcdef0123456789abcdef"}
	handled := report.Handling{ReportID: filed.ID, RecordedAt: at}

	c := newCountedStanding()
	c.pull(standingKey(started.Record, nil, nil))
	c.pull(standingKey(started.Record, nil, nil))
	c.want(t, 1, "two pulls with nothing changed")
	c.pull(standingKey(started.Record, []report.Report{filed}, nil))
	c.want(t, 2, "a report filed between two pulls")
	c.pull(standingKey(started.Record, []report.Report{filed}, []report.Handling{handled}))
	c.want(t, 3, "a report handled between two pulls")

	added, err := operator.Add("yoyodyne-ep", "yoyodyne-ep.2", at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	c.pull(standingKey(added, []report.Report{filed}, []report.Handling{handled}))
	c.want(t, 4, "a member added to a named epic between two pulls")
	ended, err := operator.End("yoyodyne-ep", "done", at.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	c.pull(standingKey(ended, []report.Report{filed}, []report.Handling{handled}))
	c.want(t, 5, "an epic ended between two pulls")
	c.pull(standingKey(ended, []report.Report{filed}, []report.Handling{handled}))
	c.want(t, 5, "a pull with nothing changed since")
}

// One pull never builds the picture twice: the check of the whole epic reads the
// one the events built at the same pull, and the events the one the check built.
func TestOnePullBuildsThePictureOnceForTheEventsAndTheCheck(t *testing.T) {
	t.Parallel()
	c := newCountedStanding()
	c.pull("same")
	c.kept.forCheck(context.Background(), "", "same")
	c.want(t, 1, "the check reading at the pull the events built it")

	c.kept.pulled()
	c.kept.forCheck(context.Background(), "", "same")
	c.want(t, 2, "the check reading at a later pull")
	c.kept.forEvents(context.Background(), "", "same")
	c.want(t, 2, "the events reading at the pull the check built it")
}

// Through the epic events themselves: ten idle pulls build the picture once, and
// a report filed between two of them builds it again.
func TestIdlePullsOfTheEpicEventsDoNotReadEveryRunRecordAgain(t *testing.T) {
	t.Parallel()
	stateRoot := t.TempDir()
	product := domain.ProductID("kept-product")
	operator, err := epicscope.ForOperator(stateRoot, product)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	reports, err := runstate.NewReportStore(stateRoot, product)
	if err != nil {
		t.Fatal(err)
	}
	c := newCountedStanding()
	wakes := epicWakes{parts: components{config: config.Config{Product: config.Product{ID: product, RepositoryID: "kept-repository"}}, stateRoot: stateRoot, reports: reports, kept: c.kept}}
	pull := func() {
		t.Helper()
		c.kept.pulled()
		if owed, err := wakes.Owed(context.Background()); err != nil || !owed.On {
			t.Fatalf("Owed() = %+v, %v; want epic mode on and no error", owed, err)
		}
		c.at = c.at.Add(30 * time.Second)
	}
	for range 10 {
		pull()
	}
	c.want(t, 1, "ten idle pulls of the epic events")

	if err := reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion,
		ID:            "report-0123456789abcdef0123456789abcdef",
		Role:          "developer",
		Agent:         "developer",
		RunID:         "run-0123456789abcdef0123456789abcdef",
		WorkItemID:    "yoyodyne-ep.1",
		ProductID:     product,
		RepositoryID:  "kept-repository",
		Severity:      report.SeverityCritical,
		Message:       "something a role has to look at",
		RecordedAt:    time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	pull()
	c.want(t, 2, "a report filed between two pulls")
	pull()
	c.want(t, 2, "the idle pull after it")
}

// A project with a pass an epic event can start and a reviewer to check a whole
// epic, so a pull wires both the epic events and the check of the whole epic.
const configWithEpicReaders = validConfig + `  manager:
    role: development-manager
    backend: claude-code
    model: opus
  reviewer:
    role: reviewer
    backend: claude-code
    model: opus
recurring_tasks:
  manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    prompt: Sweep what waits on you.
`

// Through the scheduler's own wiring: each pull the session's scheduler opens
// hands the one kept picture to the epic events and to the check of the whole
// epic, so a second idle pull reads no run record again, and the scheduler's
// Ended reaches it. A pull opened with none keeps nothing, as
// every command that is not the scheduler does.
func TestEveryPullTheSchedulerOpensSharesOneKeptPicture(t *testing.T) {
	// Not parallel: the state root the components read is set here.
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, configWithEpicReaders)
	parts, err := buildComponents(configPath)
	if err != nil {
		t.Fatal(err)
	}
	operator, err := epicscope.ForOperator(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"}, time.Now()); err != nil {
		t.Fatal(err)
	}

	c := newCountedStanding()
	scheduler := keptScheduler(configPath, io.Discard, c.kept)
	pull := func() {
		t.Helper()
		opened, err := scheduler.Open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		trigger, wired := opened.Recurring.(*orchestrator.Trigger)
		if !wired {
			t.Fatalf("the pull's recurring schedule is %T, want the orchestrator's trigger", opened.Recurring)
		}
		wakes, wired := trigger.EpicWakes.(epicWakes)
		if !wired || wakes.parts.kept != c.kept {
			t.Fatalf("the pull's epic events are not handed the kept picture: %T", trigger.EpicWakes)
		}
		checks, wired := opened.EpicChecks.(epicChecks)
		if !wired || checks.parts.kept != c.kept {
			t.Fatalf("the pull's check of the whole epic is not handed the kept picture: %T", opened.EpicChecks)
		}
		if owed, err := trigger.EpicWakes.Owed(context.Background()); err != nil || !owed.On {
			t.Fatalf("Owed() = %+v, %v; want epic mode on and no error", owed, err)
		}
		c.at = c.at.Add(30 * time.Second)
	}
	pull()
	pull()
	pull()
	c.want(t, 1, "three idle pulls the scheduler opened")
	// A run or pass the session started ending reaches the kept picture through
	// the scheduler's own Ended, so the next pull builds it again.
	scheduler.Ended()
	pull()
	c.want(t, 2, "the pull after a run or pass of the session ended")

	unkept, err := openPull(configPath, io.Discard, nil)
	if err != nil {
		t.Fatal(err)
	}
	if wakes := unkept.Recurring.(*orchestrator.Trigger).EpicWakes.(epicWakes); wakes.parts.kept != nil {
		t.Fatal("a pull opened with no kept picture was handed one")
	}
}

// epicItems is a tracker holding a named epic and its one member, which is ready.
type epicItems struct{}

func (epicItems) List(_ context.Context, status string) ([]beads.WorkItem, error) {
	if status != "" && status != "open" {
		return nil, nil
	}
	return []beads.WorkItem{{ID: "yoyodyne-ep", Title: "An epic", Status: "open"}, {ID: "yoyodyne-ep.1", Title: "A member", Status: "open"}}, nil
}

func (epicItems) Ready(context.Context) ([]beads.WorkItem, error) {
	return []beads.WorkItem{{ID: "yoyodyne-ep.1", Title: "A member", Status: "open"}}, nil
}

// Through the scheduler's own wiring, over a cost log of a few megabytes: the
// check for due passes builds its picture again and decodes only the line added
// since, the spending on that line stops the epic's next new start at once, with
// no check in between, and status, read afresh, shows the same cost and limit.
func TestTheSecondCheckForDuePassesReadsOnlyWhatWasAddedToTheCostLog(t *testing.T) {
	// Not parallel: the state root the components read is set here.
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, configWithEpicReaders)
	parts, err := buildComponents(configPath)
	if err != nil {
		t.Fatal(err)
	}
	product := parts.config.Product.ID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	operator, err := epicscope.ForOperator(parts.stateRoot, product)
	must(err)
	named := time.Now().Add(-time.Hour)
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"}, named)
	must(err)
	_, err = operator.SetBudget("yoyodyne-ep", 5, named.Add(time.Minute))
	must(err)
	progress, err := epicprogress.Open(parts.stateRoot, product)
	must(err)
	judgment, err := runstate.NewBranchReviewID()
	must(err)
	_, err = progress.CallWhileOpen(epicprogress.Of(started.Epic), judgment, epicprogress.JudgmentFor+"whether a piece joins", nil, func() (string, error) { return "inside", nil })
	must(err)
	spends, err := runstate.NewSpendStore(parts.stateRoot, product)
	must(err)
	judged := func(usd float64, session string) runstate.Spend {
		return runstate.Spend{
			SchemaVersion: runstate.SpendSchemaVersion, ProductID: product, At: time.Now().UTC(), Role: "reviewer", Phase: runstate.SpendPhaseReview,
			Classification: runstate.SpendKnown, AmountUSD: usd, AccountAlias: "default", ConfigRevision: "cfg-0123456789ab",
			BranchReviewID: judgment, SessionID: session, Backend: "claude-code",
		}
	}
	must(spends.Append(judged(2, "session-1")))
	// The rest of the log is other work's calls, written as one block.
	other := judged(1, "session-other")
	other.Role, other.Phase, other.BranchReviewID, other.ConversationID = "product-manager", runstate.SpendPhaseConversation, "", "chat-0123456789abcdef0123456789abcdef"
	line, err := json.Marshal(other)
	must(err)
	log, err := os.OpenFile(spends.Path(), os.O_WRONLY|os.O_APPEND, 0o600)
	must(err)
	_, err = log.Write(bytes.Repeat(append(line, '\n'), costLogTestBytes/len(line)))
	must(errors.Join(err, log.Close()))
	size := func() int64 {
		t.Helper()
		info, err := os.Stat(spends.Path())
		must(err)
		return info.Size()
	}

	kept := newKeptStanding(io.Discard)
	var picture readmodel.Standing
	kept.read = func(ctx context.Context, sources readmodel.Sources) readmodel.Standing {
		sources.Tracker = epicItems{}
		picture = readmodel.ReadStanding(ctx, sources)
		return picture
	}
	scheduler := keptScheduler(configPath, io.Discard, kept)
	check := func() (decoded int64) {
		t.Helper()
		before := kept.readings.SpendBytesDecoded()
		pull, err := scheduler.Open(context.Background())
		must(err)
		if owed, err := pull.Recurring.(*orchestrator.Trigger).EpicWakes.Owed(context.Background()); err != nil || !owed.On {
			t.Fatalf("Owed() = %+v, %v; want epic mode on and no error", owed, err)
		}
		return kept.readings.SpendBytesDecoded() - before
	}
	status := func(want float64) readmodel.EpicStanding {
		t.Helper()
		sources := standingSources(configPath)
		sources.Tracker = epicItems{}
		epics := readmodel.ReadStanding(context.Background(), sources).Epics
		if epics == nil || len(epics.Open) != 1 || epics.Open[0].Cost == nil {
			t.Fatalf("status reads the epics as %+v", epics)
		}
		if cost := epics.Open[0].Cost; cost.KnownUSD != want || cost.Budget == nil || cost.Budget.LimitUSD != 5 {
			t.Fatalf("status shows %+v, want $%.2f of a limit of $5.00", cost, want)
		}
		return epics.Open[0].EpicStanding
	}
	start := maystart.Run(maystart.ReadyWork, "yoyodyne-ep.1")

	check()
	if cost := picture.Epics.Open[0].Cost; cost == nil || cost.KnownUSD != 2 {
		t.Fatalf("the first check read the cost as %+v, want $2.00", cost)
	}
	status(2)
	if decision := maystart.Decide(parts.stateRoot, product, start); !decision.MayStart() {
		t.Fatalf("below its limit the epic's member may not start: %+v", decision)
	}

	before := size()
	must(spends.Append(judged(3, "session-2")))
	if decision := maystart.Decide(parts.stateRoot, product, start); decision.MayStart() || !decision.ByBudget {
		t.Fatalf("straight after the spending that reached the limit the start is %+v, want refused by the budget", decision)
	}
	scheduler.Ended()
	if decoded, added := check(), size()-before; decoded != added {
		t.Fatalf("the second check decoded %d bytes of a cost log of %d, want only the %d added", decoded, size(), added)
	}
	shown, read := status(5), picture.Epics.Open[0].EpicStanding
	if !reflect.DeepEqual(read.Cost, shown.Cost) || read.State != shown.State || !reflect.DeepEqual(read.HeldByBudget, shown.HeldByBudget) || read.HeldByBudget == nil {
		t.Fatalf("the check read the epic as %+v, want it as status shows it, %+v", read, shown)
	}
	scheduler.Ended()
	if decoded := check(); decoded != 0 {
		t.Fatalf("a check with nothing spent since decoded %d bytes, want none", decoded)
	}
}

// costLogTestBytes is about how long the cost log of the test above is.
const costLogTestBytes = 4 << 20
