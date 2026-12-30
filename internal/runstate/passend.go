package runstate

// Why a role's pass ended, what it carried out, and whether it was started
// quickly after the one before it.
//
// All three are fields of the pass's own record, written once with it, so the
// next pass, the decision on starting it quickly and `yoyo sweeps` read them
// from the log and nothing else keeps a count of its own.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// PassEnd is why a pass stopped taking turns.
type PassEnd string

const (
	PassEndComplete       PassEnd = "complete"
	PassEndTurnLimit      PassEnd = "turn-limit"
	PassEndNoReport       PassEnd = "no-report"
	PassEndTwoUnreported  PassEnd = "two-turns-unreported"
	PassEndRestart        PassEnd = "restart"
	PassEndCompacted      PassEnd = "compacted-twice"
	PassEndProviderFailed PassEnd = "provider-failed"
	PassEndTurnFailed     PassEnd = "turn-failed"
	PassEndNotStarted     PassEnd = "not-started"
)

// Describe is why the pass ended, in the words that finish "it ended because".
func (e PassEnd) Describe() string {
	switch e {
	case PassEndComplete:
		return "its last report said the work was done"
	case PassEndTurnLimit:
		return "it had used all its turns and still had more to do"
	case PassEndNoReport:
		return "its last turn gave no closing report even when asked, and no report before it said there was more to do"
	case PassEndTwoUnreported:
		return "two turns in a row gave no closing report even when asked"
	case PassEndRestart:
		return "the harness was restarting onto a new version"
	case PassEndCompacted:
		return "the AI provider shortened the conversation twice within one turn"
	case PassEndProviderFailed:
		return "the AI provider failed or was cut off during a turn"
	case PassEndTurnFailed:
		return "the harness could not carry out its last turn"
	case PassEndNotStarted:
		return "its first turn never reached the AI provider"
	}
	return fmt.Sprintf("of a reason this version does not know (%s)", string(e))
}

// Valid reports whether the reason is one of the vocabulary's.
func (e PassEnd) Valid() bool {
	switch e {
	case PassEndComplete, PassEndTurnLimit, PassEndNoReport, PassEndTwoUnreported, PassEndRestart, PassEndCompacted, PassEndProviderFailed, PassEndTurnFailed, PassEndNotStarted:
		return true
	}
	return false
}

// MaxQuickStarts is how many passes of one role may be started quickly in a row
// before the usual wait applies again.
const MaxQuickStarts = 3

// QuickStartReason is why a pass was started without the usual wait.
type QuickStartReason string

const (
	QuickEndedEarly   QuickStartReason = "ended-early"
	QuickTurnLimit    QuickStartReason = "turn-limit"
	QuickStepsWaiting QuickStartReason = "steps-waiting"
)

// Describe is the reason, in the words that finish "started without the usual
// wait because".
func (r QuickStartReason) Describe() string {
	switch r {
	case QuickEndedEarly:
		return "the pass before it ended early with more to do"
	case QuickTurnLimit:
		return "the pass before it used all its turns with more to do"
	case QuickStepsWaiting:
		return "two or more steps were waiting on the role"
	}
	return fmt.Sprintf("of a reason this version does not know (%s)", string(r))
}

// QuickStart marks a pass started without the usual wait. After is when the
// role's pass before it started, and InARow how many such starts there have
// been without an ordinary one between them, this one included.
type QuickStart struct {
	Reason QuickStartReason `json:"reason"`
	After  time.Time        `json:"after"`
	InARow int              `json:"in_a_row"`
}

func (q QuickStart) validate() error {
	switch q.Reason {
	case QuickEndedEarly, QuickTurnLimit, QuickStepsWaiting:
	default:
		return fmt.Errorf("quick start reason %q is not one this harness has", q.Reason)
	}
	if q.After.IsZero() || q.InARow < 1 || q.InARow > MaxQuickStarts {
		return fmt.Errorf("a quick start names the pass before it and is one of at most %d in a row", MaxQuickStarts)
	}
	return nil
}

// QuickStartAfter is the quick start this pass, the latest of its role, earns
// the next one, where it earns one. steps is how many steps that may start a
// pass wait on the role now. A pass that failed earns none for having more to
// do: what stopped it meets the next one too.
func (s Sweep) QuickStartAfter(steps int) (QuickStart, bool) {
	next := QuickStart{After: s.StartedAt, InARow: 1}
	if s.QuickStart != nil {
		if s.QuickStart.InARow >= MaxQuickStarts || len(s.CarriedOut()) == 0 {
			return QuickStart{}, false
		}
		next.InARow = s.QuickStart.InARow + 1
	}
	more := !s.Failed && s.Result != nil && s.Result.Status == sweep.StatusMore
	switch {
	case more && s.Ended == PassEndTurnLimit:
		next.Reason = QuickTurnLimit
	case more:
		next.Reason = QuickEndedEarly
	case steps >= 2:
		next.Reason = QuickStepsWaiting
	default:
		return QuickStart{}, false
	}
	return next, true
}

// maxCarriedOutListed bounds how many identifiers one line of CarriedOut names;
// the count beside them is whole.
const maxCarriedOutListed = 20

// MaxSweepActBytes bounds one line of Acts.
const MaxSweepActBytes = 256

// CarriedOut is everything the harness carried out for the pass, a line each,
// and nothing where it carried out nothing.
func (s Sweep) CarriedOut() []string {
	var lines []string
	named := func(says string, ids []string) {
		if len(ids) == 0 {
			return
		}
		listed, more := ids, ""
		if len(listed) > maxCarriedOutListed {
			listed, more = listed[:maxCarriedOutListed], fmt.Sprintf(" and %d more", len(ids)-maxCarriedOutListed)
		}
		lines = append(lines, fmt.Sprintf("%s: %s%s", says, strings.Join(listed, ", "), more))
	}
	if s.Documents > 0 {
		lines = append(lines, fmt.Sprintf("recorded %d document(s)", s.Documents))
	}
	named("changed work items", s.ActedOn)
	named("admitted work items", s.Admitted)
	lines = append(lines, s.Acts...)
	if s.OtherActions > 0 {
		lines = append(lines, fmt.Sprintf("carried out %d other action(s), such as handling a report or deciding a proposed change", s.OtherActions))
	}
	if s.ReportsFiled > 0 {
		lines = append(lines, fmt.Sprintf("filed %d report(s)", s.ReportsFiled))
	}
	saved := make([]string, 0, len(s.Saved))
	for _, write := range s.Saved {
		saved = append(saved, write.Describe())
	}
	named("saved", saved)
	return lines
}

// validatePassEnd reports every contract violation in the fields this file owns.
func (s Sweep) validatePassEnd() []error {
	var problems []error
	if s.Ended != "" && !s.Ended.Valid() {
		problems = append(problems, fmt.Errorf("ended %q is not one this harness has", s.Ended))
	}
	if s.ReportRequests < 0 || s.Documents < 0 || s.OtherActions < 0 {
		problems = append(problems, errors.New("report requests, documents and other actions are counts, and none can be negative"))
	}
	if len(s.ActedOn) > MaxSweepSavedWrites {
		problems = append(problems, fmt.Errorf("%d items acted on in one pass, limit is %d", len(s.ActedOn), MaxSweepSavedWrites))
	}
	for i, id := range s.ActedOn {
		if strings.TrimSpace(id) == "" || len(id) > MaxSweepModelBytes {
			problems = append(problems, fmt.Errorf("acted_on[%d] must name a work item", i))
		}
	}
	if len(s.Acts) > MaxSweepSavedWrites {
		problems = append(problems, fmt.Errorf("%d acts in one pass, limit is %d", len(s.Acts), MaxSweepSavedWrites))
	}
	for i, act := range s.Acts {
		if strings.TrimSpace(act) == "" || len(act) > MaxSweepActBytes {
			problems = append(problems, fmt.Errorf("acts[%d] must say what was carried out in at most %d bytes", i, MaxSweepActBytes))
		}
	}
	if s.QuickStart != nil {
		if err := s.QuickStart.validate(); err != nil {
			problems = append(problems, err)
		}
	}
	return problems
}

// markNextStartedQuickly writes on each pass read when the role's next pass was
// started quickly after it. The log is only appended to, so a pass's own line
// cannot say it: the next pass's line does, and a listing joins the two.
func markNextStartedQuickly(passes []Sweep) {
	type key struct {
		role, agent string
		at          int64
	}
	started := map[key]time.Time{}
	for _, pass := range passes {
		if pass.QuickStart != nil {
			started[key{string(pass.Role), pass.Agent, pass.QuickStart.After.UnixNano()}] = pass.StartedAt
		}
	}
	if len(started) == 0 {
		return
	}
	for i := range passes {
		if at, quick := started[key{string(passes[i].Role), passes[i].Agent, passes[i].StartedAt.UnixNano()}]; quick && passes[i].Turns > 0 {
			passes[i].NextStartedQuickly = &at
		}
	}
}

// recentSweepBytes is how much of the end of the log Recent reads. It is more
// than one record may be, so the latest is always whole in it, and at the size
// records usually are it holds several days of passes.
const recentSweepBytes = 2 * maxEncodedSweepBytes

// Recent is the passes at the end of the log, in the order they were written:
// what a decision made at every pull reads, in place of the whole history. A
// line that will not decode is left out, as List leaves it out of its passes.
func (s *SweepStore) Recent() ([]Sweep, error) {
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open the sweep log: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("size the sweep log: %w", err)
	}
	from := max(info.Size()-recentSweepBytes, 0)
	tail, err := io.ReadAll(io.NewSectionReader(file, from, recentSweepBytes))
	if err != nil {
		return nil, fmt.Errorf("read the end of the sweep log: %w", err)
	}
	if from > 0 {
		// The first line is most likely cut, so it is not read.
		_, tail, _ = bytes.Cut(tail, []byte("\n"))
	}
	var recorded []Sweep
	for line := range bytes.SplitSeq(tail, []byte("\n")) {
		if entry, _, ok := s.decodeLine(strings.TrimSpace(string(line)), 0); ok {
			recorded = append(recorded, entry)
		}
	}
	return recorded, nil
}
