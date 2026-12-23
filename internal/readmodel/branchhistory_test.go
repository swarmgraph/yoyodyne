package readmodel

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// historyCounter is a repository that counts how often a branch's history is
// listed, and how often one commit is asked about on its own.
type historyCounter struct {
	branchCounter
	history  map[string]bool
	listed   int
	contains int
	descends int
	added    int
	refuse   bool
}

func (c *historyCounter) BranchHistory(context.Context, string) (map[string]bool, error) {
	c.listed++
	if c.refuse {
		return nil, errors.New("git would not list it")
	}
	return c.history, nil
}

func (c *historyCounter) ContainsCommit(_ context.Context, commit, _ string) (bool, error) {
	c.contains++
	return c.history[commit], nil
}

func (c *historyCounter) CommitDescendsFrom(context.Context, string, string) (bool, error) {
	c.descends++
	return true, nil
}

func (c *historyCounter) FirstAdded(context.Context, string, string) (string, error) {
	c.added++
	return "added", nil
}

// One reading answers whether each commit recorded for an epic's members is on
// its target branch from one listing of that branch, however many commits it
// checks, and asks each other question about two commits once; a listing that
// fails leaves each commit to be asked about on its own, with the same answers.
func TestOneReadingListsATargetBranchOnceForEveryCommitItChecks(t *testing.T) {
	t.Parallel()
	for _, refuse := range []bool{false, true} {
		repository := &historyCounter{history: map[string]bool{}, refuse: refuse}
		var commits []string
		for index := range 240 {
			commit := fmt.Sprintf("%040x", index+1)
			commits = append(commits, commit)
			repository.history[commit] = index%2 == 0
		}
		look := Sources{Remains: repository}.lookingOnce().Remains.(TargetContents)
		firsts := look.(DocumentFirstLandings)
		for round := range 2 {
			for index, commit := range commits {
				on, err := look.ContainsCommit(context.Background(), commit, "main")
				if err != nil || on != (index%2 == 0) {
					t.Fatalf("round %d: ContainsCommit(%s) = %v, %v", round, commit, on, err)
				}
			}
			if _, err := firsts.CommitDescendsFrom(context.Background(), commits[0], commits[1]); err != nil {
				t.Fatal(err)
			}
			if _, err := firsts.FirstAdded(context.Background(), commits[0], "docs/designs/a.md"); err != nil {
				t.Fatal(err)
			}
		}
		if repository.listed != 1 {
			t.Fatalf("with the listing refused = %v the branch was listed %d times, want once", refuse, repository.listed)
		}
		if want := map[bool]int{false: 0, true: 2 * len(commits)}[refuse]; repository.contains != want {
			t.Fatalf("with the listing refused = %v, %d commits were asked about on their own, want %d", refuse, repository.contains, want)
		}
		if repository.descends != 1 || repository.added != 1 {
			t.Fatalf("the same two questions were asked %d and %d times, want once each", repository.descends, repository.added)
		}
	}
}
