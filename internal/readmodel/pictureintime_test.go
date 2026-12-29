//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package readmodel

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// slowBD is a bd every call of which takes ten seconds, over the items it
// holds. It notes the readings that were not a person's.
type slowBD struct {
	items map[string]string
	mu    sync.Mutex
	pages []string
}

func (s *slowBD) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	time.Sleep(10 * time.Second)
	if command.Args[0] == "show" {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "[" + s.items["calc-1"] + "]"}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := strings.Join(command.Args, " ")
	s.pages = append(s.pages, asked)
	_, named, byID := strings.Cut(asked, "--id=")
	var rows []string
	for id, row := range s.items {
		closed := strings.Contains(row, `"status":"closed"`)
		switch {
		case byID && !slices.Contains(strings.Split(named, ","), id),
			!byID && command.Args[0] == "list" && closed != strings.Contains(asked, "--status=closed"),
			command.Args[0] == "ready" && !strings.Contains(row, `"status":"open"`):
			continue
		}
		rows = append(rows, row)
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "[" + strings.Join(rows, ",") + "]"}, nil
}

// slowRow is one item as bd lists it, under parent where it has one.
func slowRow(id, status, parent string) string {
	edges := ""
	if parent != "" {
		edges = fmt.Sprintf(`,"dependencies":[{"issue_id":%q,"depends_on_id":%q,"type":"parent-child"}]`, id, parent)
	}
	return fmt.Sprintf(`{"id":%q,"title":"The work %s","status":%q%s}`, id, id, status, edges)
}

// The standing is finished within its two minutes though every tracker reading
// takes ten seconds and readings for a person's turn never stop arriving. It
// makes the most tracker readings a standing makes: what is ready, the
// unfinished items, and the closed items changed since they were last listed.
// Two stopped runs' items stand held on the development manager's decisions to
// wait, one on work that has closed and one on an item five levels above it.
// What those waits need is read from the same listings and asks nothing more;
// each level of parents was once a reading of its own. The clock is the test's, so the seconds are real ones and nothing waits.
//
// It is made as the dashboard makes it, and as Slack does, whose client says its
// readings refresh pages where the dashboard says so of the whole picture.
func TestAStandingFinishesInItsTimeWhileATrackerIsSlowAndPeopleAreWriting(t *testing.T) {
	for _, surface := range []struct {
		name   string
		client beads.Client
		ctx    context.Context
	}{
		{"the dashboard", beads.Client{}, beads.ForPageRefresh(context.Background())},
		{"Slack", beads.Client{RefreshesPages: true}, context.Background()},
	} {
		t.Run(surface.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, ".beads"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".beads", "config.yaml"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			state := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				readings, err := runstate.NewTrackerReadingStore(state, "calc")
				if err != nil {
					t.Fatal(err)
				}
				// A whole listing kept from three minutes ago: old enough that the
				// closed items are asked for again beside the unfinished ones.
				if _, err := readings.Share(context.Background(), 0, func(*runstate.TrackerReading) (runstate.TrackerReading, bool) {
					return runstate.TrackerReading{WholeAt: time.Now(), ClosedAt: time.Now()}, true
				}); err != nil {
					t.Fatal(err)
				}
				time.Sleep(3 * time.Minute)

				bd := &slowBD{items: map[string]string{
					"calc-1":       slowRow("calc-1", "open", ""),
					"calc-over":    slowRow("calc-over", "blocked", ""),
					"calc-done":    slowRow("calc-done", "closed", ""),
					"calc-e":       slowRow("calc-e", "open", ""),
					"calc-e.1":     slowRow("calc-e.1", "open", "calc-e"),
					"calc-e.1.1":   slowRow("calc-e.1.1", "open", "calc-e.1"),
					"calc-e.1.1.1": slowRow("calc-e.1.1.1", "open", "calc-e.1.1"),
					"calc-e.1.1.2": slowRow("calc-e.1.1.2", "open", "calc-e.1.1.1"),
					"calc-under":   slowRow("calc-under", "blocked", "calc-e.1.1.2"),
				}}
				stopped := time.Now().Add(-time.Hour)
				over, under := preservedRun("run-over", "calc-over", stopped), preservedRun("run-under", "calc-under", stopped)
				waiting := func(run runstate.State, on string) runstate.TriageCounters {
					return runstate.TriageCounters{WorkItemID: run.WorkItemID, Decisions: []runstate.TriageDecision{
						{Decision: runstate.TriageDecisionWait, RunID: run.RunID, DecidedAt: stopped.Add(time.Minute), WaitsOn: on},
					}}
				}
				sources := Sources{
					Stoppages: fakeStoppages{runs: []runstate.State{over, under}},
					Decisions: recordedDecisions{"calc-over": waiting(over, "calc-done"), "calc-under": waiting(under, "calc-e")},
				}
				client := surface.client
				client.Runner, client.Binary, client.Dir = bd, "bd-test", dir
				busy, stop := context.WithCancel(beads.ForPersonsTurn(context.Background()))
				var people sync.WaitGroup
				for range 2 {
					people.Go(func() {
						for busy.Err() == nil {
							if _, err := client.Show(context.WithoutCancel(busy), "calc-1"); err != nil {
								t.Errorf("a person's reading: %v", err)
								return
							}
						}
					})
				}
				time.Sleep(time.Second)

				sources.Tracker, sources.TrackerReadings, sources.TrackerTimeout = client, readings, beads.DefaultTimeout
				started := time.Now()
				ctx, cancel := context.WithTimeout(surface.ctx, StandingDeadline)
				defer cancel()
				standing := ReadStanding(ctx, sources)
				took := time.Since(started)
				if listing := standing.TrackerListing; ctx.Err() != nil || listing == nil || listing.Failure != "" {
					t.Errorf("the standing was not finished in %s: it took %s, over the listing %+v", StandingDeadline, took, listing)
				}
				stop()
				people.Wait()
				said := map[string]string{}
				for _, refused := range standing.NotStartable {
					said[refused.WorkItemID] = refused.Reason
				}
				if !strings.Contains(said["calc-over"], "that wait is over") || !strings.Contains(said["calc-under"], "that wait can never end") {
					t.Errorf("the held items read %q, want one wait over and one that can never end", said)
				}
				if len(bd.pages) != 3 {
					t.Errorf("the standing made %d tracker readings, want the 3 it makes at most: %v", len(bd.pages), bd.pages)
				}
				t.Logf("%d readings, %s", len(bd.pages), took)
			})
		})
	}
}

// Everything one reading asks the tracker is one picture's, whether or not it is
// one of the shared listings: the context the reading goes on with says so
// already where the client's readings only refresh pages, as Slack's do.
func TestAReadingGoesOnUnderOnePicturesTime(t *testing.T) {
	t.Parallel()
	ctx, _, _ := Sources{Tracker: beads.Client{RefreshesPages: true}}.sharing(context.Background())
	if ctx == context.Background() || beads.ForPageRefresh(ctx) != ctx {
		t.Error("what Slack's reading asks after its listings would be given time of its own")
	}
	if ctx, _, _ := (Sources{Tracker: beads.Client{}}).sharing(context.Background()); ctx != context.Background() {
		t.Error("a reading that says nothing of pages was made one that people's readings pass")
	}
}

// A standing says of a wait on work its listing does not name that it could not
// be read, and asks the tracker about it no more than it asks about any other.
func TestAWaitOnWorkTheListingDoesNotNameSaysItCouldNotBeRead(t *testing.T) {
	t.Parallel()
	_, sources, _ := Sources{Tracker: newCountingTracker(nil, nil)}.sharing(context.Background())
	if _, err := sources.waitedOn().Show(context.Background(), "calc-gone"); err == nil || !strings.Contains(err.Error(), "has no calc-gone") {
		t.Errorf("err = %v, want it saying the listing has no such item", err)
	}
}
