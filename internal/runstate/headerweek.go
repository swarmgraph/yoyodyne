package runstate

// The tries at one week's header landing. At most one landing a week merges.
// One handed back only because it no longer merges, since something landed on
// the target branch first, does not count as that week's: the landing is made
// again, worked out afresh from the target as it then stands and checked and
// reviewed whole, as a run of its own. At most HeaderTriesPerDay tries start in
// one day, one open at a time; after the last of them the next starts the next
// day, until one merges or the week ends. A landing stopped by a failed check
// or by its review, or by anything else, is not made again that week.
//
// Nothing is kept beside the runs to say this: each try's run identifier
// follows from the week and the try (HeaderLanding.RunID), and when the next
// one starts follows from the runs' own records, so what makes the landing and
// what shows it read one rule.

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
)

// HeaderTriesPerDay is how many tries at the week's header landing start in one
// day, the first included.
const HeaderTriesPerDay = 3

const maxHeaderTriesPerWeek = 7 * HeaderTriesPerDay

// HeaderWeek is one week's header landings, in the order they were made.
type HeaderWeek struct {
	Week  time.Time
	Tries []State
}

// ReadHeaderWeek reads the runs of one week's header landings through read,
// which answers a run nobody recorded with fs.ErrNotExist.
func ReadHeaderWeek(week time.Time, read func(runID string) (State, error)) (HeaderWeek, error) {
	made := HeaderWeek{Week: week}
	for try := range maxHeaderTriesPerWeek {
		runID := HeaderLanding{Week: week, Try: try}.RunID()
		state, err := read(runID)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return made, fmt.Errorf("read the weekly header landing's run %s: %w", runID, err)
		}
		made.Tries = append(made.Tries, state)
	}
	return made, nil
}

// Last is the week's latest try, and false where none was made.
func (w HeaderWeek) Last() (State, bool) {
	if len(w.Tries) == 0 {
		return State{}, false
	}
	return w.Tries[len(w.Tries)-1], true
}

// NextTry is when the week's landing is made again, and false where it is not:
// none was made, the last is still open, landed, or stopped for anything but no
// longer merging, or the week ends first. The day is the week's own, in the
// time zone the week was recorded in.
func (w HeaderWeek) NextTry() (time.Time, bool) {
	last, made := w.Last()
	if !made || !last.HeaderLandingNoLongerMerged() || len(w.Tries) >= maxHeaderTriesPerWeek {
		return time.Time{}, false
	}
	at := last.UpdatedAt
	if last.CompletedAt != nil {
		at = *last.CompletedAt
	}
	at = at.In(w.Week.Location())
	year, month, day := at.Date()
	started := 0
	for _, try := range w.Tries {
		if y, m, d := try.StartedAt.In(w.Week.Location()).Date(); y == year && m == month && d == day {
			started++
		}
	}
	if started >= HeaderTriesPerDay {
		at = time.Date(year, month, day+1, 0, 0, 0, 0, w.Week.Location())
	}
	return at, at.Before(w.Week.AddDate(0, 0, 7))
}

// HeaderLandingNoLongerMerged reports a weekly header landing that ended
// without landing only because its change no longer merges onto the target
// branch, whether or not it has been retired since.
func (s State) HeaderLandingNoLongerMerged() bool {
	return s.Headers != nil && s.Status.Terminal() && s.Status != StatusSucceeded &&
		s.Integration == nil && s.ReplayConflict != nil && s.CheckFailure == nil
}

// HeaderHandbackSays is what a surface shows of a weekly header landing handed
// back because it no longer merges: that it was, why, and when it is made
// again. It is empty for every other run. read is ReadHeaderWeek's.
func HeaderHandbackSays(state State, read func(runID string) (State, error)) string {
	if !state.HeaderLandingNoLongerMerged() {
		return ""
	}
	conflict := state.ReplayConflict
	said := fmt.Sprintf("it was handed back because it no longer merges onto %s at %s", conflict.TargetBranch, shortCommit(conflict.TargetCommit))
	if len(conflict.Paths) > 0 {
		said += fmt.Sprintf(", where %s changed first", strings.Join(conflict.Paths, ", "))
		if conflict.Omitted > 0 {
			said += fmt.Sprintf(" and %d more", conflict.Omitted)
		}
	}
	week, err := ReadHeaderWeek(state.Headers.Week, read)
	if err != nil {
		return said + fmt.Sprintf("; when it is made again could not be read: %v", err)
	}
	if next := state.Headers.Try + 1; next < len(week.Tries) {
		return said + fmt.Sprintf("; it was made again as run %s", week.Tries[next].RunID)
	}
	at, due := week.NextTry()
	if !due {
		return said + "; it is not made again this week, and next week's landing works its header moves out afresh"
	}
	return said + fmt.Sprintf("; it is made again from %s as it then stands, within ten minutes of %s", conflict.TargetBranch, at.Local().Format("Mon Jan 2 15:04 MST"))
}
