package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// maxSandboxChecks and maxSandboxCheckTextBytes bound one reading, so a pass's
// record stays one line the sweep log takes.
const (
	maxSandboxChecks         = 16
	maxSandboxCheckTextBytes = 1 << 10
)

// SandboxReading is what one round of the live checks of a provider's sandbox
// came to (docs/designs/live-sandbox-checks.md). The maintenance pass writes it
// on its own step, and the newest one recorded is what says when the next is
// due.
type SandboxReading struct {
	Provider domain.Backend `json:"provider"`
	// Version is the installed program's own answer to which version it is.
	Version string `json:"version"`
	// Build is the yoyo build that took the reading, and empty for a binary
	// that carries none.
	Build   string                 `json:"build,omitempty"`
	TakenAt time.Time              `json:"taken_at"`
	Checks  []backend.SandboxCheck `json:"checks"`
}

// Validate refuses a reading that does not say what was checked, when, or on
// which version.
func (r SandboxReading) Validate() error {
	var problems []error
	if !r.Provider.Valid() {
		problems = append(problems, fmt.Errorf("sandbox reading's provider %q is not a backend identifier", r.Provider))
	}
	if strings.TrimSpace(r.Version) == "" || len(r.Version) > maxSandboxCheckTextBytes {
		problems = append(problems, errors.New("a sandbox reading names the version it was taken on"))
	}
	if r.TakenAt.IsZero() {
		problems = append(problems, errors.New("a sandbox reading says when it was taken"))
	}
	if len(r.Checks) == 0 || len(r.Checks) > maxSandboxChecks {
		problems = append(problems, fmt.Errorf("a sandbox reading holds %d checks, and has to hold 1 to %d", len(r.Checks), maxSandboxChecks))
	}
	for _, check := range r.Checks {
		if strings.TrimSpace(check.Name) == "" || strings.TrimSpace(check.Line) == "" || len(check.Name)+len(check.Line) > maxSandboxCheckTextBytes {
			problems = append(problems, fmt.Errorf("sandbox check %q has to have a name and a line, of at most %d bytes together", check.Name, maxSandboxCheckTextBytes))
		}
	}
	return errors.Join(problems...)
}

// Failed is the checks that failed, in the order they were taken.
func (r SandboxReading) Failed() []backend.SandboxCheck {
	var failed []backend.SandboxCheck
	for _, check := range r.Checks {
		if !check.Passed {
			failed = append(failed, check)
		}
	}
	return failed
}

// Says is the reading in one line: when, on which version, and how many passed.
func (r SandboxReading) Says() string {
	return fmt.Sprintf("taken at %s on %s %s, and %d of %d passed", LocalStamp(r.TakenAt), r.Provider, r.Version, len(r.Checks)-len(r.Failed()), len(r.Checks))
}
