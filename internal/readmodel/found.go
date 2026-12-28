package readmodel

import (
	"context"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// Look is the one way a surface finds out what a stopped run left: asked of the
// repository as the surface writes, never read off the run's removal flags.
// The hold the pull reads, the claim audit and the note it writes, the triage
// docket, and `yoyo status` all take one of these, so none of them can answer
// the question a way the others do not.
type Look func(run runstate.State) triage.Found

// Looking is the look one reading makes, over however many runs it asks about.
// Every run's branch is answered from one listing of the branches, made the
// first time a run is looked at (ListedOnce), so a reading makes its own look
// rather than keeping one, and reads its run records first. One run looked for
// alone is LookAt's.
func Looking(ctx context.Context, remains Remains, now func() time.Time) Look {
	return lookingIn(ctx, ListedOnce(remains), now)
}

// LookAt is the look for one run alone, with its branch asked of Git by name.
func LookAt(ctx context.Context, remains Remains, now func() time.Time, run runstate.State) triage.Found {
	return lookingIn(ctx, remains, now)(run)
}

// lookingIn is the look itself. A run that recorded neither a branch nor a
// worktree has nothing to look for and is answered without asking.
//
// remains may be nil, for a reading wired without a repository. It then answers
// from what the run's record says survived, and says in the answer that nothing
// looked, so no surface can pass a record off as a check. A look that fails
// answers nothing and says why, and triage.Found.Holds treats that as a change
// that may still be there.
func lookingIn(ctx context.Context, remains Remains, now func() time.Time) Look {
	if now == nil {
		now = time.Now
	}
	return func(run runstate.State) triage.Found {
		found := triage.Found{At: now(), Branch: run.Branch, WorktreePath: run.WorktreePath}
		if !found.Recorded() {
			return found
		}
		// The repository asked here is the project's. A run in the companion intent
		// repository has its branch and checkout there, so asking would answer for
		// a repository the run is not in; its record is read as written instead and
		// says that nothing looked.
		if remains == nil || run.Repository == runstate.RepositoryIntent {
			recorded := run.Artifacts()
			found.BranchThere = recorded.Branch != "" && !recorded.BranchRemoved
			found.WorktreeThere = recorded.WorktreePath != "" && !recorded.WorktreeRemoved
			found.Unchecked = "nothing was wired to look in the repository"
			if run.Repository == runstate.RepositoryIntent {
				found.Unchecked = "the run is in the companion intent repository, which this reading does not look in"
			}
			return found
		}
		survives, err := remains.Survives(ctx, gitworktree.Worktree{
			RunID:         run.RunID,
			WorkItemID:    run.WorkItemID,
			Path:          run.WorktreePath,
			Branch:        run.Branch,
			BaseCommit:    run.BaseCommit,
			TargetBranch:  run.TargetBranch,
			HarnessCommit: run.HarnessCommit,
		})
		if err != nil {
			found.Unknown = true
			found.Unchecked = boundUnchecked(fmt.Sprintf("the repository could not be asked (%v)", err))
			return found
		}
		found.BranchThere = run.Branch != "" && survives.BranchExists
		found.WorktreeThere = run.WorktreePath != "" && survives.WorktreePresent
		return found
	}
}

// LookFor is LookAt now.
func LookFor(ctx context.Context, remains Remains, run runstate.State) triage.Found {
	return LookAt(ctx, remains, nil, run)
}

// Recorded is the durable run state a listing looks the runs up in. It is
// satisfied by *runstate.Store.
type Recorded interface {
	Recorded() ([]runstate.State, error)
}

// LookForSummaries puts what the repository holds onto every summarized run
// that is over and did not succeed, which is the set `yoyo status` says
// preservation about. The summary names the run but not its base commit, which
// the repository's ownership check asks for, so each is looked for through the
// run's own record; where those records cannot be read the summaries say that
// nothing could be looked for, rather than falling back on the flags unsaid.
func LookForSummaries(ctx context.Context, remains Remains, recorded Recorded, summaries []runstate.RunSummary) {
	byID := map[string]runstate.State{}
	runs, err := recorded.Recorded()
	for _, run := range runs {
		byID[run.RunID] = run
	}
	look := Looking(ctx, remains, nil)
	for index := range summaries {
		summary := &summaries[index]
		if !summary.Status.Terminal() || summary.Outcome == runstate.OutcomeSucceeded {
			continue
		}
		run, known := byID[summary.RunID]
		if !known {
			if err == nil {
				continue
			}
			summary.Found = &triage.Found{
				At:           time.Now(),
				Branch:       summary.Branch,
				WorktreePath: summary.WorktreePath,
				Unknown:      true,
				Unchecked:    boundUnchecked(fmt.Sprintf("the run records could not be read to look for it (%v)", err)),
			}
			continue
		}
		found := look(run)
		summary.Found = &found
	}
}

func boundUnchecked(reason string) string {
	if len(reason) <= triage.MaxFoundUncheckedBytes {
		return reason
	}
	cut := triage.MaxFoundUncheckedBytes - len("...")
	for cut > 0 && !utf8.RuneStart(reason[cut]) {
		cut--
	}
	return reason[:cut] + "..."
}

// LookForPrices answers preservation beside each run's price from the same
// repository lookup as the hold. The price itself remains event-log evidence.
func LookForPrices(ctx context.Context, remains Remains, recorded Recorded, prices []runstate.ItemPrice) {
	runs, err := recorded.Recorded()
	byID := make(map[string]runstate.State, len(runs))
	for _, run := range runs {
		byID[run.RunID] = run
	}
	look := Looking(ctx, remains, nil)
	for i := range prices {
		for j := range prices[i].Runs {
			price := &prices[i].Runs[j]
			run, known := byID[price.RunID]
			if !known {
				reason := "the run record was not found"
				if err != nil {
					reason = fmt.Sprintf("the run records could not be read (%v)", err)
				}
				price.Found = &triage.Found{At: time.Now(), Unknown: true, Unchecked: boundUnchecked(reason)}
				price.Remains = price.Found.DescribeRemains()
				continue
			}
			found := look(run)
			price.Found = &found
			price.Remains = found.DescribeRemains()
		}
	}
}

// BranchListing is a repository that can list every local branch at once and
// answer a run's look from that list. It is satisfied by *gitworktree.Manager,
// with the questions a named epic asks of the same repository beside it.
type BranchListing interface {
	Remains
	TargetContents
	DocumentFirstLandings
	LocalBranches(ctx context.Context) (map[string]bool, error)
	SurvivesAmong(worktree gitworktree.Worktree, branches map[string]bool) (gitworktree.Survival, error)
}

// oneLook is the repository as one reading looks in it: every stopped run's
// branch is answered from one listing of the branches, made the first time a
// run is looked at, rather than by a Git command per run. A reading looks at
// every stopped run the product has kept, which on a product with thousands of
// runs was thousands of Git commands and most of a build's time. A listing
// that fails leaves each look to ask Git itself, as it did before.
type oneLook struct {
	BranchListing
	once     sync.Once
	branches map[string]bool
	err      error
	// mu guards what the reading has already asked of the repository about
	// commits: each target branch's history, listed once (BranchHistories),
	// and each answer about a commit, which never changes.
	mu         sync.Mutex
	histories  map[string]branchHistory
	descends   map[[2]string]bool
	firstAdded map[[2]string]string
}

// BranchHistories lists every commit in a local branch's history in one
// command. It is an optional capability of a BranchListing, satisfied by
// *gitworktree.Manager; a reading through one answers whether each commit
// recorded for an epic's members is on its target branch from one listing a
// branch, where asking each took a Git process a commit.
type BranchHistories interface {
	BranchHistory(ctx context.Context, branch string) (map[string]bool, error)
}

type branchHistory struct {
	commits map[string]bool
	err     error
}

// ContainsCommit answers from the branch's history listed once for the
// reading. A listing that fails, or a repository that cannot list one, leaves
// each commit to be asked about on its own, as before.
func (l *oneLook) ContainsCommit(ctx context.Context, commit, branch string) (bool, error) {
	histories, listable := l.BranchListing.(BranchHistories)
	if !listable {
		return l.BranchListing.ContainsCommit(ctx, commit, branch)
	}
	l.mu.Lock()
	history, listed := l.histories[branch]
	if !listed {
		history.commits, history.err = histories.BranchHistory(ctx, branch)
		if l.histories == nil {
			l.histories = map[string]branchHistory{}
		}
		l.histories[branch] = history
	}
	l.mu.Unlock()
	if history.err != nil {
		return l.BranchListing.ContainsCommit(ctx, commit, branch)
	}
	return history.commits[commit], nil
}

// CommitDescendsFrom and FirstAdded are each asked once a reading for the same
// commits: the answer about two commits never changes.
func (l *oneLook) CommitDescendsFrom(ctx context.Context, ancestor, descendant string) (bool, error) {
	key := [2]string{ancestor, descendant}
	l.mu.Lock()
	known, asked := l.descends[key]
	l.mu.Unlock()
	if asked {
		return known, nil
	}
	descends, err := l.BranchListing.CommitDescendsFrom(ctx, ancestor, descendant)
	if err == nil {
		l.mu.Lock()
		if l.descends == nil {
			l.descends = map[[2]string]bool{}
		}
		l.descends[key] = descends
		l.mu.Unlock()
	}
	return descends, err
}

func (l *oneLook) FirstAdded(ctx context.Context, commit, path string) (string, error) {
	key := [2]string{commit, path}
	l.mu.Lock()
	known, asked := l.firstAdded[key]
	l.mu.Unlock()
	if asked {
		return known, nil
	}
	added, err := l.BranchListing.FirstAdded(ctx, commit, path)
	if err == nil {
		l.mu.Lock()
		if l.firstAdded == nil {
			l.firstAdded = map[[2]string]string{}
		}
		l.firstAdded[key] = added
		l.mu.Unlock()
	}
	return added, err
}

func (l *oneLook) Survives(ctx context.Context, worktree gitworktree.Worktree) (gitworktree.Survival, error) {
	l.once.Do(func() { l.branches, l.err = l.BranchListing.LocalBranches(ctx) })
	if l.err != nil {
		return l.BranchListing.Survives(ctx, worktree)
	}
	return l.BranchListing.SurvivesAmong(worktree, l.branches)
}

// ListedOnce is the repository answering one reading's looks from one listing
// of its branches (oneLook). One that already does is kept, so a reading made
// of several shares the listing, and one that cannot list them is used as it is.
func ListedOnce(remains Remains) Remains {
	if _, already := remains.(*oneLook); already {
		return remains
	}
	if listing, ok := remains.(BranchListing); ok {
		return &oneLook{BranchListing: listing}
	}
	return remains
}

// lookingOnce is the sources with the repository listed once (ListedOnce).
func (s Sources) lookingOnce() Sources {
	s.Remains = ListedOnce(s.Remains)
	return s
}
