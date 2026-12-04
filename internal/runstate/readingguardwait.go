package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// ReadingGuardWait is a run whose review the reviewer's provider would not
// start, because the installed CLI would not run the guard in front of the
// reviewer's tools, while the product's reading guard hold stands
// (readingguardhold.go). The run keeps its claim, its branch, its checkout and
// its developer session, and gives its developer slot back while it waits, as
// a run paused on its item's dependencies does. A watching session's pull
// continues it once the hold has lifted, or once the hold's next check is due,
// when the review it asks for again is that check.
type ReadingGuardWait struct {
	// Provider is the reviewer's provider the hold is on.
	Provider domain.Backend `json:"provider"`
	// Since is when the run stopped to wait.
	Since time.Time `json:"since"`
	// TakenUp is when a pull continued the run to ask its review again, which
	// takes its developer slot back. The wait stays on the record until the
	// review is started, so the next pulls know a check of the hold is under
	// way and do not continue every other run waiting on it meanwhile
	// (orchestrator's readingGuardDue). Nil while the run waits.
	TakenUp *time.Time `json:"taken_up,omitempty"`
}

// Waiting reports a wait the run is still stopped for, holding no developer
// slot: recorded, and not yet taken up again.
func (w *ReadingGuardWait) Waiting() bool {
	return w != nil && w.TakenUp == nil
}

// CheckUnderway reports a run continued to ask its review again while the
// hold stood, within bound of when it was taken up: past that a run that never
// reached its review is not counted as the hold's check any longer.
func (w *ReadingGuardWait) CheckUnderway(now time.Time, bound time.Duration) bool {
	return w != nil && w.TakenUp != nil && now.Before(w.TakenUp.Add(bound))
}

// Validate rejects a wait that does not say when it began or on which provider.
func (w ReadingGuardWait) Validate() error {
	var problems []error
	if w.Since.IsZero() {
		problems = append(problems, errors.New("since is required"))
	}
	if err := domain.ValidateIdentifier("provider", string(w.Provider)); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

// Summary is what the run waits for, as the object of "waiting on".
func (w ReadingGuardWait) Summary() string {
	return fmt.Sprintf("the hold on reviews on %s, which the installed CLI would not start with the guard in front of the reviewer's reads", w.Provider)
}

// ReadingGuardWaitStarted records that a run stops to wait on the reading
// guard hold, which gives its developer slot back. It changes nothing on a run
// that already waits, or that has no checkout to wait with; a run taken up to
// ask its review again and refused again waits afresh. The session,
// commit and sequence are what the step the run just finished left, where its
// holder had not yet saved them.
type ReadingGuardWaitStarted struct {
	Provider      domain.Backend
	SessionID     string
	HarnessCommit string
	LastSequence  uint64
	At            time.Time
}

func (u ReadingGuardWaitStarted) apply(state *State) (bool, error) {
	if state.ReadingGuardWait.Waiting() || state.Status != StatusRunning || state.WorktreePath == "" || state.Branch == "" || state.BaseCommit == "" {
		return false, nil
	}
	if strings.TrimSpace(string(u.Provider)) == "" {
		return false, errors.New("a wait on the reading guard hold names the provider the hold is on")
	}
	state.ReadingGuardWait = &ReadingGuardWait{Provider: u.Provider, Since: u.At.UTC()}
	if u.SessionID != "" {
		state.ProviderSessionID = u.SessionID
	}
	if u.HarnessCommit != "" {
		state.HarnessCommit = u.HarnessCommit
	}
	state.LastSequence = max(state.LastSequence, u.LastSequence)
	state.UpdatedAt = u.At
	return true, nil
}
