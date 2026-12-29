//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// slowBD is a bd every call of which takes ten seconds. It notes the readings
// that were not a person's.
type slowBD struct {
	mu    sync.Mutex
	pages []string
}

func (s *slowBD) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	time.Sleep(10 * time.Second)
	if command.Args[0] != "show" {
		s.mu.Lock()
		s.pages = append(s.pages, strings.Join(command.Args, " "))
		s.mu.Unlock()
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: `[{"id":"calc-1","title":"One","status":"open"}]`}, nil
}

// The standing is finished within its two minutes though every tracker reading
// takes ten seconds and readings for a person's turn never stop arriving. It
// makes the most tracker readings a standing makes: what is ready, the
// unfinished items, and the closed items changed since they were last listed.
// The clock is the test's, so the seconds are real ones and nothing waits.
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

				bd := &slowBD{}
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

				started := time.Now()
				ctx, cancel := context.WithTimeout(surface.ctx, StandingDeadline)
				defer cancel()
				standing := ReadStanding(ctx, Sources{Tracker: client, TrackerReadings: readings, TrackerTimeout: beads.DefaultTimeout})
				took := time.Since(started)
				if listing := standing.TrackerListing; ctx.Err() != nil || listing == nil || listing.Failure != "" {
					t.Errorf("the standing was not finished in %s: it took %s, over the listing %+v", StandingDeadline, took, listing)
				}
				stop()
				people.Wait()
				if len(bd.pages) != 3 {
					t.Errorf("the standing made %d tracker readings, want the 3 it makes at most: %v", len(bd.pages), bd.pages)
				}
				t.Logf("%d readings, %s", len(bd.pages), took)
			})
		})
	}
}
