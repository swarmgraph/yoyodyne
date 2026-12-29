//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package beads

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// spanRunner answers each call after how long its kind takes, noting when each
// ran and whether two ever ran at once.
type spanRunner struct {
	page, person time.Duration

	mu      sync.Mutex
	running int
	overlap bool
	// asked and started are when each call was asked for and began, by the id
	// it names.
	asked, started map[string]time.Time
}

func (r *spanRunner) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	id, takes := command.Args[1], r.page
	r.mu.Lock()
	if r.running++; r.running > 1 {
		r.overlap = true
	}
	if strings.HasPrefix(id, "person") {
		takes = r.person
	}
	r.started[id] = time.Now()
	r.mu.Unlock()
	time.Sleep(takes)
	r.mu.Lock()
	r.running--
	r.mu.Unlock()
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "{}"}, nil
}

// ask makes the reading of id, noting when it was asked for.
func (r *spanRunner) ask(ctx context.Context, client Client, id string) error {
	r.mu.Lock()
	r.asked[id] = time.Now()
	r.mu.Unlock()
	_, err := client.run(ctx, "show", id, "--json")
	return err
}

// All the readings of one picture together are passed over for at most thirty
// seconds, however many there are and though readings for a person's turn never
// stop arriving, and the next picture starts with thirty seconds of its own.
// The clock is the test's, so the seconds are real ones and nothing waits.
//
// What is measured is what the line did, not what the picture counted: for each
// of its readings, the time from the first person's reading that asked after it
// and ran before it until it ran itself.
func TestAWholePictureIsPassedOverForAtMostItsBoundAndTheNextStartsAfresh(t *testing.T) {
	dir := listingStore(t)
	synctest.Test(t, func(t *testing.T) {
		const readings, personTakes = 5, time.Second
		runner := &spanRunner{page: 2 * time.Second, person: personTakes, asked: map[string]time.Time{}, started: map[string]time.Time{}}
		client := Client{Runner: runner, Binary: "bd-test", Dir: dir}
		busy, stop := context.WithCancel(ForPersonsTurn(context.Background()))
		var people sync.WaitGroup
		// Two conversations, each asking again as soon as it is answered, so one
		// is always waiting while the other is read for.
		for who := range 2 {
			people.Go(func() {
				for turn := 0; busy.Err() == nil; turn++ {
					if err := runner.ask(context.WithoutCancel(busy), client, fmt.Sprintf("person-%d-%d", who, turn)); err != nil {
						t.Errorf("a person's reading: %v", err)
						return
					}
				}
			})
		}
		time.Sleep(personTakes / 2)
		for picture := range 2 {
			ctx := ForPageRefresh(context.Background())
			var over time.Duration
			for reading := range readings {
				id := fmt.Sprintf("page-%d-%d", picture, reading)
				if err := runner.ask(ctx, client, id); err != nil {
					t.Fatal(err)
				}
				over += runner.passedOver(id)
			}
			// The reading going ahead when the time runs out is finished.
			if limit := pageReadingPassedFor + personTakes + time.Second/2; over > limit {
				t.Errorf("picture %d was passed over for %s in all, want at most %s", picture+1, over, limit)
			}
			if over < pageReadingPassedFor {
				t.Errorf("picture %d was passed over for %s in all, want its own %s", picture+1, over, pageReadingPassedFor)
			}
		}
		stop()
		people.Wait()
		if runner.overlap {
			t.Error("two calls ran at once")
		}
	})
}

// passedOver is how long the page's reading id was passed over: from when the
// first person's reading that asked after it ran before it, until it ran.
func (r *spanRunner) passedOver(id string) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	first := r.started[id]
	for other, started := range r.started {
		if strings.HasPrefix(other, "person") && r.asked[other].After(r.asked[id]) && started.Before(first) {
			first = started
		}
	}
	return r.started[id].Sub(first)
}

// A reading of a picture whose time is used up says on its ticket that it keeps
// its place as it joins the line, before any person's reading is behind it, so
// none can go ahead of it in the moment before it would have noticed.
func TestAReadingOfAPictureOutOfTimeKeepsItsPlaceFromWhenItJoins(t *testing.T) {
	dir := listingStore(t)
	line := &kindLine{t: t, dir: dir, client: Client{Runner: &orderRunner{}, Binary: "bd-test", Dir: dir}}
	first := holdTicket(t, dir, turnName(time.Now().Add(-time.Minute), 1, 1, turnOrdinary))
	page := ForPageRefresh(context.Background())
	passedOverOf(page).spent = pageReadingPassedFor
	line.ask(page, "show", "page", "--json")
	waitForPlace(t, dir)
	first()
	line.wg.Wait()
}
