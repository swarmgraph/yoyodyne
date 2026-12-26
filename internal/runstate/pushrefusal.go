package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// MaxPushRefusalBytes bounds the forge's words kept on a PushRefusal. It is
// the bound a failed check's output is held to, because the refusal is handed
// to the developer as one.
const MaxPushRefusalBytes = MaxCheckOutputBytes

// PushRefusal is the forge refusing a run's push for what the change carries,
// such as GitHub's push protection finding a secret in it. Nothing the harness
// or a person does to the forge answers that refusal; a different change does,
// so it is handed to the run's developer as a repair round rather than ending
// the run.
//
// It is kept once the refusal is answered, as the record that the push was
// refused and why. Only the latest refusal is kept: a later one replaces it.
type PushRefusal struct {
	// Commit is the commit the forge refused, and Branch the branch it was to
	// go onto.
	Commit string `json:"commit"`
	Branch string `json:"branch"`
	// Onto is the commit the remote branch last accepted from this run, or the
	// run's base where it accepted none. The refused commits never reached the
	// remote, and the forge reads every commit a push brings, so the push that
	// follows the repair is rebuilt as one commit onto this one: pushing the
	// repair on top of the refused commits would carry the secret again.
	Onto string `json:"onto"`
	// Says is what the forge said, as Git printed it, cut to
	// MaxPushRefusalBytes.
	Says string    `json:"says"`
	At   time.Time `json:"at"`
	// HandedBack says the refusal has been handed to the developer as a repair
	// round, so it is not handed back again.
	HandedBack bool `json:"handed_back,omitempty"`
	// Rebuilt is the commit the repaired change was rebuilt into onto Onto
	// before it was pushed again. Empty until then.
	Rebuilt string `json:"rebuilt,omitempty"`
}

// Validate reports every contract violation in the record at once.
func (r PushRefusal) Validate() error {
	var problems []error
	if strings.TrimSpace(r.Commit) == "" {
		problems = append(problems, errors.New("commit is required"))
	}
	if strings.TrimSpace(r.Onto) == "" {
		problems = append(problems, errors.New("onto is required"))
	}
	if strings.TrimSpace(r.Says) == "" {
		problems = append(problems, errors.New("says is required"))
	}
	if len(r.Says) > MaxPushRefusalBytes {
		problems = append(problems, fmt.Errorf("says is %d bytes, which exceeds the %d byte bound", len(r.Says), MaxPushRefusalBytes))
	}
	if r.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	return errors.Join(problems...)
}

// PushRefusalOwed reports a refusal of the run's current commit that has not yet
// been handed to the developer.
func (s State) PushRefusalOwed() bool {
	r := s.PushRefusal
	return r != nil && !r.HandedBack && r.Commit == s.HarnessCommit
}

// PushRebuildOwed reports a refusal whose repair has to be rebuilt onto Onto before
// it is pushed: it was handed back, the developer's repair moved the run past
// the refused commit, and no rebuild has been made for it yet.
func (s State) PushRebuildOwed() bool {
	r := s.PushRefusal
	return r != nil && r.HandedBack && r.Rebuilt == "" && s.HarnessCommit != "" && s.HarnessCommit != r.Commit
}

func (s State) validatePushRefusal() []error {
	if s.PushRefusal == nil {
		return nil
	}
	if err := s.PushRefusal.Validate(); err != nil {
		return []error{fmt.Errorf("push_refusal: %w", err)}
	}
	return nil
}
