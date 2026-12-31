package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// recordsReader reads the standing, the throughput and the spend from a state
// directory on disk, with the stores and the read model the running dashboard
// uses, so what a broken directory does here is what it does there.
type recordsReader struct {
	stubReader
	runs    *runstate.Store
	streams *runstate.StreamStore
	reports *runstate.ReportStore
	now     func() time.Time
}

func (r recordsReader) Standing(ctx context.Context) (readmodel.Standing, error) {
	return readmodel.ReadStanding(ctx, readmodel.Sources{Runs: r.runs, Reports: r.reports, Now: r.now}), nil
}

func (r recordsReader) Throughput(ctx context.Context) (readmodel.Throughput, error) {
	reading := readmodel.ReadThroughput(ctx, readmodel.ThroughputSources{Runs: r.runs, Now: r.now})
	return reading, reading.Unread()
}

func (r recordsReader) Spend(ctx context.Context) (readmodel.Spend, error) {
	reading := readmodel.ReadSpend(ctx, readmodel.SpendSources{Ledger: r.streams, Now: r.now})
	return reading, reading.Unread()
}

// With the run records made unreadable on disk after a good reading, the
// spend, the throughput, and the runs in flight are each served as they were
// last read, with that time and the failure, and the reports, whose own records
// read, are served as they are now. The summary says which of its answers are
// old. Once the records read again so does everything, and nothing is old. Then
// the reports are made unreadable in the same way: the report filed is still
// listed, as it was last read, and not among this reading's problems.
func TestSectionsKeepTheirLastGoodFiguresWhenTheRecordsOnDiskCannotBeRead(t *testing.T) {
	t.Parallel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const product domain.ProductID = "yoyodyne"
	root := t.TempDir()
	start := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)
	clock := &heldClock{at: start, asleep: make(chan struct{}), tick: make(chan bool)}
	runs, err := runstate.NewStore(root, product)
	must(err)
	streams, err := runstate.NewStreamStore(root, product)
	must(err)
	reports, err := runstate.NewReportStore(root, product)
	must(err)
	record := func(item string, status runstate.Status) string {
		id, err := runstate.NewRunID()
		must(err)
		began := start.Add(-2 * time.Hour)
		state := runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: product, RepositoryID: "yoyodyne",
			WorkItemID: item, Backend: "claude-code", Status: status, StartedAt: began, UpdatedAt: began}
		if status.Terminal() {
			state.CompletedAt = &began
		}
		must(runs.Create(state))
		event, err := execution.NewEvent(id, 1, began, execution.EventRunCompleted, "claude-code", map[string]any{"session_id": "s", "total_cost_usd": 3.5})
		must(err)
		must(runs.AppendEvent(event))
		return id
	}
	record("yoyodyne-ended", runstate.StatusSucceeded)
	going := record("yoyodyne-going", runstate.StatusRunning)

	w := serve(t, recordsReader{runs: runs, streams: streams, reports: reports, now: clock.now})
	life, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	readings := []*snapshot{w.server.standing, w.server.throughput, w.server.spend}
	for _, reading := range readings {
		reading.now, reading.sleep, reading.firstWait = clock.now, clock.sleep, time.Hour
		reading.live(life)
		reading.start()
	}
	built := func() {
		for range readings {
			<-clock.asleep
		}
	}
	again := func() {
		clock.advance(time.Minute)
		for range readings {
			clock.tick <- true
		}
		built()
	}
	get := func(path string, into any) string {
		t.Helper()
		response, body := w.get(path, bearer(w.server.Token()))
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, response.StatusCode, body)
		}
		must(json.Unmarshal([]byte(body), into))
		return body
	}
	type served struct {
		Snapshot SnapshotAge `json:"snapshot"`
		readmodel.Standing
	}
	type spent struct {
		Snapshot SnapshotAge `json:"snapshot"`
		readmodel.Spend
	}
	type done struct {
		Snapshot SnapshotAge `json:"snapshot"`
		readmodel.Throughput
	}
	// check holds the figures to what the two runs left, and each reading that
	// came from their records to the time and the failure given.
	check := func(when string, taken time.Time, failing bool, pile int) {
		t.Helper()
		var standing served
		body := get("/api/standing", &standing)
		health := standing.SectionHealth["running"]
		if len(standing.Running) != 1 || standing.Running[0].WorkItemID != "yoyodyne-going" || standing.RunningProblem != "" ||
			!health.TakenAt.Equal(taken) || health.OutOfDate() != failing {
			t.Fatalf("%s: the runs in flight: %s", when, body)
		}
		if failing && (!strings.Contains(health.Failure, "could not be read") || !health.FailedAt.Equal(clock.now())) {
			t.Fatalf("%s: the runs in flight say %+v", when, health)
		}
		if read := standing.SectionHealth["reports"]; standing.Reports.Collected != pile || read.OutOfDate() || !read.TakenAt.Equal(clock.now()) || standing.Snapshot.Failure != "" {
			t.Fatalf("%s: the reports did not keep updating: %s", when, body)
		}
		var spend spent
		body = get("/api/spend", &spend)
		if len(spend.Windows) != 2 || spend.Windows[0].CostUSD != 7 || !spend.Snapshot.TakenAt.Equal(taken) || (spend.Snapshot.Failure != "") != failing {
			t.Fatalf("%s: the spend: %s", when, body)
		}
		var throughput done
		body = get("/api/throughput", &throughput)
		if len(throughput.Windows) != 2 || throughput.Windows[1].Succeeded != 1 || !throughput.Snapshot.TakenAt.Equal(taken) || (throughput.Snapshot.Failure != "") != failing {
			t.Fatalf("%s: the throughput: %s", when, body)
		}
		var summary readmodel.OwnerSummary
		body = get("/api/summary?since=week", &summary)
		for _, answer := range []readmodel.SummaryAnswer{summary.Landed, summary.Failures, summary.Moving, summary.Cost} {
			if answer.Unread || strings.Contains(answer.Says, "out of date, read at ") != failing {
				t.Fatalf("%s: the summary's %q: %s", when, answer.Heading, body)
			}
		}
	}

	built()
	check("the first reading", start, false, 0)

	// A file where the folder of run records was: every listing of it fails.
	aside := runs.Root() + "-aside"
	must(os.Rename(runs.Root(), aside))
	must(os.WriteFile(runs.Root(), nil, 0o600))
	id, err := report.NewID()
	must(err)
	must(reports.Append(report.Report{SchemaVersion: report.SchemaVersion, ID: id, ProductID: product, RepositoryID: "yoyodyne", RunID: going,
		Role: domain.RoleDeveloper, For: domain.RoleArchitect, Severity: report.SeverityNote, Message: "filed while the runs could not be read", RecordedAt: start}))
	again()
	check("with the run records unreadable", start, true, 1)
	again()
	check("with them still unreadable", start, true, 1)

	must(os.Remove(runs.Root()))
	must(os.Rename(aside, runs.Root()))
	again()
	check("with them back", clock.now(), false, 1)

	// listed holds the list of reports to the one filed, with the time it was
	// filed, and the reports to when they were read.
	listed := func(when string, taken time.Time, failing bool) {
		t.Helper()
		var standing served
		body := get("/api/standing", &standing)
		health := standing.SectionHealth["reports"]
		if !health.TakenAt.Equal(taken) || health.OutOfDate() != failing || standing.Reports.Collected != 1 || standing.ReportsProblem != "" {
			t.Fatalf("%s: the reports say %+v: %s", when, health, body)
		}
		if len(standing.ReportGroups) != 1 || len(standing.ReportGroups[0].Entries) != 1 {
			t.Fatalf("%s: the report filed is not listed: %s", when, body)
		}
		identity := standing.ReportGroups[0].Entries[0].Identity
		entry := func(problems []readmodel.Problem) *readmodel.Problem {
			for index := range problems {
				if problems[index].Identity == identity {
					return &problems[index]
				}
			}
			return nil
		}
		current, kept := entry(standing.Problems), entry(standing.KeptReports)
		if failing {
			current, kept = kept, current
			if !strings.Contains(health.Failure, "the collected reports could not be read") || !health.FailedAt.Equal(clock.now()) {
				t.Fatalf("%s: the reports say %+v", when, health)
			}
		}
		if current == nil || kept != nil || current.Since == nil || !current.Since.Equal(start) || current.Entry.Report == nil || current.Entry.Report.ID != id {
			t.Fatalf("%s: the entry of the report filed: %s", when, body)
		}
		if running := standing.SectionHealth["running"]; running.OutOfDate() || !running.TakenAt.Equal(clock.now()) {
			t.Fatalf("%s: the runs in flight did not keep updating: %+v", when, running)
		}
	}
	read := clock.now()
	listed("with the reports read", read, false)
	must(os.Rename(reports.Path(), reports.Path()+"-aside"))
	must(os.Mkdir(reports.Path(), 0o700))
	again()
	listed("with the reports unreadable", read, true)
	again()
	listed("with them still unreadable", read, true)
	must(os.Remove(reports.Path()))
	must(os.Rename(reports.Path()+"-aside", reports.Path()))
	again()
	listed("with the reports back", clock.now(), false)
}
