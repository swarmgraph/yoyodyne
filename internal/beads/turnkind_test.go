//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package beads

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// kindLine asks calls of one store, each once the one before it has its ticket,
// so the order they asked in is known.
type kindLine struct {
	t      *testing.T
	dir    string
	client Client
	wg     sync.WaitGroup
}

func (l *kindLine) ask(ctx context.Context, args ...string) {
	l.t.Helper()
	before := len(tickets(l.t, l.dir))
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		if _, err := l.client.run(ctx, args...); err != nil {
			l.t.Errorf("%v: %v", args, err)
		}
	}()
	for deadline := time.Now().Add(5 * time.Second); len(tickets(l.t, l.dir)) <= before; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			l.t.Fatalf("%v never took a ticket", args)
		}
	}
}

// holdTicket stands for a call of another process: a ticket held under its
// lock, given up by the function returned.
func holdTicket(t *testing.T, dir, name string) func() {
	t.Helper()
	path := filepath.Join(dir, ".beads", turnDirectory, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	giveUp := func() {
		once.Do(func() { _ = os.Remove(path); _ = held.Close() })
	}
	t.Cleanup(giveUp)
	return giveUp
}

// A reading for a person's turn goes ahead of the page readings in the line,
// and of nothing else: the write that asked before it is answered before it,
// though that write was asked for by a page. Calls of one kind keep the order
// they asked in, and never two run at once.
func TestAPersonsReadingGoesAheadOfPageReadingsAndNeverOfAWrite(t *testing.T) {
	dir := listingStore(t)
	runner := &orderRunner{pause: 60 * time.Millisecond}
	line := &kindLine{t: t, dir: dir, client: Client{Runner: runner, Binary: "bd-test", Dir: dir}}
	first := holdTicket(t, dir, turnName(time.Now().Add(-time.Minute), 1, 1, turnOrdinary))
	page, person := ForPageRefresh(context.Background()), ForPersonsTurn(context.Background())
	line.ask(page, "show", "page-1", "--json")
	line.ask(page, "update", "write", "--json")
	line.ask(page, "show", "page-2", "--json")
	line.ask(page, "show", "page-3", "--json")
	line.ask(person, "show", "person-1", "--json")
	line.ask(person, "show", "person-2", "--json")
	first()
	line.wg.Wait()
	if got, want := strings.Join(runner.order, " "), "page-1 write person-1 person-2 page-2 page-3"; got != want {
		t.Errorf("calls ran in the order %s, want %s", got, want)
	}
	if peak := runner.peak.Load(); peak != 1 {
		t.Errorf("%d calls ran at once, want one at a time", peak)
	}
	if left := tickets(t, dir); len(left) != 0 {
		t.Errorf("tickets left behind: %v", left)
	}
}

// While people's readings keep arriving, a page's reading is passed over for as
// long as it may be and no longer, and then goes before every one that asked
// after it. The bound is thirty seconds; the test runs the same line with a
// shorter one.
func TestAPageReadingIsPassedOverForAtMostItsBound(t *testing.T) {
	if pageReadingPassedFor != 30*time.Second {
		t.Errorf("a page's reading may be passed over for %s, want 30s", pageReadingPassedFor)
	}
	dir := listingStore(t)
	const bound, pause = 400 * time.Millisecond, 40 * time.Millisecond
	runner := &orderRunner{pause: pause, started: make(chan string, 256)}
	line := &kindLine{t: t, dir: dir, client: Client{Runner: runner, Binary: "bd-test", Dir: dir, passedFor: bound}}
	person := ForPersonsTurn(context.Background())
	line.ask(person, "show", "person-0", "--json")
	line.ask(ForPageRefresh(context.Background()), "show", "page", "--json")
	asked := time.Now()
	// Two readings wait at every moment, so there is always one to pass it.
	stop, stopped := make(chan struct{}), sync.WaitGroup{}
	for caller := range 3 {
		stopped.Add(1)
		go func() {
			defer stopped.Done()
			for call := 0; ; call++ {
				select {
				case <-stop:
					return
				default:
				}
				if _, err := line.client.run(person, "show", fmt.Sprintf("person-%d-%d", caller, call), "--json"); err != nil {
					t.Errorf("a person's reading: %v", err)
					return
				}
			}
		}()
	}
	var waited time.Duration
	passed := 0
	for deadline := time.After(20 * time.Second); waited == 0; {
		select {
		case id := <-runner.started:
			if id == "page" {
				waited = time.Since(asked)
			} else {
				passed++
			}
		case <-deadline:
			t.Error("the page's reading was never answered while people's readings kept arriving")
			waited = -1
		}
	}
	close(stop)
	stopped.Wait()
	line.wg.Wait()
	if waited > 0 && waited < bound/2 || passed < 3 {
		t.Errorf("the page's reading ran after %s and %d of the people's, want it passed over first", waited, passed)
	}
	if peak := runner.peak.Load(); peak != 1 {
		t.Errorf("%d calls ran at once, want one at a time", peak)
	}
}

// earlierBuildWaits is whether a build from before the kinds would still be
// waiting: it waits for every held ticket named before its own.
func earlierBuildWaits(t *testing.T, dir, mine string) bool {
	t.Helper()
	for _, name := range tickets(t, dir) {
		if name >= mine {
			break
		}
		if held, err := turnHeld(filepath.Join(dir, ".beads", turnDirectory, name)); err == nil && held {
			return true
		}
	}
	return false
}

// A build from before the kinds and this one share the line: an earlier
// build's ticket keeps its place whatever is on either side of it, a person's
// reading does not go ahead of it, and it runs beside none of this build's
// calls.
func TestAnEarlierBuildsTicketSharesTheLineAndNoTwoCallsRunAtOnce(t *testing.T) {
	dir := listingStore(t)
	runner := &orderRunner{pause: 60 * time.Millisecond}
	line := &kindLine{t: t, dir: dir, client: Client{Runner: runner, Binary: "bd-test", Dir: dir}}
	first := holdTicket(t, dir, turnName(time.Now().Add(-time.Minute), 1, 1, turnOrdinary))
	page, person := ForPageRefresh(context.Background()), ForPersonsTurn(context.Background())
	line.ask(page, "show", "page-1", "--json")
	// The name an earlier build gives its ticket, written out as it writes it.
	earlier := fmt.Sprintf("%020d-%010d-%020d.turn", time.Now().UnixNano(), 7, 1)
	giveUp := holdTicket(t, dir, earlier)
	line.ask(page, "show", "page-2", "--json")
	line.ask(person, "show", "person", "--json")
	first()
	for deadline := time.Now().Add(10 * time.Second); earlierBuildWaits(t, dir, earlier); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the earlier build's call never had its turn")
		}
	}
	// The earlier build's call runs: nothing of this build's may.
	for end := time.Now().Add(200 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if running := runner.running.Load(); running != 0 {
			t.Fatalf("%d of this build's calls ran beside the earlier build's", running)
		}
	}
	giveUp()
	line.wg.Wait()
	if got, want := strings.Join(runner.order, " "), "page-1 person page-2"; got != want {
		t.Errorf("this build's calls ran in the order %s, want %s", got, want)
	}
	if peak := runner.peak.Load(); peak != 1 {
		t.Errorf("%d calls ran at once, want one at a time", peak)
	}
}

// A person's listing does not wait for the same listing a page asked for that
// is still in the line: it asks for its own, which goes ahead. A page's waits
// for the person's.
func TestAPersonsListingDoesNotWaitForAPagesInTheLine(t *testing.T) {
	dir := listingStore(t)
	var mu sync.Mutex
	var read int
	client := Client{Runner: startRunner{started: func(string) { mu.Lock(); read++; mu.Unlock() }}, Binary: "bd-test", Dir: dir}
	first := holdTicket(t, dir, turnName(time.Now().Add(-time.Minute), 1, 1, turnOrdinary))
	done := make(chan error, 3)
	list := func(ctx context.Context) { _, err := client.List(ctx, "open"); done <- err }
	joined := func(want int) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); len(tickets(t, dir)) < want; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("tickets = %v, want %d", tickets(t, dir), want)
			}
		}
	}
	go list(ForPageRefresh(context.Background()))
	joined(2)
	go list(ForPersonsTurn(context.Background()))
	joined(3)
	go list(ForPageRefresh(context.Background()))
	first()
	for range 3 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if read > 2 {
		t.Errorf("bd was asked %d times, want the pages to share", read)
	}
}
