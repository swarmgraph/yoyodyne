package publish

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func workflowJobs(t *testing.T, run string, jobs ...string) (map[string]WorkflowJobResult, *scriptedRunner, error) {
	t.Helper()
	ok := func(stdout string) execution.ProcessResult {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}
	}
	runner := &scriptedRunner{}
	runner.reply("remote get-url", ok("https://example.invalid/acme/thing\n"))
	runner.reply("workflows/ci.yml/runs?", ok("["+run+"]"))
	runner.reply("actions/runs/7/jobs?", ok("["+strings.Join(jobs, ",")+"]"))
	results, err := GitHub{Runner: runner}.WorkflowJobs(context.Background(), "ci.yml", askedCommit, "main", []string{"test", "race"})
	return results, runner, err
}

func pushRun(commit, branch, event, path, status string) string {
	return fmt.Sprintf(`{"id":7,"head_sha":%q,"head_branch":%q,"event":%q,"path":%q,"status":%q,"html_url":"run"}`, commit, branch, event, path, status)
}

func job(name, commit string, attempt int, status, conclusion string) string {
	return fmt.Sprintf(`{"name":%q,"head_sha":%q,"run_attempt":%d,"status":%q,"conclusion":%q,"html_url":"https://example.invalid/%s/%d"}`, name, commit, attempt, status, conclusion, name, attempt)
}

const ciPath = ".github/workflows/ci.yml"

// The jobs asked for come back with their results and links, a job nobody asked
// for does not, and GitHub is asked only for pushes to the branch at the commit.
func TestWorkflowJobsReadsAPushOfTheCommit(t *testing.T) {
	t.Parallel()
	results, runner, err := workflowJobs(t, pushRun(askedCommit, "main", "push", ciPath, "completed"),
		job("test", askedCommit, 1, "completed", "success"), job("other", askedCommit, 1, "completed", "success"))
	if err != nil || len(results) != 1 || results["test"] != (WorkflowJobResult{Result: CheckPassed, Link: "https://example.invalid/test/1"}) {
		t.Fatalf("WorkflowJobs() = %+v, %v; want test alone, passed", results, err)
	}
	asked := fmt.Sprint(runner.commands)
	for _, want := range []string{"head_sha=" + askedCommit, "event=push", "branch=main"} {
		if !strings.Contains(asked, want) {
			t.Errorf("GitHub was asked %s, want %s in it", asked, want)
		}
	}
}

// A run or a job that is not a push of this commit to the branch by this
// workflow is refused, whatever its result.
func TestWorkflowJobsRefusesAnythingElse(t *testing.T) {
	t.Parallel()
	other := strings.Repeat("b", 40)
	for name, run := range map[string]string{
		"another commit":     pushRun(other, "main", "push", ciPath, "completed"),
		"a pull request":     pushRun(askedCommit, "main", "pull_request", ciPath, "completed"),
		"another branch":     pushRun(askedCommit, "topic", "push", ciPath, "completed"),
		"another workflow":   pushRun(askedCommit, "main", "push", ".github/workflows/else.yml", "completed"),
		"a job of another's": pushRun(askedCommit, "main", "push", ciPath, "completed"),
	} {
		commit := askedCommit
		if name == "a job of another's" {
			commit = other
		}
		if results, _, err := workflowJobs(t, run, job("test", commit, 1, "completed", "success")); err == nil {
			t.Errorf("%s: WorkflowJobs() = %+v, want it refused", name, results)
		}
	}
	if _, err := (GitHub{Runner: &scriptedRunner{}}).WorkflowJobs(context.Background(), "ci.yml", askedCommit[:12], "main", nil); err == nil {
		t.Error("a shortened commit was accepted")
	}
}

// A job tried more than once: a failure stands until a later try passes.
func TestWorkflowJobsSettlesAJobTriedAgain(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		tries [][2]string
		want  CheckResult
	}{
		"failed, then passed":    {[][2]string{{"completed", "failure"}, {"completed", "success"}}, CheckPassed},
		"failed, then cancelled": {[][2]string{{"completed", "failure"}, {"completed", "cancelled"}}, CheckFailed},
		"failed, then running":   {[][2]string{{"completed", "failure"}, {"in_progress", ""}}, CheckFailed},
		"passed, then failed":    {[][2]string{{"completed", "success"}, {"completed", "failure"}}, CheckFailed},
		"passed, then running":   {[][2]string{{"completed", "success"}, {"in_progress", ""}}, CheckPending},
		"passed, then cancelled": {[][2]string{{"completed", "success"}, {"completed", "cancelled"}}, CheckPassed},
		"cancelled":              {[][2]string{{"completed", "cancelled"}}, CheckCancelled},
		"skipped":                {[][2]string{{"completed", "skipped"}}, CheckSkipped},
	} {
		var jobs []string
		for index, try := range test.tries {
			// Newest first, so the order they are read in is not the order given.
			jobs = append([]string{job("test", askedCommit, index+1, try[0], try[1])}, jobs...)
		}
		results, _, err := workflowJobs(t, pushRun(askedCommit, "main", "push", ciPath, "completed"), jobs...)
		if err != nil || results["test"].Result != test.want {
			t.Errorf("%s: %+v, %v; want %s", name, results, err, test.want)
		}
	}
}

// A job a run has yet to start is pending while the run is not over, and
// absent once it is.
func TestWorkflowJobsSaysAJobNotStartedIsPending(t *testing.T) {
	t.Parallel()
	results, _, err := workflowJobs(t, pushRun(askedCommit, "main", "push", ciPath, "queued"))
	if err != nil || results["race"].Result != CheckPending {
		t.Errorf("a queued run gave %+v, %v; want race pending", results, err)
	}
	results, _, err = workflowJobs(t, pushRun(askedCommit, "main", "push", ciPath, "completed"))
	if err != nil || len(results) != 0 {
		t.Errorf("a finished run without the job gave %+v, %v; want nothing", results, err)
	}
}
