package budget

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The question every provider call asks reads the pause each time it is asked,
// and one that cannot be read refuses the call and says why.
func TestTheQuestionACallAsksReadsThePauseEachTime(t *testing.T) {
	t.Parallel()
	var pause Pause
	var unread error
	ask := AskFor(nil, func() (Pause, error) { return pause, unread })
	if permit := ask("default"); !permit.Granted() || permit.Paused() != nil {
		t.Fatalf("with no pause: %+v", permit)
	}
	pause = Pause{Held: true, Since: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)}
	if permit := ask("default"); permit.Granted() || permit.Paused() == nil || !strings.Contains(permit.For("default"), "paused all harness activity") {
		t.Fatalf("with the pause on: %+v", permit)
	}
	torn := errors.New("the file is torn")
	pause, unread = Pause{}, torn
	permit := ask("default")
	if permit.Granted() || permit.Paused() == nil || !strings.Contains(permit.Refusal(), "could not be read") || !strings.Contains(permit.Refusal(), "torn") {
		t.Fatalf("with a pause nobody can read: %+v", permit)
	}
	if paused := PausedBy(fmt.Errorf("start: %w", *permit.Paused())); paused == nil || !errors.Is(paused, torn) {
		t.Fatalf("PausedBy() = %v, want the refusal and why it could not be read", paused)
	}
	unread = nil
	if permit := ask("default"); !permit.Granted() {
		t.Fatalf("once lifted: %+v", permit)
	}
	stoodDown := AskFor(func(string) Account { return Account{Budgeted: true} }, nil)("default")
	if stoodDown.Granted() || stoodDown.Paused() != nil {
		t.Fatalf("an account at $0 is refused as paused: %+v", stoodDown)
	}
}
