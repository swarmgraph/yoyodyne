package publish

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// WorkflowJobResult is what GitHub says of one job of a workflow on one
// commit, and the page that shows it.
type WorkflowJobResult struct {
	Result CheckResult
	Link   string
}

// maxWorkflowRunsRead bounds how many runs of one workflow on one commit are
// read. A push starts one, and starting it again is another attempt of it.
const maxWorkflowRunsRead = 5

// WorkflowJobs is what the named jobs of one workflow, named by its file in
// .github/workflows, came to for a push to branch that left it at commit, by
// the job's name. Only such a run is read: a pull request's run is of its head
// or of a trial merge, and may pass without running for a change made only of
// documents. A run GitHub returns for any other commit, event, branch or
// workflow is refused. A job GitHub has not started in a run that is not over is
// pending, and one it never ran for the commit is absent.
//
// A job may have been tried more than once. A failure stands until a later try
// passes: one cancelled, skipped or still running after it does not take it
// back.
func (g GitHub) WorkflowJobs(ctx context.Context, workflow, commit, branch string, names []string) (map[string]WorkflowJobResult, error) {
	commit = strings.ToLower(strings.TrimSpace(commit))
	if !fullCommitPattern.MatchString(commit) {
		return nil, fmt.Errorf("commit %q is not a full commit identifier", commit)
	}
	if workflow == "" || workflow != path.Base(workflow) || branch == "" {
		return nil, fmt.Errorf("workflow %q on branch %q does not name a workflow file and a branch", workflow, branch)
	}
	what := fmt.Sprintf("ask GitHub for the runs of %s on %s", workflow, commit)
	var runs []struct {
		ID     int64  `json:"id"`
		Commit string `json:"head_sha"`
		Branch string `json:"head_branch"`
		Event  string `json:"event"`
		Path   string `json:"path"`
		Status string `json:"status"`
		Link   string `json:"html_url"`
	}
	query := url.Values{"head_sha": {commit}, "event": {"push"}, "branch": {branch}, "per_page": {fmt.Sprint(maxWorkflowRunsRead)}}
	if err := g.readList(ctx, what, "repos/{owner}/{repo}/actions/workflows/"+url.PathEscape(workflow)+"/runs?"+query.Encode(),
		"[(.workflow_runs // [])[] | {id, head_sha, head_branch, event, path, status, html_url}]", &runs); err != nil {
		return nil, err
	}
	tries := map[string][]WorkflowJobResult{}
	// GitHub lists the newest run first, and the tries are read oldest first.
	for index := len(runs) - 1; index >= 0; index-- {
		run := runs[index]
		file, _, _ := strings.Cut(run.Path, "@")
		if !strings.EqualFold(run.Commit, commit) || run.Event != "push" || run.Branch != branch || file != ".github/workflows/"+workflow {
			return nil, fmt.Errorf("%s: GitHub answered with run %d, of %s for a %s on %s at %s, which is not what was asked for", what, run.ID, run.Path, run.Event, run.Branch, run.Commit)
		}
		var jobs []struct {
			Name       string `json:"name"`
			Commit     string `json:"head_sha"`
			Attempt    int    `json:"run_attempt"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			Link       string `json:"html_url"`
		}
		if err := g.readList(ctx, what, fmt.Sprintf("repos/{owner}/{repo}/actions/runs/%d/jobs?filter=all&per_page=100", run.ID),
			"[(.jobs // [])[] | {name, head_sha, run_attempt, status, conclusion, html_url}]", &jobs); err != nil {
			return nil, err
		}
		sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].Attempt < jobs[j].Attempt })
		started := map[string]bool{}
		for _, job := range jobs {
			if !strings.EqualFold(job.Commit, commit) {
				return nil, fmt.Errorf("%s: GitHub answered with job %q of commit %s, which is not the commit asked about", what, job.Name, job.Commit)
			}
			started[job.Name] = true
			tries[job.Name] = append(tries[job.Name], WorkflowJobResult{Result: checkResult(job.Status, job.Conclusion), Link: job.Link})
		}
		for _, name := range names {
			if !started[name] && !strings.EqualFold(run.Status, "completed") {
				tries[name] = append(tries[name], WorkflowJobResult{Result: CheckPending, Link: run.Link})
			}
		}
	}
	results := map[string]WorkflowJobResult{}
	for _, name := range names {
		if tried := tries[name]; len(tried) > 0 {
			results[name] = settledTry(tried)
		}
	}
	return results, nil
}

// settledTry is what a job's tries, oldest first, come to: the newest one,
// except that a failure before it stands unless a later try passed, and a pass
// before one that was cancelled or skipped still counts.
func settledTry(tried []WorkflowJobResult) WorkflowJobResult {
	newest := tried[len(tried)-1]
	for index := len(tried) - 1; index >= 0; index-- {
		switch tried[index].Result {
		case CheckFailed:
			return tried[index]
		case CheckPassed:
			if newest.Result == CheckPending {
				return newest
			}
			return tried[index]
		}
	}
	return newest
}

// readList reads one list from GitHub, reduced by query inside gh.
func (g GitHub) readList(ctx context.Context, what, endpoint, query string, into any) error {
	result, err := g.apiQuery(ctx, "GET", endpoint, "--jq", query)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return g.forgeFailure(what, result)
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Stdout)), into); err != nil {
		return fmt.Errorf("%s: decode the answer: %w", what, err)
	}
	return nil
}
