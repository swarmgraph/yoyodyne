package doccoverage

// The answers one reading of the documents' standing got from Git, kept for
// the next reading.
//
// Every `yoyo status` works out where each document stands, and for each it
// asks Git which commits since the document was last checked changed the code
// it covers (ChangesSince) and whether that check's commit is on the target
// branch (OnBranch). Within one reading the answers are remembered
// (gitAnswers), but a command that runs once and ends asked them all again on
// its next call: one Git process a document, most of what a status call spent.
// What Git says about two commits never changes, so the answers are saved in
// one file beside the other saved readings and taken up by the next reading
// (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md, rules 12
// to 14):
//
//   - An answer is saved only where every commit it names is a full commit id
//     the repository holds, and nothing is saved from a shallow checkout,
//     because a commit missing today may be fetched tomorrow.
//   - The file holds the answers of the latest reading, about one tip of the
//     target branch, so it grows with the number of documents and never with
//     history.
//   - Where the tip has moved since, an answer about the old tip is carried to
//     the new one only where the old tip is on the new tip's line of first
//     parents and one listing of the commits between the two, each compared
//     against every one of its parents, shows none of them changed any path
//     the answer is about. Git then gives the same answer for the new tip: it
//     follows a merge that changed none of the paths along its first parent
//     and lists no commit that changed none of them. Every other answer is
//     asked of Git as before.
//
// It is a saved reading and nothing else: nothing waits on it, and a file that
// is missing, cut short, or in a format this build does not read is passed
// over, its answers asked of Git, and written again. Deleting it costs one
// slower reading.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	savedAnswersVersion = 1
	// SavedAnswersFolder is the folder under SavedIn the file is kept in, with
	// the product's other saved readings.
	SavedAnswersFolder = "kept-readings"
	savedAnswersName   = "document-git-answers.json"
	savedAnswersLock   = "document-git-answers.lock"
	// savedAnswersWait bounds the wait for another reader writing the file;
	// a reader that cannot have the lock in that time writes nothing.
	savedAnswersWait = 10 * time.Second
)

// changeQuestion is one ChangesSince asked: the commits after From, up to and
// including To, that changed any of Paths.
type changeQuestion struct {
	From  string   `json:"from"`
	To    string   `json:"to"`
	Paths []string `json:"paths"`
}

func changeKey(from, to string, paths []string) string {
	return from + "\x00" + to + "\x00" + strings.Join(paths, "\x00")
}

type savedChange struct {
	changeQuestion
	Commits []Commit `json:"commits"`
}

type savedOnBranch struct {
	Commit string `json:"commit"`
	Head   string `json:"head"`
	On     bool   `json:"on"`
}

// savedAnswers is the file.
type savedAnswers struct {
	Version int `json:"version"`
	// Repository is the checkout the answers were asked of, so a file is never
	// read for another one.
	Repository string          `json:"repository"`
	Tip        string          `json:"tip"`
	Changes    []savedChange   `json:"changes"`
	OnBranch   []savedOnBranch `json:"on_branch"`
}

func (g Git) savedFolder() string {
	return filepath.Join(g.SavedIn, SavedAnswersFolder)
}

// readSaved is the file as it was written, and false where there is none this
// build can trust for this checkout.
func (g Git) readSaved() (savedAnswers, bool) {
	content, err := readFileUnder(g.SavedIn, filepath.Join(SavedAnswersFolder, savedAnswersName))
	if err != nil {
		return savedAnswers{}, false
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var saved savedAnswers
	if err := decoder.Decode(&saved); err != nil || decoder.More() {
		return savedAnswers{}, false
	}
	if saved.Version != savedAnswersVersion || saved.Repository != g.Directory || !fullCommitID(saved.Tip) {
		return savedAnswers{}, false
	}
	for _, change := range saved.Changes {
		if !fullCommitID(change.From) || !fullCommitID(change.To) {
			return savedAnswers{}, false
		}
		for _, commit := range change.Commits {
			if !fullCommitID(commit.ID) {
				return savedAnswers{}, false
			}
		}
	}
	for _, answer := range saved.OnBranch {
		if !fullCommitID(answer.Commit) || !fullCommitID(answer.Head) {
			return savedAnswers{}, false
		}
	}
	return saved, true
}

// readFileUnder reads a file below a folder without following a link out of
// it.
func readFileUnder(folder, relative string) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return nil, err
	}
	root, err := repowrite.OpenPinnedRoot(resolved)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(relative)
}

// takeUpSaved puts what the saved file answers for head into the reading's
// remembered answers, before any document is asked about, and returns the
// file as it was read, or nil where none was taken up.
func (g Git) takeUpSaved(ctx context.Context, head string) *savedAnswers {
	if g.SavedIn == "" || g.answers == nil || !fullCommitID(head) {
		return nil
	}
	saved, ok := g.readSaved()
	if !ok {
		return nil
	}
	changed, carried := []string(nil), true
	if saved.Tip != head {
		// Where it is not carried, answers about the old tip say nothing about
		// this one; the answers about two other commits still hold.
		changed, carried = g.changedSinceTip(ctx, saved.Tip, head)
	}
	g.seed(saved, head, changed, carried)
	return &saved
}

// seed puts the saved answers into the reading's remembered ones. An answer
// about the saved tip is carried to head only where carried says the old tip
// is on head's line of first parents and changed, the files the commits
// between them changed, touches none of its paths; an answer about two other
// commits is taken as it is.
func (g Git) seed(saved savedAnswers, head string, changed []string, carried bool) {
	g.answers.mu.Lock()
	defer g.answers.mu.Unlock()
	for _, change := range saved.Changes {
		question := change.changeQuestion
		if question.To == saved.Tip && saved.Tip != head {
			if !carried || touchesAny(changed, question.Paths) {
				continue
			}
			question.To = head
		}
		key := changeKey(question.From, question.To, question.Paths)
		g.answers.changes[key] = slices.Clone(change.Commits)
		g.answers.questions[key] = changeQuestion{From: question.From, To: question.To, Paths: slices.Clone(question.Paths)}
	}
	for _, answer := range saved.OnBranch {
		pair := answer
		if pair.Head == saved.Tip && saved.Tip != head {
			// A commit in the old tip's history is in the history of every
			// commit that descends from it; one that was not may have been
			// merged since, so that answer is asked again.
			if !carried || !pair.On {
				continue
			}
			pair.Head = head
		}
		g.answers.onBranch[[2]string{pair.Commit, pair.Head}] = pair.On
	}
}

// commitMark opens each commit's line in changedSinceTip's listing. It is a
// control character, which Git quotes in a file name, so no name reads as one.
const commitMark = "\x01"

// changedSinceTip is every file any commit after old, up to and including
// head, changed against any of its parents, and whether old is on head's line
// of first parents and the listing can be trusted. It is one Git process for
// every document.
func (g Git) changedSinceTip(ctx context.Context, old, head string) ([]string, bool) {
	out, err := g.run(ctx, "-c", "core.quotePath=false", "log", "--no-renames", "--root", "-m", "--name-only", "--format="+commitMark+"%H %P", old+".."+head)
	if err != nil {
		return nil, false
	}
	firstParent := map[string]string{}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if ids, found := strings.CutPrefix(line, commitMark); found {
			fields := strings.Fields(ids)
			if len(fields) == 0 || !fullCommitID(fields[0]) {
				return nil, false
			}
			if len(fields) > 1 {
				firstParent[fields[0]] = fields[1]
			} else {
				firstParent[fields[0]] = ""
			}
			continue
		}
		// A name Git had to quote cannot be matched as written, so nothing is
		// carried on a listing holding one.
		if strings.HasPrefix(line, `"`) {
			return nil, false
		}
		files = append(files, line)
	}
	// Walk head's first parents: every step is a commit listed, until old.
	at := head
	for steps := 0; at != old; steps++ {
		parent, listed := firstParent[at]
		if !listed || steps > len(firstParent) {
			return nil, false
		}
		at = parent
	}
	return files, true
}

// touchesAny reports whether a file in changed is one of paths, lies in a
// folder paths names, or is matched by a covers pattern among them, as the
// covers check reads them (artifact.CoverSpecificity). A path naming the whole
// repository touches everything.
func touchesAny(changed, paths []string) bool {
	for _, each := range paths {
		clean := strings.Trim(strings.TrimSpace(each), "/")
		if clean == "" || clean == "." {
			if len(changed) > 0 {
				return true
			}
			continue
		}
		for _, file := range changed {
			if artifact.CoverIsPattern(clean) {
				if artifact.CoverSpecificity(clean, file) >= 0 {
					return true
				}
				continue
			}
			if file == clean || strings.HasPrefix(file, clean+"/") {
				return true
			}
		}
	}
	return false
}

// keepSaved writes the reading's answers about head where the saved file did
// not already hold them all, so the next reading takes them up. Only answers
// naming full commit ids the repository holds are written, and nothing is
// written from a shallow checkout. A file that cannot be written costs the
// next reading the questions, never this one's answer.
func (g Git) keepSaved(ctx context.Context, head string, saved *savedAnswers) {
	if g.SavedIn == "" || g.answers == nil || !fullCommitID(head) {
		return
	}
	g.answers.mu.Lock()
	asked := g.answers.asked
	next := savedAnswers{Version: savedAnswersVersion, Repository: g.Directory, Tip: head}
	for key, question := range g.answers.questions {
		if question.To != head || !fullCommitID(question.From) {
			continue
		}
		next.Changes = append(next.Changes, savedChange{changeQuestion: question, Commits: slices.Clone(g.answers.changes[key])})
	}
	for pair, on := range g.answers.onBranch {
		if fullCommitID(pair[0]) && fullCommitID(pair[1]) {
			next.OnBranch = append(next.OnBranch, savedOnBranch{Commit: pair[0], Head: pair[1], On: on})
		}
	}
	g.answers.mu.Unlock()
	if saved != nil && saved.Tip == head && asked == 0 {
		return
	}
	if shallow, err := g.Shallow(ctx); err != nil || shallow {
		return
	}
	held, ok := g.heldCommits(ctx, next)
	if !ok {
		return
	}
	next.Changes = slices.DeleteFunc(next.Changes, func(change savedChange) bool {
		if !held[change.From] || !held[change.To] {
			return true
		}
		return slices.ContainsFunc(change.Commits, func(commit Commit) bool { return !held[commit.ID] })
	})
	next.OnBranch = slices.DeleteFunc(next.OnBranch, func(answer savedOnBranch) bool { return !held[answer.Commit] || !held[answer.Head] })
	slices.SortFunc(next.Changes, func(a, b savedChange) int {
		return strings.Compare(changeKey(a.From, a.To, a.Paths), changeKey(b.From, b.To, b.Paths))
	})
	slices.SortFunc(next.OnBranch, func(a, b savedOnBranch) int {
		return strings.Compare(a.Commit+a.Head, b.Commit+b.Head)
	})
	_ = g.writeSaved(ctx, next)
}

// heldCommits is which of the commits the answers name the repository holds,
// asked in one Git process.
func (g Git) heldCommits(ctx context.Context, answers savedAnswers) (map[string]bool, bool) {
	ids := map[string]bool{answers.Tip: true}
	for _, change := range answers.Changes {
		ids[change.From], ids[change.To] = true, true
		for _, commit := range change.Commits {
			ids[commit.ID] = true
		}
	}
	for _, answer := range answers.OnBranch {
		ids[answer.Commit], ids[answer.Head] = true, true
	}
	var input strings.Builder
	for id := range ids {
		input.WriteString(id + "^{commit}\n")
	}
	out, err := g.runWith(ctx, strings.NewReader(input.String()), nil, "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return nil, false
	}
	held := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == "commit" && ids[fields[0]] {
			held[fields[0]] = true
		}
	}
	return held, true
}

// writeSaved replaces the file whole, under its lock, through the confined
// writer, so an interrupted write leaves the file before it.
func (g Git) writeSaved(ctx context.Context, answers savedAnswers) error {
	content, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(g.SavedIn)
	if err != nil {
		return err
	}
	root, err := repowrite.OpenPinnedRoot(resolved)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MakeDirectory(SavedAnswersFolder, 0o700); err != nil {
		return err
	}
	folder, err := root.OpenDirectory(SavedAnswersFolder)
	if err != nil {
		return err
	}
	defer folder.Close()
	lock, err := folder.OpenLock(savedAnswersLock, 0o600)
	if err != nil {
		return err
	}
	waiting, cancel := context.WithTimeout(ctx, savedAnswersWait)
	defer cancel()
	release, err := runstate.LockFile(waiting, lock)
	if err != nil {
		return err
	}
	return errors.Join(folder.WriteFile(savedAnswersName, content, 0o600, false), release())
}
