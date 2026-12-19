package gitworktree

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// MergeCheck is what comparing a merge commit the forge made against the
// candidate that was checked found. The target branch does not require pull
// requests to be up to date with it, so the forge may merge a candidate onto a
// base nobody checked; the checks and the review judged the candidate built on
// RecordedBase, and the merge is the same revision only where it landed on that
// base and changed exactly what the candidate changed.
type MergeCheck struct {
	MergeCommit  string `json:"merge_commit"`
	Candidate    string `json:"candidate"`
	RecordedBase string `json:"recorded_base"`
	// FirstParent is the merge commit's first parent: the target branch as the
	// forge found it.
	FirstParent string `json:"first_parent"`
	// FilesDiffer names each path where the merge's files are not the
	// candidate's change applied to the first parent, sorted. Where the first
	// parent is the recorded base that is every path whose content or mode the
	// merge and the candidate left differently. Where the target had moved, a
	// file both the change and the commits since the base touched holds both
	// edits after a faithful merge, so it is named only where the merge left it
	// otherwise than replaying the change onto the first parent does.
	FilesDiffer []string `json:"files_differ,omitempty"`
	// Conflicts is set where the candidate's change does not apply cleanly to
	// the first parent, so no faithful merge of it exists there; the paths the
	// merge resolved some other way are among FilesDiffer.
	Conflicts bool `json:"conflicts,omitempty"`
}

// BaseDiffers reports a merge that landed on something other than the base the
// candidate was checked on.
func (c MergeCheck) BaseDiffers() bool { return c.FirstParent != c.RecordedBase }

// Matches reports a merge on the recorded base whose files are the candidate's.
func (c MergeCheck) Matches() bool {
	return !c.BaseDiffers() && len(c.FilesDiffer) == 0 && !c.Conflicts
}

// maxNamedPaths bounds the paths Says names, so a wholly different merge says
// so without listing a repository.
const maxNamedPaths = 10

// Says is the difference in plain words, and empty where the merge matches.
func (c MergeCheck) Says() string {
	var differences []string
	if c.BaseDiffers() {
		differences = append(differences, fmt.Sprintf("its first parent is %s, and the candidate was checked on %s", c.FirstParent, c.RecordedBase))
	}
	if len(c.FilesDiffer) > 0 {
		named := c.FilesDiffer
		more := ""
		if len(named) > maxNamedPaths {
			more = fmt.Sprintf(" and %d more", len(named)-maxNamedPaths)
			named = named[:maxNamedPaths]
		}
		differences = append(differences, fmt.Sprintf("its files are not the candidate's: %s%s differ", strings.Join(named, ", "), more))
	}
	if c.Conflicts {
		differences = append(differences, "the candidate's change does not apply cleanly to that first parent")
	}
	return strings.Join(differences, "; ")
}

// CheckMergeCommit compares a merge commit with the candidate it landed. All
// three commits must be in this repository, which holds once the remote target
// has been read after the merge. It reads and changes nothing.
func (m *Manager) CheckMergeCommit(ctx context.Context, mergeCommit, recordedBase, candidate string) (MergeCheck, error) {
	check := MergeCheck{MergeCommit: mergeCommit, Candidate: candidate, RecordedBase: recordedBase}
	for _, commit := range []string{mergeCommit, recordedBase, candidate} {
		if !commitPattern.MatchString(commit) {
			return check, fmt.Errorf("commit %q is invalid", commit)
		}
	}
	parents, err := m.parentsOf(ctx, mergeCommit)
	if err != nil {
		return check, err
	}
	if len(parents) == 0 {
		return check, fmt.Errorf("merge commit %s has no parent, so it landed nothing on a base", mergeCommit)
	}
	check.FirstParent = parents[0]
	expected, conflicts, err := m.replayOnto(ctx, recordedBase, check.FirstParent, candidate)
	if err != nil {
		return check, err
	}
	check.Conflicts = conflicts
	listed, err := m.run(ctx, "-C", m.repositoryRoot, "diff-tree", "-r", "-z", "--name-only", "--no-renames", expected, mergeCommit+"^{tree}")
	if err != nil {
		return check, err
	}
	if listed.Status != execution.ProcessSucceeded {
		return check, fmt.Errorf("compare merge %s with the change replayed onto %s failed with exit code %d: %s", mergeCommit, check.FirstParent, listed.ExitCode, strings.TrimSpace(listed.Stderr))
	}
	// The runner ends the output with a newline after git's last NUL.
	for _, path := range strings.Split(strings.TrimSuffix(listed.Stdout, "\n"), "\x00") {
		if path != "" {
			check.FilesDiffer = append(check.FilesDiffer, path)
		}
	}
	sort.Strings(check.FilesDiffer)
	return check, nil
}

// replayOnto is the tree the change from base to candidate makes when applied
// to onto, which is what a faithful merge of the candidate onto onto holds, and
// whether applying it conflicted. A conflicted tree carries the conflict
// markers, so a merge that resolved them is named as differing in those paths.
func (m *Manager) replayOnto(ctx context.Context, base, onto, candidate string) (string, bool, error) {
	merged, err := m.run(ctx, "-C", m.repositoryRoot, "merge-tree", "--write-tree", "--no-messages", "--merge-base="+base, onto, candidate)
	if err != nil {
		return "", false, err
	}
	if merged.Status != execution.ProcessSucceeded && merged.ExitCode != 1 {
		return "", false, fmt.Errorf("replay %s onto %s in memory failed with exit code %d: %s", candidate, onto, merged.ExitCode, strings.TrimSpace(merged.Stderr))
	}
	lines := strings.Fields(merged.Stdout)
	if len(lines) == 0 || !commitPattern.MatchString(lines[0]) {
		return "", false, fmt.Errorf("replay %s onto %s in memory answered %q", candidate, onto, strings.TrimSpace(merged.Stdout))
	}
	return lines[0], merged.ExitCode == 1, nil
}

// queueCandidateBranchMark is in the subject of the forge's merge of a merge
// queue candidate, which the forge names after the branch it merged. Such a
// candidate is a commit the harness built directly on the base it recorded, so
// the candidate's own first parent is that base.
const queueCandidateBranchMark = "/merge-queue/"

// LandedPullRequest is one commit on a target branch's first-parent history, as
// a landing through a pull request leaves it: the merge, the candidate it
// merged (its second parent), and the base that candidate was built on (the
// candidate's first parent).
type LandedPullRequest struct {
	Merge     string
	Candidate string
	Base      string
	Subject   string
	// QueueCandidate is a merge of a merge queue candidate, whose Base is the
	// base the harness recorded for it. For any other merge Base is only the
	// first parent of the merged commit, which says nothing about what was
	// checked, and the caller looks the recorded base up elsewhere.
	QueueCandidate bool
	// Unchecked is why no candidate or base could be read from the commit,
	// where none could: a squash or rebase merge leaves a single-parent commit.
	Unchecked string
}

// LandedPullRequests lists, oldest first, each commit on ref's first-parent
// history made after since. It reads this repository only.
func (m *Manager) LandedPullRequests(ctx context.Context, ref string, since time.Time) ([]LandedPullRequest, error) {
	result, err := m.run(ctx, "-C", m.repositoryRoot, "log", "--first-parent", "--reverse",
		"--since="+since.UTC().Format(time.RFC3339), "--format=%H %P%x09%s", ref, "--")
	if err != nil {
		return nil, err
	}
	if result.Status != execution.ProcessSucceeded {
		return nil, fmt.Errorf("list the landings on %s since %s failed with exit code %d: %s", ref, since.UTC().Format(time.RFC3339), result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	var landings []LandedPullRequest
	for _, line := range strings.Split(strings.TrimSpace(result.Stdout), "\n") {
		if line == "" {
			continue
		}
		heads, subject, _ := strings.Cut(line, "\t")
		fields := strings.Fields(heads)
		landed := LandedPullRequest{Merge: fields[0], Subject: subject}
		if len(fields) != 3 {
			landed.Unchecked = fmt.Sprintf("it has %d parents, so it is not a merge of a candidate", len(fields)-1)
			landings = append(landings, landed)
			continue
		}
		landed.Candidate = fields[2]
		landed.QueueCandidate = strings.Contains(subject, queueCandidateBranchMark)
		if !landed.QueueCandidate {
			landings = append(landings, landed)
			continue
		}
		parents, err := m.parentsOf(ctx, landed.Candidate)
		if err != nil {
			return nil, err
		}
		if len(parents) == 0 {
			landed.Unchecked = "its merged commit has no parent, so no base can be read"
		} else {
			landed.Base = parents[0]
		}
		landings = append(landings, landed)
	}
	return landings, nil
}
