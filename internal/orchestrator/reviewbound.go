package orchestrator

import (
	"context"
	"fmt"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxReviewBoundFilesNamed is how many over-bound files a refusal names one by
// one; the rest are counted. A change too big for the reviewer can be too big to
// list, and the blocker that carries the list onto the item and the docket is
// itself bounded.
const maxReviewBoundFilesNamed = 20

// reviewDiffLimits is the limits on the reviewer's copy of a change, as the
// project's configuration sets them (review_limits). The size check below, the
// rendering a review is shown, the merge queue's review of a candidate, and the
// limits the developer's contract states all read them from here, so a change
// the check lets through is the change the reviewer is shown whole, and the
// numbers the developer is told are the ones it is held to. They are the
// project's and never a run's: nothing in a run's own state changes them, and a
// run reads them from the configuration it runs under.
func (p Pipeline) reviewDiffLimits() gitworktree.DiffLimits {
	return p.Config.ReviewLimits.DiffLimits()
}

// gateReviewBound measures the change the way the reviewer's copy of it is
// rendered, before any check is run on it, and refuses one the reviewer could
// not be shown.
//
// It refuses two things. A change whose source or test files the copy would
// keep out cannot be approved: a source or test file the patch does not show
// refuses an approval whatever the reviewer thinks of the rest. And a copy that
// would pass the whole limit once its checks had run cannot be sent at all: the
// copy is built by the code that builds it for the reviewer (reviewRequest,
// review.Reviewer.MeasureCopy) and compared with the whole limit less the part
// kept for check results, which are held to that part once they exist. So no
// run passes this and its checks and is then stopped before review for the size
// of its copy (docs/decisions/review-size-limits.md, decision 4).
//
// The bound is the project's, not the run's, so no review round changes it;
// only a smaller change does, which is why the first refusal goes back to the
// developer once (repairLoop). A copy too large because of what does not come
// from the change — the item, its intent, the invariants — is not one a smaller
// change fixes, and goes to the development manager instead
// (reviewCopyOutsideChange).
//
// It is asked of every run whose checks a review follows, whichever integration
// policy it runs under. A run that publishes a document is held only to the
// whole copy, and a copy too large for it fails the run, which goes back to the
// document's owner as any document run that did not land does.
//
// A change whose only omissions are test data proceeds as it always has: the
// rules allow an approval over omitted fixtures that are listed whole, and the
// review decides that.
func (a *activeRun) gateReviewBound(ctx context.Context) error {
	p := a.pipeline
	changes, err := p.Worktrees.UnifiedChanges(ctx, a.worktree, p.reviewDiffLimits())
	if err != nil {
		return fmt.Errorf("measure the change against the review bound: %w", err)
	}
	if a.state.Document == nil {
		if over := changes.OverReviewBound(); len(over) > 0 {
			// Nothing was checked, so the run never left developing: the phase the
			// gate set on its way in is put back before anything records it.
			a.state.Phase = runstate.PhaseDeveloping
			return reviewBoundRefusal{over: over}
		}
	}
	copySize, err := a.measureReviewCopy(ctx, changes)
	if err != nil {
		return err
	}
	if !copySize.TooLarge() {
		// The change fits the reviewer's copy now, so a refusal an earlier attempt
		// was handed no longer describes it.
		a.state.ReviewBoundRefusal = nil
		return nil
	}
	if a.state.Document != nil {
		return stoppedBy(runstate.StopReviewBound, fmt.Errorf("the document is too large for the reviewer's copy: %s; the largest parts that do not come from the change: %s; nothing was checked or reviewed", copySize.Describe(), copySize.Largest(maxReviewCopyPartsNamed)))
	}
	a.state.Phase = runstate.PhaseDeveloping
	if copySize.OutsideChangeTooLarge(p.reviewDiffLimits().WithDefaults().MaxTotalBytes) {
		return reviewCopyOutsideChange{size: copySize, diffLimit: p.reviewDiffLimits().WithDefaults().MaxTotalBytes}
	}
	return reviewBoundRefusal{copy: &copySize, largest: largestChangedFiles(changes, maxReviewCopyPartsNamed)}
}

// maxReviewCopyPartsNamed is how many parts of a copy, or files of a change, a
// refusal of the whole copy names with their sizes.
const maxReviewCopyPartsNamed = 5

// measureReviewCopy measures the copy the run's reviewer would be shown of
// changes, as the size check counts it.
func (a *activeRun) measureReviewCopy(ctx context.Context, changes gitworktree.ChangeDiff) (review.CopySize, error) {
	request, err := a.reviewRequest(ctx, changes)
	if err != nil {
		return review.CopySize{}, fmt.Errorf("build the reviewer's copy to measure it: %w", err)
	}
	reviewer, _ := a.pipeline.reviewerForChange(isDocumentReview(a.state))
	return measureCopy(reviewer, request), nil
}

// copyMeasuringReviewer is a reviewer that can measure the copy it would be
// shown, persona included, as review.Reviewer does.
type copyMeasuringReviewer interface {
	MeasureCopy(request review.Request) review.CopySize
}

// measureCopy measures request's copy with reviewer's own measure, or with the
// reviewer's code and no persona where reviewer is a stand-in that has none.
func measureCopy(reviewer ChangeReviewer, request review.Request) review.CopySize {
	if measuring, ok := reviewer.(copyMeasuringReviewer); ok {
		return measuring.MeasureCopy(request)
	}
	return review.MeasureCopy("", request)
}

// largestChangedFiles names the largest files of a change by their size at the
// tip, at most limit of them.
func largestChangedFiles(changes gitworktree.ChangeDiff, limit int) []string {
	files := append([]gitworktree.ChangedFile(nil), changes.Files...)
	sort.SliceStable(files, func(i, j int) bool { return files[i].Bytes > files[j].Bytes })
	if len(files) > limit {
		files = files[:limit]
	}
	named := make([]string, 0, len(files))
	for _, file := range files {
		named = append(named, fmt.Sprintf("%s, %d bytes", file.Path, file.Bytes))
	}
	return named
}

// reviewCopyOutsideChange is a copy too large for the reviewer because of what
// does not come from the change: with the part kept for check results, those
// parts leave less than the project's diff limit of the whole. The developer
// cannot shorten the item, its intent or the invariants, so it is not handed
// back: the run stops for the development manager, naming the largest of those
// parts, and spends no repair attempt.
type reviewCopyOutsideChange struct {
	size      review.CopySize
	diffLimit int
}

func (e reviewCopyOutsideChange) Error() string {
	return fmt.Sprintf("the reviewer's copy is too large because of what does not come from the change: %s, and the %d bytes that do not come from the change, with the %d bytes kept for check results, leave less than the project's %d-byte diff limit of the %d-byte whole; the largest of those parts: %s; nothing was checked or reviewed, and no smaller change would make it fit",
		e.size.Describe(), e.size.OutsideChange(), review.PostCheckReserveBytes, e.diffLimit, review.MaxReviewInputBytes, e.size.Largest(maxReviewCopyPartsNamed))
}

// blockOnReviewCopy ends a run whose copy is too large because of what does
// not come from the change. No repair attempt is spent and nothing is checked;
// the item is blocked with the largest parts and their sizes, which the
// development manager's list carries, and the branch and worktree are kept.
func (a *activeRun) blockOnReviewCopy(refused reviewCopyOutsideChange) error {
	notes := strings.Join([]string{
		"Yoyodyne stopped this item before checking or reviewing it: what the reviewer would be shown is too large, and the change is not what makes it so.",
		refused.Error() + ".",
		"No repair attempt was spent, because the developer cannot shorten the item, its intent or the architectural invariants.",
		"Run: " + a.outcome.RunID,
		"Branch: " + a.outcome.Branch,
		"Worktree: " + a.outcome.WorktreePath,
		"The branch and worktree are preserved. The item, or what it names, needs making smaller before it can be reviewed.",
	}, "\n")
	if err := a.block(notes); err != nil {
		return stoppedBy(runstate.StopReviewBound, withFailedRecord(refused, fmt.Errorf("record the size of the reviewer's copy as a blocker: %w", err)))
	}
	return stoppedBy(runstate.StopReviewBound, refused)
}

// reviewBoundRefusal is a change the reviewer could not be shown: the review
// bound would keep source or test files of it out of the reviewer's copy, or
// the whole copy, with the change as its cause, would be too large. It is its
// own error type because it is repair input only once: the first refusal on a
// run goes back to the developer, who can often make the change fit — a
// generated file left out, a fixture recorded as test data, a smaller edit —
// and every later one goes to the development manager, because splitting the
// work is a decision about the item rather than an edit to the change
// (docs/decisions/review-size-limits.md).
type reviewBoundRefusal struct {
	over []gitworktree.OmittedFile
	// copy is set where the whole copy is what is too large, with the largest
	// files of the change.
	copy    *review.CopySize
	largest []string
}

func (e reviewBoundRefusal) Error() string {
	if e.copy != nil {
		return fmt.Sprintf("the change is too large for the reviewer's copy: %s; the largest files in the change: %s; nothing was checked or reviewed",
			e.copy.Describe(), strings.Join(e.largest, "; "))
	}
	return fmt.Sprintf("the change is too large for the reviewer's copy: %s kept out by the review bound, so it could not be approved; nothing was checked or reviewed",
		describeOverBound(e.over))
}

// describeOverBound is the over-bound files in one line: each with its size and
// the bound it was compared against, the first few by name and the rest counted.
func describeOverBound(over []gitworktree.OmittedFile) string {
	named := over
	if len(named) > maxReviewBoundFilesNamed {
		named = named[:maxReviewBoundFilesNamed]
	}
	parts := make([]string, 0, len(named)+1)
	for _, file := range named {
		parts = append(parts, overBoundFile(file))
	}
	if rest := len(over) - len(named); rest > 0 {
		parts = append(parts, fmt.Sprintf("and %d more", rest))
	}
	noun := "files"
	if len(over) == 1 {
		noun = "file"
	}
	return fmt.Sprintf("%d source or test %s (%s)", len(over), noun, strings.Join(parts, "; "))
}

// overBoundFile is one file's size against the bound that kept it out, in the
// numbers the bound actually compared.
func overBoundFile(file gitworktree.OmittedFile) string {
	measured := fmt.Sprintf("%s, %s, %d bytes", file.Path, file.Class.Describe(), file.Bytes)
	switch {
	case file.Reason == gitworktree.OmittedTooManyFiles:
		return fmt.Sprintf("%s, past the bound of %d new files", measured, file.Bound)
	case file.Reason == gitworktree.OmittedTooLarge && file.DiffBytes == 0:
		return fmt.Sprintf("%s, over the %d-byte bound on one new file", measured, file.Bound)
	case file.Reason == gitworktree.OmittedTooLarge:
		return fmt.Sprintf("%s, diff %d bytes, over the whole %d-byte patch bound", measured, file.DiffBytes, file.Bound)
	case file.DiffBytes > 0:
		return fmt.Sprintf("%s, diff %d bytes, over what was left of the %d-byte patch bound", measured, file.DiffBytes, file.Bound)
	default:
		return fmt.Sprintf("%s, over what was left of the %d-byte patch bound", measured, file.Bound)
	}
}

// blockOnReviewBound ends a run whose change the review bound would keep source
// or test files of out of the reviewer's copy. Nothing is handed back and no
// check or review is spent: the item is blocked with the file sizes and the
// bound on it, which is what the development manager's docket entry carries,
// and the branch and worktree are preserved for whatever she decides — most
// often splitting the item.
func (a *activeRun) blockOnReviewBound(refused reviewBoundRefusal) error {
	if err := a.block(renderReviewBoundBlockerNotes(a.outcome, refused, a.state.ReviewBoundReturned)); err != nil {
		return stoppedBy(runstate.StopReviewBound, withFailedRecord(refused, fmt.Errorf("record the change's size against the review bound as a blocker: %w", err)))
	}
	return stoppedBy(runstate.StopReviewBound, refused)
}

// renderReviewBoundBlockerNotes describes a run stopped before its checks
// because its change is too large to be reviewed. It lists every over-bound file
// it can with its size and the bound, because those numbers are what deciding
// how to split the work starts from.
func renderReviewBoundBlockerNotes(outcome Outcome, refused reviewBoundRefusal, returned bool) string {
	lines := []string{
		"Yoyodyne stopped this item before checking or reviewing it: its change is too large for the reviewer's copy, so it could not be approved however sound it is.",
		"Source and test files have to be shown to the reviewer whole, and the review bound would keep the files below out. No check ran and no review round was spent.",
	}
	if returned {
		lines = append(lines, "The change was already handed back to its developer once to be made to fit, and it still does not.")
	}
	lines = append(lines,
		"Run: "+outcome.RunID,
		"Branch: "+outcome.Branch,
		"Worktree: "+outcome.WorktreePath,
		"The branch and worktree are preserved. The change needs splitting into items each small enough to review, or a smaller way of doing the work.",
		"Kept out by the review bound:",
	)
	recorded := recordedReviewBoundRefusal(refused)
	for _, file := range recorded.Files {
		lines = append(lines, "- "+file)
	}
	if recorded.Omitted > 0 {
		lines = append(lines, fmt.Sprintf("- and %d more source or test files", recorded.Omitted))
	}
	return strings.Join(lines, "\n")
}

// recordedReviewBoundRefusal is the refusal as the run's record keeps it: the
// first files by name, each with its size and the limit it was compared
// against, and the rest counted.
func recordedReviewBoundRefusal(refused reviewBoundRefusal) runstate.ReviewBoundRefusal {
	named := refused.over
	if len(named) > maxReviewBoundFilesNamed {
		named = named[:maxReviewBoundFilesNamed]
	}
	recorded := runstate.ReviewBoundRefusal{Files: make([]string, 0, len(named)), Omitted: len(refused.over) - len(named)}
	if refused.copy != nil {
		recorded.Files = append(recorded.Files, fmt.Sprintf("the whole copy: %s, so the change has to be smaller by at least %d bytes", refused.copy.Describe(), refused.copy.Bytes-refused.copy.Limit()))
		for _, file := range refused.largest {
			recorded.Files = append(recorded.Files, "among the largest files in the change: "+file)
		}
	}
	for _, file := range named {
		recorded.Files = append(recorded.Files, overBoundFile(file))
	}
	return recorded
}

// recordReviewBoundRefusal makes the size check's refusal the run's outstanding
// repair input and marks the run as having been handed it, so a later refusal
// stops the run. The size check is decided after the protected-path check and
// in front of the developer's execution record and the checks, so what those
// later gates recorded no longer describes the change and is cleared, as the
// path refusal clears it.
func (a *activeRun) recordReviewBoundRefusal(refused reviewBoundRefusal) {
	a.clearReviewEvidence()
	a.state.CheckFailure = nil
	a.state.ChecksPassed = nil
	a.state.ReplayConflict = nil
	recorded := recordedReviewBoundRefusal(refused)
	a.state.ReviewBoundRefusal = &recorded
	a.state.ReviewBoundReturned = true
}

// reviewBoundRepairPrompt hands a change the size check refused back to the
// developer that produced it, once. It lists each file kept out with its size
// and the limit it was compared against, which are the numbers making the
// change fit starts from, and it says that a second refusal stops the run, so a
// developer that cannot make the change smaller says so rather than trying
// again.
func reviewBoundRepairPrompt(invariants, scratchDirectory string, checks []string, limits gitworktree.DiffLimits, held toolcatalog.Held, refusal runstate.ReviewBoundRefusal, attempt, limit int) string {
	var prompt strings.Builder
	prompt.WriteString(developerContract(scratchDirectory, checks, limits, held))
	prompt.WriteString("\n\n")
	prompt.WriteString(deliveredInvariantSection(invariants))
	prompt.WriteString("# Too large to review: repair required\n\n")
	fmt.Fprintf(&prompt, "Your change is too large for the reviewer's copy, so it was refused before any check ran and before it reached a reviewer: source and test files have to be shown to the reviewer whole, and everything the reviewer is shown together is held to %d KiB, so the size limits would keep the files below out or the copy is too large as a whole. This is repair attempt %d of %d. Continue the change already in your worktree instead of starting over, and make it fit.\n\n", review.MaxReviewInputBytes>>10, attempt, limit)
	prompt.WriteString("What the size check found:\n\n")
	for _, file := range refusal.Files {
		prompt.WriteString("- " + file + "\n")
	}
	if refusal.Omitted > 0 {
		fmt.Fprintf(&prompt, "- and %d more source or test files not listed here\n", refusal.Omitted)
	}
	prompt.WriteString("\nA change can often be made to fit: leave out a generated or vendored file, record a large fixture as test data under a testdata directory, or do the work with a smaller edit. This change is handed back once. If it is refused again, the run stops and goes to the development manager, most often to split the item, with nothing checked or reviewed. If the change cannot be made smaller and still do what the item asks, leave it as it is and say so and why in your summary. Finish with a concise summary of the whole change.")
	return prompt.String()
}

// reviewBoundContract is the section of the developer's contract that states
// the size limits the run is held to, beside what the developer verifies before
// submitting. It is built from the limits the reviewer's copy is rendered with,
// the project's review_limits as reviewDiffLimits reads them, so the numbers the
// developer is told are the ones the size check compares.
func reviewBoundContract(limits gitworktree.DiffLimits) string {
	resolved := limits.WithDefaults()
	return fmt.Sprintf(`# How large a change the reviewer can be shown

Before any check runs, the harness measures your change the way the reviewer's copy of it is rendered. Every source and test file has to fit in that copy whole. The limits are: %d KiB of diff for the whole change; %d KiB for one new file; and %d new files. A change that would keep a source or test file out of the copy is refused before it is checked or reviewed. Test data and generated files — under a testdata or fixtures directory, golden files, lock files, files marked as generated — are not held to them. The first refusal on a run is handed back to you, with each file kept out and its size, and spends one repair attempt; a second refusal stops the run and goes to the development manager. Keep generated and vendored files out of the change, and check its size before you hand it over.`,
		resolved.MaxTotalBytes>>10, resolved.MaxFileBytes>>10, resolved.MaxFiles)
}
