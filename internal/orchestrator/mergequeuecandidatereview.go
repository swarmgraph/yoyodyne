package orchestrator

// The review of a candidate that carries several entries:
// docs/designs/merge-queue-design.md, section 6.1, "A candidate of several
// entries". The reviewer is given every entry with its own work item and
// judges each change against its own item. Its verdict approves the candidate,
// refuses named entries (review.Verdict.Refuses, recorded as
// MergeQueueReviewEvidence.RefusedEntries), or refuses the candidate as a
// whole. A candidate of one entry is reviewed exactly as it always was: nothing
// here adds to its request but the message its item was started from, where it
// was started from one (candidateIntakeMessages).
//
// What a refusal naming entries does is recovery's (mergequeuerefusedentries.go).

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// candidateItem is one entry of a candidate of several, with the queue's
// record of it and its work item as the tracker has it now.
type candidateItem struct {
	listed runstate.MergeQueueCandidateEntry
	entry  runstate.MergeQueueEntry
	item   beads.WorkItem
}

// candidateItems is every entry of the generation's candidate with its work
// item, in the order the candidate applied them, and nil for a candidate of
// one entry. first is the work item of the generation's own entry, already
// read.
func (w MergeQueueWorker) candidateItems(ctx context.Context, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, first beads.WorkItem) ([]candidateItem, error) {
	listed, err := generation.CandidateEntries()
	if err != nil {
		return nil, err
	}
	if len(listed) < 2 {
		return nil, nil
	}
	entries, err := w.Queue.Entries(key)
	if err != nil {
		return nil, fmt.Errorf("read the entries generation %d's candidate carries: %w", generation.Number, err)
	}
	byID := map[string]runstate.MergeQueueEntry{}
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	items := make([]candidateItem, 0, len(listed))
	for index, one := range listed {
		entry, found := byID[one.EntryID]
		if !found {
			return nil, fmt.Errorf("entry %s, which generation %d's candidate carries, is not in the queue's record", one.EntryID, generation.Number)
		}
		item := first
		if index > 0 {
			if item, err = w.Pipeline.Tracker.Show(ctx, one.WorkItemID); err != nil {
				return nil, fmt.Errorf("read work item %s for the candidate's review: %w", one.WorkItemID, err)
			}
		}
		items = append(items, candidateItem{listed: one, entry: entry, item: item})
	}
	return items, nil
}

// reviewCandidateEntries is the list the reviewer is told the candidate
// carries, and nil for a candidate of one entry.
func reviewCandidateEntries(items []candidateItem) []review.CandidateEntry {
	if len(items) < 2 {
		return nil
	}
	entries := make([]review.CandidateEntry, 0, len(items))
	for _, one := range items {
		entries = append(entries, review.CandidateEntry{EntryID: one.listed.EntryID, RunID: one.listed.RunID, WorkItemID: one.listed.WorkItemID, Title: one.item.Title})
	}
	return entries
}

// candidateItemTexts is every entry's work item text, for choosing the
// invariants the candidate is judged against.
func candidateItemTexts(items []candidateItem) []string {
	var texts []string
	for _, one := range items {
		texts = append(texts, one.item.Title, one.item.Description, one.item.Design, one.item.AcceptanceCriteria)
	}
	return texts
}

// severalCandidateReviewContext is what the harness knows about a candidate of
// several entries, and each entry's work item as it was approved, under a
// heading naming its entry id so each change is judged against its own item.
func severalCandidateReviewContext(items []candidateItem, generation runstate.MergeQueueGeneration) string {
	lines := []string{
		fmt.Sprintf("# Merge queue candidate carrying %d changes", len(items)),
		"",
		fmt.Sprintf("The candidate under review is commit `%s`: the target branch `%s` at `%s` with each change below merged onto it in order. It is the exact revision that would land, and nothing else is.",
			generation.Candidate, generation.TargetBranch, generation.TargetBase),
		"",
		"Each change was approved on the base it was written against. That approval does not answer for this candidate: the target has other work in it now, and the other changes of the candidate are in it too. What you are asked is whether each change, combined with that work, still does what its own item asks and breaks nothing. The configured checks have already run on this candidate, and their results are below.",
	}
	if ahead := generation.BuiltAhead; ahead != nil {
		lines = append(lines, "",
			fmt.Sprintf("This candidate was built ahead: its base `%s` is the candidate of the change before it in the queue, which has not landed yet, so the target is at `%s` for now. It lands only if the target becomes exactly `%s`; otherwise this review is set aside and the changes are built and reviewed again.",
				ahead.Candidate, ahead.OnTarget, ahead.Candidate))
	}
	for index, one := range items {
		lines = append(lines, "",
			fmt.Sprintf("## Change %d of %d, entry id `%s`: %s, %s", index+1, len(items), one.listed.EntryID, one.listed.WorkItemID, one.item.Title),
			"",
			fmt.Sprintf("From run %s. %s", one.listed.RunID, entryAdmittedSays(one.entry, generation.TargetBranch, one.listed.Head)),
			"",
			"### Description",
			"",
			strings.TrimSpace(one.item.Description),
		)
		if strings.TrimSpace(one.item.Design) != "" {
			lines = append(lines, "", "### Design guidance", "", strings.TrimSpace(one.item.Design))
		}
		if strings.TrimSpace(one.item.AcceptanceCriteria) != "" {
			lines = append(lines, "", "### Acceptance criteria", "", strings.TrimSpace(one.item.AcceptanceCriteria))
		}
	}
	return strings.Join(lines, "\n") + "\n\n"
}

// candidateIntakeMessages is the message each work item a candidate carries
// was started from, for the queue's reviewer, and empty where none was
// (docs/designs/scheduled-message-intake.md, section 3, "Every review sees the
// message"). It goes after the context of every entry. A candidate of one entry
// is given its item's section as the run's reviewer is; one of several gives
// each item started from a message a section of its own, headed by that change
// and item, in the order the candidate applied them. The text is read from the
// intake record each time, through intakeMessageEvidence, so it is marked as
// untrusted text from outside with secrets removed, or says why it could not be
// read, and no copy of it is kept anywhere. It is never among the texts that
// choose the review's invariants.
func (p Pipeline) candidateIntakeMessages(first beads.WorkItem, items []candidateItem) string {
	if len(items) < 2 {
		section := strings.TrimLeft(p.intakeMessageEvidence(first), "\n")
		if section == "" {
			return ""
		}
		return section + "\n"
	}
	var sections []string
	for index, one := range items {
		section := strings.TrimLeft(p.intakeMessageEvidence(one.item), "\n")
		if section == "" {
			continue
		}
		// The section's own heading is put under the change's, so the reviewer can
		// tell which message belongs to which change.
		if strings.HasPrefix(section, "# ") {
			section = "##" + section
		}
		sections = append(sections, fmt.Sprintf("## The message change %d of %d was started from: entry id `%s`, %s, %s\n\n%s",
			index+1, len(items), one.listed.EntryID, one.listed.WorkItemID, one.item.Title, section))
	}
	if len(sections) == 0 {
		return ""
	}
	return fmt.Sprintf("# The messages changes of this candidate were started from\n\n%d of the %d changes this candidate carries were made for work items the harness started from intake messages. Each message is under the change it belongs to, and is judged only against that change.\n\n",
		len(sections), len(items)) + strings.Join(sections, "\n") + "\n"
}

// entryAdmittedSays is how one entry of a candidate of several came to the
// queue, and the head the candidate applied for it.
func entryAdmittedSays(entry runstate.MergeQueueEntry, target, head string) string {
	if entry.ResolvedHead != "" {
		return fmt.Sprintf("Its change was approved at head `%s`, handed back because it no longer merged onto `%s`, and resolved at head `%s`, which no reviewer has approved; the candidate applies `%s`.", entry.ApprovedHead, target, entry.ResolvedHead, head)
	}
	return fmt.Sprintf("Its change was approved at head `%s`; the candidate applies `%s`.", entry.ApprovedHead, head)
}
