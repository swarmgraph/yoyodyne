package runstate

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// What one check on one candidate commit has spent on a machine that could not
// start programs (checks.MachineShortage): the waits for the machine and the
// reruns once it could. It is kept on the run, or on the merge queue's
// generation, and written before each wait and each rerun begins, so a restart
// comes back to what was already spent rather than starting afresh.

const (
	// MaxMachineWait is how long one check on one commit is waited for in all.
	MaxMachineWait = 15 * time.Minute
	// MaxMachineReruns is how many times it is run again.
	MaxMachineReruns = 3
	// MaxMachineWaitRecords is how many checks' waits a record keeps; the
	// oldest is dropped past it.
	MaxMachineWaitRecords = 32
)

// machineWaitSteps are the waits between one look at the machine and the next;
// past them every wait is machineWaitStep.
var machineWaitSteps = []time.Duration{5 * time.Second, 8 * time.Second, 13 * time.Second, 21 * time.Second, 34 * time.Second, 55 * time.Second}

const machineWaitStep = time.Minute

// MachineWait is one check's waits and reruns on one commit.
type MachineWait struct {
	Commit  string `json:"commit"`
	Command string `json:"command"`
	// FailedAt is when the check last failed for the machine, Shortage what the
	// machine showed in words, and Output the end of what the check printed.
	FailedAt time.Time `json:"failed_at"`
	Shortage string    `json:"shortage"`
	Output   string    `json:"output,omitempty"`
	// Looks is how many waits have ended since the check last failed, which is
	// what the next wait's length is chosen by.
	Looks int `json:"looks,omitempty"`
	// WaitedSeconds is every wait begun so far, over every failure of this
	// check on this commit, the one going included.
	WaitedSeconds int64 `json:"waited_seconds,omitempty"`
	// NextLookAt is when the machine is next looked at, and nil once the check
	// was started again, or once every rerun is used.
	NextLookAt *time.Time `json:"next_look_at,omitempty"`
	// Reruns is how many times the check was started again.
	Reruns int `json:"reruns,omitempty"`
	// GivenUp is the check having failed for the machine with every rerun used.
	GivenUp bool `json:"given_up,omitempty"`
	// ToldAt is when the development manager was told the merge queue has
	// stopped starting candidates for this machine.
	ToldAt *time.Time `json:"told_at,omitempty"`
}

// Waiting reports a check waiting for the machine.
func (w MachineWait) Waiting() bool { return w.NextLookAt != nil }

// Waited is every wait begun so far.
func (w MachineWait) Waited() time.Duration { return time.Duration(w.WaitedSeconds) * time.Second }

// WaitSpent reports the whole of MaxMachineWait spent.
func (w MachineWait) WaitSpent() bool { return w.Waited() >= MaxMachineWait }

// RerunsSpent reports every rerun used.
func (w MachineWait) RerunsSpent() bool { return w.Reruns >= MaxMachineReruns }

// BeginWait begins the next wait at now, and refuses where the time is spent.
// The check is then still waiting, with its next look due at once, so whoever
// takes it up later looks at the machine, and counts a rerun, before running it.
func (w *MachineWait) BeginWait(now time.Time) bool {
	if w.WaitSpent() {
		w.LookNext(now)
		return false
	}
	step := machineWaitStep
	if w.Looks < len(machineWaitSteps) {
		step = machineWaitSteps[w.Looks]
	}
	step = min(step, MaxMachineWait-w.Waited())
	next := now.Add(step).UTC()
	w.WaitedSeconds += int64(step / time.Second)
	w.NextLookAt = &next
	return true
}

// LookNext leaves the check waiting with its next look at the machine due at
// once, and no time spent.
func (w *MachineWait) LookNext(now time.Time) {
	due := now.UTC()
	w.NextLookAt = &due
}

// Describe is what a card and the status line say of a check waiting for the
// machine.
func (w MachineWait) Describe() string {
	said := "the machine could not start programs, so this check will run again: " + w.Command
	if w.NextLookAt != nil {
		said += ", and the machine is looked at next at " + w.NextLookAt.Local().Format("15:04:05 MST")
	}
	return said
}

// MachineWaitFor is what is recorded for one check on one commit, and an empty
// record where nothing is.
func MachineWaitFor(waits []MachineWait, commit, command string) MachineWait {
	for _, wait := range waits {
		if wait.Commit == commit && wait.Command == command {
			return wait
		}
	}
	return MachineWait{Commit: commit, Command: command}
}

// WithMachineWait is waits with wait recorded last, in place of any for the
// same check and commit, without changing the list it was given.
func WithMachineWait(waits []MachineWait, wait MachineWait) []MachineWait {
	kept := slices.DeleteFunc(slices.Clone(waits), func(other MachineWait) bool {
		return other.Commit == wait.Commit && other.Command == wait.Command
	})
	kept = append(kept, wait)
	return kept[max(len(kept)-MaxMachineWaitRecords, 0):]
}

// CheckedCommit is the commit a wait of this run's checks is recorded for: the
// harness's commit of the change, or the base in a project where it makes none.
func (s State) CheckedCommit() string {
	if s.HarnessCommit != "" {
		return s.HarnessCommit
	}
	return s.BaseCommit
}

// MachineWaitingOn is the check a run in flight is waiting for the machine to
// run again, and nil where there is none.
func (s State) MachineWaitingOn() *MachineWait {
	if s.Status.Terminal() || s.Phase != PhaseChecking {
		return nil
	}
	for index := len(s.MachineWaits) - 1; index >= 0; index-- {
		if wait := s.MachineWaits[index]; wait.Waiting() && wait.Commit == s.CheckedCommit() {
			return &wait
		}
	}
	return nil
}

func validateMachineWaits(waits []MachineWait) []error {
	var problems []error
	if len(waits) > MaxMachineWaitRecords {
		problems = append(problems, fmt.Errorf("machine_waits holds at most %d checks", MaxMachineWaitRecords))
	}
	for index, wait := range waits {
		if !commitPattern.MatchString(wait.Commit) || strings.TrimSpace(wait.Command) == "" || wait.FailedAt.IsZero() {
			problems = append(problems, fmt.Errorf("machine_waits[%d]: %w", index, errors.New("a commit, a command and when the check failed are required")))
		}
		if wait.WaitedSeconds < 0 || wait.Waited() > MaxMachineWait || wait.Looks < 0 || wait.Reruns < 0 || wait.Reruns > MaxMachineReruns {
			problems = append(problems, fmt.Errorf("machine_waits[%d]: %w", index, errors.New("the waits or reruns are outside their bounds")))
		}
	}
	return problems
}

// machineWaitTexts names the free text of the waits.
func (s *State) machineWaitTexts(unstated func(key, path string, text *string, limit int)) {
	for index := range s.MachineWaits {
		wait := &s.MachineWaits[index]
		at := fmt.Sprintf("machine_waits[%d]", index)
		unstated("machine_waits[].shortage", at+".shortage", &wait.Shortage, MaxRecordedTextBytes)
		unstated("machine_waits[].output", at+".output", &wait.Output, MaxCheckOutputBytes)
	}
}
