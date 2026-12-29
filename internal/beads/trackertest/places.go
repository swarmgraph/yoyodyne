package trackertest

import (
	"strings"
	"sync"
	"testing"
)

// atOnce is how many tests of one test program hold a scratch tracker at a
// time. Two left internal/beads waiting on itself: in a whole `make test` it
// took 1,816 seconds, against 1,272 with four and 837 with no limit, and
// readings of a tracker the size of the real one took about as long with either.
const atOnce = 4

var program = newPlaces(atOnce)

// places is who holds a scratch tracker. A place belongs to a test and not to a
// tracker: a test asking for a second one, or a subtest of a test that holds
// one, uses the place already held, or two tests that each held one and wanted
// another would wait for each other for ever.
type places struct {
	mu    sync.Mutex
	freed *sync.Cond
	limit int
	// held is how many parts of each test, by its top-level name, are using
	// the place it holds.
	held map[string]int
}

func newPlaces(limit int) *places {
	p := &places{limit: limit, held: map[string]int{}}
	p.freed = sync.NewCond(&p.mu)
	return p
}

// take waits for a place and gives it back when the last part of the test using
// it ends.
func (p *places) take(t testing.TB) {
	test, _, _ := strings.Cut(t.Name(), "/")
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.held[test] == 0 && len(p.held) >= p.limit {
		p.freed.Wait()
	}
	p.held[test]++
	t.Cleanup(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.held[test]--; p.held[test] == 0 {
			delete(p.held, test)
			p.freed.Broadcast()
		}
	})
}
