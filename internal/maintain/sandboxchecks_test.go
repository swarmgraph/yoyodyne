package maintain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checkedSandbox is a provider whose sandbox is checked, and how many rounds
// were taken on it.
type checkedSandbox struct {
	version, missing, refused string
	fails                     []string
	err                       error
	rounds                    int
	folder                    string
}

func (c *checkedSandbox) open() (SandboxProvider, string, error) {
	return SandboxProvider{
		Provider: domain.BackendClaudeCode,
		Version:  func(context.Context) (string, string, error) { return c.version, c.missing, nil },
		Refused:  func() string { return c.refused },
		Check: func(_ context.Context, folder string) ([]backend.SandboxCheck, error) {
			c.rounds++
			c.folder = folder
			if err := os.WriteFile(filepath.Join(folder, "left"), nil, 0o600); err != nil {
				return nil, err
			}
			if c.err != nil {
				return nil, c.err
			}
			taken := []backend.SandboxCheck{{Name: "a developer session starts", Passed: true, Line: "it answered"}}
			for _, name := range c.fails {
				taken = append(taken, backend.SandboxCheck{Name: name, Line: "the write was let through"})
			}
			return taken, nil
		},
	}, "", nil
}

// withSandbox wires the provider and a report pile to the pass.
func withSandbox(t *testing.T, f *fixture, sandbox *checkedSandbox) *runstate.ReportStore {
	t.Helper()
	reports, err := runstate.NewReportStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	f.pass.SandboxChecks, f.pass.SandboxTemporary = sandbox.open, t.TempDir()
	f.pass.Reports, f.pass.RepositoryID, f.pass.Build = reports, "calc", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	return reports
}

// sandboxStep takes a pass after the given time and returns its sandbox step.
func (f *fixture) sandboxStep(t *testing.T, after time.Duration) runstate.SweepStep {
	t.Helper()
	f.now = f.now.Add(after)
	return stepNamed(t, f.pass1(t), StepSandboxChecks)
}

func wantSandboxStep(t *testing.T, step runstate.SweepStep, outcome runstate.SweepStepOutcome, reading bool, says string) {
	t.Helper()
	if step.Outcome != outcome || (step.SandboxReading != nil) != reading || !strings.Contains(step.Detail, says) {
		t.Fatalf("sandbox step = %+v, want it %s, a reading: %t, saying %q", step, outcome, reading, says)
	}
}

// The checks are taken where none are recorded, when the installed version
// changes and once a day, and not between; what each came to is on the step, and
// a restarted supervisor reads it back rather than taking them again.
func TestTheSandboxChecksAreTakenOnAVersionChangeAndOnceADay(t *testing.T) {
	t.Parallel()
	f, sandbox := newFixture(t), &checkedSandbox{version: "2.1.332"}
	reports := withSandbox(t, f, sandbox)

	step := f.sandboxStep(t, 0)
	wantSandboxStep(t, step, runstate.StepRan, true, "no earlier sandbox checks are recorded")
	if got := step.SandboxReading; got.Version != "2.1.332" || !got.TakenAt.Equal(f.now) || got.Build != f.pass.Build || len(got.Checks) != 1 || !got.Checks[0].Passed {
		t.Fatalf("reading = %+v", got)
	}
	if left, err := os.ReadDir(filepath.Join(f.pass.SandboxTemporary, checks.CheckTemporaryFolder)); err != nil || len(left) != 0 {
		t.Fatalf("folders left behind = %v, %v; the checks ran in %s", left, err, sandbox.folder)
	}
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepSkipped, false, "next due at "+local(step.SandboxReading.TakenAt.Add(24*time.Hour)))

	sandbox.version = "2.1.358"
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepRan, true, "claude-code 2.1.358 is installed")
	if line := f.pass.Describe(); !strings.Contains(line, "the sandbox checks were last taken at "+local(f.now)+" on claude-code 2.1.358, and 1 of 1 passed") {
		t.Fatalf("the pass's line = %q", line)
	}

	restarted := newFixture(t)
	restarted.now, restarted.pass.Claims = f.now, f.sweeps
	restarted.pass.SandboxChecks, restarted.pass.SandboxTemporary, restarted.pass.Reports = sandbox.open, f.pass.SandboxTemporary, reports
	if line := restarted.pass.Describe(); !strings.Contains(line, "on claude-code 2.1.358, and 1 of 1 passed") {
		t.Fatalf("a restarted supervisor's line = %q", line)
	}
	wantSandboxStep(t, restarted.sandboxStep(t, 23*time.Hour), runstate.StepSkipped, false, "next due at")
	if sandbox.rounds != 2 {
		t.Fatalf("%d rounds were taken, want 2", sandbox.rounds)
	}
	wantSandboxStep(t, restarted.sandboxStep(t, time.Hour), runstate.StepRan, true, "the last sandbox checks were at")
	if filed := listReports(t, reports); len(filed) != 0 {
		t.Fatalf("checks that passed were reported: %+v", filed)
	}
}

// A pause, a missing program and a provider nobody can reach take no reading.
// The pause is asked about again at the next pass; a round that broke off is not
// paid for again at once.
func TestTheSandboxChecksTakeNoReadingWhereTheyCannotRun(t *testing.T) {
	t.Parallel()
	f, sandbox := newFixture(t), &checkedSandbox{version: "2.1.358", refused: "the operator paused all harness activity"}
	reports := withSandbox(t, f, sandbox)
	wantSandboxStep(t, f.sandboxStep(t, 0), runstate.StepSkipped, false, "the operator paused all harness activity")

	sandbox.missing = "claude was not found"
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepSkipped, false, "claude was not found")
	if sandbox.rounds != 0 {
		t.Fatalf("%d rounds were taken while paused or missing", sandbox.rounds)
	}

	sandbox.missing, sandbox.refused, sandbox.err = "", "", errors.New("nobody is logged in to the provider")
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepFailed, false, "nobody is logged in to the provider")
	sandbox.err = nil
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepFailed, false, "nobody is logged in to the provider")
	if sandbox.rounds != 1 {
		t.Fatalf("%d rounds were taken within the hour, want 1", sandbox.rounds)
	}
	wantSandboxStep(t, f.sandboxStep(t, time.Hour), runstate.StepRan, true, "1 of 1 passed")
	if filed := listReports(t, reports); len(filed) != 0 {
		t.Fatalf("a round that took no reading was reported: %+v", filed)
	}
}

// refusingPile is a report pile that cannot be written.
type refusingPile struct{ *runstate.ReportStore }

func (refusingPile) Append(report.Report) error { return errors.New("the disk is full") }

// A failing check is reported once to the development manager, for each version
// and set of failing checks, and to nobody else; one that could not be filed is
// tried again at the next pass, though no new reading is due.
func TestAFailingSandboxCheckIsReportedOnceToTheDevelopmentManager(t *testing.T) {
	t.Parallel()
	const fails = "a developer cannot write the install cache"
	f, sandbox := newFixture(t), &checkedSandbox{version: "2.1.358", fails: []string{fails}}
	reports := withSandbox(t, f, sandbox)
	f.pass.Reports = refusingPile{reports}
	wantSandboxStep(t, f.sandboxStep(t, 0), runstate.StepRan, true, "the next pass tries again: the disk is full")
	f.pass.Reports = reports
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepSkipped, false, "the development manager was told")

	wantSandboxStep(t, f.sandboxStep(t, 24*time.Hour), runstate.StepRan, true, "1 SANDBOX CHECKS FAILED: "+fails)
	filed := listReports(t, reports)
	if len(filed) != 1 {
		t.Fatalf("filed %d reports, want one: %+v", len(filed), filed)
	}
	got := filed[0]
	if got.For != domain.RoleDevelopmentManager || got.Severity != report.SeverityWarning || got.Role != report.HarnessReporter {
		t.Errorf("report = %+v, want a warning from the harness for the development manager", got)
	}
	for _, want := range []string{"claude-code 2.1.358", fails, "the write was let through"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("the report says %q, want it to name %q", got.Message, want)
		}
	}
	if strings.Contains(strings.ToLower(got.Message), "operator") {
		t.Errorf("the report names the operator: %q", got.Message)
	}

	sandbox.version = "2.1.360"
	wantSandboxStep(t, f.sandboxStep(t, 11*time.Minute), runstate.StepRan, true, "the development manager was told")
	if filed := listReports(t, reports); len(filed) != 2 || filed[1].For != domain.RoleDevelopmentManager {
		t.Fatalf("after a new version the pile holds %+v, want a second report", filed)
	}
}
