package cli

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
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
