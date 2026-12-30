package releasecut

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Which of a release's checks GitHub has already answered for.
//
// The commit being tagged was pushed to the default branch, and the project's
// own workflow ran its checks on it there. A finished success for that exact
// commit is taken in place of running the check here again. The checks GitHub
// answers for are only those named, each with its workflow and job, in the
// list the commit itself carries (ChecksList); a commit with no list is checked
// here whole. For each listed check:
//
//   - passed there: accepted, and recorded with its link;
//   - failed there: the release stops. Nothing is run here to overrule it, and
//     only a later pass of the same commit there lets the release go on;
//   - still running, or GitHub not answering: a later pass asks again, and
//     after GitHubWaitLimit the check runs here;
//   - anything else, such as cancelled, skipped or never run: it runs here.

// ChecksList is where a repository names the checks GitHub answers for. A line
// is a local check, the workflow file and the job, separated by "|". Blank
// lines and lines starting with "#" say nothing.
const ChecksList = "scripts/release-checks.github"

const (
	// GitHubWaitLimit is how long a release waits for GitHub to finish a check,
	// or to answer, before running the check here. GitHub's jobs are each given
	// an hour or less.
	GitHubWaitLimit = 2 * time.Hour
	// TurnWait is how long one release waits in line behind other runs' heavy
	// checks, over everything it runs, before it is the next to go.
	TurnWait = 30 * time.Minute
)

// CheckResults is what the cut asks GitHub. It is satisfied by publish.GitHub.
type CheckResults interface {
	WorkflowJobs(ctx context.Context, workflow, commit, branch string, names []string) (map[string]publish.WorkflowJobResult, error)
}

// Turns is the line for the machine's heavy checks. It is satisfied by
// orchestrator.HeavyCheckPermits.
type Turns interface {
	// AcquireForRelease waits for a place, and after nextAfter in line is the
	// next given one.
	AcquireForRelease(ctx context.Context, ask checks.PermitAsk, nextAfter time.Duration) (checks.Permit, error)
}

// ListedCheck is one check GitHub answers for: the command that runs it here,
// and the workflow file and job that run it there.
type ListedCheck struct {
	Command, Workflow, Job string
}

// ParseChecksList reads a ChecksList. A line that does not name all three, or a
// check or job named twice, is refused, so no result is ever matched by guess.
func ParseChecksList(text string) ([]ListedCheck, error) {
	var listed []ListedCheck
	seen := map[string]bool{}
	for number, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "|")
		for index := range fields {
			fields[index] = strings.TrimSpace(fields[index])
		}
		if len(fields) != 3 || fields[0] == "" || fields[1] == "" || fields[2] == "" || strings.Contains(fields[1], "/") {
			return nil, fmt.Errorf("line %d, %q, is not a check, a workflow file name and a job separated by |", number+1, line)
		}
		check := ListedCheck{Command: fields[0], Workflow: fields[1], Job: fields[2]}
		job := check.Workflow + "|" + check.Job
		if seen[check.Command] || seen[job] {
			return nil, fmt.Errorf("line %d, %q, names a check or a job an earlier line names", number+1, line)
		}
		seen[check.Command], seen[job] = true, true
		listed = append(listed, check)
	}
	if len(listed) == 0 {
		return nil, errors.New("it names no check")
	}
	return listed, nil
}

// hereCheck is a listed check that runs here, and why GitHub's result was not
// taken.
type hereCheck struct {
	command, why string
}

func (h hereCheck) says() string { return h.command + ", because " + h.why }

// checkPlan is where a release's checks run. Without a list everything runs
// here, in one launch of the script.
type checkPlan struct {
	listed bool
	here   []hereCheck
}

// askGitHub settles which listed checks run here. It writes what GitHub said on
// refused, which every record of this cut is made from, and returns the step's
// outcome where the release goes no further on this pass.
func (c *Cutter) askGitHub(ctx context.Context, cuts []runstate.ReleaseCut, refused *runstate.ReleaseCut, branch string) (checkPlan, *runstate.SweepStep) {
	stop := func(step runstate.SweepStep) (checkPlan, *runstate.SweepStep) { return checkPlan{}, &step }
	step := runstate.SweepStep{Name: StepName}
	version, commit := refused.Version, refused.Commit
	if c.GitHub == nil {
		return checkPlan{}, nil
	}
	_, present, err := c.blob(ctx, commit, ChecksList)
	if err != nil {
		return stop(failed(step, fmt.Sprintf("whether commit %s carries %s could not be read: %v", short(commit), ChecksList, err)))
	}
	if !present {
		return checkPlan{}, nil
	}
	text, err := c.git(ctx, c.Repository, gitTimeout, "show", commit+":"+ChecksList)
	if err != nil {
		return stop(failed(step, fmt.Sprintf("%s at commit %s could not be read: %v", ChecksList, short(commit), err)))
	}
	listed, err := ParseChecksList(text)
	if err != nil {
		return stop(failed(step, fmt.Sprintf("%s was not cut, because %s at commit %s cannot be followed: %v", version, ChecksList, short(commit), err)))
	}

	failedBefore := map[string]string{}
	for _, cut := range cuts {
		if cut.Key() == refused.Key() {
			refused.GitHubAskedAt = cut.GitHubAskedAt
			for _, result := range cut.GitHubFailed {
				failedBefore[result.Check] = result.Link
			}
		}
	}
	jobs := map[string][]string{}
	for _, check := range listed {
		jobs[check.Workflow] = append(jobs[check.Workflow], check.Job)
	}
	answers, unanswered := map[string]map[string]publish.WorkflowJobResult{}, map[string]error{}
	for workflow, names := range jobs {
		answers[workflow], unanswered[workflow] = c.GitHub.WorkflowJobs(ctx, workflow, commit, branch, names)
	}

	plan := checkPlan{listed: true}
	var late []hereCheck
	for _, check := range listed {
		result := answers[check.Workflow][check.Job]
		link, before := failedBefore[check.Command]
		switch {
		case unanswered[check.Workflow] == nil && result.Result == publish.CheckPassed:
			refused.GitHubResults = append(refused.GitHubResults, runstate.ReleaseCheckResult{Check: check.Command, Link: result.Link})
		case unanswered[check.Workflow] == nil && result.Result == publish.CheckFailed:
			refused.GitHubFailed = append(refused.GitHubFailed, runstate.ReleaseCheckResult{Check: check.Command, Link: result.Link})
		case before:
			refused.GitHubFailed = append(refused.GitHubFailed, runstate.ReleaseCheckResult{Check: check.Command, Link: link})
		case unanswered[check.Workflow] != nil:
			late = append(late, hereCheck{check.Command, "GitHub did not answer (" + oneline.Fold(unanswered[check.Workflow].Error(), maxQuotedLineBytes) + ")"})
		case result.Result == publish.CheckPending:
			late = append(late, hereCheck{check.Command, "GitHub had not finished it"})
		case result.Result == "":
			plan.here = append(plan.here, hereCheck{check.Command, "GitHub has no result for it on this commit"})
		default:
			plan.here = append(plan.here, hereCheck{check.Command, fmt.Sprintf("GitHub's result for it was %s", result.Result)})
		}
	}

	if len(refused.GitHubFailed) > 0 {
		var said []string
		for _, result := range refused.GitHubFailed {
			said = append(said, result.Check+" ("+result.Link+")")
		}
		refused.AwaitingGitHub = true
		refused.Detail = runstate.BoundReleaseCutText(fmt.Sprintf("no tag was written for %s at %s when GitHub was asked at %s, and nothing was run here in place of the checks GitHub says failed on that commit: %s",
			version, short(commit), local(c.now()), strings.Join(said, ", ")))
		refused.Reported = true
		refused.Noted = notedBefore(cuts, version, func(cut runstate.ReleaseCut) bool {
			return len(cut.GitHubFailed) > 0 && sameRefusal(cut.Detail, refused.Detail)
		})
		return stop(c.record(ctx, *refused, runstate.StepRan, refused.Detail))
	}
	if len(late) == 0 {
		return plan, nil
	}
	asked := c.now().UTC()
	if refused.GitHubAskedAt == nil {
		refused.GitHubAskedAt = &asked
	}
	if until := refused.GitHubAskedAt.Add(GitHubWaitLimit); asked.Before(until) {
		var said []string
		for _, check := range late {
			said = append(said, check.says())
		}
		waiting := *refused
		waiting.AwaitingGitHub = true
		// Nothing is said on the item for a wait that ends by itself.
		waiting.Noted, waiting.Reported = true, true
		waiting.Detail = runstate.BoundReleaseCutText(fmt.Sprintf("%s waits for GitHub's checks of %s, and each later pass asks again until %s, after which they run here: %s",
			version, short(commit), local(until), strings.Join(said, "; ")))
		return stop(c.record(ctx, waiting, runstate.StepSkipped, waiting.Detail))
	}
	for _, check := range late {
		check.why += fmt.Sprintf(" within %d hours of first being asked", int(GitHubWaitLimit.Hours()))
		plan.here = append(plan.here, check)
	}
	return plan, nil
}

// acceptedSays is the results taken from GitHub, for the release item's note.
func acceptedSays(results []runstate.ReleaseCheckResult) string {
	if len(results) == 0 {
		return ""
	}
	var said []string
	for _, result := range results {
		said = append(said, result.Check+" ("+result.Link+")")
	}
	return " Taken from GitHub's passing results for that commit, and not run here: " + strings.Join(said, "; ") + "."
}

// errPaused is a cut given up because the operator paused the harness while it
// waited its turn.
var errPaused = errors.New("the operator's pause was placed, or could not be read, once its turn among the machine's heavy checks came")

// waitInLine is how much longer one release waits in line in the ordinary
// order, over every place it asks for.
type waitInLine struct{ left time.Duration }

// takeTurn runs one command of the cut in a place of its own among the
// machine's heavy checks, waiting for it. turnFor is the check the place is
// asked for. The command's time limit starts when it launches.
func (c *Cutter) takeTurn(ctx context.Context, line *waitInLine, version, commit, turnFor string, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if c.Turns == nil {
		return c.Runner.Run(ctx, command, observer)
	}
	permit, err := c.Turns.AcquireForRelease(ctx, checks.PermitAsk{
		RunID: "release-cut-" + version, Commit: commit, Command: turnFor,
	}, max(line.left, time.Nanosecond))
	if err != nil {
		return execution.ProcessResult{}, fmt.Errorf("take a turn among the machine's heavy checks for %s: %w", turnFor, err)
	}
	line.left -= permit.Waited()
	if c.paused() {
		return execution.ProcessResult{}, errors.Join(errPaused, permit.Finish(execution.ProcessResult{}, 0))
	}
	command.Gate = &execution.LaunchGate{Hold: permit.Hold(), Register: permit.Register}
	result, err := c.Runner.Run(ctx, command, observer)
	if finished := permit.Finish(result, command.Timeout); finished != nil {
		return result, errors.Join(err, fmt.Errorf("give back the place %s ran in: %w", turnFor, finished))
	}
	return result, err
}
