package beads

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// gatedRunner answers every bd call once release is closed, counting the calls
// made and how many were running at the same moment.
type gatedRunner struct {
	release chan struct{}
	started chan struct{}
	stdout  string
	status  execution.ProcessStatus
	calls   atomic.Int32
	running atomic.Int32
	peak    *atomic.Int32
}

func (g *gatedRunner) Run(_ context.Context, _ execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	g.calls.Add(1)
	now := g.running.Add(1)
	defer g.running.Add(-1)
	if g.peak != nil {
		for {
			seen := g.peak.Load()
			if now <= seen || g.peak.CompareAndSwap(seen, now) {
				break
			}
		}
	}
	if g.started != nil {
		g.started <- struct{}{}
	}
	<-g.release
	if g.status == execution.ProcessFailed {
		return execution.ProcessResult{Status: g.status, ExitCode: 1, Stderr: "store broken"}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: g.stdout}, nil
}

func listingStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".beads"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".beads", "config.yaml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// asking is a context that says how often it has been waited on. A request for
// a listing first waits on its context once it has either joined the read under
// way or begun one of its own, so once every request has waited, none can still be
// on its way to the read when a test lets it go.
type asking struct {
	context.Context
	waits atomic.Int32
}

func newAsking() *asking { return &asking{Context: context.Background()} }

func (a *asking) Done() <-chan struct{} {
	a.waits.Add(1)
	return a.Context.Done()
}

func waitForAsking(t *testing.T, times int32, asked ...*asking) {
	t.Helper()
	waitFor(t, "every request to join a read", func() bool {
		for _, a := range asked {
			if a.waits.Load() < times {
				return false
			}
		}
		return true
	})
}

// noKeptAnswer is a clock by which every kept answer is too old to use, so that
// only a read a request joined can answer it.
func noKeptAnswer() func() time.Time {
	clock := newListingClock()
	return func() time.Time {
		clock.move(sharedListingFresh)
		return clock.read()
	}
}

const oneItemListing = `[{"id":"yoyodyne-1","title":"One","status":"open"}]`

func TestConcurrentRequestsForOneListingShareOneRead(t *testing.T) {
	dir := listingStore(t)
	runner := &gatedRunner{release: make(chan struct{}), started: make(chan struct{}, 8), stdout: oneItemListing}
	const askers = 5
	var wg sync.WaitGroup
	results := make([][]WorkItem, askers)
	errs := make([]error, askers)
	asked := make([]*asking, askers)
	for i := range asked {
		asked[i] = newAsking()
	}
	aged := noKeptAnswer()
	ask := func(i int) {
		defer wg.Done()
		results[i], errs[i] = Client{Runner: runner, Binary: "bd-test", Dir: dir, listingClock: aged}.List(asked[i], "open")
	}
	wg.Add(1)
	go ask(0)
	<-runner.started
	for i := 1; i < askers; i++ {
		wg.Add(1)
		go ask(i)
	}
	waitForAsking(t, 1, asked...)
	close(runner.release)
	wg.Wait()
	if got := runner.calls.Load(); got != 1 {
		t.Fatalf("bd ran %d times for %d concurrent requests, want 1", got, askers)
	}
	for i := range results {
		if errs[i] != nil || len(results[i]) != 1 || results[i][0].ID != "yoyodyne-1" {
			t.Fatalf("asker %d got %v, %v", i, results[i], errs[i])
		}
	}
	results[0][0].Title = "changed"
	if results[1][0].Title == "changed" {
		t.Fatal("askers share one decoded list")
	}
}

func TestFailedListingIsReportedToEveryWaiter(t *testing.T) {
	dir := listingStore(t)
	runner := &gatedRunner{release: make(chan struct{}), started: make(chan struct{}, 8), status: execution.ProcessFailed}
	const askers = 4
	var wg sync.WaitGroup
	errs := make([]error, askers)
	asked := make([]*asking, askers)
	for i := range asked {
		asked[i] = newAsking()
	}
	aged := noKeptAnswer()
	ask := func(i int) {
		defer wg.Done()
		_, errs[i] = Client{Runner: runner, Binary: "bd-test", Dir: dir, listingClock: aged}.Ready(asked[i])
	}
	wg.Add(1)
	go ask(0)
	<-runner.started
	for i := 1; i < askers; i++ {
		wg.Add(1)
		go ask(i)
	}
	waitForAsking(t, 1, asked...)
	close(runner.release)
	wg.Wait()
	if got := runner.calls.Load(); got != 1 {
		t.Fatalf("bd ran %d times, want 1", got)
	}
	for i, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "store broken") {
			t.Fatalf("asker %d error = %v, want the failure", i, err)
		}
	}
}

func TestWaiterReadsAgainWhenTheAskerGaveUp(t *testing.T) {
	dir := listingStore(t)
	runner := &cancelableRunner{started: make(chan struct{}, 4), release: make(chan struct{}), stdout: oneItemListing}
	first, cancel := context.WithCancel(context.Background())
	client := Client{Runner: runner, Binary: "bd-test", Dir: dir, listingClock: noKeptAnswer()}
	done := make(chan error, 1)
	go func() { _, err := client.List(first, "open"); done <- err }()
	<-runner.started
	waiters := []*asking{newAsking(), newAsking()}
	answered := make(chan error, len(waiters))
	for _, waiter := range waiters {
		go func() { _, err := client.List(waiter, "open"); answered <- err }()
	}
	waitForAsking(t, 1, waiters...)
	cancel()
	if err := <-done; err == nil {
		t.Fatal("the asker that gave up got an answer")
	}
	// Each waiter waits a second time once it has begun the read made again or
	// joined it.
	waitForAsking(t, 2, waiters...)
	close(runner.release)
	for range waiters {
		if err := <-answered; err != nil {
			t.Fatalf("waiter inherited the first asker's giving up: %v", err)
		}
	}
	if got := runner.calls.Load(); got != 2 {
		t.Fatalf("bd ran %d times, want 2: the read given up, and one more for both waiters", got)
	}
}

// cancelableRunner answers its first call only by that call's caller giving up,
// and every later one once release is closed.
type cancelableRunner struct {
	started chan struct{}
	release chan struct{}
	stdout  string
	calls   atomic.Int32
}

func (r *cancelableRunner) Run(ctx context.Context, _ execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	if r.calls.Add(1) == 1 {
		r.started <- struct{}{}
		<-ctx.Done()
		return execution.ProcessResult{}, ctx.Err()
	}
	<-r.release
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: r.stdout}, nil
}

func TestTwoProcessesNeverHoldTheStoreForListingsTogether(t *testing.T) {
	dir := listingStore(t)
	var peak atomic.Int32
	// Distinct bd binaries keep the two from sharing a read in memory, standing
	// for two processes that only the lock file joins.
	a := &gatedRunner{release: make(chan struct{}), started: make(chan struct{}, 2), stdout: oneItemListing, peak: &peak}
	b := &gatedRunner{release: a.release, started: make(chan struct{}, 2), stdout: oneItemListing, peak: &peak}
	var wg sync.WaitGroup
	for i, runner := range []*gatedRunner{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := (Client{Runner: runner, Binary: []string{"bd-a", "bd-b"}[i], Dir: dir}).List(context.Background(), "open"); err != nil {
				t.Error(err)
			}
		}()
	}
	// The first listing to reach the store and the second to join the line are
	// waited for rather than given a fixed time, so a slow machine cannot let the
	// first go before the second is behind it. The time given after that is only
	// for the second to slip in beside the first, which it must not.
	select {
	case <-a.started:
	case <-b.started:
	case <-time.After(time.Minute):
		t.Fatal("neither listing reached the store")
	}
	waitFor(t, "both listings to be in the line", func() bool {
		tickets, _ := filepath.Glob(filepath.Join(dir, ".beads", turnDirectory, "*"+turnSuffix))
		return len(tickets) == 2
	})
	time.Sleep(100 * time.Millisecond)
	if running := a.running.Load() + b.running.Load(); running != 1 {
		t.Fatalf("%d listings held the store at once, want 1", running)
	}
	close(a.release)
	wg.Wait()
	if peak.Load() != 1 {
		t.Fatalf("peak concurrent listings = %d, want 1", peak.Load())
	}
	if a.calls.Load() != 1 || b.calls.Load() != 1 {
		t.Fatalf("each process reads for itself: %d and %d", a.calls.Load(), b.calls.Load())
	}
}

// valueRunner is shaped like execution.OSProcessRunner: a value holding a
// function, which can never be compared.
type valueRunner struct {
	run   func() execution.ProcessResult
	calls *atomic.Int32
	hold  chan struct{}
}

func (v valueRunner) Run(context.Context, execution.Command, execution.OutputObserver) (execution.ProcessResult, error) {
	v.calls.Add(1)
	<-v.hold
	return v.run(), nil
}

func TestClientsBuiltLikeProductionShareOneRead(t *testing.T) {
	dir := listingStore(t)
	var calls atomic.Int32
	hold := make(chan struct{})
	answer := func() execution.ProcessResult {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: oneItemListing}
	}
	var wg sync.WaitGroup
	// The four ask at the same moment, so none finds the store already read.
	asked := []*asking{newAsking(), newAsking(), newAsking(), newAsking()}
	aged := noKeptAnswer()
	for _, request := range asked {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Each caller builds its own client with its own runner value.
			client := Client{Runner: valueRunner{run: answer, calls: &calls, hold: hold}, Binary: "bd-test", Dir: dir, listingClock: aged}
			if _, err := client.List(request, "open"); err != nil {
				t.Error(err)
			}
		}()
	}
	waitForAsking(t, 1, asked...)
	close(hold)
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("bd ran %d times for 4 concurrent requests from separate clients, want 1", got)
	}
}

// Callers that find a store with no mark yet all start from one mark. A mark
// made over another would look like a write between them, and each would make
// its own read of a listing they could share.
func TestCallersStartingAStoresMarkTogetherGetOneMark(t *testing.T) {
	for range 20 {
		store := Client{Dir: listingStore(t)}.answersStore()
		const callers = 8
		marks := make([]string, callers)
		begin := make(chan struct{})
		var wg sync.WaitGroup
		for i := range callers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-begin
				marks[i] = writesTo(store).Mark
			}()
		}
		close(begin)
		wg.Wait()
		for i, mark := range marks {
			if mark == "" || mark != marks[0] {
				t.Fatalf("caller %d started from mark %q, and caller 0 from %q", i, mark, marks[0])
			}
		}
	}
}
