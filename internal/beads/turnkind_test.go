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

	"github.com/mason-bryant/yoyodyne/internal/execution"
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

// heldRunner starts each call, says so, and lets it end only when told.
type heldRunner struct {
	orderRunner
	end chan struct{}
}

func (r *heldRunner) Run(ctx context.Context, command execution.Command, output execution.OutputObserver) (execution.ProcessResult, error) {
	result, err := r.orderRunner.Run(ctx, command, output)
	<-r.end
	return result, err
}

// waitForPlace waits until the one page reading in the line says on its ticket
// that it keeps its place.
func waitForPlace(t *testing.T, dir string) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(time.Millisecond) {
		for _, name := range tickets(t, dir) {
			if info, err := os.Stat(filepath.Join(dir, ".beads", turnDirectory, name)); err == nil && kindOfTurn(name) == turnPage && info.Size() > 0 {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the page's reading never took to keeping its place")
		}
	}
}

// A page's reading that has been passed over for as long as it may be keeps its
// place: it goes before every person's reading still waiting and every one that
// asks later. The test holds the reading that is passing it, and then puts the
// moment it was first passed thirty seconds back, so what is judged is the
// order and never how fast the machine is.
func TestAPageReadingIsPassedOverForAtMostItsBound(t *testing.T) {
	if pageReadingPassedFor != 30*time.Second {
		t.Errorf("a page's reading may be passed over for %s, want 30s", pageReadingPassedFor)
	}
	dir := listingStore(t)
	runner := &heldRunner{orderRunner: orderRunner{started: make(chan string, 8)}, end: make(chan struct{})}
	line := &kindLine{t: t, dir: dir, client: Client{Runner: runner, Binary: "bd-test", Dir: dir}}
	first := holdTicket(t, dir, turnName(time.Now().Add(-time.Minute), 1, 1, turnOrdinary))
	person, page := ForPersonsTurn(context.Background()), ForPageRefresh(context.Background())
	line.ask(page, "show", "page", "--json")
	line.ask(person, "show", "person-1", "--json")
	line.ask(person, "show", "person-2", "--json")
	first()
	if id := <-runner.started; id != "person-1" {
		t.Errorf("%s ran first, want the person's reading to go ahead of the page's", id)
	}
	over := passedOverOf(page)
	for deadline, moved := time.Now().Add(30*time.Second), false; !moved; time.Sleep(time.Millisecond) {
		if over.mu.Lock(); over.waiting == 1 {
			over.since, moved = over.since.Add(-pageReadingPassedFor), true
		}
		over.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("the page's reading never saw a person's go ahead of it")
		}
	}
	waitForPlace(t, dir)
	line.ask(person, "show", "person-3", "--json")
	close(runner.end)
	line.wg.Wait()
	if got, want := strings.Join(runner.order, " "), "person-1 page person-2 person-3"; got != want {
		t.Errorf("calls ran in the order %s, want %s", got, want)
	}
	if peak := runner.peak.Load(); peak != 1 {
		t.Errorf("%d calls ran at once, want one at a time", peak)
	}
}

// The readings of one picture share the time they may be passed over for: where
// earlier ones used it up, a later one keeps its place as soon as it is passed,
// with the whole thirty seconds of its own still ahead of it.
func TestTheReadingsOfOnePictureShareTheTimeTheyMayBePassedOver(t *testing.T) {
	picture := ForPageRefresh(context.Background())
	if passedOverOf(ForPageRefresh(picture)) != passedOverOf(picture) {
		t.Error("a reading of the picture was given time of its own")
	}
	if passedOverOf(ForPageRefresh(context.Background())) == passedOverOf(picture) {
		t.Error("two pictures share their time")
	}
	passedOverOf(picture).spent = pageReadingPassedFor
	directory := t.TempDir()
	hold := func(kind turnKind, sequence uint64) (string, *os.File) {
		name := turnName(time.Now(), 1, sequence, kind)
		file, err := os.OpenFile(filepath.Join(directory, name), os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = file.Close() })
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
		return name, file
	}
	name, ticket := hold(turnPage, 1)
	hold(turnPerson, 2)
	for _, test := range []struct {
		ctx   context.Context
		keeps bool
	}{{ForPageRefresh(context.Background()), false}, {picture, true}} {
		line := turnLine{directory: directory, mine: name, ticket: ticket, over: passedOverOf(test.ctx)}
		ahead, err := line.waitsFor()
		if err != nil || line.keepsPlace != test.keeps || (ahead == "") != test.keeps {
			t.Errorf("the reading waits for %q and keeps its place = %t (%v), want %t", ahead, line.keepsPlace, err, test.keeps)
		}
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
// calls. The same holds where a picture's time to be passed over is used up, so
// that its readings keep their place on both sides of the earlier build's.
func TestAnEarlierBuildsTicketSharesTheLineAndNoTwoCallsRunAtOnce(t *testing.T) {
	t.Run("a picture that may still be passed over", func(t *testing.T) {
		shareWithAnEarlierBuild(t, 0, "page-1 person page-2")
	})
	t.Run("a picture that may be passed over no more", func(t *testing.T) {
		shareWithAnEarlierBuild(t, pageReadingPassedFor, "page-1 page-2 person")
	})
}

func shareWithAnEarlierBuild(t *testing.T, spent time.Duration, want string) {
	t.Helper()
	dir := listingStore(t)
	runner := &orderRunner{pause: 60 * time.Millisecond}
	line := &kindLine{t: t, dir: dir, client: Client{Runner: runner, Binary: "bd-test", Dir: dir}}
	first := holdTicket(t, dir, turnName(time.Now().Add(-time.Minute), 1, 1, turnOrdinary))
	page, person := ForPageRefresh(context.Background()), ForPersonsTurn(context.Background())
	passedOverOf(page).spent = spent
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
	if got := strings.Join(runner.order, " "); got != want {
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
