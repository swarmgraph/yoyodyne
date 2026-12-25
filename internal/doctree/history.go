package doctree

// The history rule (docs/designs/documents-pass-history-and-tree-check.md,
// decision 13): a change may add a file under the history folder and never edit
// or delete one. It judges what the folder holds, not each commit: every file
// ever added there must still hold what the landing that added it put there,
// and must have no uncommitted change. So an edit later put back exactly
// passes, and a file the change in hand adds may be finished over several of
// its own commits.

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// History is what the history rule found.
type History struct {
	Edits []doccoverage.FolderEdit `json:"edits,omitempty"`
	// CannotTell says for which files the commit that added them could not be
	// read: a checkout made without its whole history. Those files are passed
	// over; their uncommitted edits are still read.
	CannotTell string `json:"cannot_tell,omitempty"`
}

// baseCandidates are the branches the change in hand is read from, in order,
// the same base make test reads the change from (scripts/check-scope.sh),
// with the remote's default branch first for a project whose target is not
// main.
var baseCandidates = []string{"origin/HEAD", "origin/main", "main"}

// ChangeBase is the commit the change in this checkout starts from: the merge
// base of HEAD with the first of baseCandidates that gives one. It is empty
// where none does, and every file is then judged against its adding commit.
func ChangeBase(ctx context.Context, git doccoverage.Git) string {
	for _, candidate := range baseCandidates {
		if base, err := git.MergeBase(ctx, candidate); err == nil && base != "" {
			return base
		}
	}
	return ""
}

// CheckHistory compares every file ever added under folder with what the
// landing that added it put there, reading the adding commit along HEAD's
// first-parent line, the target branch's line of landings. A file whose
// content or type differs at HEAD, or that HEAD no longer holds, is an edit
// naming that commit, as is an uncommitted change to one.
//
// A landing is the adding commit together with the commits straight after it
// on that line whose message names the same run (landings.end), and the file is
// judged against the last of them. A project that lands by moving its target
// straight onto a run's own commits puts each of them on the line, so a file
// the run added in one commit and finished in the next is not an edit. A
// commit naming no run is a landing of its own, and one naming another run
// ends the landing. A merge landing is one commit on the line, so it is judged
// as that commit unless the commit after it names the same run.
//
// A file added by a commit base does not hold is the change in hand's own, and
// is not judged: the change is judged against its base as a whole, so a later
// commit of its own finishing the file is not an edit. With base empty, every
// file is judged.
//
// On a shallow checkout a file whose adding commit is the oldest the checkout
// holds may have been added earlier, so whether it was edited cannot be told;
// the check says so and passes over it. The merge queue's checks run with the
// whole history, so they hold the rule on every landing.
func CheckHistory(ctx context.Context, git doccoverage.Git, folder, base string) (History, error) {
	var history History
	additions, err := git.AdditionsUnder(ctx, folder)
	if err != nil {
		return History{}, fmt.Errorf("read the commits that added files to %s: %w", folder, err)
	}
	own := map[string]bool{}
	if base != "" {
		if own, err = git.FirstParentsSince(ctx, base); err != nil {
			return History{}, fmt.Errorf("read the commits of the change since %s: %w", base, err)
		}
	}
	var shallow bool
	for _, addition := range additions {
		if !addition.Parented {
			if shallow, err = git.Shallow(ctx); err != nil {
				return History{}, fmt.Errorf("read whether this checkout holds its whole history: %w", err)
			}
			break
		}
	}
	var head map[string]doccoverage.TreeEntry
	var ends landings
	if len(additions) > 0 {
		if head, err = git.FilesUnder(ctx, "HEAD", folder); err != nil {
			return History{}, fmt.Errorf("read the files under %s: %w", folder, err)
		}
		line, err := git.FirstParentRuns(ctx)
		if err != nil {
			return History{}, fmt.Errorf("read the runs the commits on the line of landings name: %w", err)
		}
		ends = newLandings(line)
	}
	landed := map[string]map[string]doccoverage.TreeEntry{}
	ownFiles := map[string]bool{}
	var untold []string
	for _, addition := range additions {
		if own[addition.Commit] {
			ownFiles[addition.Path] = true
			continue
		}
		if shallow && !addition.Parented {
			untold = append(untold, addition.Path)
			continue
		}
		want := doccoverage.TreeEntry{Mode: addition.Mode, Blob: addition.Blob}
		if end := ends.end(addition.Commit); end != addition.Commit {
			files, read := landed[end]
			if !read {
				if files, err = git.FilesUnder(ctx, end, folder); err != nil {
					return History{}, fmt.Errorf("read the files under %s at %s: %w", folder, end, err)
				}
				landed[end] = files
			}
			// A file the landing added and then removed again is held to
			// what its adding commit put there, so nothing later can bring
			// it back changed unseen.
			if finished, held := files[addition.Path]; held {
				want = finished
			}
		}
		now, held := head[addition.Path]
		switch {
		case !held:
			history.Edits = append(history.Edits, doccoverage.FolderEdit{Commit: addition.Commit, Change: "D", Path: addition.Path})
		case now.Mode != want.Mode && now.Blob == want.Blob:
			history.Edits = append(history.Edits, doccoverage.FolderEdit{Commit: addition.Commit, Change: "T", Path: addition.Path})
		case now.Mode != want.Mode || now.Blob != want.Blob:
			history.Edits = append(history.Edits, doccoverage.FolderEdit{Commit: addition.Commit, Change: "M", Path: addition.Path})
		}
	}
	if len(untold) > 0 {
		history.CannotTell = cannotTell(folder, untold)
	}
	uncommitted, err := git.UncommittedEditsUnder(ctx, folder)
	if err != nil {
		return History{}, fmt.Errorf("read the uncommitted changes under %s: %w", folder, err)
	}
	for _, edit := range uncommitted {
		if !ownFiles[edit.Path] {
			history.Edits = append(history.Edits, edit)
		}
	}
	return history, nil
}

// landings reads where each landing on the first-parent line ends.
type landings struct {
	line  []doccoverage.CommitRun
	index map[string]int
}

func newLandings(line []doccoverage.CommitRun) landings {
	index := make(map[string]int, len(line))
	for i, each := range line {
		index[each.Commit] = i
	}
	return landings{line: line, index: index}
}

// end is the last commit of the landing commit begins: commit itself, then
// each commit straight after it on the line that names the same run. A commit
// naming no run, or one the line does not hold, is a landing of its own.
func (l landings) end(commit string) string {
	i, found := l.index[commit]
	if !found || l.line[i].Run == "" {
		return commit
	}
	run := l.line[i].Run
	for i+1 < len(l.line) && l.line[i+1].Run == run {
		i++
	}
	return l.line[i].Commit
}

// cannotTell names the files whose adding commit this checkout lacks, up to
// five of them, with how many more.
func cannotTell(folder string, files []string) string {
	named := files
	if len(named) > 5 {
		named = named[:5]
	}
	list := strings.Join(named, ", ")
	if more := len(files) - len(named); more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	count := "1 file"
	if len(files) != 1 {
		count = fmt.Sprintf("%d files", len(files))
	}
	return fmt.Sprintf("this checkout was made without its whole history and lacks the commit that added %s in %s (%s), so whether each was edited since could not be told", count, folder, list)
}
