package maintain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The sandbox step: the live checks of the installed provider's sandbox
// (docs/designs/live-sandbox-checks.md), taken here because this pass runs
// outside any session's own sandbox, where they cannot run.
//
// It is due where no pass recorded a reading, where the installed version is not
// the one on the newest reading, and once that reading is sandboxCheckEvery old.
// The newest reading is read back from the passes' own records, which is the
// only place one is kept. A round costs about six model calls, each of which
// asks the budget first; a pause takes no reading, and the next pass asks again.
// A round that could not be taken for any other reason is tried again after
// sandboxCheckRetry, since one that got part way has already paid for the
// sessions before it stopped, and until then the step goes on saying it failed.
//
// A reading with a failing check is reported once to the development manager,
// known again by a fingerprint of the provider, the version and the failing
// checks in the report's run id. It is filed from the newest reading whether or
// not this pass took it, so a report that could not be written is tried again.
// Nothing here is addressed to the operator, and a failing check stops no run.

// StepSandboxChecks is the sandbox step's name, as the sweep record carries it.
const StepSandboxChecks = "sandbox"

// SandboxCheckFolder names the throwaway folder the checks run in, among the
// harness's temporary folders for checks.
const SandboxCheckFolder = "sandbox-check"

const (
	// sandboxRunPrefix begins the run id of every report the step files.
	sandboxRunPrefix = "sandbox-check:"
	// sandboxCheckEvery is how old a reading on an unchanged version may get.
	sandboxCheckEvery = 24 * time.Hour
	// sandboxCheckRetry is how long after a round that could not be taken the
	// next is tried.
	sandboxCheckRetry = time.Hour
)

// SandboxProvider is the provider whose sandbox is checked, as configured now.
type SandboxProvider struct {
	Provider domain.Backend
	// Version asks the installed program which version it is, and says in missing
	// why there is none to ask.
	Version func(ctx context.Context) (version, missing string, err error)
	// Refused is why the budget allows no call now, and empty where it does.
	Refused func() string
	// Check takes the checks in an empty folder.
	Check func(ctx context.Context, folder string) ([]backend.SandboxCheck, error)
}

// OpenSandboxProvider reads the configuration as it is now and returns the
// provider to check, or in none why this project has none.
type OpenSandboxProvider func() (provider SandboxProvider, none string, err error)

// sweepList is a sweep store that can be read back. It is satisfied by
// *runstate.SweepStore.
type sweepList interface {
	List() ([]runstate.Sweep, []runstate.UnreadableSweep, error)
}

// sandboxAttempt is a round that could not be taken.
type sandboxAttempt struct {
	at      time.Time
	version string
	why     string
}

// loadSandboxReading reads the newest reading back from the recorded passes,
// once a process. It is called on the supervisor's goroutine alone.
func (p *Pass) loadSandboxReading() {
	if p.SandboxChecks == nil || p.sandboxRead {
		return
	}
	lister, ok := p.Claims.(sweepList)
	if !ok {
		p.sandboxUnread = errors.New("the passes' records cannot be read back")
		return
	}
	recorded, _, err := lister.List()
	p.sandboxUnread = err
	if err != nil {
		return
	}
	p.sandboxRead = true
	for _, sweep := range recorded {
		if sweep.Task != config.MaintenanceTaskName {
			continue
		}
		for _, step := range sweep.Steps {
			if reading := step.SandboxReading; reading != nil && (p.sandboxReading == nil || reading.TakenAt.After(p.sandboxReading.TakenAt)) {
				p.sandboxReading = reading
			}
		}
	}
}

// checkSandbox takes the checks where they are due and reports a failing one.
// It runs off the supervisor's goroutine, last, and is given the newest reading
// and why it could not be read rather than reading either from the pass.
func (p *Pass) checkSandbox(ctx context.Context, newest *runstate.SandboxReading, unread error) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepSandboxChecks}
	if p.SandboxChecks == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no provider is wired, so the live checks of its sandbox are not taken"
		return step
	}
	if held, step := p.heldForMove(StepSandboxChecks, "the live checks of the provider's sandbox were not taken"); held {
		return step
	}
	if unread != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the earlier sandbox checks could not be read, so whether they are due cannot be told and none was taken: %v", unread)
		return step
	}
	step = p.takeSandboxChecks(ctx, newest)
	if step.SandboxReading != nil {
		newest = step.SandboxReading
	}
	if newest != nil && len(newest.Failed()) > 0 {
		step.Detail += "; " + p.reportSandbox(*newest)
	}
	return step
}

func (p *Pass) takeSandboxChecks(ctx context.Context, newest *runstate.SandboxReading) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepSandboxChecks, Outcome: runstate.StepFailed}
	provider, none, err := p.SandboxChecks()
	if err != nil {
		step.Detail = fmt.Sprintf("the provider whose sandbox is checked could not be read from the configuration: %v", err)
		return step
	}
	if none != "" {
		step.Outcome, step.Detail = runstate.StepSkipped, none
		return step
	}
	version, missing, err := provider.Version(ctx)
	if err != nil {
		step.Detail = fmt.Sprintf("which version of %s is installed could not be read, so its sandbox was not checked: %v", provider.Provider, err)
		return step
	}
	if missing != "" {
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("%s is not installed, so there is no sandbox to check: %s", provider.Provider, missing)
		return step
	}
	now := p.now()
	reason, notDue := sandboxDue(newest, provider.Provider, version, now)
	if reason == "" {
		step.Outcome, step.Detail = runstate.StepSkipped, notDue
		return step
	}
	if last := p.sandboxAttempt; last != nil && last.version == version && now.Before(last.at.Add(sandboxCheckRetry)) {
		step.Detail = fmt.Sprintf("%s; no reading could be taken at %s, and the next try is at %s: %s", reason, local(last.at), local(last.at.Add(sandboxCheckRetry)), last.why)
		return step
	}
	if refused := provider.Refused(); refused != "" {
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("%s, and no check was taken because %s; the next pass asks again", reason, refused)
		return step
	}
	taken, err := p.runSandboxChecks(ctx, provider)
	if err != nil {
		// The pause may have come on between two of the checks.
		if refused := provider.Refused(); refused != "" {
			step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("%s, and the checks were stopped part way because %s; the next pass asks again", reason, refused)
			return step
		}
		p.sandboxAttempt = &sandboxAttempt{at: now, version: version, why: err.Error()}
		step.Detail = fmt.Sprintf("%s, and no reading could be taken, which says nothing about the sandbox; the next try is at %s: %v", reason, local(now.Add(sandboxCheckRetry)), err)
		return step
	}
	p.sandboxAttempt = nil
	reading := runstate.SandboxReading{Provider: provider.Provider, Version: version, Build: p.Build, TakenAt: now.UTC(), Checks: taken}
	if err := reading.Validate(); err != nil {
		step.Detail = fmt.Sprintf("the sandbox checks were taken and could not be recorded: %v", err)
		return step
	}
	step.Outcome, step.SandboxReading = runstate.StepRan, &reading
	step.Detail = reason + "; " + reading.Says()
	if failed := reading.Failed(); len(failed) > 0 {
		step.Detail = fmt.Sprintf("%d SANDBOX CHECKS FAILED: %s; %s", len(failed), sandboxCheckNames(failed), step.Detail)
	}
	return step
}

// sandboxDue is why the checks are due, or where they are not, why not.
func sandboxDue(newest *runstate.SandboxReading, provider domain.Backend, version string, now time.Time) (reason, notDue string) {
	switch {
	case newest == nil:
		return "no earlier sandbox checks are recorded", ""
	case newest.Provider != provider || newest.Version != version:
		return fmt.Sprintf("the last sandbox checks were on %s %s and %s %s is installed", newest.Provider, newest.Version, provider, version), ""
	case !now.Before(newest.TakenAt.Add(sandboxCheckEvery)):
		return fmt.Sprintf("the last sandbox checks were at %s", local(newest.TakenAt)), ""
	}
	return "", fmt.Sprintf("the sandbox checks were %s; next due at %s, or when the installed version changes", newest.Says(), local(newest.TakenAt.Add(sandboxCheckEvery)))
}

// runSandboxChecks takes the checks in a throwaway folder and removes it. One
// left by a process that was killed is cleared by the temporary folders step.
func (p *Pass) runSandboxChecks(ctx context.Context, provider SandboxProvider) ([]backend.SandboxCheck, error) {
	folder, remove, err := checks.MakeTemporaryFolder(p.SandboxTemporary, SandboxCheckFolder)
	if err != nil {
		return nil, err
	}
	taken, err := provider.Check(ctx, folder)
	if removeErr := remove(); removeErr != nil {
		p.log("the sandbox checks' throwaway folder is left for a later pass to clear: %v", removeErr)
	}
	return taken, err
}

// reportSandbox files the one report of a reading's failing checks, and says
// what became of it.
func (p *Pass) reportSandbox(reading runstate.SandboxReading) string {
	if p.Reports == nil {
		return "no report pile is wired, so the development manager could not be told"
	}
	failed := reading.Failed()
	fingerprint := sandboxFingerprint(reading)
	if p.sandboxFiled == nil {
		filed := map[string]bool{}
		if lister, ok := p.Reports.(ReportList); ok {
			reports, err := lister.List()
			if err != nil {
				return fmt.Sprintf("the reports already filed could not be read, so none was filed and the next pass tries again: %v", err)
			}
			for _, earlier := range reports {
				if known, ok := strings.CutPrefix(earlier.RunID, sandboxRunPrefix); ok {
					filed[known] = true
				}
			}
		}
		p.sandboxFiled = filed
	}
	if p.sandboxFiled[fingerprint] {
		return "the development manager was already told of these failing checks"
	}
	var said []string
	for _, check := range failed {
		said = append(said, fmt.Sprintf("%s: %s", check.Name, check.Line))
	}
	message := fmt.Sprintf("The live checks of the provider's sandbox were %s. What failed: %s. "+
		"A developer or reviewer run depends on each of these, so runs on this version may fail, or be able to write where they should not. "+
		"No run is stopped for it: what to do about this version is yours to decide. This is reported once for each version and set of failing checks.",
		reading.Says(), strings.Join(said, "; "))
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning,
		For:      domain.RoleDevelopmentManager,
		Message:  oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)),
	}}, report.Attribution{
		Role:         report.HarnessReporter,
		RunID:        sandboxRunPrefix + fingerprint,
		Build:        p.Build,
		ProductID:    p.Product,
		RepositoryID: p.RepositoryID,
	}, p.now())
	if err == nil {
		err = p.Reports.Append(collected[0])
	}
	if err != nil {
		return fmt.Sprintf("the development manager could not be told, and the next pass tries again: %v", err)
	}
	p.sandboxFiled[fingerprint] = true
	return "the development manager was told"
}

func sandboxCheckNames(failed []backend.SandboxCheck) string {
	names := make([]string, 0, len(failed))
	for _, check := range failed {
		names = append(names, check.Name)
	}
	return strings.Join(names, ", ")
}

// sandboxFingerprint knows a reading's failing checks again by the provider,
// the version and their names, and not by what each session said.
func sandboxFingerprint(reading runstate.SandboxReading) string {
	sum := sha256.Sum256([]byte(string(reading.Provider) + "\x00" + reading.Version + "\x00" + sandboxCheckNames(reading.Failed())))
	return hex.EncodeToString(sum[:6])
}
