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
// continues it once no hold stands on its provider. The run asks nothing
// itself while it waits: the hold is lifted by the first reading session on
// that provider that starts, such as the architect's next recurring turn or a
// merge queue review.
type ReadingGuardWait struct {
	// Provider is the reviewer's provider the hold is on.
	Provider domain.Backend `json:"provider"`
	// Since is when the run stopped to wait.
	Since time.Time `json:"since"`
}

// Waiting reports a run stopped to wait on the hold, holding no developer
// slot.
func (w *ReadingGuardWait) Waiting() bool {
	return w != nil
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
// that already waits, or that has no checkout to wait with. The session,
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
