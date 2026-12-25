package publish

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The reads and the one act the release step makes to find a release tag
// GitHub holds no published release for (docs/designs/unpublished-release-tags.md).
// Every read is one question; none of them changes anything, and the act is
// the same run again AskChecksAgain makes for a check.

// ReleaseWorkflow is the file name of the release workflow, which runs on every
// pushed tag starting with v and creates the release page.
const ReleaseWorkflow = "release.yml"

// RemoteTag is one tag on the remote: its name, the commit it names, and the
// tag object where it is an annotated tag.
type RemoteTag struct {
	Name   string
	Commit string
	// Object is the annotated tag's own object, and empty for a tag that names
	// its commit directly.
	Object string
}

// ReleaseRun is one run of the release workflow.
type ReleaseRun struct {
	ID         int64     `json:"id"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	Attempt    int       `json:"run_attempt"`
	CreatedAt  time.Time `json:"created_at"`
	StartedAt  time.Time `json:"run_started_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Ended reports a run GitHub says has finished, whatever way it finished.
func (r ReleaseRun) Ended() bool { return strings.EqualFold(r.Status, "completed") }

// RemoteTags lists the tags the remote holds, each with the commit it names.
func (g GitHub) RemoteTags(ctx context.Context) ([]RemoteTag, error) {
	result, err := g.Runner.Run(ctx, execution.Command{
		Name: g.gitBinary(), Args: []string{"-C", g.Dir, "ls-remote", "--tags", g.remoteName()},
		Env: execution.ForgeEnvironment(nil), Timeout: g.timeout(),
		Redactor: execution.NewRedactor(g.RedactValues...),
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("list the tags on %s: %w", g.remoteName(), err)
	}
	if result.Status != execution.ProcessSucceeded {
		return nil, fmt.Errorf("list the tags on %s: %s", g.remoteName(), execution.DescribeEnding(result, nil, g.redact(firstLine(strings.TrimSpace(result.Stderr)))))
	}
	return parseRemoteTags(result.Stdout), nil
}

// parseRemoteTags reads `git ls-remote --tags`: an annotated tag is listed
// once as its own object and once, with ^{} after its name, as the commit it
// names.
func parseRemoteTags(stdout string) []RemoteTag {
	byName := map[string]*RemoteTag{}
	var order []string
	for _, line := range strings.Split(stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "refs/tags/") {
			continue
		}
		name := strings.TrimPrefix(fields[1], "refs/tags/")
		peeled := strings.HasSuffix(name, "^{}")
		name = strings.TrimSuffix(name, "^{}")
		tag, seen := byName[name]
		if !seen {
			tag = &RemoteTag{Name: name}
			byName[name] = tag
			order = append(order, name)
		}
		if peeled {
			if tag.Object == "" {
				tag.Object = tag.Commit
			}
			tag.Commit = fields[0]
		} else if tag.Commit == "" {
			tag.Commit = fields[0]
		} else {
			tag.Object = fields[0]
		}
	}
	tags := make([]RemoteTag, 0, len(order))
	for _, name := range order {
		tags = append(tags, *byName[name])
	}
	return tags
}

// PublishedReleases is the tags GitHub holds a published release for: one
// that is not a draft. It reads the newest hundred releases, which is far more
// than the release step ever looks back over.
func (g GitHub) PublishedReleases(ctx context.Context) (map[string]bool, error) {
	what := "ask GitHub for the repository's releases"
	result, err := g.apiQuery(ctx, "GET", "repos/{owner}/{repo}/releases?per_page=100",
		"--jq", "[.[] | {tag_name, draft}]")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return nil, g.forgeFailure(what, result)
	}
	var releases []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Stdout)), &releases); err != nil {
		return nil, fmt.Errorf("decode the repository's releases: %w", err)
	}
	published := map[string]bool{}
	for _, release := range releases {
		if !release.Draft {
			published[release.Tag] = true
		}
	}
	return published, nil
}

// ReleaseRuns lists the release workflow's runs on one commit, newest first.
func (g GitHub) ReleaseRuns(ctx context.Context, commit string) ([]ReleaseRun, error) {
	commit = strings.ToLower(strings.TrimSpace(commit))
	if !fullCommitPattern.MatchString(commit) {
		return nil, fmt.Errorf("commit %q is not a full commit identifier", commit)
	}
	what := "ask GitHub for the release workflow's runs on " + commit
	result, err := g.apiQuery(ctx, "GET", "repos/{owner}/{repo}/actions/workflows/"+ReleaseWorkflow+"/runs?head_sha="+commit+"&per_page=20",
		"--jq", "[(.workflow_runs // [])[] | {id, status, conclusion, run_attempt, created_at, run_started_at, updated_at}]")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return nil, g.forgeFailure(what, result)
	}
	var runs []ReleaseRun
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Stdout)), &runs); err != nil {
		return nil, fmt.Errorf("decode the release workflow's runs on %s: %w", commit, err)
	}
	sortRunsNewestFirst(runs)
	return runs, nil
}

func sortRunsNewestFirst(runs []ReleaseRun) {
	for i := 1; i < len(runs); i++ {
		for j := i; j > 0 && runs[j].CreatedAt.After(runs[j-1].CreatedAt); j-- {
			runs[j], runs[j-1] = runs[j-1], runs[j]
		}
	}
}

// TagDate is when a tag was made: the tag's own date for an annotated tag, and
// the date of the commit it names otherwise.
func (g GitHub) TagDate(ctx context.Context, tag RemoteTag) (time.Time, error) {
	endpoint, field := "repos/{owner}/{repo}/commits/"+url.PathEscape(tag.Commit), ".commit.committer.date"
	if tag.Object != "" {
		endpoint, field = "repos/{owner}/{repo}/git/tags/"+url.PathEscape(tag.Object), ".tagger.date"
	}
	what := "ask GitHub when " + tag.Name + " was made"
	result, err := g.apiQuery(ctx, "GET", endpoint, "--jq", field)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return time.Time{}, g.forgeFailure(what, result)
	}
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(result.Stdout))
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: GitHub answered %q, which is not a time", what, strings.TrimSpace(result.Stdout))
	}
	return at, nil
}

// RunReleaseAgain asks GitHub to run a release workflow run again: one that has
// not ended is cancelled first, as AskChecksAgain does for a check. A refusal
// of the token's access is marked ErrForgeAccessRefused.
func (g GitHub) RunReleaseAgain(ctx context.Context, run ReleaseRun) error {
	if !run.Ended() {
		if err := g.forceCancel(ctx, workflowRun{ID: run.ID, Status: run.Status, Conclusion: run.Conclusion}); err != nil {
			return err
		}
	}
	return g.rerunWorkflow(ctx, run.ID)
}
