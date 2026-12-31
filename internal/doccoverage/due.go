package doccoverage

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// State is where a document stands against the code it covers, always said as
// words so it survives a screen that shows no colour.
type State string

const (
	// StateNeedsUpdate is a document the last check found untrue, or one the
	// review of every design against the code found built differently or
	// not built and nobody has revised or checked since.
	StateNeedsUpdate State = "needs update"
	// StateNeedsReview is a document behind the code with no check since, one
	// whose last check could not tell, or one never checked against it at all.
	StateNeedsReview State = "needs review"
	// StateCurrent is a document with no change to its code since its last
	// check.
	StateCurrent State = "current"
)

// States lists the states in the order a list of documents is grouped in.
func States() []State { return []State{StateNeedsUpdate, StateNeedsReview, StateCurrent} }

// Standing is one document that covers code, or that a check or the design
// review put on the list, and where it stands.
type Standing struct {
	Document Document `json:"document"`
	State    State    `json:"state"`
	// Finding says what the last check found, or why there is nothing to say.
	Finding string `json:"finding"`
	// CodeState and CodeFinding are State and Finding as they stand against
	// the code alone, before any contradiction with another document is counted.
	// Both are empty for a document only a contradiction put on the list.
	CodeState   State  `json:"code_state,omitempty"`
	CodeFinding string `json:"code_finding,omitempty"`
	// PlanFinding is why a planned document is due, in words about the plan:
	// CodeFinding speaks of code it does not describe yet. It is empty for any
	// other document and for one that is current.
	PlanFinding string `json:"plan_finding,omitempty"`
	// Found is what the check, or the review of every design, that found the
	// document untrue recorded, nil for a document neither found so.
	Found *Found `json:"found,omitempty"`
	// CheckedAt is the commit the document was last checked against: the
	// header's checked_at, or a later quick check's landing. It is empty for a
	// document never checked, and for one whose checks left it no starting
	// point.
	CheckedAt string `json:"checked_at,omitempty"`
	// NeverChecked says no check has ever compared the document with the code
	// it covers (the function neverChecked), whatever its state.
	NeverChecked bool `json:"never_checked,omitempty"`
	// Changes are the commits to the covered code since the last check,
	// newest first. They are empty for a document never checked, whose
	// changes cannot be counted from any point.
	Changes []Commit `json:"changes,omitempty"`
	// BehindSince is when the first of those commits landed, the zero time
	// for a document that is not behind.
	BehindSince time.Time `json:"behind_since,omitzero"`
	// DueSince is when the document came to need an update or a review: when
	// it fell behind, or when the check or the review found it so. It is the
	// zero time for a current document and for one never checked.
	DueSince time.Time `json:"due_since,omitzero"`
	// BuiltOnly says the document is due only because its header does not say
	// whether it is built: nothing else put it on the list.
	BuiltOnly bool `json:"built_only,omitempty"`
	// MarkQuestion is why its mark is in question, or left for its owner, in a
	// sentence, and MarkOnly says nothing else put it on the list (mark.go).
	MarkQuestion string `json:"mark_question,omitempty"`
	MarkOnly     bool   `json:"mark_only,omitempty"`
	// UntrueByReading says the daily reading of what is built found the document
	// untrue, nothing has answered that yet, and its latest check did not find
	// it untrue too.
	UntrueByReading bool `json:"untrue_by_reading,omitempty"`
	// Contradictions are what this document, as the lower of two in the
	// document tree, was found to contradict after one of them landed, and
	// what put it at needs update (contradicted). Empty for most documents.
	Contradictions []Contradiction `json:"contradictions,omitempty"`
	// From is the commit the change a check of the document is handed starts
	// from, and Whole says a check is handed the covered files whole instead,
	// as the daily pass and a person's check read it (Evidence). It is the
	// document's starting point, except that a document found untrue, or one
	// whose check could not tell and recorded no From, is handed the change
	// from the commit before the one it was checked at, so the change the
	// check judged is included.
	From  string `json:"from,omitempty"`
	Whole bool   `json:"whole,omitempty"`
	// TooLarge says the document's last check sent nothing because the
	// document, or the change to its code, was too large to send, so it waits
	// for a round's later check from its starting point
	// (docs/designs/checking-documents-too-large-to-check.md, point 3).
	// TooLargeEvenInParts says that later check found it too large even in
	// parts, so it waits for its covered code or its own file to change.
	TooLarge            bool `json:"too_large,omitempty"`
	TooLargeEvenInParts bool `json:"too_large_even_in_parts,omitempty"`
}

// Evidence is where the change a check of the document is handed starts: From
// where it is set, otherwise the last check, and the covered files whole
// (whole) where the document was never checked.
func (s Standing) Evidence() (from string, whole bool) {
	switch {
	case s.Whole:
		return "", true
	case s.From != "":
		return s.From, false
	case s.CheckedAt == "":
		return "", true
	}
	return s.CheckedAt, false
}

// LateDays is how many whole days the document has been behind the code at
// now.
func (s Standing) LateDays(now time.Time) int {
	if s.BehindSince.IsZero() || now.Before(s.BehindSince) {
		return 0
	}
	return int(now.Sub(s.BehindSince) / (24 * time.Hour))
}

// Behind reports a document a commit after its last check changed code it
// covers.
func (s Standing) Behind() bool { return len(s.Changes) > 0 }

// Stand works out where each document stands against head, in the order
// given, from its header, checks, the latest quick check of each document by
// id (internal/doccheck), and the review of every design against the code
// (ReviewSummaryPath). A document that covers no code is listed only where a
// check or the review put it on the list.
//
// The last check is the later of the header's checked_at and the latest
// quick check, where that check's landing is on the target branch and the
// document has not been revised since it. A writing turn's check, which says
// the revision it wrote waits to land, also stops counting once the
// document's own file changes on the target branch after the turn read it,
// whether by that revision or another. A check that found the document
// untrue puts it at needs update, and one that could not tell at needs
// review, until a later check or a revision. Still true, or a header with no
// check after it, is current unless the covered code changed since, which is
// needs review. A document never checked takes what the review found of it,
// where the review read it and it has not been revised since, and is
// otherwise needs review, because nothing says it was ever true of the code.
//
// A check that sent nothing never moves the last check forward: the document
// is needs review, behind the code from where that check would have started.
// And a check that did not see everything since the starting point such a
// check left clears nothing (docs/designs/checking-documents-too-large-to-check.md,
// points 1, 2 and 6; standOne).
func Stand(ctx context.Context, git Git, documents []Document, head string, checks map[string]CheckResult) ([]Standing, error) {
	git = git.remembering()
	saved := git.takeUpSaved(ctx, head)
	seeds, err := readSeeds(ctx, git, head)
	if err != nil {
		return nil, err
	}
	// Each document asks Git a few questions of its own, a process each, and
	// on a repository of a few hundred documents asking them one document
	// after another took most of what `yoyo status` spent. Up to
	// standConcurrently documents are asked about at once; what each answers,
	// and the first error in the documents' order, are as asking in turn gives.
	type stood struct {
		standing Standing
		listed   bool
		err      error
	}
	answers := make([]stood, len(documents))
	next := make(chan int)
	var asking sync.WaitGroup
	for range min(standConcurrently, len(documents)) {
		asking.Add(1)
		go func() {
			defer asking.Done()
			for index := range next {
				standing, listed, err := standOne(ctx, git, documents[index], head, checks, seeds)
				answers[index] = stood{standing, listed, err}
			}
		}()
	}
	for index := range documents {
		next <- index
	}
	close(next)
	asking.Wait()
	var standings []Standing
	product := ProductDocuments(documents)
	for index, document := range documents {
		standing, listed, err := answers[index].standing, answers[index].listed, answers[index].err
		if err != nil {
			return nil, err
		}
		if document.BuiltMissing() {
			standing, listed = builtNotStated(standing, listed, document), true
		}
		standing.CodeState, standing.CodeFinding = standing.State, standing.Finding
		standing, listed = standing.asked(listed, document)
		if found := standingContradictions(document, checks[document.ID], product); len(found) > 0 {
			standing, listed = contradicted(standing, listed, document, found), true
		}
		if listed {
			standing.NeverChecked = neverChecked(document, checks[document.ID], seeds)
			standings = append(standings, standing)
		}
	}
	git.keepSaved(ctx, head, saved)
	return standings, nil
}

// standConcurrently is how many documents Stand asks Git about at once.
const standConcurrently = 8

// BuiltNotStated is what the list says of a document whose kind says whether
// it is built and whose header does not.
const BuiltNotStated = "built not stated"

// builtNotSaid is the finding for such a document, in words a person reads.
const builtNotSaid = "its header does not say how much of it is built"

// builtNotStated puts a document whose header does not say whether it is
// built on the list as needs review, so the upkeep run fills it in, and says
// so beside whatever else was found. It is due from when it was last revised
// without saying.
func builtNotStated(standing Standing, listed bool, document Document) Standing {
	if !listed {
		standing = Standing{Document: document, CheckedAt: document.CheckedAt}
	}
	switch standing.State {
	case "", StateCurrent:
		standing.State, standing.DueSince, standing.BuiltOnly = StateNeedsReview, document.Revised, true
		standing.Finding = builtNotSaid
	default:
		standing.Finding += "; " + builtNotSaid
	}
	return standing
}

// standOne is where one document stands, and false where it is not listed.
func standOne(ctx context.Context, git Git, document Document, head string, checks map[string]CheckResult, seeds map[string]seed) (Standing, bool, error) {
	check, checked := checks[document.ID]
	check = check.Resolve(document.CheckedAt)
	// A result holding only contradictions records no check against the code.
	checked = checked && check.Answer != ""
	if checked && check.At.Before(document.Revised) {
		checked = false
	}
	if checked {
		onBranch, err := git.OnBranch(ctx, check.Commit, head)
		if err != nil {
			return Standing{}, false, fmt.Errorf("read where %s was last checked: %w", document.ID, err)
		}
		checked = onBranch
	}
	if checked && check.Written != "" && document.Path != "" {
		// A writing turn's check is stamped when the turn ends, after the
		// revision it wrote was recorded, so the revision's time never
		// makes the check older than the document. What says the revision
		// waits to land is the document's own file unchanged since the
		// turn read it; once a later landing changes it, the check is
		// about text the document no longer holds.
		changed, err := git.ChangesSince(ctx, check.Commit, head, []string{document.Path})
		if err != nil {
			return Standing{}, false, fmt.Errorf("read whether %s changed since its revision was written: %w", document.ID, err)
		}
		checked = len(changed) == 0
	}
	if checked && document.CheckedAt != "" && document.CheckedAt != check.Commit {
		// The header is later where the check's landing lies below it.
		later, err := git.OnBranch(ctx, check.Commit, document.CheckedAt)
		if err != nil {
			return Standing{}, false, fmt.Errorf("read where %s was last checked: %w", document.ID, err)
		}
		checked = !later
	}
	standing := Standing{Document: document, CheckedAt: document.CheckedAt}
	sawEverything := true
	if checked && !check.SentNothing && check.Answer != AnswerUntrue {
		saw, err := check.SawEverything(ctx, git, document.Revised)
		if err != nil {
			return Standing{}, false, fmt.Errorf("read whether the last check of %s saw everything since its starting point: %w", document.ID, err)
		}
		sawEverything = saw
	}
	switch {
	case checked && check.SentNothing:
		// A check that sent nothing never moves the starting point forward:
		// the document is behind the code from where that check would have
		// started (docs/designs/checking-documents-too-large-to-check.md,
		// point 1). A line from before checks recorded it starts from the
		// latest earlier check that sent something, else the header's
		// checked_at, else the covered files whole (point 6, Resolve).
		start, whole := check.From, check.Whole
		standing.State, standing.CheckedAt, standing.DueSince = StateNeedsReview, start, check.At
		standing.From, standing.Whole = start, whole
		standing.TooLarge, standing.TooLargeEvenInParts = check.TooLarge, check.TooLargeEvenInParts
		standing.Finding = fmt.Sprintf("%s sent nothing: %s", check.by(), check.Reason)
		standing.planned("The plan still has to be reviewed, because %s sent nothing: %s", check.by(), check.Reason)
		if whole {
			return standing, true, nil
		}
	case checked && !sawEverything:
		// The check saw only a change later than the starting point a check
		// that sent nothing left, so whatever it answered, the change from
		// that starting point is still not checked (point 2).
		standing.State, standing.CheckedAt, standing.DueSince = StateNeedsReview, check.Owed, check.OwedAt
		standing.From, standing.Whole = check.Owed, check.OwedWhole
		from := "an unrecorded commit"
		if check.From != "" {
			from = short(check.From)
		}
		owed := "the covered files whole have"
		if !check.OwedWhole {
			owed = "the change from its starting point at " + short(check.Owed) + " has"
		}
		standing.Finding = fmt.Sprintf("%s was checked against a later change only, from %s, and %s not been checked yet", check.by(), from, owed)
		standing.planned("The plan still has to be reviewed against an earlier change to the code it plans to change")
		if check.OwedWhole {
			return standing, true, nil
		}
	case checked && check.Answer == AnswerUntrue:
		standing.State, standing.CheckedAt, standing.DueSince = StateNeedsUpdate, check.Commit, check.At
		standing.From = check.Commit + "^1"
		standing.Finding = fmt.Sprintf("%s found it untrue: %s", check.by(), check.Reason)
		standing.planned("This was found wrong with the plan by %s: %s", check.by(), check.Reason)
		standing.Found = &Found{Says: check.Reason, At: check.At, FirstSection: check.FirstSection, LastSection: check.LastSection}
	case checked && check.Answer == AnswerCannotTell:
		standing.State, standing.CheckedAt, standing.DueSince = StateNeedsReview, check.Commit, check.At
		// The change the check could not judge is handed again: from where it
		// started, or, for a line that does not say, from the commit before.
		standing.From, standing.Whole = check.From, check.Whole
		if standing.From == "" && !standing.Whole {
			standing.From = check.Commit + "^1"
		}
		standing.Finding = fmt.Sprintf("%s could not tell: %s", check.by(), check.Reason)
		standing.planned("Whether the plan is right could not be told by %s: %s", check.by(), check.Reason)
	case checked:
		standing.CheckedAt = check.Commit
	case document.CheckedAt == "":
		if found, ok := seedFor(seeds, document); ok {
			standing.State, standing.Finding = found.state, found.finding
			if found.state != StateCurrent {
				standing.DueSince = reviewReadBy
				standing.planned("%s", found.plan)
			}
			if found.state == StateNeedsUpdate {
				standing.Found = &Found{Says: found.finding, At: reviewReadBy}
				if Planned(document.Built) {
					standing.Found.Says = found.plan
				}
			}
			return standing, true, nil
		}
		if !document.DescribesCode() {
			return standing, false, nil
		}
		standing.State = StateNeedsReview
		standing.Finding = "no check of it against the code is recorded"
		standing.planned("The plan has not been reviewed yet")
		return standing, true, nil
	}
	if standing.State == "" && !document.DescribesCode() {
		return standing, false, nil
	}
	if err := standing.measure(ctx, git, head); err != nil {
		return Standing{}, false, err
	}
	return standing, true, nil
}

// measure counts the commits to the covered code since the standing's last
// check, and, where nothing already put the document on the list, settles it
// as current or behind.
func (s *Standing) measure(ctx context.Context, git Git, head string) error {
	onBranch, err := git.OnBranch(ctx, s.CheckedAt, head)
	if err != nil {
		return fmt.Errorf("read where %s was last checked: %w", s.Document.ID, err)
	}
	if !onBranch {
		if s.State == "" {
			s.State = StateNeedsReview
			s.Finding = fmt.Sprintf("it was last checked at %s, which is not a commit on the target branch", short(s.CheckedAt))
			s.planned("The plan was last reviewed at %s, which is not a commit on the target branch", short(s.CheckedAt))
		}
		return nil
	}
	if s.Document.DescribesCode() {
		changes, err := git.ChangesSince(ctx, s.CheckedAt, head, s.Document.Covers)
		if err != nil {
			return fmt.Errorf("read what changed under %s: %w", s.Document.ID, err)
		}
		s.Changes = changes
		if len(changes) > 0 {
			s.BehindSince = changes[len(changes)-1].At
		}
	}
	if s.State != "" {
		return nil
	}
	if len(s.Changes) == 0 {
		s.State = StateCurrent
		s.Finding = fmt.Sprintf("nothing it covers has changed since it was last checked at %s", short(s.CheckedAt))
		return nil
	}
	s.State, s.DueSince = StateNeedsReview, s.BehindSince
	s.Finding = fmt.Sprintf("%s to the code it covers since it was last checked at %s, and no check since", countCommits(len(s.Changes)), short(s.CheckedAt))
	s.planned("%s to the code it plans to change since the plan was last reviewed at %s", countCommits(len(s.Changes)), short(s.CheckedAt))
	return nil
}

// planned records why the document is due as PlanFinding, where nothing it
// describes is built yet.
func (s *Standing) planned(format string, arguments ...any) {
	if Planned(s.Document.Built) {
		s.PlanFinding = strings.TrimSuffix(fmt.Sprintf(format, arguments...), ".") + "."
	}
}

// Oldest is the due document that has waited longest, and false where none
// is due. A document due since no known moment counts as the oldest of all,
// because nothing says when it was last true.
func Oldest(standings []Standing) (Standing, bool) {
	var oldest Standing
	found := false
	for _, standing := range standings {
		if standing.State == StateCurrent {
			continue
		}
		if !found || standing.DueSince.Before(oldest.DueSince) {
			oldest, found = standing, true
		}
	}
	return oldest, found
}

// Count is how many of the standings are in each state.
func Count(standings []Standing) map[State]int {
	counts := map[State]int{}
	for _, state := range States() {
		counts[state] = 0
	}
	for _, standing := range standings {
		counts[standing.State]++
	}
	return counts
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func countCommits(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}
