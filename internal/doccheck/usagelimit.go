package doccheck

// A provider call the scheduled pass makes, a check or a writing turn, that the
// provider refused because a usage limit is closed. It is not a failure of the
// document or of the turn: nothing was asked, and every further call the pass
// made while the limit stays closed would be refused the same way. So the pass
// stops taking calls at the first such refusal, records nothing for the call
// that was refused, which leaves the document due exactly as it was, and the
// supervisor's resident runs the pass again once the limit lifts, with the
// calls the day had not yet taken (PassWatch).

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// LimitRetryEvery is how long the resident waits to run the pass again after a
// refusal that named no time the limit lifts.
const LimitRetryEvery = time.Hour

// UsageLimitClosed is the error an Asker or a Writer returns, or joins into the
// one it returns, for a call the provider refused because a usage limit is
// closed. Kind is the provider's own name for the limit, empty where it gave
// none, and ResetsAt when it said the limit lifts, the zero time where it named
// no time.
type UsageLimitClosed struct {
	Kind     string
	ResetsAt time.Time
}

func (e *UsageLimitClosed) Error() string {
	limit := "a usage limit"
	if kind := strings.TrimSpace(e.Kind); kind != "" {
		limit = "its " + kind + " usage limit"
	}
	if e.ResetsAt.IsZero() {
		return fmt.Sprintf("the provider refused the call because %s is closed, and named no time it lifts", limit)
	}
	return fmt.Sprintf("the provider refused the call because %s is closed until %s", limit, e.ResetsAt.Local().Format("Mon Jan 2 15:04 MST"))
}

// closedLimit is the refusal err carries, nil where it carries none.
func closedLimit(err error) *UsageLimitClosed {
	var closed *UsageLimitClosed
	if errors.As(err, &closed) {
		return closed
	}
	return nil
}

// RetryAt is when the resident runs the pass again after this refusal, met at
// now: the time the provider said the limit lifts where that is still ahead,
// and otherwise LimitRetryEvery from now.
func (e *UsageLimitClosed) RetryAt(now time.Time) time.Time {
	if e.ResetsAt.After(now) {
		return e.ResetsAt
	}
	return now.Add(LimitRetryEvery)
}
