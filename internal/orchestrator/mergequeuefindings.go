package orchestrator

// A change the merge queue's reviewer sent back, as its repair is handed it:
// every finding of that review, kept with the candidate's generation, carried on
// the hand-back, and recorded on the run beside the bounded reason
// (runstate.CheckFailure.QueueReview). The reason, the item's note and the
// development manager's list each either carry the findings whole or say where
// they are whole and how to read them.

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// queueReviewCommand is what a run records as having failed where no check did.
const queueReviewCommand = "the merge queue candidate's review"

// queueReviewSummaryBound is what a generation's record takes of a summary.
const queueReviewSummaryBound = 4 << 10

const queueReviewSummaryCut = "\n[cut; the rest of this summary was not recorded]"

// boundedReviewSummary is a review's summary within the generation's bound,
// saying where it was cut.
func boundedReviewSummary(summary string) string {
	if len(summary) <= queueReviewSummaryBound {
		return summary
	}
	cut := queueReviewSummaryBound - len(queueReviewSummaryCut)
	for cut > 0 && (summary[cut]&0xC0) == 0x80 {
		cut--
	}
	return summary[:cut] + queueReviewSummaryCut
}

// maxHandbackReasonBytes is what a hand-back's reason may hold, inside the
// queue record's bound on a text (runstate.MaxMergeQueueTextBytes).
const maxHandbackReasonBytes = 1500

// maxQueueReviewNoteBytes bounds what a hand-back writes of a review's summary
// and findings on the item and the blocker. It sits well inside the blocker's
// own bound (runstate.MaxBlockerBytes), with the reason, the marker and a failed
// check's output beside it, so that bound never cuts the findings.
const maxQueueReviewNoteBytes = 10 << 10

// queueReviewReadAt says where a merge queue review's whole text is kept and
// how to read it. The run's record keeps the summary and every finding whole,
// as the check failure's queue review, until a repair starts from it.
func queueReviewReadAt(workItemID, runID string) string {
	return fmt.Sprintf("run %s's record keeps the reviewer's summary and every finding whole: `yoyo status %s` prints each finding, and `yoyo status %s --json` carries them under failing_check.queue_review",
		runID, workItemID, workItemID)
}

// queueRecordReadAt says where the merge queue keeps a review whole for a
// hand-back that is not written on its run: the review is kept on the entry's
// landing record beside the queue.
func queueRecordReadAt(entry runstate.MergeQueueEntry) string {
	return fmt.Sprintf("the merge queue's record of entry %s keeps the reviewer's summary and every finding whole, as the review of its hand-back, in landing-%s.json in the folder the harness keeps for the merge queue of %s, among the product's records in its state directory",
		entry.EntryID, entry.EntryID, entry.TargetBranch)
}

// handbackReason is a failure's reason as a hand-back records it, followed by
// suffix. A reason that carries a review is shortened between words and ends
// saying where, which names where the whole review is, so the suffix is never
// what is cut and no reader is left with half a word of the reviewer's summary;
// any other reason is folded as before.
func handbackReason(failure MergeQueueFailure, where, suffix string) string {
	if failure.Review == nil {
		return oneline.Fold(failure.Reason+suffix, maxHandbackReasonBytes)
	}
	suffix = oneline.Fold(suffix, maxHandbackReasonBytes/3)
	return oneline.Shorten(failure.Reason, where, maxHandbackReasonBytes-len(suffix)) + suffix
}

// queueReviewNotes is what a hand-back over a review writes on the item, after
// its reason: each finding whole, numbered, with its file and line, and the
// reviewer's summary where the reason had to shorten it and room is left. The
// findings are given the room first, because they are what a repair or a
// decision acts on. A finding that does not fit is left out whole rather than
// cut, with every one after it so the numbering holds, and the note then says
// what was left out and, in where's words, where to read it.
func queueReviewNotes(review runstate.ReviewBefore, reason, where string) string {
	room := maxQueueReviewNoteBytes
	var findings strings.Builder
	left := 0
	if len(review.Findings) == 0 {
		findings.WriteString("\nThe reviewer recorded no findings beside its summary.\n")
	} else {
		findings.WriteString(fmt.Sprintf("\nThe reviewer's %d finding(s), each whole:\n", len(review.Findings)))
		for index, finding := range review.Findings {
			location := ""
			if finding.File != "" {
				location = finding.File
				if finding.Line > 0 {
					location = fmt.Sprintf("%s:%d", finding.File, finding.Line)
				}
				location = " (" + location + ")"
			}
			said := fmt.Sprintf("%d. [%s]%s %s\n", index+1, finding.Severity, location, strings.TrimSpace(finding.Message))
			if left > 0 || findings.Len()+len(said) > room {
				left++
				continue
			}
			findings.WriteString(said)
		}
	}
	room -= findings.Len()
	var notes strings.Builder
	summaryLeftOut := false
	if summary := strings.TrimSpace(review.Summary); summary != "" && strings.Contains(reason, oneline.Shortened) {
		if whole := "\nThe reviewer's summary, whole:\n" + summary + "\n"; len(whole) <= room {
			notes.WriteString(whole)
		} else {
			summaryLeftOut = true
		}
	}
	notes.WriteString(findings.String())
	// The pointer is said whatever room is left: it is what a reader of a note
	// that could not hold everything needs most.
	switch {
	case left > 0 && summaryLeftOut:
		fmt.Fprintf(&notes, "The reviewer's summary and %d of the %d findings do not fit in this note and are not written here; %s.\n", left, len(review.Findings), where)
	case left > 0:
		fmt.Fprintf(&notes, "%d of the %d findings do not fit in this note and are not written here; %s.\n", left, len(review.Findings), where)
	case summaryLeftOut:
		fmt.Fprintf(&notes, "The reviewer's summary does not fit in this note and is not written here; %s.\n", where)
	}
	return notes.String()
}

// queueReviewWithoutFindings reports a hand-back over the queue's review made by
// a build that kept only the review's summary.
func queueReviewWithoutFindings(failure runstate.CheckFailure) bool {
	return failure.QueueReview == nil && failure.Command == queueReviewCommand && strings.Contains(failure.Output, "the independent reviewer decided ")
}

// writeQueueReview writes the repair a merge queue's review asks for, after the
// contract and the invariants every repair prompt opens with.
func writeQueueReview(prompt *strings.Builder, review runstate.ReviewBefore, failure runstate.CheckFailure, attempt, limit int) {
	prompt.WriteString("# The merge queue's review: repair required\n\n")
	fmt.Fprintf(prompt, "Your change was approved and queued to land, and the independent reviewer of the merge queue's candidate, commit %s, which is the target branch with your change merged onto it, decided %q. This is repair attempt %d of %d. Continue the change already in your worktree instead of starting over, and resolve every finding below.\n\n", review.ReviewedCommit, review.Decision, attempt, limit)
	if summary := strings.TrimSpace(review.Summary); summary != "" {
		prompt.WriteString("Reviewer summary: " + summary + "\n\n")
	}
	if len(review.Findings) == 0 {
		prompt.WriteString("No findings are recorded beside that review.\n\n")
	} else if encoded, err := json.MarshalIndent(review.Findings, "", "  "); err == nil {
		prompt.WriteString("Every finding of that review:\n\n")
		prompt.Write(encoded)
		prompt.WriteString("\n\n")
	}
	if failure.Output != "" {
		prompt.WriteString("The queue's own account, which repeats the summary above within a limit of its own:\n\n```\n" + failure.Output + "\n```\n\n")
	}
	prompt.WriteString("Fix each finding, re-run the relevant checks, and finish with a concise summary of the whole change that stands on its own rather than pointing to an earlier attempt's summary. If a finding is wrong, say why in your summary rather than leaving it unaddressed. The harness checks and reviews the repaired change again before it is queued.")
}
