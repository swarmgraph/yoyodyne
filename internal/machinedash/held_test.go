package machinedash

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

// stoppedClock is a clock that moves only when the test moves it.
type stoppedClock struct {
	lock sync.Mutex
	at   time.Time
}

func newStoppedClock() *stoppedClock {
	return &stoppedClock{at: time.Date(2026, 12, 25, 16, 0, 0, 0, time.UTC)}
}

func (c *stoppedClock) now() time.Time {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.at
}

func (c *stoppedClock) step(by time.Duration) {
	c.lock.Lock()
	c.at = c.at.Add(by)
	c.lock.Unlock()
}

// healthyFactories is twoFactories with every factory Working or Idle.
func healthyFactories() director.Report {
	report := twoFactories()
	for i := range report.Factories {
		report.Factories[i].State = director.Idle
	}
	report.Factories[0].State = director.Working
	return report
}

// countedServer is a server under a stopped clock whose status reading answers
// what status says at the time and whose trees reading answers severalTrees,
// each counting its calls.
func countedServer(t *testing.T, status func() (director.Report, error)) (*Server, *stoppedClock, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	var statuses, trees atomic.Int32
	server := testServerWithTrees(t, func(context.Context) (director.Report, error) {
		statuses.Add(1)
		return status()
	}, func(context.Context) (director.DocumentsReport, error) {
		trees.Add(1)
		return severalTrees(), nil
	})
	clock := newStoppedClock()
	server.now = clock.now
	return server, clock, &statuses, &trees
}

func TestTwentyRequestsWithinFiveMinutesStartOneStatusReadingAndTheNextAfterStartsASecond(t *testing.T) {
	server, clock, statuses, _ := countedServer(t, func() (director.Report, error) { return healthyFactories(), nil })
	for range 20 {
		if answer := get(server, "/api/view?page=/", bearer); answer.Code != http.StatusOK {
			t.Fatalf("view = %d %s", answer.Code, answer.Body)
		}
		clock.step(director.ReadEvery / 20)
	}
	// The twentieth step put the clock exactly at ReadEvery after the first
	// reading ended, so the held reading is due now and not a moment before.
	if statuses.Load() != 1 {
		t.Fatalf("twenty requests within five minutes started %d status readings, want 1", statuses.Load())
	}
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 2 {
		t.Errorf("a request five minutes after the reading ended started %d readings in all, want a second", statuses.Load())
	}
}

func TestAReadingThatFoundAFactoryStuckIsReadAgainAfterOneMinuteAndNotBefore(t *testing.T) {
	server, clock, statuses, _ := countedServer(t, func() (director.Report, error) {
		report := healthyFactories()
		report.Factories[1].State = director.Stuck
		return report, nil
	})
	get(server, "/api/view?page=/", bearer)
	clock.step(director.ReadAgainAfter - time.Second)
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 1 {
		t.Fatalf("read %d times before a minute had passed, want the held reading answered", statuses.Load())
	}
	clock.step(time.Second)
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 2 {
		t.Errorf("read %d times a minute after a reading that found a factory stuck, want it read again", statuses.Load())
	}
}

// A factory that stays stopped, and one kept in the earlier home, which never
// leaves it, are read again after a minute only on the reading that first
// finds the stop, as the watch reads them, and every five minutes after that.
// Reading every factory each minute for as long as one stays stopped is what
// kept a healthy factory's tracker listings slow.
func TestAFactoryThatStaysStoppedIsReadAgainAfterAMinuteOnceAndThenEveryFiveMinutes(t *testing.T) {
	var stopped atomic.Bool
	server, clock, statuses, _ := countedServer(t, func() (director.Report, error) {
		report := healthyFactories()
		report.Factories = append(report.Factories, director.Factory{ID: "old", State: director.EarlierHome})
		if stopped.Load() {
			report.Factories[1].State = director.Stopped
		}
		return report, nil
	})
	get(server, "/api/view?page=/", bearer)
	clock.step(director.ReadAgainAfter)
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 1 {
		t.Fatalf("read %d times a minute after a reading where every factory was healthy or kept in the earlier home, want it held for five minutes", statuses.Load())
	}
	stopped.Store(true)
	clock.step(director.ReadEvery - director.ReadAgainAfter)
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 2 {
		t.Fatalf("read %d times five minutes after the first reading, want a second, which first finds the stop", statuses.Load())
	}
	clock.step(director.ReadAgainAfter)
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 3 {
		t.Fatalf("read %d times a minute after the reading that first found the stop, want it read again", statuses.Load())
	}
	for range 4 {
		clock.step(director.ReadAgainAfter)
		get(server, "/api/view?page=/", bearer)
	}
	if statuses.Load() != 3 {
		t.Errorf("read %d times in the four minutes after a second reading found the same stop, want it held for five minutes", statuses.Load())
	}
	clock.step(director.ReadAgainAfter)
	get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 4 {
		t.Errorf("read %d times five minutes after the second reading of the stop, want it read again", statuses.Load())
	}
}

func TestAFailedReadingIsHeldWithWhenItEndedAndReadAgainAfterOneMinuteAndNotBefore(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	server, clock, statuses, _ := countedServer(t, func() (director.Report, error) {
		if fail.Load() {
			return director.Report{}, errors.New("the projects on this machine could not be listed")
		}
		return healthyFactories(), nil
	})
	first := get(server, "/api/view?page=/", bearer)
	clock.step(director.ReadAgainAfter - time.Second)
	fail.Store(false)
	held := get(server, "/api/view?page=/", bearer)
	if statuses.Load() != 1 {
		t.Fatalf("read %d times before a minute had passed since a failed reading, want it held", statuses.Load())
	}
	for _, answer := range []string{first.Body.String(), held.Body.String()} {
		if !strings.Contains(answer, "could not be read at 2026-12-25 16:00:00 UTC: the projects on this machine could not be listed") {
			t.Errorf("a held failure = %s, want the error and when it happened", answer)
		}
	}
	clock.step(time.Second)
	if answer := get(server, "/api/view?page=/", bearer); answer.Code != http.StatusOK || statuses.Load() != 2 {
		t.Errorf("a minute after a failed reading = %d after %d readings, want it read again and answered", answer.Code, statuses.Load())
	}
}

func TestTheTreesAreReadAgainAfterFiveMinutesAndNotBeforeWhateverTheStatusFound(t *testing.T) {
	server, clock, statuses, trees := countedServer(t, func() (director.Report, error) { return twoFactories(), nil })
	get(server, "/api/view?page=/documents", bearer)
	clock.step(director.ReadEvery - time.Second)
	get(server, "/api/view?page=/documents", bearer)
	if trees.Load() != 1 {
		t.Fatalf("read the trees %d times before five minutes had passed, want them held", trees.Load())
	}
	// twoFactories finds factories stopped and not readable, so the status was
	// read again after a minute while the trees were held.
	if statuses.Load() != 2 {
		t.Errorf("read the status %d times, want it read again after a minute", statuses.Load())
	}
	clock.step(time.Second)
	get(server, "/api/view?page=/documents", bearer)
	if trees.Load() != 2 {
		t.Errorf("read the trees %d times five minutes after they ended, want them read again", trees.Load())
	}
}

func TestEveryRequestArrivingWhileADueReadingRunsJoinsItAndNothingIsHeldBeforeTheFirst(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var statuses atomic.Int32
	server := testServer(t, func(context.Context) (director.Report, error) {
		if statuses.Add(1) == 1 {
			close(started)
		}
		<-release
		return healthyFactories(), nil
	})
	server.now = newStoppedClock().now
	var waiting sync.WaitGroup
	codes := make([]int, 5)
	ask := func(i int) {
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			codes[i] = get(server, "/api/view?page=/", bearer).Code
		}()
	}
	// The first request finds nothing held and starts the reading; the other
	// four arrive while it runs, and none is answered until it ends.
	ask(0)
	<-started
	for i := 1; i < len(codes); i++ {
		ask(i)
	}
	time.Sleep(20 * time.Millisecond)
	for i, code := range codes {
		if code != 0 {
			t.Errorf("request %d was answered (%d) before the first reading ended", i, code)
		}
	}
	close(release)
	waiting.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Errorf("request %d = %d", i, code)
		}
	}
	if statuses.Load() != 1 {
		t.Errorf("five requests while one reading ran started %d readings, want them all to join one", statuses.Load())
	}
}
