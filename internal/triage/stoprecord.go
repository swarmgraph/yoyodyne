package triage

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// StopRecord is the run's own record of the stop an entry is about, copied
// from the run record's stop (runstate.RunStop) when the entry is built. The
// cause and the reason are the run state's wire names, converted at the owning
// type; this package declares no vocabulary of its own for them, and the words
// a person reads are carried in CauseSays.
type StopRecord struct {
	Attempt   int       `json:"attempt"`
	StoppedAt time.Time `json:"stopped_at"`
	Step      string    `json:"step,omitempty"`
	Candidate string    `json:"candidate,omitempty"`
	Kept      bool      `json:"kept"`
	Reason    string    `json:"reason"`
	Cause     string    `json:"cause"`
	CauseSays string    `json:"cause_says"`
	// Charged says the stop counts against the item's repair attempts and
	// review rounds, which only a stop about the work does.
	Charged bool `json:"charged"`
	// Unrecognised says the run's stop reason is one the build that recorded it
	// did not recognise. A stop recorded since the ruling of November 18 is
	// outside the work for it, and charged nothing; one recorded before may say
	// it was charged, and Charged says which.
	Unrecognised bool `json:"unrecognised,omitempty"`
	// Waited is how long the stop had waited when the docket was listed, which
	// the listing works out each time it is read and nothing writes down.
	Waited time.Duration `json:"-"`
	// Superseded says a later stop of the same run replaces this one, which the
	// listing works out from the run's record each time it is read; no decision
	// answers a replaced stop.
	Superseded bool `json:"-"`
}

// Validate rejects a stop that cannot describe a recorded one.
func (s StopRecord) Validate() error {
	var problems []error
	if s.StoppedAt.IsZero() {
		problems = append(problems, errors.New("stopped_at is required"))
	}
	if strings.TrimSpace(s.Reason) == "" {
		problems = append(problems, errors.New("reason is required"))
	}
	if strings.TrimSpace(s.Cause) == "" || strings.TrimSpace(s.CauseSays) == "" {
		problems = append(problems, errors.New("cause and cause_says are required"))
	}
	if len(s.CauseSays) > MaxMessageBytes {
		problems = append(problems, fmt.Errorf("cause_says is %d bytes, limit is %d", len(s.CauseSays), MaxMessageBytes))
	}
	return errors.Join(problems...)
}

// Describe is the stop in one sentence: when and where it stopped, its cause,
// whether it was charged, and whether the change is kept.
func (s StopRecord) Describe() string {
	var said strings.Builder
	// The operator reads this, so the moment is in his local time with the zone
	// named, and how long it has waited is said beside it where the listing
	// worked it out.
	fmt.Fprintf(&said, "attempt %d stopped at %s", s.Attempt, s.StoppedAt.Local().Format("Jan 2, 2006 15:04 MST"))
	if s.Waited > 0 {
		fmt.Fprintf(&said, " and has waited %s since", WaitedSays(s.Waited))
	}
	// A run that died before it reached any step, such as while its worktree was
	// being set up, records no step, and is said to have stopped before its first
	// rather than at a blank one.
	if step := strings.TrimSpace(s.Step); step != "" {
		fmt.Fprintf(&said, " at the %s step", step)
	} else {
		said.WriteString(" before its first step")
	}
	fmt.Fprintf(&said, "; cause %s", s.CauseSays)
	if s.Unrecognised {
		fmt.Fprintf(&said, ", because its stop reason %q is not one the harness recognises", s.Reason)
	}
	if s.Charged {
		said.WriteString("; charged against the item's repair attempts and review rounds")
	} else {
		said.WriteString("; no repair attempt or review round charged")
	}
	switch {
	case s.Kept && s.Candidate != "":
		fmt.Fprintf(&said, "; the change is kept at %s", s.Candidate)
	case s.Kept:
		said.WriteString("; the change is kept")
	default:
		said.WriteString("; no change was kept")
	}
	return said.String()
}

func (e Entry) renderStop() string {
	if e.Stop == nil {
		return ""
	}
	return indented("Stop", e.Stop.Describe())
}

// Binding is the stop a decision on an entry answers and how the run stood when
// the list was read, in the shape the triage action carries it as "stop". The
// status and step are the run state's wire names, converted at the owning type
// (runstate.StopBinding).
type Binding struct {
	Attempt   int       `json:"attempt"`
	StoppedAt time.Time `json:"stopped_at"`
	Status    string    `json:"status"`
	Step      string    `json:"step"`
}

// JSON is the binding exactly as a decision copies it.
func (b Binding) JSON() string {
	return fmt.Sprintf(`{"attempt":%d,"stopped_at":%q,"status":%q,"step":%q}`,
		b.Attempt, b.StoppedAt.UTC().Format(time.RFC3339Nano), b.Status, b.Step)
}

// renderAnswer says which decisions the entry accepts and what each one names,
// so what the list offers is what recording one accepts.
func (e Entry) renderAnswer() string {
	if e.Binding == nil {
		if e.Stop != nil && e.Stop.Superseded {
			return "      A later stop of this run replaces this one, so no decision answers it; decide the later stop.\n"
		}
		return ""
	}
	return fmt.Sprintf("      Decisions this stop accepts: %s; each one names it as \"stop\": %s\n",
		strings.Join(e.Accepts, ", "), e.Binding.JSON())
}

// WaitedSays is a wait in the words a person reads: days and hours, hours and
// minutes, or minutes.
func WaitedSays(waited time.Duration) string {
	plural := func(count int, unit string) string {
		if count == 1 {
			return fmt.Sprintf("1 %s", unit)
		}
		return fmt.Sprintf("%d %ss", count, unit)
	}
	minutes := int(waited / time.Minute)
	hours, days := minutes/60, minutes/(60*24)
	switch {
	case days > 0:
		return plural(days, "day") + " " + plural(hours%24, "hour")
	case hours > 0:
		return plural(hours, "hour") + " " + plural(minutes%60, "minute")
	default:
		return plural(minutes, "minute")
	}
}
