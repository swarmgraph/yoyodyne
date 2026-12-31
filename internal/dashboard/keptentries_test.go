package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// sourcesReader reads the standing alone from what it is given.
type sourcesReader struct {
	stubReader
	sources readmodel.Sources
}

func (r sourcesReader) Standing(ctx context.Context) (readmodel.Standing, error) {
	return readmodel.ReadStanding(ctx, r.sources), nil
}

type nothingPaused struct{}

func (nothingPaused) Held() (runstate.OperatorHold, bool, error) {
	return runstate.OperatorHold{}, false, nil
}

// listedItems is a tracker that lists its items, or cannot while unread is
// there on disk.
type listedItems struct {
	items  []beads.WorkItem
	unread string
}

func (l listedItems) List(context.Context, string) ([]beads.WorkItem, error) {
	if _, err := os.Stat(l.unread); err == nil {
		return nil, errors.New("the tracker did not answer")
	}
	return l.items, nil
}

func (l listedItems) Ready(ctx context.Context) ([]beads.WorkItem, error) { return l.List(ctx, "") }

// What waits on you, the program managers and the open epics are each made
// from many records. With the conversations unreadable on disk after a good
// reading, the document waiting on the operator is still listed with when it
// was last read, apart from what this reading found; with the record of the
// epics unreadable, the epics are still shown; with a lane report unreadable,
// that program manager's row is still there. Everything is current again once
// the records are.
func TestEntriesAreKeptWhenTheRecordTheyComeFromCannotBeReadOnDisk(t *testing.T) {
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
	conversations, err := runstate.NewConversationStore(root, product)
	must(err)
	reports, err := runstate.NewReportStore(root, product)
	must(err)
	amendments, err := runstate.NewAmendmentStore(root, product)
	must(err)
	directives, err := runstate.NewDirectiveStore(root, product)
	must(err)
	intake, err := runstate.NewIntakeHoldStore(root, product)
	must(err)
	sweeps, err := runstate.NewSweepStore(root, product)
	must(err)
	sessions, err := runstate.NewWatchStore(root, product)
	must(err)
	refusals, err := runstate.NewUsageLimitStore(root, product)
	must(err)
	lanes, err := runstate.NewLaneReportStore(root, product, readmodel.CheckLaneReportMover)
	must(err)
	written := start.Add(-3 * time.Hour)
	chat, err := runstate.NewConversationID()
	must(err)
	must(conversations.Save(runstate.Conversation{SchemaVersion: runstate.ConversationSchemaVersion, ConversationID: chat, ProductID: product,
		RepositoryID: "yoyodyne", Agent: "product-manager", Role: domain.RoleProductManager, Backend: domain.BackendClaudeCode, StartedAt: written, UpdatedAt: written, Turns: 4, ProviderModel: "opus",
		PendingWrites: []runstate.PendingWrite{{ID: "document-4.1", Turn: 4, WrittenAt: written, Action: "create", Artifact: "v2-goals", Kind: "goals",
			Title: "V2 goals", Directory: "docs/product", Body: "# Goals", Reason: "the operator asked for the next goals"}}}))
	_, err = lanes.Write(context.Background(), runstate.LaneReport{ProductID: product, Agent: "factory-pgm",
		Report: runstate.LaneReportContent{Summary: "The lane is moving.", Remaining: []string{}, Blockers: []runstate.LaneReportBlocker{}},
		Stamp:  runstate.LaneReportStamp{ConversationID: chat, Turn: 1}, RecordedAt: written})
	must(err)
	operator, err := epicscope.ForOperator(root, product)
	must(err)
	_, err = operator.Start(epicscope.Naming{Epic: "yoyodyne-epic", From: "the terminal", Members: []string{"yoyodyne-piece"}}, written)
	must(err)
	trackerDown := filepath.Join(root, "tracker-down")
	tracker := listedItems{unread: trackerDown, items: []beads.WorkItem{
		{ID: "yoyodyne-epic", Title: "The epic", Status: "open", IssueType: "epic"},
		{ID: "yoyodyne-piece", Title: "Its piece", Status: "open", IssueType: "task"},
	}}

	w := serve(t, sourcesReader{sources: readmodel.Sources{Runs: runs, Conversations: conversations, Reports: reports, Amendments: amendments,
		Directives: directives, IntakeHolds: intake, OperatorHolds: nothingPaused{}, Sessions: sessions, UsageLimits: refusals, Sweeps: sweeps, Passes: sweeps, LaneReports: lanes, Tracker: tracker,
		ProgramManagers: []readmodel.ProgramManagerInstance{{Agent: "factory-pgm", Lane: "factory"}}, Epics: readmodel.NewEpicRecords(root, product), Now: clock.now}})
	life, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	reading := w.server.standing
	reading.now, reading.sleep, reading.firstWait = clock.now, clock.sleep, time.Hour
	reading.live(life)
	reading.start()
	<-clock.asleep
	again := func() {
		clock.advance(time.Minute)
		clock.tick <- true
		<-clock.asleep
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
	// shown holds the document, the epic and the program manager to when each
	// was last read: now, where the record it comes from still reads.
	shown := func(when string, document, epics, card, manager time.Time) {
		t.Helper()
		now := clock.now()
		var standing readmodel.Standing
		body := get("/api/standing", &standing)
		const identity = "document-approval"
		listed, kept := 0, 0
		for _, problem := range standing.Problems {
			if strings.Contains(problem.Identity, identity) {
				listed++
			}
		}
		for _, problem := range standing.KeptProblems {
			if strings.Contains(problem.Identity, identity) && problem.Group == readmodel.BlockedYours && problem.Listed != nil && problem.LastReadAt.Equal(document) && problem.Since != nil && problem.Since.Equal(written) {
				kept++
			}
		}
		if current := document.Equal(now); (current && (listed != 1 || kept != 0)) || (!current && (listed != 0 || kept != 1)) {
			t.Fatalf("%s: the document waiting is listed %d times and kept %d times: %s", when, listed, kept, body)
		}
		if health := standing.SectionHealth["needs_human"]; !document.Equal(now) && (!health.Partly || !health.TakenAt.Equal(document) || !health.FailedAt.Equal(now) || !strings.Contains(health.Failure, "could not be read")) {
			t.Fatalf("%s: what waits says %+v", when, health)
		}
		if standing.Epics == nil || standing.Epics.Mode != epicscope.ModeEpic || len(standing.Epics.Open) != 1 || standing.Epics.Open[0].OpenMembers != 1 {
			t.Fatalf("%s: the open epics: %s", when, body)
		}
		health := standing.SectionHealth["epics"]
		if !epics.Equal(now) && (!health.OutOfDate() || health.Partly || !health.TakenAt.Equal(epics)) {
			t.Fatalf("%s: the epics say %+v", when, health)
		}
		if read := standing.Epics.Open[0].LastReadAt; card.Equal(now) != (read == nil) && epics.Equal(now) || read != nil && !read.Equal(card) {
			t.Fatalf("%s: the epic's card was read at %v, not %v", when, read, card)
		}
		if len(standing.ProgramManagers) != 1 || standing.ProgramManagers[0].ReportWrittenAt == nil || !standing.ProgramManagers[0].ReportWrittenAt.Equal(written) {
			t.Fatalf("%s: the program manager's row: %s", when, body)
		}
		if read := standing.ProgramManagers[0].LastReadAt; manager.Equal(now) != (read == nil) || read != nil && !read.Equal(manager) {
			t.Fatalf("%s: the program manager's row was read at %v, not %v: %s", when, read, manager, standing.ProgramManagersProblem)
		}
		if health := standing.SectionHealth["program_managers"]; !manager.Equal(now) && (!health.Partly || !health.TakenAt.Equal(manager)) {
			t.Fatalf("%s: the program managers say %+v", when, health)
		}
		var summary readmodel.OwnerSummary
		body = get("/api/summary?since=week", &summary)
		if !strings.Contains(body, "v2-goals") && !strings.Contains(body, "V2 goals") {
			t.Fatalf("%s: the summary does not name the document: %s", when, body)
		}
	}
	// broken puts a folder where a record was, or a file where a folder was, for
	// two readings, and then puts the record back.
	broken := func(path string, check func(read time.Time)) {
		t.Helper()
		read := clock.now()
		was, err := os.Stat(path)
		must(err)
		must(os.Rename(path, path+"-aside"))
		if was.IsDir() {
			must(os.WriteFile(path, nil, 0o600))
		} else {
			must(os.Mkdir(path, 0o700))
		}
		for range 2 {
			again()
			check(read)
		}
		must(os.Remove(path))
		must(os.Rename(path+"-aside", path))
		again()
		now := clock.now()
		shown("with "+filepath.Base(path)+" back", now, now, now, now)
	}

	shown("the first reading", start, start, start, start)
	broken(conversations.Root(), func(read time.Time) {
		now := clock.now()
		// Where the epic stands is worked out from the conversations as well.
		shown("with the conversations unreadable", read, now, read, read)
	})
	epicRecord, err := filepath.Glob(filepath.Join(root, "projects", string(product), "*", "epic-scope.json"))
	must(err)
	if len(epicRecord) == 0 {
		epicRecord, err = filepath.Glob(filepath.Join(root, "projects", string(product), "epic-scope.json"))
		must(err)
	}
	if len(epicRecord) != 1 {
		t.Fatalf("the record of the epics is at %v", epicRecord)
	}
	broken(epicRecord[0], func(read time.Time) {
		now := clock.now()
		shown("with the record of the epics unreadable", now, read, read, now)
	})
	broken(lanes.ReportPath("factory-pgm"), func(read time.Time) {
		now := clock.now()
		shown("with the lane report unreadable", now, now, now, read)
	})
	read := clock.now()
	must(os.WriteFile(trackerDown, nil, 0o600))
	again()
	shown("with the tracker not answering", clock.now(), clock.now(), read, read)
}
