package gitworktree

import (
	"context"
	"fmt"
)

// TargetHolding names the newest copy of a target branch this repository has
// that holds a commit: the local branch where it holds it, and otherwise the
// last copy of the branch fetched from the remote, read first from the
// harness's own record of its last fetch (FetchedTargetRef) and then from Git's
// remote-tracking branch. It answers found false where none of them holds the
// commit yet, which is the local branch not having caught up with a change that
// landed on the remote. Nothing is fetched: it reads only this repository.
//
// It is what a document held until a work item closes has its links checked
// against when the hold lifts, so that it is never checked against a copy of
// the target older than the item's landing
// (docs/designs/document-landing-route.md, rule 8).
func (m *Manager) TargetHolding(ctx context.Context, branch, commit string) (string, bool, error) {
	if !commitPattern.MatchString(commit) {
		return "", false, fmt.Errorf("commit %q is invalid", commit)
	}
	if err := validateTargetBranch(branch); err != nil {
		return "", false, err
	}
	local, err := m.resolveBranchCommit(ctx, branch)
	if err != nil {
		return "", false, err
	}
	copies := []string{local}
	// The harness's record of a fetch is a commit whose parent is the fetched
	// target; either copy may be missing, which is a repository never fetched.
	if fetched, err := m.resolveCommit(ctx, FetchedTargetRef(branch)+"^1"); err == nil {
		copies = append(copies, fetched)
	}
	if m.remote != "" {
		if tracking, err := m.resolveCommit(ctx, "refs/remotes/"+m.remote+"/"+branch+"^{commit}"); err == nil {
			copies = append(copies, tracking)
		}
	}
	for _, candidate := range copies {
		holds, err := m.descendsFrom(ctx, commit, candidate)
		if err != nil {
			return "", false, err
		}
		if holds {
			return candidate, true, nil
		}
	}
	return "", false, nil
}
